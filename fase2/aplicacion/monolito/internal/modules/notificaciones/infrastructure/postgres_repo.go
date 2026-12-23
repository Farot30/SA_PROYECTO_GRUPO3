package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func (r *PostgresRepository) MarcarComoUsado(ctx context.Context, codigoQR string, validadorID string) (domain.ResultadoValidacion, error) {
	const consultaMarcar = `
		UPDATE notificaciones.boletos
		SET usado = TRUE, usado_en = NOW(), validado_por = $2
		WHERE (qr_payload = $1 OR id = $1) AND usado = FALSE
		RETURNING id, evento_id, asiento_id, fila, numero, usado_en
	`
	var resultado domain.ResultadoValidacion
	var usadoEn time.Time
	err := r.pool.QueryRow(ctx, consultaMarcar, codigoQR, validadorID).Scan(
		&resultado.BoletoID,
		&resultado.EventoID,
		&resultado.AsientoID,
		&resultado.Fila,
		&resultado.Numero,
		&usadoEn,
	)
	if err == nil {
		resultado.Valido = true
		resultado.Estado = "VALIDADO"
		resultado.UsadoEn = &usadoEn
		resultado.Mensaje = "Boleto validado correctamente"
		return resultado, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.ResultadoValidacion{}, err
	}

	const consultaExistente = `
		SELECT id, evento_id, asiento_id, fila, numero, usado_en
		FROM notificaciones.boletos
		WHERE qr_payload = $1 OR id = $1
		LIMIT 1
	`
	var usadoEnPrevio *time.Time
	err = r.pool.QueryRow(ctx, consultaExistente, codigoQR).Scan(
		&resultado.BoletoID,
		&resultado.EventoID,
		&resultado.AsientoID,
		&resultado.Fila,
		&resultado.Numero,
		&usadoEnPrevio,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ResultadoValidacion{
			Valido:  false,
			Estado:  "NO_ENCONTRADO",
			Mensaje: "Boleto no encontrado",
		}, nil
	}
	if err != nil {
		return domain.ResultadoValidacion{}, err
	}

	resultado.Valido = false
	resultado.Estado = "YA_USADO"
	resultado.UsadoEn = usadoEnPrevio
	resultado.Mensaje = "Boleto ya utilizado previamente"
	return resultado, nil
}
