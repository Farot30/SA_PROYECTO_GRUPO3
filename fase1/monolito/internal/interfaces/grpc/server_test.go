package grpcserver

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	ticketerav1 "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/gen/ticketera/v1"
	catapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/application"
	catdom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/domain"
	invapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/application"
	invdom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/domain"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	notifdom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/domain"
	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	orddom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	ordinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/infrastructure"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type memCatRepo struct {
	eventos []catdom.Evento
}

func (m *memCatRepo) ListarEventos(_ context.Context) ([]catdom.Evento, error) {
	return m.eventos, nil
}

type memInvRepo struct {
	mu       sync.Mutex
	asientos map[string]invdom.Asiento
	reservas map[string]invdom.Reserva
}

func newMemInvRepo(asientos ...invdom.Asiento) *memInvRepo {
	r := &memInvRepo{
		asientos: make(map[string]invdom.Asiento),
		reservas: make(map[string]invdom.Reserva),
	}
	for _, a := range asientos {
		r.asientos[a.ID] = a
	}
	return r
}

func (m *memInvRepo) ListarAsientosPorEvento(_ context.Context, eventoID string) ([]invdom.Asiento, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []invdom.Asiento
	for _, a := range m.asientos {
		if a.EventoID == eventoID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *memInvRepo) ObtenerAsientoPorID(_ context.Context, eventoID, asientoID string) (invdom.Asiento, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.asientos[asientoID]
	if !ok || a.EventoID != eventoID {
		return invdom.Asiento{}, invdom.ErrAsientoNoEncontrado
	}
	return a, nil
}

func (m *memInvRepo) ReservarAsientoOptimista(_ context.Context, reserva invdom.Reserva, versionActual int64, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.asientos[reserva.AsientoID]
	if !ok {
		return invdom.ErrAsientoNoEncontrado
	}
	if a.Version != versionActual || !a.EstaDisponible(time.Now().UTC()) {
		return invdom.ErrConflictoVersion
	}
	exp := reserva.ExpiraEn
	a.Estado = invdom.EstadoReservado
	a.Version++
	a.ReservadoHasta = &exp
	m.asientos[a.ID] = a
	m.reservas[reserva.ID] = reserva
	return nil
}

func (m *memInvRepo) ObtenerReservaPorID(_ context.Context, reservaID string) (invdom.Reserva, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reservas[reservaID]
	if !ok {
		return invdom.Reserva{}, invdom.ErrReservaNoEncontrada
	}
	return r, nil
}

func (m *memInvRepo) ConfirmarVentaAsiento(_ context.Context, reservaID, asientoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.asientos[asientoID]
	a.Estado = invdom.EstadoVendido
	a.Version++
	a.ReservadoHasta = nil
	m.asientos[asientoID] = a
	r := m.reservas[reservaID]
	r.Estado = invdom.ReservaConfirmada
	m.reservas[reservaID] = r
	return nil
}

func (m *memInvRepo) LiberarAsiento(_ context.Context, reservaID, asientoID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.asientos[asientoID]
	a.Estado = invdom.EstadoDisponible
	a.Version++
	a.ReservadoHasta = nil
	m.asientos[asientoID] = a
	r := m.reservas[reservaID]
	r.Estado = invdom.ReservaCancelada
	m.reservas[reservaID] = r
	return nil
}

func (m *memInvRepo) ExpirarReservasVencidas(_ context.Context, _ time.Time) (int, error) {
	return 0, nil
}

type memOrdRepo struct {
	mu      sync.Mutex
	ordenes map[string]orddom.Orden
}

func newMemOrdRepo() *memOrdRepo {
	return &memOrdRepo{ordenes: make(map[string]orddom.Orden)}
}

func (m *memOrdRepo) GuardarConOutbox(_ context.Context, orden orddom.Orden, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ordenes[orden.ID] = orden
	return nil
}

func (m *memOrdRepo) ObtenerPorID(_ context.Context, ordenID string) (orddom.Orden, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.ordenes[ordenID]
	if !ok {
		return orddom.Orden{}, orddom.ErrOrdenNoEncontrada
	}
	return o, nil
}

func (m *memOrdRepo) Actualizar(_ context.Context, orden orddom.Orden) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ordenes[orden.ID] = orden
	return nil
}

