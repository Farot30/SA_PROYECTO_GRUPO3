use chrono::{DateTime, Duration, Utc};
use thiserror::Error;

pub const DURACION_RESERVA_MINUTOS: i64 = 10;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum EstadoAsiento {
    Disponible,
    Reservado,
    Vendido,
}

impl EstadoAsiento {
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::Disponible => "DISPONIBLE",
            Self::Reservado => "RESERVADO",
            Self::Vendido => "VENDIDO",
        }
    }

    pub fn from_db(s: &str) -> Self {
        match s {
            "RESERVADO" => Self::Reservado,
            "VENDIDO" => Self::Vendido,
            _ => Self::Disponible,
        }
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum EstadoReserva {
    Activa,
    Confirmada,
    Expirada,
    Cancelada,
}

impl EstadoReserva {
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::Activa => "ACTIVA",
            Self::Confirmada => "CONFIRMADA",
            Self::Expirada => "EXPIRADA",
            Self::Cancelada => "CANCELADA",
        }
    }

    pub fn from_db(s: &str) -> Self {
        match s {
            "CONFIRMADA" => Self::Confirmada,
            "EXPIRADA" => Self::Expirada,
            "CANCELADA" => Self::Cancelada,
            _ => Self::Activa,
        }
    }
}

#[derive(Clone, Debug)]
pub struct Asiento {
    pub id: String,
    pub evento_id: String,
    pub zona_id: String,
    pub fila: String,
    pub numero: i32,
    pub precio: f64,
    pub estado: EstadoAsiento,
    pub version: i64,
    pub reservado_hasta: Option<DateTime<Utc>>,
}

impl Asiento {
    /// Un asiento está disponible si su estado es DISPONIBLE o si su reserva temporal ya venció.
    pub fn esta_disponible(&self, now: DateTime<Utc>) -> bool {
        match self.estado {
            EstadoAsiento::Disponible => true,
            EstadoAsiento::Reservado => self.reservado_hasta.is_some_and(|exp| exp < now),
            EstadoAsiento::Vendido => false,
        }
    }
}

#[derive(Clone, Debug)]
pub struct Reserva {
    pub id: String,
    pub evento_id: String,
    pub asiento_id: String,
    pub zona_id: String,
    pub fila: String,
    pub numero: i32,
    pub precio: f64,
    pub usuario_id: String,
    pub estado: EstadoReserva,
    pub expira_en: DateTime<Utc>,
    pub creado_en: DateTime<Utc>,
}

impl Reserva {
    pub fn nueva(asiento: &Asiento, usuario_id: String, now: DateTime<Utc>) -> Self {
        Self {
            id: uuid::Uuid::new_v4().to_string(),
            evento_id: asiento.evento_id.clone(),
            asiento_id: asiento.id.clone(),
            zona_id: asiento.zona_id.clone(),
            fila: asiento.fila.clone(),
            numero: asiento.numero,
            precio: asiento.precio,
            usuario_id,
            estado: EstadoReserva::Activa,
            expira_en: now + Duration::minutes(DURACION_RESERVA_MINUTOS),
            creado_en: now,
        }
    }

    pub fn esta_expirada(&self, now: DateTime<Utc>) -> bool {
        self.estado != EstadoReserva::Activa || self.expira_en <= now
    }
}

#[derive(Debug, Error)]
pub enum InventarioError {
    #[error("asiento no encontrado")]
    AsientoNoEncontrado,
    #[error("el asiento no está disponible")]
    AsientoNoDisponible,
    #[error("conflicto de concurrencia al reservar asiento (versión modificada)")]
    ConflictoVersion,
    #[error("reserva no encontrada")]
    ReservaNoEncontrada,
    #[error("la reserva expiró o no está activa")]
    ReservaExpirada,
    #[error("error interno de almacenamiento: {0}")]
    Storage(String),
}

#[cfg(test)]
mod tests {
    use super::*;

    fn sample_asiento(estado: EstadoAsiento, reservado_hasta: Option<DateTime<Utc>>) -> Asiento {
        Asiento {
            id: "a1".into(),
            evento_id: "evt-1".into(),
            zona_id: "zona-vip".into(),
            fila: "A".into(),
            numero: 1,
            precio: 1200.0,
            estado,
            version: 1,
            reservado_hasta,
        }
    }

    #[test]
    fn asiento_disponible_y_reserva_expirada() {
        let now = Utc::now();
        assert!(sample_asiento(EstadoAsiento::Disponible, None).esta_disponible(now));
        assert!(!sample_asiento(EstadoAsiento::Vendido, None).esta_disponible(now));
        assert!(!sample_asiento(EstadoAsiento::Reservado, Some(now + Duration::minutes(5))).esta_disponible(now));
        assert!(sample_asiento(EstadoAsiento::Reservado, Some(now - Duration::seconds(1))).esta_disponible(now));
    }

    #[test]
    fn nueva_reserva_expira_en_10_minutos() {
        let now = Utc::now();
        let asiento = sample_asiento(EstadoAsiento::Disponible, None);
        let reserva = Reserva::nueva(&asiento, "usr-1".into(), now);
        assert_eq!(reserva.estado, EstadoReserva::Activa);
        assert!(!reserva.esta_expirada(now));
        assert!(reserva.esta_expirada(now + Duration::minutes(10)));
    }
}
