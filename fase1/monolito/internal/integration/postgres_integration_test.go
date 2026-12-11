package integration

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	invapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/application"
	invdom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/domain"
	invinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/infrastructure"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	notifinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/infrastructure"
	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	ordinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/infrastructure"
	pagosapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/application"
	pagosinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/infrastructure"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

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

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL no definida; omitiendo pruebas de integración PostgreSQL")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pgxpool.New falló: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("pool.Ping falló: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func cleanupTestEvent(t *testing.T, pool *pgxpool.Pool, eventoID string) {
	t.Helper()
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `DELETE FROM notificaciones.outbox WHERE aggregate_id IN (SELECT id FROM notificaciones.boletos WHERE evento_id = $1)`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM notificaciones.boletos WHERE evento_id = $1`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM pagos.outbox WHERE aggregate_id IN (SELECT p.id FROM pagos.pagos p JOIN ordenes.ordenes o ON p.orden_id = o.id WHERE o.evento_id = $1)`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM pagos.pagos WHERE orden_id IN (SELECT id FROM ordenes.ordenes WHERE evento_id = $1)`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM ordenes.outbox WHERE aggregate_id IN (SELECT id FROM ordenes.ordenes WHERE evento_id = $1)`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM ordenes.ordenes WHERE evento_id = $1`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM inventario.outbox WHERE aggregate_id IN (SELECT id FROM inventario.reservas WHERE evento_id = $1)`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM inventario.reservas WHERE evento_id = $1`, eventoID)
	_, _ = pool.Exec(ctx, `DELETE FROM inventario.asientos WHERE evento_id = $1`, eventoID)
}

func TestPostgres_Concurrencia200SolicitudesBloqueoOptimista(t *testing.T) {
	pool := openTestPool(t)
	ctx := correlation.WithID(context.Background(), "it-corr-200")

	eventoID := "evt-it-" + uuid.NewString()[:8]
	asientoID := "ast-it-" + uuid.NewString()[:8]
	t.Cleanup(func() { cleanupTestEvent(t, pool, eventoID) })

	if _, err := pool.Exec(ctx, `
		INSERT INTO inventario.asientos (id, evento_id, zona_id, fila, numero, precio, estado, version)
		VALUES ($1, $2, 'zona-vip', 'Z', 1, 1200.00, 'DISPONIBLE', 1)
	`, asientoID, eventoID); err != nil {
		t.Fatalf("error insertando asiento de prueba: %v", err)
	}

	invSvc := invapp.NewService(invinfra.NewPostgresRepository(pool))

	const total = 200
	var exitos, conflictos atomic.Int32
	var reservaGanadora string
	var mu sync.Mutex

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(total)

	for i := 0; i < total; i++ {
		go func(idx int) {
			defer wg.Done()
			<-start
			res, err := invSvc.ReservarAsiento(ctx, eventoID, asientoID, "usr-it")
			if err == nil {
				exitos.Add(1)
				mu.Lock()
				reservaGanadora = res.ID
				mu.Unlock()
				return
			}
			if errors.Is(err, invdom.ErrConflictoVersion) || errors.Is(err, invdom.ErrAsientoNoDisponible) {
				conflictos.Add(1)
				return
			}
			t.Errorf("error inesperado en goroutine %d: %v", idx, err)
		}(i)
	}
	close(start)
	wg.Wait()

	if exitos.Load() != 1 || conflictos.Load() != total-1 {
		t.Fatalf("esperado 1 éxito y %d conflictos, obtenido exitos=%d conflictos=%d", total-1, exitos.Load(), conflictos.Load())
	}

	var estado string
	var version int64
	if err := pool.QueryRow(ctx, `SELECT estado, version FROM inventario.asientos WHERE id = $1`, asientoID).Scan(&estado, &version); err != nil {
		t.Fatalf("error consultando asiento: %v", err)
	}
	if estado != "RESERVADO" || version != 2 {
		t.Fatalf("esperado RESERVADO v2, obtenido %s v%d", estado, version)
	}

	var reservasCount, outboxCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventario.reservas WHERE asiento_id = $1`, asientoID).Scan(&reservasCount); err != nil {
		t.Fatalf("error contando reservas: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventario.outbox WHERE aggregate_id = $1 AND event_type = 'ReservaCreada'`, reservaGanadora).Scan(&outboxCount); err != nil {
		t.Fatalf("error contando outbox: %v", err)
	}
	if reservasCount != 1 || outboxCount != 1 {
		t.Fatalf("esperado reservas=1 outbox=1, obtenido reservas=%d outbox=%d", reservasCount, outboxCount)
	}
}

