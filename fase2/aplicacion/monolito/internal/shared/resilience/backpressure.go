package resilience

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// BackpressureUnaryInterceptor limita las peticiones gRPC concurrentes en entrada
// y rechaza inmediatamente con ResourceExhausted cuando el servidor se satura.
func BackpressureUnaryInterceptor(maxConcurrent int, onReject func()) grpc.UnaryServerInterceptor {
	if maxConcurrent <= 0 {
		maxConcurrent = 200
	}
	sem := make(chan struct{}, maxConcurrent)

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		// No bloquear health probes de Kubernetes.
		if info.FullMethod == "/grpc.health.v1.Health/Check" || info.FullMethod == "/grpc.health.v1.Health/Watch" {
			return handler(ctx, req)
		}
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
			return handler(ctx, req)
		default:
			if onReject != nil {
				onReject()
			}
			return nil, status.Error(codes.ResourceExhausted, "servicio saturado: intente nuevamente")
		}
	}
}
