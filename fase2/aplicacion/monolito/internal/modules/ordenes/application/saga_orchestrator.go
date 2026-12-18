package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/idempotency"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/metrics"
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

// SagaOrchestrator coordina la Saga orquestada distribuida y su compensación.
type SagaOrchestrator struct {
	repo           domain.OrdenRepository
	inventario     domain.InventarioPort
	pagos          domain.PagosPort
	notificaciones domain.NotificacionesPort
	idempotency    idempotency.Store
	now            func() time.Time
	logger         *slog.Logger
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

// SetPagosPort configura el adaptador gRPC hacia pagos-svc (protegido por Bulkhead y Circuit Breaker).
func (s *SagaOrchestrator) SetPagosPort(pagos domain.PagosPort) {
	s.pagos = pagos
}

// SetLogger configura el logger estructurado del orquestador.
func (s *SagaOrchestrator) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

// CrearOrden inicia la Saga validando la reserva vía gRPC contra inventario-svc
// y guardando Orden + OrdenCreada en una transacción local.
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
	metrics.OrdenesTotal.WithLabelValues(string(orden.Estado)).Inc()

	// Invocación gRPC opcional protegida por Bulkhead + Circuit Breaker + Deadline.
	// Si el circuito está abierto o el bulkhead lleno, la orden permanece PENDIENTE_PAGO
	// para resolución asíncrona vía Kafka o compensación por timeout.
	if s.pagos != nil {
		if _, err := s.pagos.ProcesarPago(ctx, orden); err != nil && s.logger != nil {
			s.logger.Warn("pago síncrono diferido a Kafka/compensación",
				slog.String("orden_id", orden.ID),
				slog.String("correlation_id", corrID),
				slog.String("error", err.Error()),
			)
		}
	}

	return orden, nil
}

// ManejarPagoAprobado completa la orden, confirma el asiento como VENDIDO en inventario-svc y emite el boleto QR.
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
	if orden.Estado == domain.OrdenCompletada {
		return nil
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
	metrics.OrdenesTotal.WithLabelValues(string(orden.Estado)).Inc()
	return nil
}

// ManejarPagoRechazado ejecuta la compensación: cancela la orden y libera el asiento en inventario-svc.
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
	if orden.Estado == domain.OrdenCancelada {
		return nil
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
	metrics.OrdenesTotal.WithLabelValues(string(orden.Estado)).Inc()
	metrics.SagaCompensacionesTotal.WithLabelValues(evt.Motivo).Inc()
	return nil
}

// CompensarOrdenesExpiradas cancela órdenes en PENDIENTE_PAGO cuyo tiempo de espera venció
// y libera sus asientos en inventario-svc para evitar asientos retenidos ante fallos de Pagos.
func (s *SagaOrchestrator) CompensarOrdenesExpiradas(ctx context.Context, paymentTimeout time.Duration) (int, error) {
	if paymentTimeout <= 0 {
		paymentTimeout = 30 * time.Second
	}
	antesDe := s.now().UTC().Add(-paymentTimeout)
	pendientes, err := s.repo.ListarPendientesExpiradas(ctx, antesDe, 50)
	if err != nil {
		return 0, err
	}

	compensadas := 0
	for _, orden := range pendientes {
		if err := orden.Cancelar("TIMEOUT", s.now().UTC()); err != nil {
			continue
		}
		if err := s.inventario.LiberarAsiento(ctx, orden.ReservaID, orden.AsientoID); err != nil {
			if s.logger != nil {
				s.logger.Error("error liberando asiento en compensación por timeout",
					slog.String("orden_id", orden.ID),
					slog.String("error", err.Error()),
				)
			}
			continue
		}
		if err := s.repo.Actualizar(ctx, orden); err != nil {
			continue
		}
		compensadas++
		metrics.OrdenesTotal.WithLabelValues(string(orden.Estado)).Inc()
		metrics.SagaCompensacionesTotal.WithLabelValues("TIMEOUT").Inc()
	}
	return compensadas, nil
}

// RunTimeoutWorker ejecuta periódicamente la compensación de órdenes estancadas en PENDIENTE_PAGO.
func (s *SagaOrchestrator) RunTimeoutWorker(ctx context.Context, interval, paymentTimeout time.Duration) {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := s.CompensarOrdenesExpiradas(ctx, paymentTimeout)
			if err != nil && s.logger != nil {
				s.logger.Error("error en worker de compensación por timeout", slog.String("error", err.Error()))
				continue
			}
			if n > 0 && s.logger != nil {
				s.logger.Info("órdenes compensadas por timeout de pago", slog.Int("count", n))
			}
		}
	}
}

// ConsultarOrden retorna el estado actual de una orden.
func (s *SagaOrchestrator) ConsultarOrden(ctx context.Context, ordenID string) (domain.Orden, error) {
	return s.repo.ObtenerPorID(ctx, ordenID)
}
