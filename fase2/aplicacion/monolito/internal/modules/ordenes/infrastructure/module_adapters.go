package infrastructure

import (
	"context"

	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
)

// NotificacionesAdapter adapta notificaciones/application.Service al puerto de ordenes.
type NotificacionesAdapter struct {
	svc *notifapp.Service
}

func NewNotificacionesAdapter(svc *notifapp.Service) *NotificacionesAdapter {
	return &NotificacionesAdapter{svc: svc}
}

func (a *NotificacionesAdapter) EmitirBoleto(ctx context.Context, ordenID string, reserva domain.ReservaDetalle) (string, error) {
	boleto, err := a.svc.EmitirBoleto(ctx, notifapp.EmitirBoletoCmd{
		OrdenID:   ordenID,
		EventoID:  reserva.EventoID,
		AsientoID: reserva.AsientoID,
		Fila:      reserva.Fila,
		Numero:    reserva.Numero,
		ZonaID:    reserva.ZonaID,
	})
	if err != nil {
		return "", err
	}
	return boleto.QRPayload, nil
}