func TestPostgres_SagaOrquestadaFlujoFelizYCompensacion(t *testing.T) {
	pool := openTestPool(t)
	ctx := correlation.WithID(context.Background(), "it-corr-saga")

	eventoID := "evt-it-" + uuid.NewString()[:8]
	asientoOK := "ast-ok-" + uuid.NewString()[:8]
	asientoFail := "ast-fail-" + uuid.NewString()[:8]
	t.Cleanup(func() { cleanupTestEvent(t, pool, eventoID) })

	if _, err := pool.Exec(ctx, `
		INSERT INTO inventario.asientos (id, evento_id, zona_id, fila, numero, precio, estado, version) VALUES
		($1, $3, 'zona-vip', 'A', 10, 1200.00, 'DISPONIBLE', 1),
		($2, $3, 'zona-vip', 'A', 11, 1200.00, 'DISPONIBLE', 1)
	`, asientoOK, asientoFail, eventoID); err != nil {
		t.Fatalf("error insertando asientos de prueba: %v", err)
	}

	idem := &memIdem{seen: make(map[string]bool)}
	invSvc := invapp.NewService(invinfra.NewPostgresRepository(pool))
	notifSvc := notifapp.NewService(notifinfra.NewPostgresRepository(pool))
	pagosSvc := pagosapp.NewService(pagosinfra.NewPostgresRepository(pool), idem)
	ordSvc := ordapp.NewSagaOrchestrator(
		ordinfra.NewPostgresRepository(pool),
		ordinfra.NewInventarioAdapter(invSvc),
		ordinfra.NewNotificacionesAdapter(notifSvc),
		idem,
	)

	// --- Flujo Feliz ---
	resOK, err := invSvc.ReservarAsiento(ctx, eventoID, asientoOK, "usr-ok")
	if err != nil {
		t.Fatalf("ReservarAsiento OK falló: %v", err)
	}
	ordOK, err := ordSvc.CrearOrden(ctx, ordapp.CrearOrdenCmd{
		ReservaID:  resOK.ID,
		UsuarioID:  "usr-ok",
		MetodoPago: "TARJETA_CREDITO",
	})
	if err != nil {
		t.Fatalf("CrearOrden OK falló: %v", err)
	}
	pagoOK, proc, err := pagosSvc.ProcesarOrdenCreada(ctx, pagosapp.OrdenCreadaEvent{
		EventID:    "evt-ord-" + ordOK.ID,
		OrdenID:    ordOK.ID,
		Monto:      ordOK.Total,
		MetodoPago: ordOK.MetodoPago,
	})
	if err != nil || !proc || pagoOK.Estado != "APROBADO" {
		t.Fatalf("ProcesarOrdenCreada OK falló: pago=%+v proc=%v err=%v", pagoOK, proc, err)
	}
	if err := ordSvc.ManejarPagoAprobado(ctx, ordapp.PagoAprobadoEvent{
		EventID: "evt-pag-" + pagoOK.ID,
		OrdenID: ordOK.ID,
	}); err != nil {
		t.Fatalf("ManejarPagoAprobado falló: %v", err)
	}

	var estOrdenOK, qrOK, estAsientoOK string
	if err := pool.QueryRow(ctx, `SELECT estado, boleto_qr FROM ordenes.ordenes WHERE id = $1`, ordOK.ID).Scan(&estOrdenOK, &qrOK); err != nil {
		t.Fatalf("error leyendo orden OK: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT estado FROM inventario.asientos WHERE id = $1`, asientoOK).Scan(&estAsientoOK); err != nil {
		t.Fatalf("error leyendo asiento OK: %v", err)
	}
	if estOrdenOK != "COMPLETADA" || qrOK == "" || estAsientoOK != "VENDIDO" {
		t.Fatalf("estado flujo feliz incorrecto: orden=%s qr=%q asiento=%s", estOrdenOK, qrOK, estAsientoOK)
	}

	var boletosCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM notificaciones.boletos WHERE orden_id = $1`, ordOK.ID).Scan(&boletosCount); err != nil || boletosCount != 1 {
		t.Fatalf("esperado 1 boleto emitido, count=%d err=%v", boletosCount, err)
	}

	// --- Flujo Compensación (TARJETA_SIN_FONDOS) ---
	resFail, err := invSvc.ReservarAsiento(ctx, eventoID, asientoFail, "usr-fail")
	if err != nil {
		t.Fatalf("ReservarAsiento Fail falló: %v", err)
	}
	ordFail, err := ordSvc.CrearOrden(ctx, ordapp.CrearOrdenCmd{
		ReservaID:  resFail.ID,
		UsuarioID:  "usr-fail",
		MetodoPago: "TARJETA_SIN_FONDOS",
	})
	if err != nil {
		t.Fatalf("CrearOrden Fail falló: %v", err)
	}
	pagoFail, procFail, err := pagosSvc.ProcesarOrdenCreada(ctx, pagosapp.OrdenCreadaEvent{
		EventID:    "evt-ord-" + ordFail.ID,
		OrdenID:    ordFail.ID,
		Monto:      ordFail.Total,
		MetodoPago: ordFail.MetodoPago,
	})
	if err != nil || !procFail || pagoFail.Estado != "RECHAZADO" {
		t.Fatalf("ProcesarOrdenCreada Fail inesperado: pago=%+v proc=%v err=%v", pagoFail, procFail, err)
	}
	if err := ordSvc.ManejarPagoRechazado(ctx, ordapp.PagoRechazadoEvent{
		EventID: "evt-pag-" + pagoFail.ID,
		OrdenID: ordFail.ID,
		Motivo:  string(pagoFail.MotivoRechazo),
	}); err != nil {
		t.Fatalf("ManejarPagoRechazado falló: %v", err)
	}

	var estOrdenFail, motivoFail, estAsientoFail string
	var versionFail int64
	if err := pool.QueryRow(ctx, `SELECT estado, motivo_rechazo FROM ordenes.ordenes WHERE id = $1`, ordFail.ID).Scan(&estOrdenFail, &motivoFail); err != nil {
		t.Fatalf("error leyendo orden Fail: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT estado, version FROM inventario.asientos WHERE id = $1`, asientoFail).Scan(&estAsientoFail, &versionFail); err != nil {
		t.Fatalf("error leyendo asiento Fail: %v", err)
	}
	if estOrdenFail != "CANCELADA" || motivoFail != "FONDOS_INSUFICIENTES" || estAsientoFail != "DISPONIBLE" || versionFail != 3 {
		t.Fatalf("compensación incorrecta: orden=%s motivo=%s asiento=%s v%d", estOrdenFail, motivoFail, estAsientoFail, versionFail)
	}
}
