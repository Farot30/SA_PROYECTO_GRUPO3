package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"time"

	ticketerav1 "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/gen/ticketera/v1"
	catapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/catalogo/application"
	notifapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/notificaciones/application"
	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	orddom "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	ordinfra "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/infrastructure"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/auth"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Server struct {
	ticketerav1.UnimplementedTicketeraServiceServer
	catalogo         *catapp.Service
	ordenes          *ordapp.SagaOrchestrator
	notificaciones   *notifapp.Service
	inventarioPublic ticketerav1.TicketeraServiceClient
	logger           *slog.Logger
}

func NewServer(
	catalogo *catapp.Service,
	ordenes *ordapp.SagaOrchestrator,
	inventarioPublic ticketerav1.TicketeraServiceClient,
	logger *slog.Logger,
) *Server {
	return &Server{
		catalogo:         catalogo,
		ordenes:          ordenes,
		inventarioPublic: inventarioPublic,
		logger:           logger,
	}
}

func (s *Server) SetNotificaciones(n *notifapp.Service) {
	s.notificaciones = n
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

// ObtenerDisponibilidad delega a inventario-svc cuando una petición llega directamente al monolito.
func (s *Server) ObtenerDisponibilidad(ctx context.Context, req *ticketerav1.ObtenerDisponibilidadRequest) (*ticketerav1.ObtenerDisponibilidadResponse, error) {
	if s.inventarioPublic == nil {
		return nil, status.Error(codes.Unimplemented, "ObtenerDisponibilidad fue extraído a inventario-svc")
	}
	tCtx, cancel := context.WithTimeout(withCorrelation(ctx), 1500*time.Millisecond)
	defer cancel()
	return s.inventarioPublic.ObtenerDisponibilidad(tCtx, req)
}

// ReservarAsiento delega a inventario-svc cuando una petición llega directamente al monolito.
func (s *Server) ReservarAsiento(ctx context.Context, req *ticketerav1.ReservarAsientoRequest) (*ticketerav1.ReservarAsientoResponse, error) {
	if s.inventarioPublic == nil {
		return nil, status.Error(codes.Unimplemented, "ReservarAsiento fue extraído a inventario-svc")
	}
	tCtx, cancel := context.WithTimeout(withCorrelation(ctx), 2000*time.Millisecond)
	defer cancel()
	return s.inventarioPublic.ReservarAsiento(tCtx, req)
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

func (s *Server) ValidarBoleto(ctx context.Context, req *ticketerav1.ValidarBoletoRequest) (*ticketerav1.ValidarBoletoResponse, error) {
	if s.notificaciones == nil {
		return nil, status.Error(codes.Unavailable, "servicio de notificaciones no disponible")
	}
	if req.GetQrPayload() == "" {
		return nil, status.Error(codes.InvalidArgument, "qr_payload es requerido")
	}

	ctx = withCorrelation(ctx)
	validadorID := req.GetValidadorId()
	if validadorID == "" {
		if claims, ok := auth.ClaimsFromContext(ctx); ok && claims.PreferredUsername != "" {
			validadorID = claims.PreferredUsername
		} else {
			validadorID = "staff-entrada"
		}
	}

	resultado, err := s.notificaciones.ValidarBoleto(ctx, req.GetQrPayload(), validadorID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "error validando boleto: %v", err)
	}

	usadoEnISO := ""
	if resultado.UsadoEn != nil {
		usadoEnISO = resultado.UsadoEn.UTC().Format(time.RFC3339)
	}

	return &ticketerav1.ValidarBoletoResponse{
		Valido:     resultado.Valido,
		Estado:     resultado.Estado,
		BoletoId:   resultado.BoletoID,
		EventoId:   resultado.EventoID,
		AsientoId:  resultado.AsientoID,
		Fila:       resultado.Fila,
		Numero:     int32(resultado.Numero),
		UsadoEnIso: usadoEnISO,
		Mensaje:    resultado.Mensaje,
	}, nil
}

func mapError(err error) error {
	switch {
	case errors.Is(err, ordinfra.ErrReservaNoActiva):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, orddom.ErrOrdenNoEncontrada):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, orddom.ErrTransicionInvalida):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Errorf(codes.Internal, "error interno: %v", err)
	}
}
