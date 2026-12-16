package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/resilience"
)

type memOrdenRepo struct {
	mu      sync.Mutex
	ordenes map[string]domain.Orden
	outbox  []string
}

func newMemOrdenRepo() *memOrdenRepo {
	return &memOrdenRepo{ordenes: make(map[string]domain.Orden)}
}

func (m *memOrdenRepo) GuardarConOutbox(_ context.Context, orden domain.Orden, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ordenes[orden.ID] = orden
	m.outbox = append(m.outbox, "OrdenCreada:"+orden.ID)
	return nil
}

func (m *memOrdenRepo) ObtenerPorID(_ context.Context, ordenID string) (domain.Orden, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.ordenes[ordenID]
	if !ok {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	return o, nil
}

func (m *memOrdenRepo) Actualizar(_ context.Context, orden domain.Orden) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.ordenes[orden.ID]; !ok {
		return domain.ErrOrdenNoEncontrada
	}
	m.ordenes[orden.ID] = orden
	return nil
}

func (m *memOrdenRepo) ListarPendientesExpiradas(_ context.Context, antesDe time.Time, _ int) ([]domain.Orden, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Orden
	for _, o := range m.ordenes {
		if o.Estado == domain.OrdenPendientePago && !o.CreadoEn.After(antesDe) {
			out = append(out, o)
		}
	}
	return out, nil
}

type memInvPort struct {
	reservaErr error
	detalle    domain.ReservaDetalle
	vendidos   int
	liberados  int
}

func (m *memInvPort) ValidarReservaActiva(_ context.Context, _ string) (domain.ReservaDetalle, error) {
	if m.reservaErr != nil {
		return domain.ReservaDetalle{}, m.reservaErr
	}
	return m.detalle, nil
}

func (m *memInvPort) ObtenerReserva(_ context.Context, _ string) (domain.ReservaDetalle, error) {
	if m.reservaErr != nil {
		return domain.ReservaDetalle{}, m.reservaErr
	}
	return m.detalle, nil
}

func (m *memInvPort) ConfirmarVentaAsiento(_ context.Context, _, _ string) error {
	m.vendidos++
	return nil
}

func (m *memInvPort) LiberarAsiento(_ context.Context, _, _ string) error {
	m.liberados++
	return nil
}

type memNotifPort struct {
	emitidos      int
	ultimoDetalle domain.ReservaDetalle
}

func (m *memNotifPort) EmitirBoleto(_ context.Context, ordenID string, reserva domain.ReservaDetalle) (string, error) {
	m.emitidos++
	m.ultimoDetalle = reserva
	return "QR-" + ordenID, nil
}

type memIdemStore struct {
	mu   sync.Mutex
	seen map[string]bool
}

func newMemIdemStore() *memIdemStore {
	return &memIdemStore{seen: make(map[string]bool)}
}

func (m *memIdemStore) CheckAndMark(_ context.Context, eventID string, _ time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen[eventID] {
		return true, nil
	}
	m.seen[eventID] = true
	return false, nil
}

func (m *memIdemStore) Release(_ context.Context, eventID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.seen, eventID)
	return nil
}

