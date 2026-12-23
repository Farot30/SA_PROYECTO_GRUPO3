package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
)

type mockNotifRepo struct {
	boleto  domain.Boleto
	boletos map[string]domain.Boleto
	corrID  string
	called  bool
}

func (m *mockNotifRepo) GuardarConOutbox(_ context.Context, boleto domain.Boleto, correlationID string) error {
	m.called = true
	m.boleto = boleto
	m.corrID = correlationID
	if m.boletos == nil {
		m.boletos = make(map[string]domain.Boleto)
	}
	m.boletos[boleto.QRPayload] = boleto
	return nil
}

func (m *mockNotifRepo) MarcarComoUsado(_ context.Context, codigoQR string, validadorID string) (domain.ResultadoValidacion, error) {
	if m.boletos == nil {
		return domain.ResultadoValidacion{
			Valido:  false,
			Estado:  "NO_ENCONTRADO",
			Mensaje: "Boleto no encontrado",
		}, nil
	}
	boleto, existe := m.boletos[codigoQR]
	if !existe {
		return domain.ResultadoValidacion{
			Valido:  false,
			Estado:  "NO_ENCONTRADO",
			Mensaje: "Boleto no encontrado",
		}, nil
	}
	if boleto.Usado {
		return domain.ResultadoValidacion{
			Valido:    false,
			Estado:    "YA_USADO",
			BoletoID:  boleto.ID,
			EventoID:  boleto.EventoID,
			AsientoID: boleto.AsientoID,
			Fila:      boleto.Fila,
			Numero:    boleto.Numero,
			UsadoEn:   boleto.UsadoEn,
			Mensaje:   "Boleto ya utilizado previamente",
		}, nil
	}
	ahora := time.Now().UTC()
	boleto.Usado = true
	boleto.UsadoEn = &ahora
	boleto.ValidadoPor = validadorID
	m.boletos[codigoQR] = boleto
	return domain.ResultadoValidacion{
		Valido:    true,
		Estado:    "VALIDADO",
		BoletoID:  boleto.ID,
		EventoID:  boleto.EventoID,
		AsientoID: boleto.AsientoID,
		Fila:      boleto.Fila,
		Numero:    boleto.Numero,
		UsadoEn:   &ahora,
		Mensaje:   "Boleto validado correctamente",
	}, nil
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

func TestNotificacionesService_ValidarBoletoIdempotente(t *testing.T) {
	repo := &mockNotifRepo{}
	svc := NewService(repo)
	ctx := context.Background()

	boleto, err := svc.EmitirBoleto(ctx, EmitirBoletoCmd{
		OrdenID:   "ord-100",
		EventoID:  "evt-estadio-2026",
		AsientoID: "ast-a2",
		Fila:      "A",
		Numero:    2,
		ZonaID:    "zona-vip",
	})
	if err != nil {
		t.Fatalf("error emitiendo boleto: %v", err)
	}

	primero, err := svc.ValidarBoleto(ctx, boleto.QRPayload, "staff1")
	if err != nil {
		t.Fatalf("error en primer escaneo: %v", err)
	}
	if !primero.Valido || primero.Estado != "VALIDADO" {
		t.Fatalf("primer escaneo esperado VALIDADO, obtenido %+v", primero)
	}

	segundo, err := svc.ValidarBoleto(ctx, boleto.QRPayload, "staff1")
	if err != nil {
		t.Fatalf("error en segundo escaneo: %v", err)
	}
	if segundo.Valido || segundo.Estado != "YA_USADO" {
		t.Fatalf("segundo escaneo esperado YA_USADO, obtenido %+v", segundo)
	}

	inexistente, err := svc.ValidarBoleto(ctx, "TICKET|no-existe", "staff1")
	if err != nil {
		t.Fatalf("error con boleto inexistente: %v", err)
	}
	if inexistente.Valido || inexistente.Estado != "NO_ENCONTRADO" {
		t.Fatalf("boleto inexistente esperado NO_ENCONTRADO, obtenido %+v", inexistente)
	}
}
