package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/catalogo/domain"
)

type mockCatalogoRepo struct {
	eventos []domain.Evento
	err     error
}

func (m *mockCatalogoRepo) ListarEventos(_ context.Context) ([]domain.Evento, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.eventos, nil
}

func TestCatalogoService_ListarEventos(t *testing.T) {
	fecha := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
	svc := NewService(&mockCatalogoRepo{
		eventos: []domain.Evento{
			{
				ID:     "evt-1",
				Nombre: "Concierto Estadio",
				Lugar:  "Estadio Nacional",
				Fecha:  fecha,
				Zonas: []domain.Zona{
					{ID: "z-vip", EventoID: "evt-1", Nombre: "VIP", Precio: 1200},
				},
			},
		},
	})

	eventos, err := svc.ListarEventos(context.Background())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(eventos) != 1 || len(eventos[0].Zonas) != 1 {
		t.Fatalf("se esperaba 1 evento con 1 zona, obtenido: %+v", eventos)
	}
	if eventos[0].Zonas[0].Precio != 1200 {
		t.Fatalf("precio esperado 1200, obtenido %v", eventos[0].Zonas[0].Precio)
	}
}

func TestCatalogoService_PropagaError(t *testing.T) {
	expected := errors.New("fallo de lectura")
	svc := NewService(&mockCatalogoRepo{err: expected})

	_, err := svc.ListarEventos(context.Background())
	if !errors.Is(err, expected) {
		t.Fatalf("se esperaba error %v, obtenido %v", expected, err)
	}
}
