# ADR-002: Base de Datos por Servicio y Estrategia de Migración

- **Estado:** Aceptado
- **Fecha:** 2026-12-15
- **Capa:** Aplicación (Integrante 2)

## Contexto

En Fase 1 todos los módulos compartían la base de datos `ticketera` (esquemas `catalogo`, `inventario`, `ordenes`, `pagos`, `notificaciones`). En Fase 2 cada microservicio extraído debe ser dueño exclusivo de sus datos, prohibiendo que el monolito lea o escriba las tablas de Inventario y Pagos.

## Decisión

Se adopta el patrón **Database per Service** sobre el StatefulSet PostgreSQL aprovisionado por Plataforma (`postgres.datos.svc.cluster.local:5432`):

1. **`ticketera` (Monolito vivo):** conserva únicamente `catalogo.*`, `ordenes.*` y `notificaciones.*`. Se eliminaron los módulos `internal/modules/inventario` e `internal/modules/pagos` del código Go.
2. **`inventario_db` (`inventario-svc`):** contiene exclusivamente `inventario.asientos`, `inventario.reservas` e `inventario.outbox` (`aplicacion/sql/02-inventario-db.sql`).
3. **`pagos_db` (`pagos-svc`):** contiene exclusivamente `pagos.pagos` (con restricción `UNIQUE (orden_id)` para idempotencia) y `pagos.outbox` (`aplicacion/sql/03-pagos-db.sql`).

### Estrategia de Migración sin Tiempo Muerto (Expand-and-Contract)

1. **Expandir:** Plataforma crea `inventario_db` y `pagos_db` en PostgreSQL mediante `postgres-init-configmap.yaml`. Se ejecutan los DDL independientes y se migran los datos históricos con `pg_dump --schema=inventario` / `--schema=pagos` hacia las nuevas bases.
2. **Enrutar (Strangler Fig):** Envoy comienza a dirigir `ObtenerDisponibilidad` y `ReservarAsiento` a `inventario-svc:50052`, mientras el monolito consulta a Inventario por gRPC (`InventarioInternalService`) y a Pagos por Kafka/gRPC.
3. **Contraer:** El monolito ya no compila ni ejecuta consultas SQL contra `inventario.*` o `pagos.*`; sus tablas legadas en `ticketera` pueden archivarse o eliminarse sin afectar la operación.

## Consecuencias

- **Positivas:** Aislamiento total de fallos y bloqueos de BD; `inventario-svc` puede escalar conexiones y pools independientemente de `pagos-svc` y del monolito.
- **Negativas:** Desaparecen los *joins* entre `ordenes` e `inventario`; el monolito obtiene los detalles de reserva vía gRPC (`InventarioInternalService`) y mantiene consistencia eventual mediante Outbox + Kafka + compensación por timeout.