type memNotifRepo struct{}

func (m *memNotifRepo) GuardarConOutbox(_ context.Context, _ notifdom.Boleto, _ string) error {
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

func setupBufconnServer(t *testing.T) (ticketerav1.TicketeraServiceClient, healthpb.HealthClient, *ordapp.SagaOrchestrator) {
	t.Helper()

	catSvc := catapp.NewService(&memCatRepo{
		eventos: []catdom.Evento{{
			ID:     "evt-estadio-2026",
			Nombre: "Concierto Estadio 2026",
			Lugar:  "Estadio Nacional",
			Fecha:  time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC),
			Zonas: []catdom.Zona{
				{ID: "zona-vip", EventoID: "evt-estadio-2026", Nombre: "VIP", Precio: 1200},
			},
		}},
	})
	invSvc := invapp.NewService(newMemInvRepo(
		invdom.Asiento{ID: "a1", EventoID: "evt-estadio-2026", ZonaID: "zona-vip", Fila: "A", Numero: 1, Precio: 1200, Estado: invdom.EstadoDisponible, Version: 1},
		invdom.Asiento{ID: "a2", EventoID: "evt-estadio-2026", ZonaID: "zona-vip", Fila: "A", Numero: 2, Precio: 1200, Estado: invdom.EstadoDisponible, Version: 1},
	))
	notifSvc := notifapp.NewService(&memNotifRepo{})
	ordSvc := ordapp.NewSagaOrchestrator(
		newMemOrdRepo(),
		ordinfra.NewInventarioAdapter(invSvc),
		ordinfra.NewNotificacionesAdapter(notifSvc),
		&memIdem{seen: make(map[string]bool)},
	)

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ticketerav1.RegisterTicketeraServiceServer(srv, NewServer(catSvc, invSvc, ordSvc, logger))

	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, healthSrv)

	go func() {
		_ = srv.Serve(lis)
	}()

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient falló: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
		srv.Stop()
		_ = lis.Close()
	})

	return ticketerav1.NewTicketeraServiceClient(conn), healthpb.NewHealthClient(conn), ordSvc
}

