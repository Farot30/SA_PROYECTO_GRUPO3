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
	invapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/application"
	invinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/infrastructure"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	notifinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/infrastructure"
	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	ordinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/infrastructure"
	pagosapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/application"
	pagosinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/infrastructure"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/auth"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/idempotency"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/messaging"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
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

	// Inicialización de módulos hexagonales
	catRepo := catinfra.NewPostgresRepository(pool)
	catSvc := catapp.NewService(catRepo)

	invRepo := invinfra.NewPostgresRepository(pool)
	invSvc := invapp.NewService(invRepo)

	notifRepo := notifinfra.NewPostgresRepository(pool)
	notifSvc := notifapp.NewService(notifRepo)

	pagosRepo := pagosinfra.NewPostgresRepository(pool)
	pagosSvc := pagosapp.NewService(pagosRepo, idemStore)
	if falla := strings.TrimSpace(os.Getenv("PAGOS_FORZAR_FALLA")); falla != "" {
		pagosSvc.SetForzarFalla(falla)
	}

	ordRepo := ordinfra.NewPostgresRepository(pool)
	ordSvc := ordapp.NewSagaOrchestrator(
		ordRepo,
		ordinfra.NewInventarioAdapter(invSvc),
		ordinfra.NewNotificacionesAdapter(notifSvc),
		idemStore,
	)

	// Mensajería Kafka + Avro (Schema Registry) + Outbox Relay + Worker de expiración
	kafkaBrokers := splitCSV(getEnv("KAFKA_BROKERS", "localhost:29092"))
	schemaRegistryURL := getEnv("SCHEMA_REGISTRY_URL", "http://localhost:8081")
	outboxInterval := time.Duration(getEnvInt("OUTBOX_INTERVAL_MS", 500)) * time.Millisecond
	expInterval := time.Duration(getEnvInt("EXPIRATION_INTERVAL_SEC", 15)) * time.Second

	registryClient := messaging.NewSchemaRegistryClient(schemaRegistryURL)
	avroCodec := messaging.NewAvroCodec(registryClient)
	kafkaPub := messaging.NewKafkaPublisher(kafkaBrokers, avroCodec)
	defer kafkaPub.Close()

	outboxRelay := outbox.NewRelay(
		pool,
		kafkaPub,
		[]string{"inventario", "ordenes", "pagos", "notificaciones"},
		logger,
		outboxInterval,
	)
	consumers := messaging.NewKafkaConsumers(kafkaBrokers, avroCodec, pagosSvc, ordSvc, logger)

	go outboxRelay.Run(ctx)
	go invSvc.RunExpirationWorker(ctx, expInterval, logger)
	go consumers.Run(ctx)

	// Interceptor JWT Keycloak (Plataforma)
	jwksURL := getEnv("KEYCLOAK_JWKS_URL", "http://keycloak:8080/realms/ticketera/protocol/openid-connect/certs")
	issuers := splitCSV(getEnv("KEYCLOAK_ISSUER", "http://localhost:8080/realms/ticketera,http://keycloak:8080/realms/ticketera"))
	clientID := getEnv("KEYCLOAK_CLIENT_ID", "ticketera-grpc")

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
		grpc.UnaryInterceptor(authInterceptor.Unary()),
		grpc.StreamInterceptor(authInterceptor.Stream()),
	)
	ticketerav1.RegisterTicketeraServiceServer(grpcServer, grpcserver.NewServer(catSvc, invSvc, ordSvc, logger))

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

	logger.Info("monolito gRPC server listening",
		slog.String("port", port),
		slog.String("jwks_url", jwksURL),
		slog.Any("allowed_issuers", issuers),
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
