package domain

import (
	"context"
	"time"
)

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

// ResultadoPago representa la respuesta síncrona de Pagos (opcional junto al flujo por Kafka).
type ResultadoPago struct {
	PagoID        string
	Estado        string
	MotivoRechazo string
	Referencia    string
}

// OrdenRepository define el puerto de persistencia del módulo ordenes.
type OrdenRepository interface {
	GuardarConOutbox(ctx context.Context, orden Orden, correlationID string) error
	ObtenerPorID(ctx context.Context, ordenID string) (Orden, error)
	Actualizar(ctx context.Context, orden Orden) error
	ListarPendientesExpiradas(ctx context.Context, antesDe time.Time, limite int) ([]Orden, error)
}

// InventarioPort desacopla ordenes del microservicio de Inventario vía gRPC.
type InventarioPort interface {
	ValidarReservaActiva(ctx context.Context, reservaID string) (ReservaDetalle, error)
	ObtenerReserva(ctx context.Context, reservaID string) (ReservaDetalle, error)
	ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error
	LiberarAsiento(ctx context.Context, reservaID, asientoID string) error
}

// PagosPort desacopla ordenes del microservicio de Pagos vía gRPC (protegido con Bulkhead + Circuit Breaker).
type PagosPort interface {
	ProcesarPago(ctx context.Context, orden Orden) (ResultadoPago, error)
}

// NotificacionesPort desacopla ordenes de la implementación de notificaciones.
type NotificacionesPort interface {
	EmitirBoleto(ctx context.Context, ordenID string, reserva ReservaDetalle) (qrPayload string, err error)
}
