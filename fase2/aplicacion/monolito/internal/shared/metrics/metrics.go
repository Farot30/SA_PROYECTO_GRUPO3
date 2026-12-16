package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

var (
	GRPCRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_grpc_requests_total",
		Help: "Total de peticiones gRPC atendidas por servicio, método y código de estado.",
	}, []string{"service", "method", "code"})

	GRPCRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "ticketera_grpc_request_duration_seconds",
		Help:    "Latencia de peticiones gRPC en segundos.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
	}, []string{"service", "method"})

	OrdenesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_ordenes_total",
		Help: "Total de órdenes por estado final o transición en la Saga.",
	}, []string{"estado"})

	SagaCompensacionesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_saga_compensaciones_total",
		Help: "Total de compensaciones ejecutadas por la Saga distribuida.",
	}, []string{"motivo"})

	CircuitBreakerState = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "ticketera_circuit_breaker_state",
		Help: "Estado actual del Circuit Breaker (0=CLOSED, 1=OPEN, 2=HALF_OPEN).",
	}, []string{"service", "target"})

	BulkheadInflight = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "ticketera_bulkhead_inflight",
		Help: "Llamadas activas dentro del bulkhead.",
	}, []string{"service", "target"})

	BackpressureRejectedTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ticketera_backpressure_rejected_total",
		Help: "Peticiones rechazadas por control de backpressure.",
	}, []string{"service"})
)

// GRPCUnaryInterceptor registra métricas RED (Rate, Errors, Duration) por método gRPC.
func GRPCUnaryInterceptor(serviceName string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		elapsed := time.Since(start).Seconds()
		code := status.Code(err).String()

		GRPCRequestsTotal.WithLabelValues(serviceName, info.FullMethod, code).Inc()
		GRPCRequestDuration.WithLabelValues(serviceName, info.FullMethod).Observe(elapsed)
		return resp, err
	}
}

// StartHTTPServer inicia el endpoint /metrics y /healthz para Prometheus y Kubernetes.
func StartHTTPServer(ctx context.Context, port string, logger *slog.Logger) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed && logger != nil {
			logger.Error("metrics http server error", slog.String("error", err.Error()))
		}
	}()
}