func TestGRPC_FlujoCompletoYConcurrencia(t *testing.T) {
	client, healthClient, ordSvc := setupBufconnServer(t)
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(correlation.HeaderKey, "test-corr-1"))

	// 1. Healthcheck
	hResp, err := healthClient.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || hResp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("healthcheck inesperado: resp=%v err=%v", hResp, err)
	}

	// 2. ListarEventos
	evResp, err := client.ListarEventos(ctx, &ticketerav1.ListarEventosRequest{})
	if err != nil || len(evResp.GetEventos()) != 1 {
		t.Fatalf("ListarEventos falló: resp=%v err=%v", evResp, err)
	}

	// 3. ObtenerDisponibilidad (validación y asientos numerados)
	if _, err := client.ObtenerDisponibilidad(ctx, &ticketerav1.ObtenerDisponibilidadRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("se esperaba InvalidArgument para evento_id vacío, obtenido %v", err)
	}
	dispResp, err := client.ObtenerDisponibilidad(ctx, &ticketerav1.ObtenerDisponibilidadRequest{EventoId: "evt-estadio-2026"})
	if err != nil || len(dispResp.GetAsientos()) != 2 {
		t.Fatalf("ObtenerDisponibilidad inesperado: resp=%v err=%v", dispResp, err)
	}

	// 4. Concurrencia gRPC: 200 solicitudes por el asiento a1
	const total = 200
	var okCount, rejectCount atomic.Int32
	var reservaA1 string
	var mu sync.Mutex
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(total)

	for i := 0; i < total; i++ {
		go func() {
			defer wg.Done()
			<-start
			resp, rErr := client.ReservarAsiento(ctx, &ticketerav1.ReservarAsientoRequest{
				EventoId:  "evt-estadio-2026",
				AsientoId: "a1",
				UsuarioId: "usr-concurrente",
			})
			if rErr == nil {
				okCount.Add(1)
				mu.Lock()
				reservaA1 = resp.GetReservaId()
				mu.Unlock()
				return
			}
			code := status.Code(rErr)
			if code == codes.Aborted || code == codes.FailedPrecondition {
				rejectCount.Add(1)
				return
			}
			t.Errorf("código gRPC inesperado: %v (%v)", code, rErr)
		}()
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 1 || rejectCount.Load() != total-1 {
		t.Fatalf("esperado 1 éxito y %d rechazos, obtenido ok=%d reject=%d", total-1, okCount.Load(), rejectCount.Load())
	}

	// 5. Flujo feliz: CrearOrden -> PagoAprobado -> ConsultarOrden
	ordenResp, err := client.CrearOrden(ctx, &ticketerav1.CrearOrdenRequest{
		ReservaId:  reservaA1,
		UsuarioId:  "usr-concurrente",
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil || ordenResp.GetEstado() != "PENDIENTE_PAGO" {
		t.Fatalf("CrearOrden falló: resp=%v err=%v", ordenResp, err)
	}

	if err := ordSvc.ManejarPagoAprobado(ctx, ordapp.PagoAprobadoEvent{
		EventID: "evt-pago-ok-1",
		OrdenID: ordenResp.GetOrdenId(),
	}); err != nil {
		t.Fatalf("ManejarPagoAprobado falló: %v", err)
	}

	consResp, err := client.ConsultarOrden(ctx, &ticketerav1.ConsultarOrdenRequest{OrdenId: ordenResp.GetOrdenId()})
	if err != nil || consResp.GetEstado() != "COMPLETADA" || consResp.GetBoletoQr() == "" {
		t.Fatalf("ConsultarOrden flujo feliz inesperado: resp=%v err=%v", consResp, err)
	}

	// 6. Flujo de compensación sobre asiento a2
	resA2, err := client.ReservarAsiento(ctx, &ticketerav1.ReservarAsientoRequest{
		EventoId:  "evt-estadio-2026",
		AsientoId: "a2",
		UsuarioId: "usr-rechazo",
	})
	if err != nil {
		t.Fatalf("ReservarAsiento a2 falló: %v", err)
	}
	ordenRech, err := client.CrearOrden(ctx, &ticketerav1.CrearOrdenRequest{
		ReservaId:  resA2.GetReservaId(),
		UsuarioId:  "usr-rechazo",
		MetodoPago: "TARJETA_SIN_FONDOS",
	})
	if err != nil {
		t.Fatalf("CrearOrden a2 falló: %v", err)
	}
	if err := ordSvc.ManejarPagoRechazado(ctx, ordapp.PagoRechazadoEvent{
		EventID: "evt-pago-fail-1",
		OrdenID: ordenRech.GetOrdenId(),
		Motivo:  "FONDOS_INSUFICIENTES",
	}); err != nil {
		t.Fatalf("ManejarPagoRechazado falló: %v", err)
	}

	consRech, err := client.ConsultarOrden(ctx, &ticketerav1.ConsultarOrdenRequest{OrdenId: ordenRech.GetOrdenId()})
	if err != nil || consRech.GetEstado() != "CANCELADA" || consRech.GetMotivoRechazo() != "FONDOS_INSUFICIENTES" {
		t.Fatalf("ConsultarOrden compensación inesperado: resp=%v err=%v", consRech, err)
	}

	// Verificar que a2 volvió a DISPONIBLE tras compensación
	dispAfter, err := client.ObtenerDisponibilidad(ctx, &ticketerav1.ObtenerDisponibilidadRequest{EventoId: "evt-estadio-2026"})
	if err != nil {
		t.Fatalf("ObtenerDisponibilidad post-compensación falló: %v", err)
	}
	for _, a := range dispAfter.GetAsientos() {
		if a.GetAsientoId() == "a2" && a.GetEstado() != "DISPONIBLE" {
			t.Fatalf("asiento a2 debía volver a DISPONIBLE, estado actual: %s", a.GetEstado())
		}
	}

	// 7. NotFound para orden inexistente
	if _, err := client.ConsultarOrden(ctx, &ticketerav1.ConsultarOrdenRequest{OrdenId: "no-existe"}); status.Code(err) != codes.NotFound {
		t.Fatalf("se esperaba NotFound, obtenido %v", err)
	}
}
