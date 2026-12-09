package domain

import (
	"context"
	"time"
)

type Boleto struct {
	ID        string
	OrdenID   string
	EventoID  string
	AsientoID string
	Fila      string
	Numero    int
	ZonaID    string
	QRPayload string
	EmitidoEn time.Time
}

// Repository define el puerto de persistencia del módulo notificaciones.
type Repository interface {
	GuardarConOutbox(ctx context.Context, boleto Boleto, correlationID string) error
}
