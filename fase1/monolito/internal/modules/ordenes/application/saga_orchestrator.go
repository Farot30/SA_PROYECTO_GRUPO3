package application

import (
	"context"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/idempotency"
	"github.com/google/uuid"
)

type CrearOrdenCmd struct {
	ReservaID  string
	UsuarioID  string
	MetodoPago string
}

type PagoAprobadoEvent struct {
	EventID string
	OrdenID string
}

type PagoRechazadoEvent struct {
	EventID string
	OrdenID string
	Motivo  string
}

// SagaOrchestrator coordina la Saga orquestada de compra y su compensación.
type SagaOrchestrator struct {
	repo           domain.OrdenRepository
	inventario     domain.InventarioPort
	notificaciones domain.NotificacionesPort
	idempotency    idempotency.Store
	now            func() time.Time
}

func NewSagaOrchestrator(
	repo domain.OrdenRepository,
	inventario domain.InventarioPort,
	notificaciones domain.NotificacionesPort,
	idem idempotency.Store,
) *SagaOrchestrator {
	return &SagaOrchestrator{
		repo:           repo,
		inventario:     inventario,
		notificaciones: notificaciones,
		idempotency:    idem,
		now:            time.Now,
	}
}

// CrearOrden inicia la Saga validando la reserva activa y guardando Orden + OrdenCreada en una transacción.
func (s *SagaOrchestrator) CrearOrden(ctx context.Context, cmd CrearOrdenCmd) (domain.Orden, error) {
	reserva, err := s.inventario.ValidarReservaActiva(ctx, cmd.ReservaID)
	if err != nil {
		return domain.Orden{}, err
	}

	ahora := s.now().UTC()
	orden := domain.Orden{
		ID:            uuid.NewString(),
		ReservaID:     reserva.ReservaID,
		EventoID:      reserva.EventoID,
		AsientoID:     reserva.AsientoID,
		UsuarioID:     cmd.UsuarioID,
		MetodoPago:    cmd.MetodoPago,
		Total:         reserva.Precio,
		Estado:        domain.OrdenPendientePago,
		CreadoEn:      ahora,
		ActualizadoEn: ahora,
	}

	corrID := correlation.FromContext(ctx)
	if err := s.repo.GuardarConOutbox(ctx, orden, corrID); err != nil {
		return domain.Orden{}, err
	}
	return orden, nil
}

// ManejarPagoAprobado completa la orden, confirma el asiento como VENDIDO y emite el boleto QR.
func (s *SagaOrchestrator) ManejarPagoAprobado(ctx context.Context, evt PagoAprobadoEvent) error {
	if s.idempotency != nil {
		duplicado, err := s.idempotency.CheckAndMark(ctx, evt.EventID, 24*time.Hour)
		if err != nil {
			return err
		}
		if duplicado {
			return nil
		}
	}

	orden, err := s.repo.ObtenerPorID(ctx, evt.OrdenID)
	if err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	reserva, err := s.inventario.ObtenerReserva(ctx, orden.ReservaID)
	if err != nil {
		reserva = domain.ReservaDetalle{
			ReservaID: orden.ReservaID,
			EventoID:  orden.EventoID,
			AsientoID: orden.AsientoID,
			UsuarioID: orden.UsuarioID,
			Precio:    orden.Total,
		}
	}

	if err := s.inventario.ConfirmarVentaAsiento(ctx, orden.ReservaID, orden.AsientoID); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	qrPayload, err := s.notificaciones.EmitirBoleto(ctx, orden.ID, reserva)
	if err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	if err := orden.Completar(qrPayload, s.now().UTC()); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	if err := s.repo.Actualizar(ctx, orden); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}
	return nil
}

// ManejarPagoRechazado ejecuta la compensación: cancela la orden y libera el asiento en inventario.
func (s *SagaOrchestrator) ManejarPagoRechazado(ctx context.Context, evt PagoRechazadoEvent) error {
	if s.idempotency != nil {
		duplicado, err := s.idempotency.CheckAndMark(ctx, evt.EventID, 24*time.Hour)
		if err != nil {
			return err
		}
		if duplicado {
			return nil
		}
	}

	orden, err := s.repo.ObtenerPorID(ctx, evt.OrdenID)
	if err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	if err := orden.Cancelar(evt.Motivo, s.now().UTC()); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	if err := s.inventario.LiberarAsiento(ctx, orden.ReservaID, orden.AsientoID); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}

	if err := s.repo.Actualizar(ctx, orden); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return err
	}
	return nil
}

// ConsultarOrden retorna el estado actual de una orden.
func (s *SagaOrchestrator) ConsultarOrden(ctx context.Context, ordenID string) (domain.Orden, error) {
	return s.repo.ObtenerPorID(ctx, ordenID)
}
