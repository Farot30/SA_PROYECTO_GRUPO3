package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	ticketerav1 "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/gen/ticketera/v1"
	grpcserver "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/interfaces/grpc"
	catapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/catalogo/application"
	catinfra "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/catalogo/infrastructure"
	invapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/inventario/application"
	invinfra "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/inventario/infrastructure"
	notifapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/notificaciones/application"
	notifinfra "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/notificaciones/infrastructure"
	ordapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/ordenes/application"
	ordinfra "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/ordenes/infrastructure"
	pagosapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/pagos/application"
	pagosinfra "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/pagos/infrastructure"
	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/shared/idempotency"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pgDSN := envOrDefault("DATABASE_URL", "postgres://ticketera_user:cambia_esta_clave@localhost:5432/ticketera?sslmode=disable")
	pool, err := pgxpool.New(ctx, pgDSN)
	if err != nil {
		logger.Error("no se pudo conectar a PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	redisAddr := envOrDefault("REDIS_ADDR", "localhost:6379")
	redisPass := envOrDefault("REDIS_PASSWORD", "cambia_esta_clave_redis")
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
	_ = pagosapp.NewService(pagosRepo, idemStore)

	ordRepo := ordinfra.NewPostgresRepository(pool)
	ordSvc := ordapp.NewSagaOrchestrator(
		ordRepo,
		ordinfra.NewInventarioAdapter(invSvc),
		ordinfra.NewNotificacionesAdapter(notifSvc),
		idemStore,
	)

	port := envOrDefault("GRPC_PORT", "50051")
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", port))
	if err != nil {
		logger.Error("error abriendo puerto gRPC", "port", port, "error", err)
		os.Exit(1)
	}

	grpcSrv := grpc.NewServer()
	ticketerav1.RegisterTicketeraServiceServer(grpcSrv, grpcserver.NewServer(catSvc, invSvc, ordSvc, logger))

	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcSrv, healthSrv)
	reflection.Register(grpcSrv)

	go func() {
		<-ctx.Done()
		logger.Info("apagando servidor gRPC...")
		done := make(chan struct{})
		go func() {
			grpcSrv.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			grpcSrv.Stop()
		}
	}()

	logger.Info("monolito gRPC escuchando", "port", port)
	if err := grpcSrv.Serve(lis); err != nil {
		logger.Error("error en servidor gRPC", "error", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
