package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/google/uuid"
)

// Service implementa los casos de uso del módulo inventario.
type Service struct {
	repo domain.Repository
	now  func() time.Time
}

// NewService crea un nuevo servicio de aplicación para inventario.
func NewService(repo domain.Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// ObtenerDisponibilidad retorna la lista de asientos numerados de un evento.
func (s *Service) ObtenerDisponibilidad(ctx context.Context, eventoID string) ([]domain.Asiento, error) {
	return s.repo.ListarAsientosPorEvento(ctx, eventoID)
}

// ReservarAsiento intenta reservar un asiento específico usando bloqueo optimista.
func (s *Service) ReservarAsiento(ctx context.Context, eventoID, asientoID, usuarioID string) (domain.Reserva, error) {
	asiento, err := s.repo.ObtenerAsientoPorID(ctx, eventoID, asientoID)
	if err != nil {
		return domain.Reserva{}, err
	}

	ahora := s.now().UTC()
	if !asiento.EstaDisponible(ahora) {
		return domain.Reserva{}, domain.ErrAsientoNoDisponible
	}

	reserva := domain.Reserva{
		ID:        uuid.NewString(),
		EventoID:  asiento.EventoID,
		AsientoID: asiento.ID,
		ZonaID:    asiento.ZonaID,
		Fila:      asiento.Fila,
		Numero:    asiento.Numero,
		Precio:    asiento.Precio,
		UsuarioID: usuarioID,
		Estado:    domain.ReservaActiva,
		ExpiraEn:  ahora.Add(domain.DuracionReserva),
		CreadoEn:  ahora,
	}

	corrID := correlation.FromContext(ctx)
	if err := s.repo.ReservarAsientoOptimista(ctx, reserva, asiento.Version, corrID); err != nil {
		return domain.Reserva{}, err
	}

	return reserva, nil
}

// ValidarReservaActiva verifica que la reserva exista y no haya expirado.
func (s *Service) ValidarReservaActiva(ctx context.Context, reservaID string) (domain.Reserva, error) {
	reserva, err := s.repo.ObtenerReservaPorID(ctx, reservaID)
	if err != nil {
		return domain.Reserva{}, err
	}
	if reserva.EstaExpirada(s.now().UTC()) {
		return domain.Reserva{}, domain.ErrReservaExpirada
	}
	return reserva, nil
}

// ObtenerReserva retorna los datos de una reserva sin exigir que siga ACTIVA.
func (s *Service) ObtenerReserva(ctx context.Context, reservaID string) (domain.Reserva, error) {
	return s.repo.ObtenerReservaPorID(ctx, reservaID)
}

// ConfirmarVentaAsiento marca el asiento como VENDIDO cuando la orden se completa.
func (s *Service) ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error {
	return s.repo.ConfirmarVentaAsiento(ctx, reservaID, asientoID)
}

// LiberarAsiento devuelve el asiento a estado DISPONIBLE como compensación de la Saga.
func (s *Service) LiberarAsiento(ctx context.Context, reservaID, asientoID string) error {
	return s.repo.LiberarAsiento(ctx, reservaID, asientoID)
}

// ExpirarReservasVencidas expira reservas activas cuyo tiempo de 10 minutos venció.
func (s *Service) ExpirarReservasVencidas(ctx context.Context) (int, error) {
	return s.repo.ExpirarReservasVencidas(ctx, s.now().UTC())
}

// RunExpirationWorker ejecuta periódicamente la expiración de reservas hasta cancelar el contexto.
func (s *Service) RunExpirationWorker(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			count, err := s.ExpirarReservasVencidas(ctx)
			if err != nil {
				if logger != nil {
					logger.Error("error expirando reservas vencidas", slog.String("error", err.Error()))
				}
				continue
			}
			if count > 0 && logger != nil {
				logger.Info("reservas expiradas automáticamente", slog.Int("count", count))
			}
		}
	}
}
