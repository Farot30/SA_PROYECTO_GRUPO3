package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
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

func (r *PostgresRepository) GuardarConOutbox(ctx context.Context, orden domain.Orden, correlationID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const insertOrden = `
		INSERT INTO ordenes.ordenes (
			id, reserva_id, evento_id, asiento_id, usuario_id,
			metodo_pago, total, estado, motivo_rechazo, boleto_qr, creado_en, actualizado_en
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`
	if _, err := tx.Exec(ctx, insertOrden,
		orden.ID, orden.ReservaID, orden.EventoID, orden.AsientoID, orden.UsuarioID,
		orden.MetodoPago, orden.Total, string(orden.Estado), orden.MotivoRechazo,
		orden.BoletoQR, orden.CreadoEn, orden.ActualizadoEn,
	); err != nil {
		return err
	}

	payload, err := json.Marshal(map[string]any{
		"ordenId":     orden.ID,
		"reservaId":   orden.ReservaID,
		"eventoId":    orden.EventoID,
		"compradorId": orden.UsuarioID,
		"total":       orden.Total,
		"metodoPago":  orden.MetodoPago,
		"creadoEn":    orden.CreadoEn.UnixMilli(),
	})
	if err != nil {
		return err
	}

	if err := outbox.InsertTx(ctx, tx, "ordenes", outbox.Message{
		ID:            uuid.NewString(),
		AggregateType: "Orden",
		AggregateID:   orden.ID,
		EventType:     "OrdenCreada",
		Topic:         "orden-creada",
		Payload:       payload,
		CorrelationID: correlationID,
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) ObtenerPorID(ctx context.Context, ordenID string) (domain.Orden, error) {
	const query = `
		SELECT id, reserva_id, evento_id, asiento_id, usuario_id,
		       metodo_pago, total, estado, motivo_rechazo, boleto_qr, creado_en, actualizado_en
		FROM ordenes.ordenes
		WHERE id = $1
	`
	var o domain.Orden
	var estado string
	err := r.pool.QueryRow(ctx, query, ordenID).Scan(
		&o.ID, &o.ReservaID, &o.EventoID, &o.AsientoID, &o.UsuarioID,
		&o.MetodoPago, &o.Total, &estado, &o.MotivoRechazo, &o.BoletoQR,
		&o.CreadoEn, &o.ActualizadoEn,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Orden{}, domain.ErrOrdenNoEncontrada
	}
	if err != nil {
		return domain.Orden{}, err
	}
	o.Estado = domain.EstadoOrden(estado)
	return o, nil
}

func (r *PostgresRepository) Actualizar(ctx context.Context, orden domain.Orden) error {
	const query = `
		UPDATE ordenes.ordenes
		SET estado = $2,
		    motivo_rechazo = $3,
		    boleto_qr = $4,
		    actualizado_en = $5
		WHERE id = $1
	`
	res, err := r.pool.Exec(ctx, query,
		orden.ID, string(orden.Estado), orden.MotivoRechazo, orden.BoletoQR, orden.ActualizadoEn,
	)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return domain.ErrOrdenNoEncontrada
	}
	return nil
}

// ListarPendientesExpiradas retorna órdenes en PENDIENTE_PAGO creadas antes de antesDe para compensación por timeout.
func (r *PostgresRepository) ListarPendientesExpiradas(ctx context.Context, antesDe time.Time, limite int) ([]domain.Orden, error) {
	if limite <= 0 {
		limite = 50
	}
	const query = `
		SELECT id, reserva_id, evento_id, asiento_id, usuario_id,
		       metodo_pago, total, estado, motivo_rechazo, boleto_qr, creado_en, actualizado_en
		FROM ordenes.ordenes
		WHERE estado = 'PENDIENTE_PAGO' AND creado_en <= $1
		ORDER BY creado_en ASC
		LIMIT $2
	`
	rows, err := r.pool.Query(ctx, query, antesDe.UTC(), limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ordenes []domain.Orden
	for rows.Next() {
		var o domain.Orden
		var estado string
		if err := rows.Scan(
			&o.ID, &o.ReservaID, &o.EventoID, &o.AsientoID, &o.UsuarioID,
			&o.MetodoPago, &o.Total, &estado, &o.MotivoRechazo, &o.BoletoQR,
			&o.CreadoEn, &o.ActualizadoEn,
		); err != nil {
			return nil, err
		}
		o.Estado = domain.EstadoOrden(estado)
		ordenes = append(ordenes, o)
	}
	return ordenes, rows.Err()
}
