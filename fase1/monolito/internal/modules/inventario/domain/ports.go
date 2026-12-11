package domain

import (
	"context"
	"time"
)

// Repository define el puerto de persistencia del módulo inventario.
type Repository interface {
	ListarAsientosPorEvento(ctx context.Context, eventoID string) ([]Asiento, error)
	ObtenerAsientoPorID(ctx context.Context, eventoID, asientoID string) (Asiento, error)
	ReservarAsientoOptimista(ctx context.Context, reserva Reserva, versionActual int64, correlationID string) error
	ObtenerReservaPorID(ctx context.Context, reservaID string) (Reserva, error)
	ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error
	LiberarAsiento(ctx context.Context, reservaID, asientoID string) error
	ExpirarReservasVencidas(ctx context.Context, now time.Time) (int, error)
}
