package application

import (
	"context"
	"fmt"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/google/uuid"
)

type EmitirBoletoCmd struct {
	OrdenID   string
	EventoID  string
	AsientoID string
	Fila      string
	Numero    int
	ZonaID    string
}

type Service struct {
	repo domain.Repository
	now  func() time.Time
}

func NewService(repo domain.Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// EmitirBoleto genera un boleto con código QR y lo persiste junto al evento BoletoEmitido en outbox.
func (s *Service) EmitirBoleto(ctx context.Context, cmd EmitirBoletoCmd) (domain.Boleto, error) {
	id := uuid.NewString()
	ahora := s.now().UTC()
	qrPayload := fmt.Sprintf("TICKET|%s|ORD:%s|EVT:%s|AST:%s|%s-%d",
		id, cmd.OrdenID, cmd.EventoID, cmd.AsientoID, cmd.Fila, cmd.Numero,
	)

	boleto := domain.Boleto{
		ID:        id,
		OrdenID:   cmd.OrdenID,
		EventoID:  cmd.EventoID,
		AsientoID: cmd.AsientoID,
		Fila:      cmd.Fila,
		Numero:    cmd.Numero,
		ZonaID:    cmd.ZonaID,
		QRPayload: qrPayload,
		EmitidoEn: ahora,
	}

	corrID := correlation.FromContext(ctx)
	if err := s.repo.GuardarConOutbox(ctx, boleto, corrID); err != nil {
		return domain.Boleto{}, err
	}
	return boleto, nil
}

func (s *Service) ValidarBoleto(ctx context.Context, codigoQR string, validadorID string) (domain.ResultadoValidacion, error) {
	return s.repo.MarcarComoUsado(ctx, codigoQR, validadorID)
}
