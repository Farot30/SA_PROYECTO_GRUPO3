use crate::domain::{Asiento, EstadoAsiento, EstadoReserva, InventarioError, Reserva};
use chrono::{DateTime, Utc};
use serde_json::json;
use sqlx::{PgPool, Row};
use uuid::Uuid;

#[derive(Clone)]
pub struct PostgresInventarioRepo {
    pool: PgPool,
}

impl PostgresInventarioRepo {
    pub fn new(pool: PgPool) -> Self {
        Self { pool }
    }

    pub async fn listar_asientos_por_evento(&self, evento_id: &str) -> Result<Vec<Asiento>, InventarioError> {
        let rows = sqlx::query(
            r#"
            SELECT id, evento_id, zona_id, fila, numero, precio::float8 AS precio,
                   estado, version, reservado_hasta
            FROM inventario.asientos
            WHERE evento_id = $1
            ORDER BY zona_id, fila, numero
            "#,
        )
        .bind(evento_id)
        .fetch_all(&self.pool)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        Ok(rows
            .into_iter()
            .map(|r| Asiento {
                id: r.get("id"),
                evento_id: r.get("evento_id"),
                zona_id: r.get("zona_id"),
                fila: r.get("fila"),
                numero: r.get("numero"),
                precio: r.get("precio"),
                estado: EstadoAsiento::from_db(r.get("estado")),
                version: r.get("version"),
                reservado_hasta: r.get("reservado_hasta"),
            })
            .collect())
    }

    pub async fn obtener_asiento_por_id(
        &self,
        evento_id: &str,
        asiento_id: &str,
    ) -> Result<Asiento, InventarioError> {
        let row = sqlx::query(
            r#"
            SELECT id, evento_id, zona_id, fila, numero, precio::float8 AS precio,
                   estado, version, reservado_hasta
            FROM inventario.asientos
            WHERE id = $1 AND evento_id = $2
            "#,
        )
        .bind(asiento_id)
        .bind(evento_id)
        .fetch_optional(&self.pool)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?
        .ok_or(InventarioError::AsientoNoEncontrado)?;

        Ok(Asiento {
            id: row.get("id"),
            evento_id: row.get("evento_id"),
            zona_id: row.get("zona_id"),
            fila: row.get("fila"),
            numero: row.get("numero"),
            precio: row.get("precio"),
            estado: EstadoAsiento::from_db(row.get("estado")),
            version: row.get("version"),
            reservado_hasta: row.get("reservado_hasta"),
        })
    }

    /// Bloqueo optimista por `version` + inserción de reserva + outbox `ReservaCreada` en la misma transacción.
    pub async fn reservar_asiento_optimista(
        &self,
        reserva: &Reserva,
        version_actual: i64,
        correlation_id: &str,
    ) -> Result<(), InventarioError> {
        let mut tx = self
            .pool
            .begin()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        let updated = sqlx::query(
            r#"
            UPDATE inventario.asientos
            SET estado = 'RESERVADO',
                version = version + 1,
                reservado_hasta = $1
            WHERE id = $2
              AND version = $3
              AND (estado = 'DISPONIBLE' OR (estado = 'RESERVADO' AND reservado_hasta < NOW()))
            "#,
        )
        .bind(reserva.expira_en)
        .bind(&reserva.asiento_id)
        .bind(version_actual)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        if updated.rows_affected() == 0 {
            return Err(InventarioError::ConflictoVersion);
        }

        sqlx::query(
            r#"
            INSERT INTO inventario.reservas
                (id, evento_id, asiento_id, zona_id, fila, numero, precio, usuario_id, estado, expira_en, creado_en)
            VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
            "#,
        )
        .bind(&reserva.id)
        .bind(&reserva.evento_id)
        .bind(&reserva.asiento_id)
        .bind(&reserva.zona_id)
        .bind(&reserva.fila)
        .bind(reserva.numero)
        .bind(reserva.precio)
        .bind(&reserva.usuario_id)
        .bind(reserva.estado.as_str())
        .bind(reserva.expira_en)
        .bind(reserva.creado_en)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        let payload = json!({
            "reservaId": reserva.id,
            "ordenId": "",
            "eventoId": reserva.evento_id,
            "asientoId": reserva.asiento_id,
            "fila": reserva.fila,
            "numero": reserva.numero,
            "zonaId": reserva.zona_id,
            "precio": reserva.precio,
            "compradorId": reserva.usuario_id,
            "expiraEn": reserva.expira_en.timestamp_millis(),
            "creadoEn": reserva.creado_en.timestamp_millis(),
        });

        sqlx::query(
            r#"
            INSERT INTO inventario.outbox
                (id, aggregate_type, aggregate_id, event_type, topic, payload, correlation_id, published, created_at)
            VALUES ($1, 'Reserva', $2, 'ReservaCreada', 'reserva-creada', $3, $4, FALSE, NOW())
            "#,
        )
        .bind(Uuid::new_v4().to_string())
        .bind(&reserva.id)
        .bind(payload)
        .bind(correlation_id)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        tx.commit()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        Ok(())
    }

