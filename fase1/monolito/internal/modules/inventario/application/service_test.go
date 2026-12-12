package application

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/domain"
)

type mockRepo struct {
	mu       sync.Mutex
	asientos map[string]domain.Asiento
	reservas map[string]domain.Reserva
}

func newMockRepo(initial ...domain.Asiento) *mockRepo {
	m := &mockRepo{
		asientos: make(map[string]domain.Asiento),
		reservas: make(map[string]domain.Reserva),
	}
	for _, a := range initial {
		m.asientos[a.ID] = a
	}
	return m
}

func (m *mockRepo) ListarAsientosPorEvento(_ context.Context, eventoID string) ([]domain.Asiento, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Asiento
	for _, a := range m.asientos {
		if a.EventoID == eventoID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *mockRepo) ObtenerAsientoPorID(_ context.Context, eventoID, asientoID string) (domain.Asiento, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.asientos[asientoID]
	if !ok || a.EventoID != eventoID {
		return domain.Asiento{}, domain.ErrAsientoNoEncontrado
	}
	return a, nil
}

func (m *mockRepo) ReservarAsientoOptimista(_ context.Context, reserva domain.Reserva, versionActual int64, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	a, ok := m.asientos[reserva.AsientoID]
	if !ok {
		return domain.ErrAsientoNoEncontrado
	}
	now := time.Now().UTC()
	if a.Version != versionActual || !a.EstaDisponible(now) {
		return domain.ErrConflictoVersion
	}

	exp := reserva.ExpiraEn
	a.Estado = domain.EstadoReservado
	a.Version++
	a.ReservadoHasta = &exp
	m.asientos[a.ID] = a
	m.reservas[reserva.ID] = reserva
	return nil
}

func (m *mockRepo) ObtenerReservaPorID(_ context.Context, reservaID string) (domain.Reserva, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reservas[reservaID]
	if !ok {
		return domain.Reserva{}, domain.ErrReservaNoEncontrada
	}
	return r, nil
}

func (m *mockRepo) ConfirmarVentaAsiento(_ context.Context, reservaID, asientoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.asientos[asientoID]
	a.Estado = domain.EstadoVendido
	a.Version++
	a.ReservadoHasta = nil
	m.asientos[asientoID] = a
	r := m.reservas[reservaID]
	r.Estado = domain.ReservaConfirmada
	m.reservas[reservaID] = r
	return nil
}

func (m *mockRepo) LiberarAsiento(_ context.Context, reservaID, asientoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.asientos[asientoID]
	a.Estado = domain.EstadoDisponible
	a.Version++
	a.ReservadoHasta = nil
	m.asientos[asientoID] = a
	r := m.reservas[reservaID]
	r.Estado = domain.ReservaCancelada
	m.reservas[reservaID] = r
	return nil
}

func (m *mockRepo) ExpirarReservasVencidas(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for id, r := range m.reservas {
		if r.Estado == domain.ReservaActiva && !r.ExpiraEn.After(now) {
			r.Estado = domain.ReservaExpirada
			m.reservas[id] = r
			if a, ok := m.asientos[r.AsientoID]; ok && a.Estado == domain.EstadoReservado {
				a.Estado = domain.EstadoDisponible
				a.Version++
				a.ReservadoHasta = nil
				m.asientos[r.AsientoID] = a
			}
			count++
		}
	}
	return count, nil
}

func TestReservarAsiento_Concurrencia200Solicitudes(t *testing.T) {
	repo := newMockRepo(domain.Asiento{
		ID:       "asiento-vip-a1",
		EventoID: "evt-estadio-2026",
		ZonaID:   "zona-vip",
		Fila:     "A",
		Numero:   1,
		Precio:   1200,
		Estado:   domain.EstadoDisponible,
		Version:  1,
	})
	svc := NewService(repo)

	const totalRequests = 200
	var exitos atomic.Int32
	var fallos atomic.Int32

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(totalRequests)

	for i := 0; i < totalRequests; i++ {
		go func(idx int) {
			defer wg.Done()
			<-start
			_, err := svc.ReservarAsiento(context.Background(), "evt-estadio-2026", "asiento-vip-a1", "user")
			if err == nil {
				exitos.Add(1)
				return
			}
			if errors.Is(err, domain.ErrConflictoVersion) || errors.Is(err, domain.ErrAsientoNoDisponible) {
				fallos.Add(1)
				return
			}
			t.Errorf("error inesperado en goroutine %d: %v", idx, err)
		}(i)
	}

	close(start)
	wg.Wait()

	if exitos.Load() != 1 {
		t.Fatalf("esperado exactamente 1 éxito, obtenido %d", exitos.Load())
	}
	if fallos.Load() != totalRequests-1 {
		t.Fatalf("esperado %d fallos controlados, obtenido %d", totalRequests-1, fallos.Load())
	}
}

func TestReservarAsiento_ReservaExpiradaPuedeReasignarse(t *testing.T) {
	expirado := time.Now().UTC().Add(-1 * time.Minute)
	repo := newMockRepo(domain.Asiento{
		ID:             "asiento-vip-a2",
		EventoID:       "evt-estadio-2026",
		ZonaID:         "zona-vip",
		Fila:           "A",
		Numero:         2,
		Precio:         1200,
		Estado:         domain.EstadoReservado,
		Version:        3,
		ReservadoHasta: &expirado,
	})
	svc := NewService(repo)

	res, err := svc.ReservarAsiento(context.Background(), "evt-estadio-2026", "asiento-vip-a2", "nuevo-usuario")
	if err != nil {
		t.Fatalf("se esperaba poder reservar asiento con reserva expirada, error: %v", err)
	}
	if res.Estado != domain.ReservaActiva {
		t.Fatalf("estado esperado ACTIVA, obtenido %s", res.Estado)
	}
	asiento, _ := repo.ObtenerAsientoPorID(context.Background(), "evt-estadio-2026", "asiento-vip-a2")
	if asiento.Version != 4 {
		t.Fatalf("versión esperada 4, obtenida %d", asiento.Version)
	}
}

func TestExpirarReservasVencidas(t *testing.T) {
	repo := newMockRepo(domain.Asiento{
		ID:       "asiento-exp-1",
		EventoID: "evt-estadio-2026",
		ZonaID:   "zona-vip",
		Fila:     "A",
		Numero:   3,
		Precio:   1200,
		Estado:   domain.EstadoDisponible,
		Version:  1,
	})
	svc := NewService(repo)
	base := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return base }

	res, err := svc.ReservarAsiento(context.Background(), "evt-estadio-2026", "asiento-exp-1", "usr-exp")
	if err != nil {
		t.Fatalf("ReservarAsiento falló: %v", err)
	}

	// Antes de 10 minutos no debe expirar
	svc.now = func() time.Time { return base.Add(9 * time.Minute) }
	if n, err := svc.ExpirarReservasVencidas(context.Background()); err != nil || n != 0 {
		t.Fatalf("esperado 0 expiradas a los 9m, got n=%d err=%v", n, err)
	}

	// A los 10 minutos exactos debe expirar y liberar el asiento
	svc.now = func() time.Time { return base.Add(10 * time.Minute) }
	n, err := svc.ExpirarReservasVencidas(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("esperado 1 expirada a los 10m, got n=%d err=%v", n, err)
	}

	rActual, _ := repo.ObtenerReservaPorID(context.Background(), res.ID)
	if rActual.Estado != domain.ReservaExpirada {
		t.Fatalf("estado esperado EXPIRADA, got %s", rActual.Estado)
	}
	aActual, _ := repo.ObtenerAsientoPorID(context.Background(), "evt-estadio-2026", "asiento-exp-1")
	if aActual.Estado != domain.EstadoDisponible {
		t.Fatalf("asiento esperado DISPONIBLE tras expirar, got %s", aActual.Estado)
	}
}
