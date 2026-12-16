package outbox

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockPublisher struct {
	failOnce bool
	calls    int
	sent     []Message
}

func (m *mockPublisher) Publish(_ context.Context, msg Message) error {
	m.calls++
	if m.failOnce && m.calls == 1 {
		return errors.New("kafka down")
	}
	m.sent = append(m.sent, msg)
	return nil
}

func TestRelay_NewRelayDefaultIntervalAndPublisherContract(t *testing.T) {
	pub := &mockPublisher{failOnce: true}
	relay := NewRelay(nil, pub, []string{"ordenes"}, nil, 0)
	if relay.interval != time.Second {
		t.Fatalf("intervalo por defecto esperado 1s, obtenido %v", relay.interval)
	}

	msg := Message{
		ID:            "evt-1",
		AggregateType: "Orden",
		AggregateID:   "ord-1",
		EventType:     "OrdenCreada",
		Topic:         "orden-creada",
		Payload:       []byte(`{"ordenId":"ord-1"}`),
		CorrelationID: "corr-1",
		CreatedAt:     time.Now().UTC(),
	}

	if err := pub.Publish(context.Background(), msg); err == nil {
		t.Fatalf("se esperaba error en primer intento")
	}
	if err := pub.Publish(context.Background(), msg); err != nil {
		t.Fatalf("segundo intento debía tener éxito: %v", err)
	}
	if len(pub.sent) != 1 || pub.sent[0].ID != "evt-1" || pub.sent[0].EventType != "OrdenCreada" {
		t.Fatalf("mensaje enviado inesperado: %+v", pub.sent)
	}
}
