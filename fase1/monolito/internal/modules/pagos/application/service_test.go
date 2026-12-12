package application

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/domain"
)

type memPagoRepo struct {
	mu    sync.Mutex
	pagos []domain.Pago
}

func (m *memPagoRepo) GuardarConOutbox(_ context.Context, pago domain.Pago, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pagos = append(m.pagos, pago)
	return nil
}

type memIdem struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (m *memIdem) CheckAndMark(_ context.Context, eventID string, _ time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen[eventID] {
		return true, nil
	}
	m.seen[eventID] = true
	return false, nil
}

func (m *memIdem) Release(_ context.Context, eventID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.seen, eventID)
	return nil
}

func TestPagosService_AprobacionRechazoEIdempotencia(t *testing.T) {
	repo := &memPagoRepo{}
	idem := &memIdem{seen: make(map[string]bool)}
	svc := NewService(repo, idem)

	pagoOK, proc, err := svc.ProcesarOrdenCreada(context.Background(), OrdenCreadaEvent{
		EventID:    "evt-1",
		OrdenID:    "ord-1",
		Monto:      1200,
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil || !proc || pagoOK.Estado != domain.PagoAprobado {
		t.Fatalf("esperado pago aprobado y procesado, got estado=%s proc=%v err=%v", pagoOK.Estado, proc, err)
	}

	// Duplicado con mismo eventID
	_, procDup, err := svc.ProcesarOrdenCreada(context.Background(), OrdenCreadaEvent{
		EventID:    "evt-1",
		OrdenID:    "ord-1",
		Monto:      1200,
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil || procDup {
		t.Fatalf("esperado que evento duplicado sea ignorado, procDup=%v err=%v", procDup, err)
	}

	// Rechazo por fondos insuficientes
	pagoRech, procRech, err := svc.ProcesarOrdenCreada(context.Background(), OrdenCreadaEvent{
		EventID:    "evt-2",
		OrdenID:    "ord-2",
		Monto:      650,
		MetodoPago: domain.MetodoTarjetaSinFondos,
	})
	if err != nil || !procRech || pagoRech.Estado != domain.PagoRechazado || pagoRech.MotivoRechazo != domain.MotivoFondosInsuficientes {
		t.Fatalf("esperado pago rechazado FONDOS_INSUFICIENTES, got=%+v proc=%v err=%v", pagoRech, procRech, err)
	}

	if len(repo.pagos) != 2 {
		t.Fatalf("esperado exactamente 2 pagos persistidos, obtenido %d", len(repo.pagos))
	}

	// Otros motivos por metodo de pago
	for _, tc := range []struct {
		metodo string
		motivo domain.MotivoRechazo
	}{
		{domain.MetodoTarjetaRechazada, domain.MotivoTarjetaRechazada},
		{domain.MetodoErrorProveedor, domain.MotivoErrorProveedor},
		{domain.MetodoTimeout, domain.MotivoTimeout},
	} {
		p, proc, err := svc.ProcesarOrdenCreada(context.Background(), OrdenCreadaEvent{
			EventID:    "evt-" + tc.metodo,
			OrdenID:    "ord-" + tc.metodo,
			Monto:      500,
			MetodoPago: tc.metodo,
		})
		if err != nil || !proc || p.Estado != domain.PagoRechazado || p.MotivoRechazo != tc.motivo {
			t.Fatalf("falló motivo %s: got=%+v proc=%v err=%v", tc.metodo, p, proc, err)
		}
	}

	// Falla global forzada
	svc.SetForzarFalla(string(domain.MotivoTimeout))
	pForz, procForz, err := svc.ProcesarOrdenCreada(context.Background(), OrdenCreadaEvent{
		EventID:    "evt-forzado",
		OrdenID:    "ord-forzado",
		Monto:      500,
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil || !procForz || pForz.Estado != domain.PagoRechazado || pForz.MotivoRechazo != domain.MotivoTimeout {
		t.Fatalf("falló SetForzarFalla: got=%+v proc=%v err=%v", pForz, procForz, err)
	}
}
