package domain

import "context"

// ReservaDetalle contiene los datos de la reserva necesarios para orquestar la orden y el boleto.
type ReservaDetalle struct {
	ReservaID string
	EventoID  string
	AsientoID string
	ZonaID    string
	Fila      string
	Numero    int
	Precio    float64
	UsuarioID string
}

// OrdenRepository define el puerto de persistencia del módulo ordenes.
type OrdenRepository interface {
	GuardarConOutbox(ctx context.Context, orden Orden, correlationID string) error
	ObtenerPorID(ctx context.Context, ordenID string) (Orden, error)
	Actualizar(ctx context.Context, orden Orden) error
}

// InventarioPort desacopla ordenes de la implementación de inventario.
type InventarioPort interface {
	ValidarReservaActiva(ctx context.Context, reservaID string) (ReservaDetalle, error)
	ObtenerReserva(ctx context.Context, reservaID string) (ReservaDetalle, error)
	ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error
	LiberarAsiento(ctx context.Context, reservaID, asientoID string) error
}

// NotificacionesPort desacopla ordenes de la implementación de notificaciones.
type NotificacionesPort interface {
	EmitirBoleto(ctx context.Context, ordenID string, reserva ReservaDetalle) (qrPayload string, err error)
}
