package domain

import (
	"errors"
	"time"
)

var (
	ErrAsientoNoDisponible = errors.New("el asiento ya fue reservado o vendido")
	ErrConflictoVersion    = errors.New("conflicto de concurrencia al reservar el asiento")
	ErrAsientoNoEncontrado = errors.New("asiento no encontrado")
	ErrReservaNoEncontrada = errors.New("reserva no encontrada")
	ErrReservaExpirada     = errors.New("la reserva ha expirado o ya no está activa")
)

type EstadoAsiento string

const (
	EstadoDisponible EstadoAsiento = "DISPONIBLE"
	EstadoReservado  EstadoAsiento = "RESERVADO"
	EstadoVendido    EstadoAsiento = "VENDIDO"
)

const DuracionReserva = 10 * time.Minute

type Asiento struct {
	ID             string
	EventoID       string
	ZonaID         string
	Fila           string
	Numero         int
	Precio         float64
	Estado         EstadoAsiento
	Version        int64
	ReservadoHasta *time.Time
}

// EstaDisponible indica si el asiento puede reservarse en el instante dado,
// considerando también reservas temporales ya expiradas.
func (a Asiento) EstaDisponible(now time.Time) bool {
	if a.Estado == EstadoDisponible {
		return true
	}
	if a.Estado == EstadoReservado && a.ReservadoHasta != nil && a.ReservadoHasta.Before(now) {
		return true
	}
	return false
}

type EstadoReserva string

const (
	ReservaActiva     EstadoReserva = "ACTIVA"
	ReservaConfirmada EstadoReserva = "CONFIRMADA"
	ReservaExpirada   EstadoReserva = "EXPIRADA"
	ReservaCancelada  EstadoReserva = "CANCELADA"
)

type Reserva struct {
	ID        string
	EventoID  string
	AsientoID string
	ZonaID    string
	Fila      string
	Numero    int
	Precio    float64
	UsuarioID string
	Estado    EstadoReserva
	ExpiraEn  time.Time
	CreadoEn  time.Time
}

// EstaExpirada indica si la reserva ya venció o dejó de estar activa.
func (r Reserva) EstaExpirada(now time.Time) bool {
	return r.Estado != ReservaActiva || !r.ExpiraEn.After(now)
}
