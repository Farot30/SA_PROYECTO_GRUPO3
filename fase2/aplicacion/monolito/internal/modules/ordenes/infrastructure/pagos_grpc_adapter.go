package infrastructure

import (
	"context"
	"time"

	ticketerav1 "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/gen/ticketera/v1"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/metrics"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/resilience"
	"google.golang.org/grpc"
)

// PagosGRPCAdapter implementa domain.PagosPort aislando las llamadas a pagos-svc
// mediante Bulkhead, Circuit Breaker y Deadline explícito (sin reintentos ciegos en cobros).
type PagosGRPCAdapter struct {
	client   ticketerav1.PagosServiceClient
	timeout  time.Duration
	bulkhead *resilience.Bulkhead
	breaker  *resilience.CircuitBreaker
}

func NewPagosGRPCAdapter(
	conn grpc.ClientConnInterface,
	timeout time.Duration,
	maxConcurrent int,
	cbFailureThreshold int,
	cbOpenTimeout time.Duration,
) *PagosGRPCAdapter {
	if timeout <= 0 {
		timeout = 3000 * time.Millisecond
	}
	metrics.CircuitBreakerState.WithLabelValues("monolito", "pagos").Set(0)

	bh := resilience.NewBulkhead(maxConcurrent, 100*time.Millisecond, func(inflight int) {
		metrics.BulkheadInflight.WithLabelValues("monolito", "pagos").Set(float64(inflight))
	})
	cb := resilience.NewCircuitBreaker(resilience.CircuitBreakerConfig{
		FailureThreshold: cbFailureThreshold,
		OpenTimeout:      cbOpenTimeout,
		HalfOpenSuccess:  2,
		OnStateChange: func(_, to resilience.CircuitState) {
			metrics.CircuitBreakerState.WithLabelValues("monolito", "pagos").Set(float64(to))
		},
	})

	return &PagosGRPCAdapter{
		client:   ticketerav1.NewPagosServiceClient(conn),
		timeout:  timeout,
		bulkhead: bh,
		breaker:  cb,
	}
}

// ProcesarPago invoca pagos-svc/ProcesarPago protegido por Bulkhead -> CircuitBreaker -> Deadline.
// Si Pagos falla o se ralentiza, retorna error para que la orden quede en PENDIENTE_PAGO o se compense.
func (a *PagosGRPCAdapter) ProcesarPago(ctx context.Context, orden domain.Orden) (domain.ResultadoPago, error) {
	ctx = propagateCorrelation(ctx)
	var out domain.ResultadoPago

	err := a.bulkhead.Execute(ctx, func(bhCtx context.Context) error {
		return a.breaker.Execute(func() error {
			tCtx, cancel := context.WithTimeout(bhCtx, a.timeout)
			defer cancel()

			resp, err := a.client.ProcesarPago(tCtx, &ticketerav1.ProcesarPagoRequest{
				OrdenId:        orden.ID,
				Monto:          orden.Total,
				MetodoPago:     orden.MetodoPago,
				IdempotencyKey: "orden:" + orden.ID,
			})
			if err != nil {
				return err
			}
			out = domain.ResultadoPago{
				PagoID:        resp.GetPagoId(),
				Estado:        resp.GetEstado(),
				MotivoRechazo: resp.GetMotivoRechazo(),
				Referencia:    resp.GetReferencia(),
			}
			return nil
		})
	})
	return out, err
}
