package domain

import (
	"context"
	"time"
)

type Zona struct {
	ID       string
	EventoID string
	Nombre   string
	Precio   float64
}

type Evento struct {
	ID     string
	Nombre string
	Lugar  string
	Fecha  time.Time
	Zonas  []Zona
}

// Repository define el puerto de lectura del módulo catálogo.
type Repository interface {
	ListarEventos(ctx context.Context) ([]Evento, error)
}
