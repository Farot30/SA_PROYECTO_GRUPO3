package resilience

import (
	"errors"
	"sync"
	"time"
)

// CircuitState representa el estado del Circuit Breaker.
type CircuitState int

const (
	StateClosed CircuitState = iota
	StateOpen
	StateHalfOpen
)

func (s CircuitState) String() string {
	switch s {
	case StateClosed:
		return "CLOSED"
	case StateOpen:
		return "OPEN"
	case StateHalfOpen:
		return "HALF_OPEN"
	default:
		return "UNKNOWN"
	}
}

// ErrCircuitOpen se retorna cuando el circuito está abierto y rechaza llamadas sin invocar al destino.
var ErrCircuitOpen = errors.New("circuit breaker abierto")

// CircuitBreakerConfig configura los umbrales del Circuit Breaker.
type CircuitBreakerConfig struct {
	FailureThreshold int
	OpenTimeout      time.Duration
	HalfOpenSuccess  int
	OnStateChange    func(from, to CircuitState)
}

// CircuitBreaker implementa la máquina de estados CLOSED -> OPEN -> HALF_OPEN.
type CircuitBreaker struct {
	mu               sync.Mutex
	state            CircuitState
	failures         int
	halfOpenSuccess  int
	openedAt         time.Time
	failureThreshold int
	openTimeout      time.Duration
	requiredSuccess  int
	now              func() time.Time
	onStateChange    func(from, to CircuitState)
}

func NewCircuitBreaker(cfg CircuitBreakerConfig) *CircuitBreaker {
	threshold := cfg.FailureThreshold
	if threshold <= 0 {
		threshold = 5
	}
	openTimeout := cfg.OpenTimeout
	if openTimeout <= 0 {
		openTimeout = 15 * time.Second
	}
	required := cfg.HalfOpenSuccess
	if required <= 0 {
		required = 2
	}
	return &CircuitBreaker{
		state:            StateClosed,
		failureThreshold: threshold,
		openTimeout:      openTimeout,
		requiredSuccess:  required,
		now:              time.Now,
		onStateChange:    cfg.OnStateChange,
	}
}

// State retorna el estado actual (evaluando transición automática OPEN -> HALF_OPEN).
func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.evaluateOpenTimeoutLocked()
	return cb.state
}

// Execute ejecuta fn si el circuito permite el paso y actualiza el estado según el resultado.
func (cb *CircuitBreaker) Execute(fn func() error) error {
	if err := cb.allow(); err != nil {
		return err
	}
	err := fn()
	if err != nil {
		cb.recordFailure()
		return err
	}
	cb.recordSuccess()
	return nil
}

func (cb *CircuitBreaker) allow() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.evaluateOpenTimeoutLocked()
	if cb.state == StateOpen {
		return ErrCircuitOpen
	}
	return nil
}

func (cb *CircuitBreaker) evaluateOpenTimeoutLocked() {
	if cb.state == StateOpen && cb.now().Sub(cb.openedAt) >= cb.openTimeout {
		cb.transitionLocked(StateHalfOpen)
		cb.halfOpenSuccess = 0
		cb.failures = 0
	}
}

func (cb *CircuitBreaker) recordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		cb.failures = 0
	case StateHalfOpen:
		cb.halfOpenSuccess++
		if cb.halfOpenSuccess >= cb.requiredSuccess {
			cb.transitionLocked(StateClosed)
			cb.failures = 0
			cb.halfOpenSuccess = 0
		}
	}
}

func (cb *CircuitBreaker) recordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		cb.failures++
		if cb.failures >= cb.failureThreshold {
			cb.openedAt = cb.now()
			cb.transitionLocked(StateOpen)
		}
	case StateHalfOpen:
		cb.openedAt = cb.now()
		cb.halfOpenSuccess = 0
		cb.transitionLocked(StateOpen)
	}
}

func (cb *CircuitBreaker) transitionLocked(to CircuitState) {
	if cb.state == to {
		return
	}
	from := cb.state
	cb.state = to
	if cb.onStateChange != nil {
		cb.onStateChange(from, to)
	}
}
