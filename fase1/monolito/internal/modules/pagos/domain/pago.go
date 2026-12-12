package domain

import (
	"context"
	"time"
)

type EstadoPago string

const (
	PagoAprobado  EstadoPago = "APROBADO"
	PagoRechazado EstadoPago = "RECHAZADO"
)

type MotivoRechazo string

const (
	MotivoFondosInsuficientes MotivoRechazo = "FONDOS_INSUFICIENTES"
	MotivoTarjetaRechazada    MotivoRechazo = "TARJETA_RECHAZADA"
	MotivoErrorProveedor      MotivoRechazo = "ERROR_PROVEEDOR"
	MotivoTimeout             MotivoRechazo = "TIMEOUT"
)

const (
	MetodoTarjetaSinFondos = "TARJETA_SIN_FONDOS"
	MetodoTarjetaRechazada = "TARJETA_RECHAZADA"
	MetodoErrorProveedor   = "ERROR_PROVEEDOR"
	MetodoTimeout          = "TIMEOUT"
)

type Pago struct {
	ID            string
	OrdenID       string
	Monto         float64
	MetodoPago    string
	Estado        EstadoPago
	MotivoRechazo MotivoRechazo
	Referencia    string
	CreadoEn      time.Time
}

// Repository define el puerto de persistencia del módulo pagos.
type Repository interface {
	GuardarConOutbox(ctx context.Context, pago Pago, correlationID string) error
}
