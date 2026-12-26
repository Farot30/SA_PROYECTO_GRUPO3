package domain

import (
	"context"
	"time"
)

type Boleto struct {
	ID          string
	OrdenID     string
	EventoID    string
	AsientoID   string
	Fila        string
	Numero      int
	ZonaID      string
	QRPayload   string
	EmitidoEn   time.Time
	Usado       bool
	UsadoEn     *time.Time
	ValidadoPor string
}

type ResultadoValidacion struct {
	Valido    bool
	Estado    string
	BoletoID  string
	EventoID  string
	AsientoID string
	Fila      string
	Numero    int
	UsadoEn   *time.Time
	Mensaje   string
}

// Repository define el puerto de persistencia del módulo notificaciones.
type Repository interface {
	GuardarConOutbox(ctx context.Context, boleto Boleto, correlationID string) error
	MarcarComoUsado(ctx context.Context, codigoQR string, validadorID string) (ResultadoValidacion, error)
}