    pub async fn obtener_reserva_por_id(&self, reserva_id: &str) -> Result<Reserva, InventarioError> {
        let row = sqlx::query(
            r#"
            SELECT id, evento_id, asiento_id, zona_id, fila, numero,
                   precio::float8 AS precio, usuario_id, estado, expira_en, creado_en
            FROM inventario.reservas
            WHERE id = $1
            "#,
        )
        .bind(reserva_id)
        .fetch_optional(&self.pool)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?
        .ok_or(InventarioError::ReservaNoEncontrada)?;

        Ok(Reserva {
            id: row.get("id"),
            evento_id: row.get("evento_id"),
            asiento_id: row.get("asiento_id"),
            zona_id: row.get("zona_id"),
            fila: row.get("fila"),
            numero: row.get("numero"),
            precio: row.get("precio"),
            usuario_id: row.get("usuario_id"),
            estado: EstadoReserva::from_db(row.get("estado")),
            expira_en: row.get("expira_en"),
            creado_en: row.get("creado_en"),
        })
    }

    /// Operación idempotente: confirma asiento como VENDIDO y reserva como CONFIRMADA.
    pub async fn confirmar_venta_asiento(
        &self,
        reserva_id: &str,
        asiento_id: &str,
    ) -> Result<String, InventarioError> {
        let mut tx = self
            .pool
            .begin()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        sqlx::query(
            r#"
            UPDATE inventario.asientos
            SET estado = 'VENDIDO',
                version = version + 1,
                reservado_hasta = NULL
            WHERE id = $1 AND estado <> 'VENDIDO'
            "#,
        )
        .bind(asiento_id)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        sqlx::query(
            r#"
            UPDATE inventario.reservas
            SET estado = 'CONFIRMADA'
            WHERE id = $1 AND estado <> 'CONFIRMADA'
            "#,
        )
        .bind(reserva_id)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        tx.commit()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        Ok("VENDIDO".to_string())
    }

    /// Compensación idempotente: devuelve asiento a DISPONIBLE si no fue vendido y cancela la reserva.
    pub async fn liberar_asiento(
        &self,
        reserva_id: &str,
        asiento_id: &str,
    ) -> Result<String, InventarioError> {
        let mut tx = self
            .pool
            .begin()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        sqlx::query(
            r#"
            UPDATE inventario.asientos
            SET estado = 'DISPONIBLE',
                version = version + 1,
                reservado_hasta = NULL
            WHERE id = $1 AND estado = 'RESERVADO'
            "#,
        )
        .bind(asiento_id)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        sqlx::query(
            r#"
            UPDATE inventario.reservas
            SET estado = 'CANCELADA'
            WHERE id = $1 AND estado = 'ACTIVA'
            "#,
        )
        .bind(reserva_id)
        .execute(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        tx.commit()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        Ok("DISPONIBLE".to_string())
    }

    /// Expira reservas activas cuyo tiempo de 10 minutos venció usando FOR UPDATE SKIP LOCKED.
    pub async fn expirar_reservas_vencidas(&self, now: DateTime<Utc>) -> Result<usize, InventarioError> {
        let mut tx = self
            .pool
            .begin()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        let rows = sqlx::query(
            r#"
            SELECT id, evento_id, asiento_id
            FROM inventario.reservas
            WHERE estado = 'ACTIVA' AND expira_en <= $1
            FOR UPDATE SKIP LOCKED
            "#,
        )
        .bind(now)
        .fetch_all(&mut *tx)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        if rows.is_empty() {
            tx.commit()
                .await
                .map_err(|e| InventarioError::Storage(e.to_string()))?;
            return Ok(0);
        }

        let expirado_ms = now.timestamp_millis();
        for row in &rows {
            let res_id: String = row.get("id");
            let evt_id: String = row.get("evento_id");
            let ast_id: String = row.get("asiento_id");

            sqlx::query("UPDATE inventario.reservas SET estado = 'EXPIRADA' WHERE id = $1")
                .bind(&res_id)
                .execute(&mut *tx)
                .await
                .map_err(|e| InventarioError::Storage(e.to_string()))?;

            sqlx::query(
                r#"
                UPDATE inventario.asientos
                SET estado = 'DISPONIBLE',
                    version = version + 1,
                    reservado_hasta = NULL
                WHERE id = $1 AND estado = 'RESERVADO'
                "#,
            )
            .bind(&ast_id)
            .execute(&mut *tx)
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

            let payload = json!({
                "reservaId": res_id,
                "asientoId": ast_id,
                "eventoId": evt_id,
                "expiradoEn": expirado_ms,
            });

            sqlx::query(
                r#"
                INSERT INTO inventario.outbox
                    (id, aggregate_type, aggregate_id, event_type, topic, payload, correlation_id, published, created_at)
                VALUES ($1, 'Reserva', $2, 'ReservaExpirada', 'reserva-expirada', $3, $4, FALSE, $5)
                "#,
            )
            .bind(Uuid::new_v4().to_string())
            .bind(&res_id)
            .bind(payload)
            .bind(Uuid::new_v4().to_string())
            .bind(now)
            .execute(&mut *tx)
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;
        }

        tx.commit()
            .await
            .map_err(|e| InventarioError::Storage(e.to_string()))?;

        Ok(rows.len())
    }

    pub async fn contar_estados_asientos(&self) -> Result<(i64, i64), InventarioError> {
        let row = sqlx::query(
            r#"
            SELECT
                COUNT(*) FILTER (WHERE estado = 'DISPONIBLE') AS disponibles,
                COUNT(*) FILTER (WHERE estado = 'RESERVADO') AS reservados
            FROM inventario.asientos
            "#,
        )
        .fetch_one(&self.pool)
        .await
        .map_err(|e| InventarioError::Storage(e.to_string()))?;

        let disponibles: i64 = row.get("disponibles");
        let reservados: i64 = row.get("reservados");
        Ok((disponibles, reservados))
    }
}
