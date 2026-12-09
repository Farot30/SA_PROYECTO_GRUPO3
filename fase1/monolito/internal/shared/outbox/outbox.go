package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Message representa una fila en cualquier tabla <esquema>.outbox.
type Message struct {
	ID            string
	AggregateType string
	AggregateID   string
	EventType     string
	Topic         string
	Payload       []byte
	CorrelationID string
	CreatedAt     time.Time
}

// Publisher abstrae el envío de eventos hacia Kafka (o un bus en memoria en pruebas).
type Publisher interface {
	Publish(ctx context.Context, topic, key string, payload []byte, correlationID string) error
}

// InsertTx inserta un evento en la tabla <schema>.outbox dentro de la transacción activa.
func InsertTx(ctx context.Context, tx pgx.Tx, schema string, msg Message) error {
	query := fmt.Sprintf(`
		INSERT INTO %s.outbox (id, aggregate_type, aggregate_id, event_type, topic, payload, correlation_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, schema)
	_, err := tx.Exec(ctx, query,
		msg.ID,
		msg.AggregateType,
		msg.AggregateID,
		msg.EventType,
		msg.Topic,
		msg.Payload,
		msg.CorrelationID,
	)
	return err
}

// Relay sondea periódicamente las tablas outbox y publica eventos pendientes.
type Relay struct {
	pool      *pgxpool.Pool
	publisher Publisher
	schemas   []string
	logger    *slog.Logger
	interval  time.Duration
}

// NewRelay crea un Relay para los esquemas indicados.
func NewRelay(pool *pgxpool.Pool, publisher Publisher, schemas []string, logger *slog.Logger, interval time.Duration) *Relay {
	if interval <= 0 {
		interval = time.Second
	}
	return &Relay{
		pool:      pool,
		publisher: publisher,
		schemas:   schemas,
		logger:    logger,
		interval:  interval,
	}
}

// Run ejecuta el ciclo de publicación hasta que el contexto sea cancelado.
func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, schema := range r.schemas {
				if err := r.flushSchema(ctx, schema); err != nil && r.logger != nil {
					r.logger.Error("error publicando outbox", "schema", schema, "error", err)
				}
			}
		}
	}
}

func (r *Relay) flushSchema(ctx context.Context, schema string) error {
	query := fmt.Sprintf(`
		SELECT id, aggregate_type, aggregate_id, event_type, topic, payload, correlation_id, created_at
		FROM %s.outbox
		WHERE published = FALSE
		ORDER BY created_at ASC
		LIMIT 50
	`, schema)

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()

	var pending []Message
	for rows.Next() {
		var m Message
		var raw json.RawMessage
		if err := rows.Scan(&m.ID, &m.AggregateType, &m.AggregateID, &m.EventType, &m.Topic, &raw, &m.CorrelationID, &m.CreatedAt); err != nil {
			return err
		}
		m.Payload = raw
		pending = append(pending, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	updateQuery := fmt.Sprintf(`UPDATE %s.outbox SET published = TRUE, published_at = NOW() WHERE id = $1`, schema)
	for _, m := range pending {
		if err := r.publisher.Publish(ctx, m.Topic, m.AggregateID, m.Payload, m.CorrelationID); err != nil {
			return err
		}
		if _, err := r.pool.Exec(ctx, updateQuery, m.ID); err != nil {
			return err
		}
	}
	return nil
}
