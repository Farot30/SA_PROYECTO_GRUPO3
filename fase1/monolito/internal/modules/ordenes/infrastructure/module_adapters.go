package infrastructure

import (
	"context"

	invapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/application"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
)

// InventarioAdapter adapta inventario/application.Service al puerto de ordenes.
type InventarioAdapter struct {
	svc *invapp.Service
}

func NewInventarioAdapter(svc *invapp.Service) *InventarioAdapter {
	return &InventarioAdapter{svc: svc}
}

func (a *InventarioAdapter) ValidarReservaActiva(ctx context.Context, reservaID string) (domain.ReservaDetalle, error) {
	res, err := a.svc.ValidarReservaActiva(ctx, reservaID)
	if err != nil {
		return domain.ReservaDetalle{}, err
	}
	return domain.ReservaDetalle{
		ReservaID: res.ID,
		EventoID:  res.EventoID,
		AsientoID: res.AsientoID,
		ZonaID:    res.ZonaID,
		Fila:      res.Fila,
		Numero:    res.Numero,
		Precio:    res.Precio,
		UsuarioID: res.UsuarioID,
	}, nil
}

func (a *InventarioAdapter) ObtenerReserva(ctx context.Context, reservaID string) (domain.ReservaDetalle, error) {
	res, err := a.svc.ObtenerReserva(ctx, reservaID)
	if err != nil {
		return domain.ReservaDetalle{}, err
	}
	return domain.ReservaDetalle{
		ReservaID: res.ID,
		EventoID:  res.EventoID,
		AsientoID: res.AsientoID,
		ZonaID:    res.ZonaID,
		Fila:      res.Fila,
		Numero:    res.Numero,
		Precio:    res.Precio,
		UsuarioID: res.UsuarioID,
	}, nil
}

func (a *InventarioAdapter) ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error {
	return a.svc.ConfirmarVentaAsiento(ctx, reservaID, asientoID)
}

func (a *InventarioAdapter) LiberarAsiento(ctx context.Context, reservaID, asientoID string) error {
	return a.svc.LiberarAsiento(ctx, reservaID, asientoID)
}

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
