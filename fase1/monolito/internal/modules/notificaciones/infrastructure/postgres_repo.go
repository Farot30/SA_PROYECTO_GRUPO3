package infrastructure

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/notificaciones/domain"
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

func (r *PostgresRepository) GuardarConOutbox(ctx context.Context, boleto domain.Boleto, correlationID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const insertBoleto = `
		INSERT INTO notificaciones.boletos (id, orden_id, evento_id, asiento_id, fila, numero, zona_id, qr_payload, emitido_en)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (orden_id) DO NOTHING
	`
	if _, err := tx.Exec(ctx, insertBoleto,
		boleto.ID, boleto.OrdenID, boleto.EventoID, boleto.AsientoID,
		boleto.Fila, boleto.Numero, boleto.ZonaID, boleto.QRPayload, boleto.EmitidoEn,
	); err != nil {
		return err
	}

	payload, err := json.Marshal(map[string]any{
		"boletoId":  boleto.ID,
		"ordenId":   boleto.OrdenID,
		"eventoId":  boleto.EventoID,
		"asientoId": boleto.AsientoID,
		"fila":      boleto.Fila,
		"numero":    boleto.Numero,
		"zonaId":    boleto.ZonaID,
		"qrPayload": boleto.QRPayload,
		"emitidoEn": boleto.EmitidoEn.UnixMilli(),
	})
	if err != nil {
		return err
	}

	if err := outbox.InsertTx(ctx, tx, "notificaciones", outbox.Message{
		ID:            uuid.NewString(),
		AggregateType: "Boleto",
		AggregateID:   boleto.ID,
		EventType:     "BoletoEmitido",
		Topic:         "boleto-emitido",
		Payload:       payload,
		CorrelationID: correlationID,
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
