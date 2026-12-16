package resilience

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDoIdempotent_ReintentaTransitorioYDetieneEnNoTransitorio(t *testing.T) {
	var attempts atomic.Int32
	res, err := DoIdempotent(context.Background(), RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   1 * time.Millisecond,
		MaxDelay:    5 * time.Millisecond,
	}, IsTransientGRPCError, func(_ context.Context) (string, error) {
		n := attempts.Add(1)
		if n < 3 {
			return "", status.Error(codes.Unavailable, "temporal")
		}
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("esperado éxito al 3er intento, got %v", err)
	}
	if res != "ok" || attempts.Load() != 3 {
		t.Fatalf("resultado inesperado res=%q attempts=%d", res, attempts.Load())
	}

	attempts.Store(0)
	_, err = DoIdempotent(context.Background(), RetryConfig{
		MaxAttempts: 3,
		BaseDelay:   1 * time.Millisecond,
		MaxDelay:    5 * time.Millisecond,
	}, IsTransientGRPCError, func(_ context.Context) (string, error) {
		attempts.Add(1)
		return "", status.Error(codes.InvalidArgument, "bad request")
	})
	if err == nil || attempts.Load() != 1 {
		t.Fatalf("no debía reintentar InvalidArgument: attempts=%d err=%v", attempts.Load(), err)
	}
}

func TestCircuitBreaker_CicloCompleto(t *testing.T) {
	fakeNow := time.Now()
	cb := NewCircuitBreaker(CircuitBreakerConfig{
		FailureThreshold: 2,
		OpenTimeout:      10 * time.Second,
		HalfOpenSuccess:  2,
	})
	cb.now = func() time.Time { return fakeNow }

	// 2 fallos abren el circuito
	_ = cb.Execute(func() error { return errors.New("fail 1") })
	_ = cb.Execute(func() error { return errors.New("fail 2") })
	if cb.State() != StateOpen {
		t.Fatalf("esperado OPEN, got %s", cb.State())
	}

	// Mientras está abierto rechaza sin ejecutar fn
	executed := false
	err := cb.Execute(func() error {
		executed = true
		return nil
	})
	if !errors.Is(err, ErrCircuitOpen) || executed {
		t.Fatalf("esperado ErrCircuitOpen sin ejecutar fn, got err=%v executed=%v", err, executed)
	}

	// Al vencer OpenTimeout pasa a HALF_OPEN y tras 2 éxitos vuelve a CLOSED
	fakeNow = fakeNow.Add(11 * time.Second)
	if cb.State() != StateHalfOpen {
		t.Fatalf("esperado HALF_OPEN, got %s", cb.State())
	}
	if err := cb.Execute(func() error { return nil }); err != nil {
		t.Fatalf("falló primer probe half-open: %v", err)
	}
	if err := cb.Execute(func() error { return nil }); err != nil {
		t.Fatalf("falló segundo probe half-open: %v", err)
	}
	if cb.State() != StateClosed {
		t.Fatalf("esperado CLOSED tras recuperación, got %s", cb.State())
	}
}

func TestBulkhead_AislaConcurrencia(t *testing.T) {
	bh := NewBulkhead(2, 0, nil)
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = bh.Execute(context.Background(), func(_ context.Context) error {
				started <- struct{}{}
				<-release
				return nil
			})
		}()
	}
	<-started
	<-started

	err := bh.Execute(context.Background(), func(_ context.Context) error { return nil })
	if !errors.Is(err, ErrBulkheadFull) {
		t.Fatalf("esperado ErrBulkheadFull, got %v", err)
	}
	close(release)
	wg.Wait()
}

func TestBackpressureUnaryInterceptor(t *testing.T) {
	var rejected atomic.Int32
	interceptor := BackpressureUnaryInterceptor(1, func() {
		rejected.Add(1)
	})

	started := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = interceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/ticketera.v1.TicketeraService/CrearOrden"}, func(ctx context.Context, req any) (any, error) {
			close(started)
			<-release
			return "ok", nil
		})
	}()

	<-started
	_, err := interceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/ticketera.v1.TicketeraService/CrearOrden"}, func(ctx context.Context, req any) (any, error) {
		return "should-not-run", nil
	})
	if status.Code(err) != codes.ResourceExhausted || rejected.Load() != 1 {
		t.Fatalf("esperado ResourceExhausted y rejected=1, got err=%v rejected=%d", err, rejected.Load())
	}
	close(release)
	wg.Wait()
}
