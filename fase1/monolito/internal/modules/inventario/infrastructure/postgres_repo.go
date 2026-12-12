package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/inventario/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository implementa domain.Repository sobre el esquema inventario.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository crea un repositorio PostgreSQL para inventario.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) ListarAsientosPorEvento(ctx context.Context, eventoID string) ([]domain.Asiento, error) {
	const query = `
		SELECT id, evento_id, zona_id, fila, numero, precio, estado, version, reservado_hasta
		FROM inventario.asientos
		WHERE evento_id = $1
		ORDER BY zona_id, fila, numero
	`
	rows, err := r.pool.Query(ctx, query, eventoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var asientos []domain.Asiento
	for rows.Next() {
		var a domain.Asiento
		var estado string
		if err := rows.Scan(
			&a.ID, &a.EventoID, &a.ZonaID, &a.Fila, &a.Numero,
			&a.Precio, &estado, &a.Version, &a.ReservadoHasta,
		); err != nil {
			return nil, err
		}
		a.Estado = domain.EstadoAsiento(estado)
		asientos = append(asientos, a)
	}
	return asientos, rows.Err()
}

func (r *PostgresRepository) ObtenerAsientoPorID(ctx context.Context, eventoID, asientoID string) (domain.Asiento, error) {
	const query = `
		SELECT id, evento_id, zona_id, fila, numero, precio, estado, version, reservado_hasta
		FROM inventario.asientos
		WHERE id = $1 AND evento_id = $2
	`
	var a domain.Asiento
	var estado string
	err := r.pool.QueryRow(ctx, query, asientoID, eventoID).Scan(
		&a.ID, &a.EventoID, &a.ZonaID, &a.Fila, &a.Numero,
		&a.Precio, &estado, &a.Version, &a.ReservadoHasta,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Asiento{}, domain.ErrAsientoNoEncontrado
	}
	if err != nil {
		return domain.Asiento{}, err
	}
	a.Estado = domain.EstadoAsiento(estado)
	return a, nil
}

// ReservarAsientoOptimista aplica bloqueo optimista por versión y registra reserva + outbox en una transacción.
func (r *PostgresRepository) ReservarAsientoOptimista(ctx context.Context, reserva domain.Reserva, versionActual int64, correlationID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const updateAsiento = `
		UPDATE inventario.asientos
		SET estado = 'RESERVADO',
		    version = version + 1,
		    reservado_hasta = $1
		WHERE id = $2
		  AND version = $3
		  AND (estado = 'DISPONIBLE' OR (estado = 'RESERVADO' AND reservado_hasta < NOW()))
	`
	res, err := tx.Exec(ctx, updateAsiento, reserva.ExpiraEn, reserva.AsientoID, versionActual)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		// Alguien más incrementó la versión milisegundos antes
		return domain.ErrConflictoVersion
	}

	const insertReserva = `
		INSERT INTO inventario.reservas (id, evento_id, asiento_id, zona_id, fila, numero, precio, usuario_id, estado, expira_en, creado_en)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`
	if _, err := tx.Exec(ctx, insertReserva,
		reserva.ID, reserva.EventoID, reserva.AsientoID, reserva.ZonaID,
		reserva.Fila, reserva.Numero, reserva.Precio, reserva.UsuarioID,
		string(reserva.Estado), reserva.ExpiraEn, reserva.CreadoEn,
	); err != nil {
		return err
	}

	payload, err := json.Marshal(map[string]any{
		"reservaId":   reserva.ID,
		"ordenId":     "",
		"eventoId":    reserva.EventoID,
		"asientoId":   reserva.AsientoID,
		"fila":        reserva.Fila,
		"numero":      reserva.Numero,
		"zonaId":      reserva.ZonaID,
		"precio":      reserva.Precio,
		"compradorId": reserva.UsuarioID,
		"expiraEn":    reserva.ExpiraEn.UnixMilli(),
		"creadoEn":    reserva.CreadoEn.UnixMilli(),
	})
	if err != nil {
		return err
	}

	if err := outbox.InsertTx(ctx, tx, "inventario", outbox.Message{
		ID:            uuid.NewString(),
		AggregateType: "Reserva",
		AggregateID:   reserva.ID,
		EventType:     "ReservaCreada",
		Topic:         "reserva-creada",
		Payload:       payload,
		CorrelationID: correlationID,
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) ObtenerReservaPorID(ctx context.Context, reservaID string) (domain.Reserva, error) {
	const query = `
		SELECT id, evento_id, asiento_id, zona_id, fila, numero, precio, usuario_id, estado, expira_en, creado_en
		FROM inventario.reservas
		WHERE id = $1
	`
	var res domain.Reserva
	var estado string
	err := r.pool.QueryRow(ctx, query, reservaID).Scan(
		&res.ID, &res.EventoID, &res.AsientoID, &res.ZonaID, &res.Fila,
		&res.Numero, &res.Precio, &res.UsuarioID, &estado, &res.ExpiraEn, &res.CreadoEn,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Reserva{}, domain.ErrReservaNoEncontrada
	}
	if err != nil {
		return domain.Reserva{}, err
	}
	res.Estado = domain.EstadoReserva(estado)
	return res, nil
}

func (r *PostgresRepository) ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const updateAsiento = `
		UPDATE inventario.asientos
		SET estado = 'VENDIDO',
		    version = version + 1,
		    reservado_hasta = NULL
		WHERE id = $1
	`
	if _, err := tx.Exec(ctx, updateAsiento, asientoID); err != nil {
		return err
	}

	const updateReserva = `
		UPDATE inventario.reservas
		SET estado = 'CONFIRMADA'
		WHERE id = $1
	`
	if _, err := tx.Exec(ctx, updateReserva, reservaID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *PostgresRepository) LiberarAsiento(ctx context.Context, reservaID, asientoID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const updateAsiento = `
		UPDATE inventario.asientos
		SET estado = 'DISPONIBLE',
		    version = version + 1,
		    reservado_hasta = NULL
		WHERE id = $1
	`
	if _, err := tx.Exec(ctx, updateAsiento, asientoID); err != nil {
		return err
	}

	const updateReserva = `
		UPDATE inventario.reservas
		SET estado = 'CANCELADA'
		WHERE id = $1
	`
	if _, err := tx.Exec(ctx, updateReserva, reservaID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// ExpirarReservasVencidas marca reservas vencidas como EXPIRADA, libera sus asientos
// y registra el evento ReservaExpirada en inventario.outbox en la misma transacción.
func (r *PostgresRepository) ExpirarReservasVencidas(ctx context.Context, now time.Time) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	const selectVencidas = `
		SELECT id, evento_id, asiento_id
		FROM inventario.reservas
		WHERE estado = 'ACTIVA' AND expira_en <= $1
		FOR UPDATE SKIP LOCKED
	`
	rows, err := tx.Query(ctx, selectVencidas, now.UTC())
	if err != nil {
		return 0, err
	}

	type vencida struct {
		id        string
		eventoID  string
		asientoID string
	}
	var lista []vencida
	for rows.Next() {
		var v vencida
		if err := rows.Scan(&v.id, &v.eventoID, &v.asientoID); err != nil {
			rows.Close()
			return 0, err
		}
		lista = append(lista, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	if len(lista) == 0 {
		return 0, tx.Commit(ctx)
	}

	const updReserva = `UPDATE inventario.reservas SET estado = 'EXPIRADA' WHERE id = $1`
	const updAsiento = `
		UPDATE inventario.asientos
		SET estado = 'DISPONIBLE',
		    version = version + 1,
		    reservado_hasta = NULL
		WHERE id = $1 AND estado = 'RESERVADO'
	`

	expiradoMs := now.UTC().UnixMilli()
	for _, v := range lista {
		if _, err := tx.Exec(ctx, updReserva, v.id); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, updAsiento, v.asientoID); err != nil {
			return 0, err
		}

		payload, err := json.Marshal(map[string]any{
			"reservaId":  v.id,
			"asientoId":  v.asientoID,
			"eventoId":   v.eventoID,
			"expiradoEn": expiradoMs,
		})
		if err != nil {
			return 0, err
		}

		if err := outbox.InsertTx(ctx, tx, "inventario", outbox.Message{
			ID:            uuid.NewString(),
			AggregateType: "Reserva",
			AggregateID:   v.id,
			EventType:     "ReservaExpirada",
			Topic:         "reserva-expirada",
			Payload:       payload,
			CorrelationID: uuid.NewString(),
			CreatedAt:     now.UTC(),
		}); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(lista), nil
}
