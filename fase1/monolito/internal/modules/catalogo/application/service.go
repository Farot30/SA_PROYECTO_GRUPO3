package application

import (
	"context"

	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/catalogo/domain"
)

type Service struct {
	repo domain.Repository
}

func NewService(repo domain.Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ListarEventos(ctx context.Context) ([]domain.Evento, error) {
	return s.repo.ListarEventos(ctx)
}
