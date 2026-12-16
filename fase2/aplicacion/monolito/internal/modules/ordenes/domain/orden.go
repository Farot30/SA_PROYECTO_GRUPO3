package domain

import (
	"errors"
	"time"
)

var (
	ErrOrdenNoEncontrada  = errors.New("orden no encontrada")
	ErrTransicionInvalida = errors.New("transición de estado de orden no permitida")
)

type EstadoOrden string

const (
	OrdenPendientePago EstadoOrden = "PENDIENTE_PAGO"
	OrdenCompletada    EstadoOrden = "COMPLETADA"
	OrdenCancelada     EstadoOrden = "CANCELADA"
)

type Orden struct {
	ID            string
	ReservaID     string
	EventoID      string
	AsientoID     string
	UsuarioID     string
	MetodoPago    string
	Total         float64
	Estado        EstadoOrden
	MotivoRechazo string
	BoletoQR      string
	CreadoEn      time.Time
	ActualizadoEn time.Time
}

// Completar avanza la máquina de estados de PENDIENTE_PAGO a COMPLETADA.
func (o *Orden) Completar(boletoQR string, now time.Time) error {
	if o.Estado != OrdenPendientePago {
		return ErrTransicionInvalida
	}
	o.Estado = OrdenCompletada
	o.BoletoQR = boletoQR
	o.ActualizadoEn = now
	return nil
}

// Cancelar ejecuta la transición de compensación de PENDIENTE_PAGO a CANCELADA.
func (o *Orden) Cancelar(motivo string, now time.Time) error {
	if o.Estado != OrdenPendientePago {
		return ErrTransicionInvalida
	}
	o.Estado = OrdenCancelada
	o.MotivoRechazo = motivo
	o.ActualizadoEn = now
	return nil
}
