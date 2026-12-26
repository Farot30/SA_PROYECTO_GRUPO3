package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	ticketerav1 "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/gen/ticketera/v1"
	grpcserver "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/interfaces/grpc"
	catapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/application"
	catinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/infrastructure"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	notifinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/infrastructure"
	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	ordinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/infrastructure"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/auth"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/idempotency"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/messaging"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/metrics"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/resilience"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/trazas"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cerrarTrazas, err := trazas.IniciarProveedorTrazas(ctx, "monolito")
	if err != nil {
		logger.Error("error iniciando proveedor de trazas", slog.String("error", err.Error()))
	} else {
		defer func() {
			ctxCierre, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancelar()
			_ = cerrarTrazas(ctxCierre)
		}()
	}

	// Métricas Prometheus (/metrics y /healthz)
	metricsPort := getEnv("METRICS_PORT", "9090")
	metrics.StartHTTPServer(ctx, metricsPort, logger)

	pgDSN := buildPostgresDSN()
	pool, err := pgxpool.New(ctx, pgDSN)
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	redisPass := getEnv("REDIS_PASSWORD", "cambia_esta_clave_redis")
	redisClient := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: redisPass,
	})
	defer redisClient.Close()

	idemStore := idempotency.NewRedisStore(redisClient, "ticketera:evt")

	// Clientes gRPC hacia los microservicios extraídos (Inventario y Pagos)
	invAddr := getEnv("INVENTARIO_GRPC_ADDR", "inventario-svc.aplicacion.svc.cluster.local:50052")
	invConn, err := grpc.NewClient(
		invAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		logger.Error("failed to create inventario gRPC client", slog.String("addr", invAddr), slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer invConn.Close()

	pagosAddr := getEnv("PAGOS_GRPC_ADDR", "pagos-svc.aplicacion.svc.cluster.local:50053")
	pagosConn, err := grpc.NewClient(
		pagosAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		logger.Error("failed to create pagos gRPC client", slog.String("addr", pagosAddr), slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pagosConn.Close()

	// Inicialización de módulos vivos del Monolito (Catálogo, Órdenes/Saga, Notificaciones)
	catRepo := catinfra.NewPostgresRepository(pool)
	catSvc := catapp.NewService(catRepo)

	notifRepo := notifinfra.NewPostgresRepository(pool)
	notifSvc := notifapp.NewService(notifRepo)

	invReadTimeout := time.Duration(getEnvInt("INVENTARIO_READ_TIMEOUT_MS", 1500)) * time.Millisecond
	invMutTimeout := time.Duration(getEnvInt("INVENTARIO_MUT_TIMEOUT_MS", 2000)) * time.Millisecond
	invAdapter := ordinfra.NewInventarioGRPCAdapter(invConn, invReadTimeout, invMutTimeout)

	pagosTimeout := time.Duration(getEnvInt("PAGOS_TIMEOUT_MS", 3000)) * time.Millisecond
	pagosBulkheadMax := getEnvInt("PAGOS_BULKHEAD_MAX", 20)
	pagosCBThreshold := getEnvInt("PAGOS_CB_FAIL_THRESHOLD", 5)
	pagosCBOpenTimeout := time.Duration(getEnvInt("PAGOS_CB_OPEN_SEC", 15)) * time.Second
	pagosAdapter := ordinfra.NewPagosGRPCAdapter(pagosConn, pagosTimeout, pagosBulkheadMax, pagosCBThreshold, pagosCBOpenTimeout)

	ordRepo := ordinfra.NewPostgresRepository(pool)
	ordSvc := ordapp.NewSagaOrchestrator(
		ordRepo,
		invAdapter,
		ordinfra.NewNotificacionesAdapter(notifSvc),
		idemStore,
	)
	if strings.EqualFold(getEnv("SAGA_SYNC_PAGOS_GRPC", "false"), "true") {
		ordSvc.SetPagosPort(pagosAdapter)
	}
	ordSvc.SetLogger(logger)

	// Mensajería Kafka + Avro + Outbox Relay (solo ordenes y notificaciones)
	kafkaBrokers := splitCSV(getEnv("KAFKA_BROKERS", "localhost:29092"))
	schemaRegistryURL := getEnv("SCHEMA_REGISTRY_URL", "http://localhost:8081")
	outboxInterval := time.Duration(getEnvInt("OUTBOX_INTERVAL_MS", 500)) * time.Millisecond
	kafkaMaxInflight := getEnvInt("KAFKA_MAX_INFLIGHT", 32)
	sagaPaymentTimeout := time.Duration(getEnvInt("SAGA_PAYMENT_TIMEOUT_SEC", 30)) * time.Second

	registryClient := messaging.NewSchemaRegistryClient(schemaRegistryURL)
	avroCodec := messaging.NewAvroCodec(registryClient)
	kafkaPub := messaging.NewKafkaPublisher(kafkaBrokers, avroCodec)
	defer kafkaPub.Close()

	outboxRelay := outbox.NewRelay(
		pool,
		kafkaPub,
		[]string{"ordenes", "notificaciones"},
		logger,
		outboxInterval,
	)
	consumers := messaging.NewKafkaConsumers(kafkaBrokers, avroCodec, ordSvc, logger, kafkaMaxInflight)

	go outboxRelay.Run(ctx)
	go consumers.Run(ctx)
	go ordSvc.RunTimeoutWorker(ctx, 10*time.Second, sagaPaymentTimeout)

	// Interceptor JWT Keycloak + Métricas RED + Backpressure
	jwksURL := getEnv("KEYCLOAK_JWKS_URL", "http://keycloak:8080/realms/ticketera/protocol/openid-connect/certs")
	issuers := splitCSV(getEnv("KEYCLOAK_ISSUER", "http://localhost:8080/realms/ticketera,http://keycloak:8080/realms/ticketera"))
	clientID := getEnv("KEYCLOAK_CLIENT_ID", "ticketera-grpc")
	maxConcurrentReqs := getEnvInt("MAX_CONCURRENT_REQUESTS", 200)

	jwksProvider := auth.NewJWKSProvider(jwksURL, 5*time.Minute)
	authInterceptor, err := auth.NewInterceptor(auth.Config{
		AllowedIssuers: issuers,
		ClientID:       clientID,
		Logger:         logger,
	}, jwksProvider)
	if err != nil {
		logger.Error("failed to initialize auth interceptor", slog.String("error", err.Error()))
		os.Exit(1)
	}

	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			metrics.GRPCUnaryInterceptor("monolito"),
			resilience.BackpressureUnaryInterceptor(maxConcurrentReqs, func() {
				metrics.BackpressureRejectedTotal.WithLabelValues("monolito").Inc()
			}),
			authInterceptor.Unary(),
		),
		grpc.StreamInterceptor(authInterceptor.Stream()),
	)

	invPublicClient := ticketerav1.NewTicketeraServiceClient(invConn)
	srv := grpcserver.NewServer(catSvc, ordSvc, invPublicClient, logger)
	srv.SetNotificaciones(notifSvc)
	ticketerav1.RegisterTicketeraServiceServer(grpcServer, srv)

	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)

	port := getEnv("GRPC_PORT", "50051")
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", port))
	if err != nil {
		logger.Error("failed to listen", slog.String("port", port), slog.String("error", err.Error()))
		os.Exit(1)
	}

	go func() {
		<-ctx.Done()
		logger.Info("shutting down gRPC server")
		healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		done := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			grpcServer.Stop()
		}
	}()

	logger.Info("monolito vivo gRPC server listening",
		slog.String("port", port),
		slog.String("metrics_port", metricsPort),
		slog.String("inventario_addr", invAddr),
		slog.String("pagos_addr", pagosAddr),
	)
	if err := grpcServer.Serve(lis); err != nil {
		logger.Error("gRPC server stopped with error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func buildPostgresDSN() string {
	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		return dsn
	}
	host := getEnv("POSTGRES_HOST", "localhost")
	port := getEnv("POSTGRES_PORT", "5432")
	db := getEnv("POSTGRES_DB", "ticketera")
	user := getEnv("POSTGRES_USER", "ticketera_user")
	pass := getEnv("POSTGRES_PASSWORD", "cambia_esta_clave")
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, db)
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
