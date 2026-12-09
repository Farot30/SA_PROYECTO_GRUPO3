package infrastructure

import (
	"context"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/catalogo/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) ListarEventos(ctx context.Context) ([]domain.Evento, error) {
	const queryEventos = `
		SELECT id, nombre, lugar, fecha
		FROM catalogo.eventos
		ORDER BY fecha ASC
	`
	rows, err := r.pool.Query(ctx, queryEventos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var eventos []domain.Evento
	idxByID := make(map[string]int)
	for rows.Next() {
		var e domain.Evento
		if err := rows.Scan(&e.ID, &e.Nombre, &e.Lugar, &e.Fecha); err != nil {
			return nil, err
		}
		idxByID[e.ID] = len(eventos)
		eventos = append(eventos, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(eventos) == 0 {
		return eventos, nil
	}

	const queryZonas = `
		SELECT id, evento_id, nombre, precio
		FROM catalogo.zonas
		ORDER BY precio DESC
	`
	zRows, err := r.pool.Query(ctx, queryZonas)
	if err != nil {
		return nil, err
	}
	defer zRows.Close()

	for zRows.Next() {
		var z domain.Zona
		if err := zRows.Scan(&z.ID, &z.EventoID, &z.Nombre, &z.Precio); err != nil {
			return nil, err
		}
		if idx, ok := idxByID[z.EventoID]; ok {
			eventos[idx].Zonas = append(eventos[idx].Zonas, z)
		}
	}
	return eventos, zRows.Err()
}
