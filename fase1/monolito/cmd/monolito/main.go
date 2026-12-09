package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	port := getEnv("GRPC_PORT", "50051")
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

	healthServer := health.NewServer()
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthServer)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", port))
	if err != nil {
		logger.Error("failed to listen", slog.String("port", port), slog.String("error", err.Error()))
		os.Exit(1)
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		sig := <-sigCh
		logger.Info("shutting down gRPC server", slog.String("signal", sig.String()))
		healthServer.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		grpcServer.GracefulStop()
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