func TestSagaOrchestrator_FlujoExitosoEIdempotencia(t *testing.T) {
	repo := newMemOrdenRepo()
	inv := &memInvPort{
		detalle: domain.ReservaDetalle{
			ReservaID: "res-1",
			EventoID:  "evt-1",
			AsientoID: "ast-1",
			ZonaID:    "zona-vip",
			Fila:      "A",
			Numero:    1,
			Precio:    1200,
			UsuarioID: "usr-1",
		},
	}
	notif := &memNotifPort{}
	idem := newMemIdemStore()
	saga := NewSagaOrchestrator(repo, inv, notif, idem)

	orden, err := saga.CrearOrden(context.Background(), CrearOrdenCmd{
		ReservaID:  "res-1",
		UsuarioID:  "usr-1",
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil {
		t.Fatalf("CrearOrden falló: %v", err)
	}
	if orden.Estado != domain.OrdenPendientePago {
		t.Fatalf("estado esperado PENDIENTE_PAGO, obtenido %s", orden.Estado)
	}

	if err := saga.ManejarPagoAprobado(context.Background(), PagoAprobadoEvent{
		EventID: "evt-pago-1",
		OrdenID: orden.ID,
	}); err != nil {
		t.Fatalf("ManejarPagoAprobado falló: %v", err)
	}

	// Evento duplicado debe ser ignorado por idempotencia
	if err := saga.ManejarPagoAprobado(context.Background(), PagoAprobadoEvent{
		EventID: "evt-pago-1",
		OrdenID: orden.ID,
	}); err != nil {
		t.Fatalf("ManejarPagoAprobado duplicado falló: %v", err)
	}

	actualizada, _ := saga.ConsultarOrden(context.Background(), orden.ID)
	if actualizada.Estado != domain.OrdenCompletada {
		t.Fatalf("estado esperado COMPLETADA, obtenido %s", actualizada.Estado)
	}
	if actualizada.BoletoQR == "" {
		t.Fatalf("se esperaba BoletoQR generado")
	}
	if inv.vendidos != 1 || notif.emitidos != 1 {
		t.Fatalf("esperado vendidos=1 y emitidos=1, obtenido vendidos=%d emitidos=%d", inv.vendidos, notif.emitidos)
	}
	if notif.ultimoDetalle.Fila != "A" || notif.ultimoDetalle.Numero != 1 {
		t.Fatalf("esperado Fila=A y Numero=1 en boleto, obtenido Fila=%s Numero=%d", notif.ultimoDetalle.Fila, notif.ultimoDetalle.Numero)
	}
}

func TestSagaOrchestrator_CompensacionPagoRechazado(t *testing.T) {
	repo := newMemOrdenRepo()
	inv := &memInvPort{
		detalle: domain.ReservaDetalle{
			ReservaID: "res-2",
			EventoID:  "evt-1",
			AsientoID: "ast-2",
			Precio:    650,
			UsuarioID: "usr-2",
		},
	}
	notif := &memNotifPort{}
	idem := newMemIdemStore()
	saga := NewSagaOrchestrator(repo, inv, notif, idem)

	orden, err := saga.CrearOrden(context.Background(), CrearOrdenCmd{
		ReservaID:  "res-2",
		UsuarioID:  "usr-2",
		MetodoPago: "TARJETA_SIN_FONDOS",
	})
	if err != nil {
		t.Fatalf("CrearOrden falló: %v", err)
	}

	if err := saga.ManejarPagoRechazado(context.Background(), PagoRechazadoEvent{
		EventID: "evt-rechazo-1",
		OrdenID: orden.ID,
		Motivo:  "FONDOS_INSUFICIENTES",
	}); err != nil {
		t.Fatalf("ManejarPagoRechazado falló: %v", err)
	}

	actualizada, _ := saga.ConsultarOrden(context.Background(), orden.ID)
	if actualizada.Estado != domain.OrdenCancelada {
		t.Fatalf("estado esperado CANCELADA, obtenido %s", actualizada.Estado)
	}
	if actualizada.MotivoRechazo != "FONDOS_INSUFICIENTES" {
		t.Fatalf("motivo inesperado: %s", actualizada.MotivoRechazo)
	}
	if inv.liberados != 1 || notif.emitidos != 0 {
		t.Fatalf("esperado liberados=1 y emitidos=0, obtenido liberados=%d emitidos=%d", inv.liberados, notif.emitidos)
	}
}

func TestSagaOrchestrator_ReservaExpirada(t *testing.T) {
	errExp := errors.New("reserva expirada")
	repo := newMemOrdenRepo()
	inv := &memInvPort{reservaErr: errExp}
	saga := NewSagaOrchestrator(repo, inv, &memNotifPort{}, newMemIdemStore())

	_, err := saga.CrearOrden(context.Background(), CrearOrdenCmd{
		ReservaID:  "res-exp",
		UsuarioID:  "usr-1",
		MetodoPago: "TARJETA_CREDITO",
	})
	if !errors.Is(err, errExp) {
		t.Fatalf("se esperaba errExp, obtenido %v", err)
	}
}

type failingPagosPort struct{ err error }

func (f *failingPagosPort) ProcesarPago(_ context.Context, _ domain.Orden) (domain.ResultadoPago, error) {
	return domain.ResultadoPago{}, f.err
}

func TestSagaOrchestrator_CircuitOpenDejaPendienteYCompensaPorTimeout(t *testing.T) {
	repo := newMemOrdenRepo()
	inv := &memInvPort{
		detalle: domain.ReservaDetalle{
			ReservaID: "res-timeout",
			EventoID:  "evt-1",
			AsientoID: "ast-timeout",
			Precio:    500,
			UsuarioID: "usr-3",
		},
	}
	saga := NewSagaOrchestrator(repo, inv, &memNotifPort{}, newMemIdemStore())
	saga.SetPagosPort(&failingPagosPort{err: resilience.ErrCircuitOpen})

	baseTime := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	saga.now = func() time.Time { return baseTime }

	orden, err := saga.CrearOrden(context.Background(), CrearOrdenCmd{
		ReservaID:  "res-timeout",
		UsuarioID:  "usr-3",
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil {
		t.Fatalf("CrearOrden no debía fallar con circuit open: %v", err)
	}
	if orden.Estado != domain.OrdenPendientePago {
		t.Fatalf("esperado PENDIENTE_PAGO, got %s", orden.Estado)
	}

	// Avanza el reloj más allá del timeout de pago (30s) y compensa automáticamente
	saga.now = func() time.Time { return baseTime.Add(35 * time.Second) }
	compensadas, err := saga.CompensarOrdenesExpiradas(context.Background(), 30*time.Second)
	if err != nil || compensadas != 1 {
		t.Fatalf("esperado 1 orden compensada, got compensadas=%d err=%v", compensadas, err)
	}
	if inv.liberados != 1 {
		t.Fatalf("esperado asiento liberado=1, got %d", inv.liberados)
	}
	actualizada, _ := saga.ConsultarOrden(context.Background(), orden.ID)
	if actualizada.Estado != domain.OrdenCancelada || actualizada.MotivoRechazo != "TIMEOUT" {
		t.Fatalf("estado esperado CANCELADA/TIMEOUT, got %s/%s", actualizada.Estado, actualizada.MotivoRechazo)
	}
}
