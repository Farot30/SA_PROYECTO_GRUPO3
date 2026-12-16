package resilience

import (
	"context"
	"errors"
	"time"
)

// ErrBulkheadFull se retorna cuando el compartimento aislado alcanzó su capacidad máxima.
var ErrBulkheadFull = errors.New("bulkhead saturado: límite de concurrencia alcanzado")

// Bulkhead limita la cantidad de ejecuciones simultáneas hacia una dependencia externa
// (por ejemplo Pagos) para evitar que su lentitud agote los hilos/goroutines del resto del sistema.
type Bulkhead struct {
	sem     chan struct{}
	timeout time.Duration
	onTrack func(inflight int)
}

func NewBulkhead(maxConcurrent int, waitTimeout time.Duration, onTrack func(inflight int)) *Bulkhead {
	if maxConcurrent <= 0 {
		maxConcurrent = 20
	}
	return &Bulkhead{
		sem:     make(chan struct{}, maxConcurrent),
		timeout: waitTimeout,
		onTrack: onTrack,
	}
}

// Execute adquiere un permiso del bulkhead y ejecuta fn.
func (b *Bulkhead) Execute(ctx context.Context, fn func(context.Context) error) error {
	if err := b.acquire(ctx); err != nil {
		return err
	}
	if b.onTrack != nil {
		b.onTrack(len(b.sem))
	}
	defer func() {
		<-b.sem
		if b.onTrack != nil {
			b.onTrack(len(b.sem))
		}
	}()
	return fn(ctx)
}

func (b *Bulkhead) acquire(ctx context.Context) error {
	if b.timeout <= 0 {
		select {
		case b.sem <- struct{}{}:
			return nil
		default:
			return ErrBulkheadFull
		}
	}

	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case b.sem <- struct{}{}:
		return nil
	case <-timer.C:
		return ErrBulkheadFull
	case <-ctx.Done():
		return ctx.Err()
	}
}

// InFlight retorna el número actual de llamadas dentro del bulkhead.
func (b *Bulkhead) InFlight() int {
	return len(b.sem)
}
