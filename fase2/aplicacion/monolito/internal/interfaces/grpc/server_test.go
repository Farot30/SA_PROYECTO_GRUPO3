package grpcserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	ticketerav1 "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/gen/ticketera/v1"
	catapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/application"
	catdom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/domain"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	notifdom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/domain"
	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	orddom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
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

type memInvPort struct {
	mu        sync.Mutex
	reservas  map[string]orddom.ReservaDetalle
	vendidos  int
	liberados int
}

func (m *memInvPort) ValidarReservaActiva(_ context.Context, reservaID string) (orddom.ReservaDetalle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.reservas[reservaID]
	if !ok {
		return orddom.ReservaDetalle{}, errors.New("reserva no encontrada")
	}
	return r, nil
}

func (m *memInvPort) ObtenerReserva(ctx context.Context, reservaID string) (orddom.ReservaDetalle, error) {
	return m.ValidarReservaActiva(ctx, reservaID)
}

func (m *memInvPort) ConfirmarVentaAsiento(_ context.Context, _, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.vendidos++
	return nil
}

func (m *memInvPort) LiberarAsiento(_ context.Context, _, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.liberados++
	return nil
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

func (m *memOrdRepo) ListarPendientesExpiradas(_ context.Context, antesDe time.Time, _ int) ([]orddom.Orden, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []orddom.Orden
	for _, o := range m.ordenes {
		if o.Estado == orddom.OrdenPendientePago && !o.CreadoEn.After(antesDe) {
			out = append(out, o)
		}
	}
	return out, nil
}

type memNotifRepo struct{}

func (m *memNotifRepo) GuardarConOutbox(_ context.Context, _ notifdom.Boleto, _ string) error {
	return nil
}

func (m *memNotifRepo) MarcarComoUsado(_ context.Context, codigoQR string, _ string) (notifdom.ResultadoValidacion, error) {
	return notifdom.ResultadoValidacion{
		Valido:  false,
		Estado:  "NO_ENCONTRADO",
		Mensaje: "Boleto no encontrado: " + codigoQR,
	}, nil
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

func setupBufconnServer(t *testing.T) (ticketerav1.TicketeraServiceClient, healthpb.HealthClient, *ordapp.SagaOrchestrator, *memInvPort) {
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
	invPort := &memInvPort{
		reservas: map[string]orddom.ReservaDetalle{
			"res-1": {ReservaID: "res-1", EventoID: "evt-estadio-2026", AsientoID: "a1", ZonaID: "zona-vip", Fila: "A", Numero: 1, Precio: 1200, UsuarioID: "usr-1"},
			"res-2": {ReservaID: "res-2", EventoID: "evt-estadio-2026", AsientoID: "a2", ZonaID: "zona-vip", Fila: "A", Numero: 2, Precio: 1200, UsuarioID: "usr-2"},
		},
	}
	notifSvc := notifapp.NewService(&memNotifRepo{})
	ordSvc := ordapp.NewSagaOrchestrator(
		newMemOrdRepo(),
		invPort,
		&notificacionesTestAdapter{svc: notifSvc},
		&memIdem{seen: make(map[string]bool)},
	)

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ticketerav1.RegisterTicketeraServiceServer(srv, NewServer(catSvc, ordSvc, nil, logger))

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

	return ticketerav1.NewTicketeraServiceClient(conn), healthpb.NewHealthClient(conn), ordSvc, invPort
}

type notificacionesTestAdapter struct {
	svc *notifapp.Service
}

func (a *notificacionesTestAdapter) EmitirBoleto(ctx context.Context, ordenID string, r orddom.ReservaDetalle) (string, error) {
	b, err := a.svc.EmitirBoleto(ctx, notifapp.EmitirBoletoCmd{
		OrdenID:   ordenID,
		EventoID:  r.EventoID,
		AsientoID: r.AsientoID,
		Fila:      r.Fila,
		Numero:    r.Numero,
		ZonaID:    r.ZonaID,
	})
	if err != nil {
		return "", err
	}
	return b.QRPayload, nil
}

func TestGRPC_MonolitoVivoYSagaDistribuida(t *testing.T) {
	client, healthClient, ordSvc, invPort := setupBufconnServer(t)
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(correlation.HeaderKey, "test-corr-1"))

	// 1. Healthcheck
	hResp, err := healthClient.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || hResp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("healthcheck inesperado: resp=%v err=%v", hResp, err)
	}

	// 2. ListarEventos (módulo catálogo vivo)
	evResp, err := client.ListarEventos(ctx, &ticketerav1.ListarEventosRequest{})
	if err != nil || len(evResp.GetEventos()) != 1 {
		t.Fatalf("ListarEventos falló: resp=%v err=%v", evResp, err)
	}

	// 3. Flujo feliz: CrearOrden -> PagoAprobado -> ConsultarOrden
	ordenResp, err := client.CrearOrden(ctx, &ticketerav1.CrearOrdenRequest{
		ReservaId:  "res-1",
		UsuarioId:  "usr-1",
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

	// 4. Flujo de compensación sobre res-2
	ordenRech, err := client.CrearOrden(ctx, &ticketerav1.CrearOrdenRequest{
		ReservaId:  "res-2",
		UsuarioId:  "usr-2",
		MetodoPago: "TARJETA_SIN_FONDOS",
	})
	if err != nil {
		t.Fatalf("CrearOrden res-2 falló: %v", err)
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
	if invPort.vendidos != 1 || invPort.liberados != 1 {
		t.Fatalf("esperado vendidos=1 y liberados=1, got vendidos=%d liberados=%d", invPort.vendidos, invPort.liberados)
	}

	// 5. NotFound para orden inexistente
	if _, err := client.ConsultarOrden(ctx, &ticketerav1.ConsultarOrdenRequest{OrdenId: "no-existe"}); status.Code(err) != codes.NotFound {
		t.Fatalf("se esperaba NotFound, obtenido %v", err)
	}
}
