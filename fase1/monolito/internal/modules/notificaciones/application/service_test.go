package application

import (
	"context"
	"strings"
	"testing"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/notificaciones/domain"
	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/shared/correlation"
)

type mockNotifRepo struct {
	boleto domain.Boleto
	corrID string
	called bool
}

func (m *mockNotifRepo) GuardarConOutbox(_ context.Context, boleto domain.Boleto, correlationID string) error {
	m.called = true
	m.boleto = boleto
	m.corrID = correlationID
	return nil
}

func TestNotificacionesService_EmitirBoleto(t *testing.T) {
	repo := &mockNotifRepo{}
	svc := NewService(repo)

	ctx := correlation.WithID(context.Background(), "corr-xyz-123")
	boleto, err := svc.EmitirBoleto(ctx, EmitirBoletoCmd{
		OrdenID:   "ord-99",
		EventoID:  "evt-estadio",
		AsientoID: "ast-a1",
		Fila:      "A",
		Numero:    1,
		ZonaID:    "zona-vip",
	})
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if !repo.called {
		t.Fatalf("se esperaba llamada al repositorio")
	}
	if repo.corrID != "corr-xyz-123" {
		t.Fatalf("correlationID esperado corr-xyz-123, obtenido %q", repo.corrID)
	}
	for _, substr := range []string{"TICKET|", "ORD:ord-99", "EVT:evt-estadio", "AST:ast-a1", "A-1"} {
		if !strings.Contains(boleto.QRPayload, substr) {
			t.Fatalf("QRPayload %q no contiene %q", boleto.QRPayload, substr)
		}
	}
}
