package resilience

import (
	"context"
	"math/rand/v2"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RetryConfig define la política de reintentos con backoff exponencial y full jitter
// exclusivamente para operaciones idempotentes.
type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// DefaultRetryConfig retorna la configuración estándar (3 intentos, 100ms–2000ms).
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   100 * time.Millisecond,
		MaxDelay:    2000 * time.Millisecond,
	}
}

// IsTransientGRPCError determina si un error gRPC es transitorio y seguro de reintentar
// en una operación idempotente.
func IsTransientGRPCError(err error) bool {
	if err == nil {
		return false
	}
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	switch st.Code() {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted, codes.Aborted:
		return true
	default:
		return false
	}
}

// DoIdempotent ejecuta fn con reintentos (solo ante errores transitorios) usando
// backoff exponencial con full jitter: sleep = rand[0, min(MaxDelay, BaseDelay * 2^attempt)].
func DoIdempotent[T any](ctx context.Context, cfg RetryConfig, isRetryable func(error) bool, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 1
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = 100 * time.Millisecond
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = 2 * time.Second
	}
	if isRetryable == nil {
		isRetryable = IsTransientGRPCError
	}

	var lastErr error
	for attempt := 0; attempt < cfg.MaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}

		res, err := fn(ctx)
		if err == nil {
			return res, nil
		}
		lastErr = err

		if attempt == cfg.MaxAttempts-1 || !isRetryable(err) {
			return zero, err
		}

		delay := fullJitterDelay(cfg.BaseDelay, cfg.MaxDelay, attempt)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
	return zero, lastErr
}

func fullJitterDelay(base, max time.Duration, attempt int) time.Duration {
	ceiling := base
	for i := 0; i < attempt; i++ {
		if ceiling >= max/2 {
			ceiling = max
			break
		}
		ceiling *= 2
	}
	if ceiling > max {
		ceiling = max
	}
	if ceiling <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(ceiling) + 1))
}
