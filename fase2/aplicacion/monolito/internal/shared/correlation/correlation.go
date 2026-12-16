package correlation

import (
	"context"

	"github.com/google/uuid"
)

type contextKey struct{}

// HeaderKey es el nombre estándar usado en metadata gRPC y headers de Kafka.
const HeaderKey = "x-correlation-id"

// WithID adjunta un correlation-id al contexto.
func WithID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, id)
}

// FromContext extrae el correlation-id del contexto, o cadena vacía si no existe.
func FromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(contextKey{}).(string); ok {
		return v
	}
	return ""
}

// EnsureID retorna el correlation-id existente o genera uno nuevo UUID v4.
func EnsureID(ctx context.Context) (context.Context, string) {
	if id := FromContext(ctx); id != "" {
		return ctx, id
	}
	id := uuid.NewString()
	return WithID(ctx, id), id
}
