package infrastructure

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/pagos/domain"
	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/shared/outbox"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) GuardarConOutbox(ctx context.Context, pago domain.Pago, correlationID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const insertPago = `
		INSERT INTO pagos.pagos (id, orden_id, monto, metodo_pago, estado, motivo_rechazo, referencia, creado_en)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	if _, err := tx.Exec(ctx, insertPago,
		pago.ID, pago.OrdenID, pago.Monto, pago.MetodoPago,
		string(pago.Estado), string(pago.MotivoRechazo), pago.Referencia, pago.CreadoEn,
	); err != nil {
		return err
	}

	var eventType, topic string
	var payload []byte

	if pago.Estado == domain.PagoAprobado {
		eventType = "PagoAprobado"
		topic = "pago-aprobado"
		payload, err = json.Marshal(map[string]any{
			"pagoId":     pago.ID,
			"ordenId":    pago.OrdenID,
			"monto":      pago.Monto,
			"referencia": pago.Referencia,
			"aprobadoEn": pago.CreadoEn.UnixMilli(),
		})
	} else {
		eventType = "PagoRechazado"
		topic = "pago-rechazado"
		payload, err = json.Marshal(map[string]any{
			"pagoId":      pago.ID,
			"ordenId":     pago.OrdenID,
			"motivo":      string(pago.MotivoRechazo),
			"rechazadoEn": pago.CreadoEn.UnixMilli(),
		})
	}
	if err != nil {
		return err
	}

	if err := outbox.InsertTx(ctx, tx, "pagos", outbox.Message{
		ID:            uuid.NewString(),
		AggregateType: "Pago",
		AggregateID:   pago.ID,
		EventType:     eventType,
		Topic:         topic,
		Payload:       payload,
		CorrelationID: correlationID,
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
