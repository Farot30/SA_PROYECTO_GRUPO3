package application

import (
	"context"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/idempotency"
	"github.com/google/uuid"
)

// OrdenCreadaEvent representa el evento consumido por el módulo pagos.
type OrdenCreadaEvent struct {
	EventID    string
	OrdenID    string
	Monto      float64
	MetodoPago string
}

// Service implementa el simulador de cobros idempotente.
type Service struct {
	repo        domain.Repository
	idempotency idempotency.Store
	forzarFalla domain.MotivoRechazo
	now         func() time.Time
}

func NewService(repo domain.Repository, idem idempotency.Store) *Service {
	return &Service{
		repo:        repo,
		idempotency: idem,
		now:         time.Now,
	}
}

// SetForzarFalla configura una falla global (FONDOS_INSUFICIENTES, TARJETA_RECHAZADA, ERROR_PROVEEDOR, TIMEOUT).
func (s *Service) SetForzarFalla(motivo string) {
	switch domain.MotivoRechazo(motivo) {
	case domain.MotivoFondosInsuficientes,
		domain.MotivoTarjetaRechazada,
		domain.MotivoErrorProveedor,
		domain.MotivoTimeout:
		s.forzarFalla = domain.MotivoRechazo(motivo)
	default:
		s.forzarFalla = ""
	}
}

// ProcesarOrdenCreada verifica idempotencia en Redis, simula el cobro y persiste Pago + Outbox.
// Retorna (pago, true, nil) si fue procesado, o (Pago{}, false, nil) si el evento era duplicado.
func (s *Service) ProcesarOrdenCreada(ctx context.Context, evt OrdenCreadaEvent) (domain.Pago, bool, error) {
	if s.idempotency != nil {
		duplicado, err := s.idempotency.CheckAndMark(ctx, evt.EventID, 24*time.Hour)
		if err != nil {
			return domain.Pago{}, false, err
		}
		if duplicado {
			return domain.Pago{}, false, nil
		}
	}

	ahora := s.now().UTC()
	pago := domain.Pago{
		ID:         uuid.NewString(),
		OrdenID:    evt.OrdenID,
		Monto:      evt.Monto,
		MetodoPago: evt.MetodoPago,
		CreadoEn:   ahora,
	}

	if s.forzarFalla != "" {
		pago.Estado = domain.PagoRechazado
		pago.MotivoRechazo = s.forzarFalla
	} else {
		switch evt.MetodoPago {
		case domain.MetodoTarjetaSinFondos:
			pago.Estado = domain.PagoRechazado
			pago.MotivoRechazo = domain.MotivoFondosInsuficientes
		case domain.MetodoTarjetaRechazada:
			pago.Estado = domain.PagoRechazado
			pago.MotivoRechazo = domain.MotivoTarjetaRechazada
		case domain.MetodoErrorProveedor:
			pago.Estado = domain.PagoRechazado
			pago.MotivoRechazo = domain.MotivoErrorProveedor
		case domain.MetodoTimeout:
			pago.Estado = domain.PagoRechazado
			pago.MotivoRechazo = domain.MotivoTimeout
		default:
			pago.Estado = domain.PagoAprobado
			pago.Referencia = "AUTH-" + uuid.NewString()[:8]
		}
	}

	corrID := correlation.FromContext(ctx)
	if err := s.repo.GuardarConOutbox(ctx, pago, corrID); err != nil {
		if s.idempotency != nil {
			_ = s.idempotency.Release(ctx, evt.EventID)
		}
		return domain.Pago{}, false, err
	}

	return pago, true, nil
}
