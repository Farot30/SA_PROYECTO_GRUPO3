package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"time"

	ticketerav1 "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/gen/ticketera/v1"
	catapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/catalogo/application"
	invapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/inventario/application"
	invdom "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/inventario/domain"
	ordapp "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/ordenes/application"
	orddom "github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/modules/ordenes/domain"
	"github.com/Farot30/SA_PROYECTO_GRUPO3/fase1/monolito/internal/shared/correlation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Server struct {
	ticketerav1.UnimplementedTicketeraServiceServer
	catalogo   *catapp.Service
	inventario *invapp.Service
	ordenes    *ordapp.SagaOrchestrator
	logger     *slog.Logger
}

func NewServer(
	catalogo *catapp.Service,
	inventario *invapp.Service,
	ordenes *ordapp.SagaOrchestrator,
	logger *slog.Logger,
) *Server {
	return &Server{
		catalogo:   catalogo,
		inventario: inventario,
		ordenes:    ordenes,
		logger:     logger,
	}
}

func withCorrelation(ctx context.Context) context.Context {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(correlation.HeaderKey); len(vals) > 0 && vals[0] != "" {
			return correlation.WithID(ctx, vals[0])
		}
	}
	ctx, _ = correlation.EnsureID(ctx)
	return ctx
}

func (s *Server) ListarEventos(ctx context.Context, _ *ticketerav1.ListarEventosRequest) (*ticketerav1.ListarEventosResponse, error) {
	ctx = withCorrelation(ctx)
	eventos, err := s.catalogo.ListarEventos(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "error listando eventos: %v", err)
	}

	resp := &ticketerav1.ListarEventosResponse{
		Eventos: make([]*ticketerav1.Evento, 0, len(eventos)),
	}
	for _, e := range eventos {
		zonas := make([]*ticketerav1.Zona, 0, len(e.Zonas))
		for _, z := range e.Zonas {
			zonas = append(zonas, &ticketerav1.Zona{
				ZonaId: z.ID,
				Nombre: z.Nombre,
				Precio: z.Precio,
			})
		}
		resp.Eventos = append(resp.Eventos, &ticketerav1.Evento{
			EventoId: e.ID,
			Nombre:   e.Nombre,
			Lugar:    e.Lugar,
			FechaIso: e.Fecha.UTC().Format(time.RFC3339),
			Zonas:    zonas,
		})
	}
	return resp, nil
}

func (s *Server) ObtenerDisponibilidad(ctx context.Context, req *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
	if req.GetEventoId() == "" {
		return nil, status.Error(codes.InvalidArgument, "evento_id es requerido")
	}
	ctx = withCorrelation(ctx)
	asientos, err := s.inventario.ObtenerDisponibilidad(ctx, req.GetEventoId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "error consultando disponibilidad: %v", err)
	}

	resp := &ticketerav1.ObtenerDisponibilidadResponse{
		EventoId: req.GetEventoId(),
		Asientos: make([]*ticketerav1.Asiento, 0, len(asientos)),
	}
	for _, a := range asientos {
		resp.Asientos = append(resp.Asientos, &ticketerav1.Asiento{
			AsientoId: a.ID,
			ZonaId:    a.ZonaID,
			Fila:      a.Fila,
			Numero:    int32(a.Numero),
			Precio:    a.Precio,
			Estado:    string(a.Estado),
		})
	}
	return resp, nil
}

func (s *Server) ReservarAsiento(ctx context.Context, req *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
	if req.GetEventoId() == "" || req.GetAsientoId() == "" || req.GetUsuarioId() == "" {
		return nil, status.Error(codes.InvalidArgument, "evento_id, asiento_id y usuario_id son requeridos")
	}
	ctx = withCorrelation(ctx)
	reserva, err := s.inventario.ReservarAsiento(ctx, req.GetEventoId(), req.GetAsientoId(), req.GetUsuarioId())
	if err != nil {
		return nil, mapError(err)
	}

	return &ticketerav1.ReservarAsientoResponse{
		ReservaId:  reserva.ID,
		AsientoId:  reserva.AsientoID,
		Estado:     string(reserva.Estado),
		ExpiraEnIso: reserva.ExpiraEn.UTC().Format(time.RFC3339),
	}, nil
}

func (s *Server) CrearOrden(ctx context.Context, req *ticketerav1.CrearOrdenRequest) (*ticketerav1.CrearOrdenResponse, error) {
	if req.GetReservaId() == "" || req.GetUsuarioId() == "" || req.GetMetodoPago() == "" {
		return nil, status.Error(codes.InvalidArgument, "reserva_id, usuario_id y metodo_pago son requeridos")
	}
	ctx = withCorrelation(ctx)
	orden, err := s.ordenes.CrearOrden(ctx, ordapp.CrearOrdenCmd{
		ReservaID:  req.GetReservaId(),
		UsuarioID:  req.GetUsuarioId(),
		MetodoPago: req.GetMetodoPago(),
	})
	if err != nil {
		return nil, mapError(err)
	}

	return &ticketerav1.CrearOrdenResponse{
		OrdenId: orden.ID,
		Estado:  string(orden.Estado),
		Total:   orden.Total,
	}, nil
}

func (s *Server) ConsultarOrden(ctx context.Context, req *ticketerav1.ConsultarOrdenRequest) (*ticketerav1.ConsultarOrdenResponse, error) {
	if req.GetOrdenId() == "" {
		return nil, status.Error(codes.InvalidArgument, "orden_id es requerido")
	}
	ctx = withCorrelation(ctx)
	orden, err := s.ordenes.ConsultarOrden(ctx, req.GetOrdenId())
	if err != nil {
		return nil, mapError(err)
	}

	return &ticketerav1.ConsultarOrdenResponse{
		OrdenId:       orden.ID,
		ReservaId:     orden.ReservaID,
		EventoId:      orden.EventoID,
		AsientoId:     orden.AsientoID,
		UsuarioId:     orden.UsuarioID,
		Estado:        string(orden.Estado),
		Total:         orden.Total,
		MotivoRechazo: orden.MotivoRechazo,
		BoletoQr:      orden.BoletoQR,
	}, nil
}

func mapError(err error) error {
	switch {
	case errors.Is(err, invdom.ErrConflictoVersion):
		return status.Error(codes.Aborted, err.Error())
	case errors.Is(err, invdom.ErrAsientoNoDisponible), errors.Is(err, invdom.ErrReservaExpirada):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, invdom.ErrAsientoNoEncontrado), errors.Is(err, invdom.ErrReservaNoEncontrada), errors.Is(err, orddom.ErrOrdenNoEncontrada):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, orddom.ErrTransicionInvalida):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Errorf(codes.Internal, "error interno: %v", err)
	}
}
