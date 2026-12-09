package application

import (
	"context"
	"time"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/pagos/domain"
	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/shared/correlation"
	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/shared/idempotency"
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
	now         func() time.Time
}

func NewService(repo domain.Repository, idem idempotency.Store) *Service {
	return &Service{
		repo:        repo,
		idempotency: idem,
		now:         time.Now,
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

	if evt.MetodoPago == domain.MetodoTarjetaSinFondos {
		pago.Estado = domain.PagoRechazado
		pago.MotivoRechazo = domain.MotivoFondosInsuficientes
	} else {
		pago.Estado = domain.PagoAprobado
		pago.Referencia = "AUTH-" + uuid.NewString()[:8]
	}

	corrID := correlation.FromContext(ctx)
	if err := s.repo.GuardarConOutbox(ctx, pago, corrID); err != nil {
		return domain.Pago{}, false, err
	}

	return pago, true, nil
}
