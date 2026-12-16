package infrastructure

import (
	"context"
	"errors"
	"time"

	ticketerav1 "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/gen/ticketera/v1"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/domain"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/resilience"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// ErrReservaNoActiva se retorna cuando inventario indica que la reserva no existe o ya expiró.
var ErrReservaNoActiva = errors.New("reserva no encontrada o expirada en inventario")

// InventarioGRPCAdapter implementa domain.InventarioPort comunicándose por gRPC
// con el microservicio inventario-svc usando deadlines explícitos y reintentos con jitter.
type InventarioGRPCAdapter struct {
	client      ticketerav1.InventarioInternalServiceClient
	readTimeout time.Duration
	mutTimeout  time.Duration
	retryCfg    resilience.RetryConfig
}

func NewInventarioGRPCAdapter(conn grpc.ClientConnInterface, readTimeout, mutTimeout time.Duration) *InventarioGRPCAdapter {
	if readTimeout <= 0 {
		readTimeout = 1500 * time.Millisecond
	}
	if mutTimeout <= 0 {
		mutTimeout = 2000 * time.Millisecond
	}
	return &InventarioGRPCAdapter{
		client:      ticketerav1.NewInventarioInternalServiceClient(conn),
		readTimeout: readTimeout,
		mutTimeout:  mutTimeout,
		retryCfg:    resilience.DefaultRetryConfig(),
	}
}

func propagateCorrelation(ctx context.Context) context.Context {
	if corrID := correlation.FromContext(ctx); corrID != "" {
		return metadata.AppendToOutgoingContext(ctx, correlation.HeaderKey, corrID)
	}
	return ctx
}

func mapInventarioGRPCError(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	if st.Code() == codes.NotFound || st.Code() == codes.FailedPrecondition {
		return ErrReservaNoActiva
	}
	return err
}

func toReservaDetalle(resp *ticketerav1.ReservaDetalleResponse) domain.ReservaDetalle {
	return domain.ReservaDetalle{
		ReservaID: resp.GetReservaId(),
		EventoID:  resp.GetEventoId(),
		AsientoID: resp.GetAsientoId(),
		ZonaID:    resp.GetZonaId(),
		Fila:      resp.GetFila(),
		Numero:    int(resp.GetNumero()),
		Precio:    resp.GetPrecio(),
		UsuarioID: resp.GetUsuarioId(),
	}
}

func (a *InventarioGRPCAdapter) ValidarReservaActiva(ctx context.Context, reservaID string) (domain.ReservaDetalle, error) {
	ctx = propagateCorrelation(ctx)
	resp, err := resilience.DoIdempotent(ctx, a.retryCfg, resilience.IsTransientGRPCError, func(callCtx context.Context) (*ticketerav1.ReservaDetalleResponse, error) {
		tCtx, cancel := context.WithTimeout(callCtx, a.readTimeout)
		defer cancel()
		return a.client.ValidarReservaActiva(tCtx, &ticketerav1.ValidarReservaActivaRequest{
			ReservaId: reservaID,
		})
	})
	if err != nil {
		return domain.ReservaDetalle{}, mapInventarioGRPCError(err)
	}
	return toReservaDetalle(resp), nil
}

func (a *InventarioGRPCAdapter) ObtenerReserva(ctx context.Context, reservaID string) (domain.ReservaDetalle, error) {
	ctx = propagateCorrelation(ctx)
	resp, err := resilience.DoIdempotent(ctx, a.retryCfg, resilience.IsTransientGRPCError, func(callCtx context.Context) (*ticketerav1.ReservaDetalleResponse, error) {
		tCtx, cancel := context.WithTimeout(callCtx, a.readTimeout)
		defer cancel()
		return a.client.ObtenerReserva(tCtx, &ticketerav1.ObtenerReservaRequest{
			ReservaId: reservaID,
		})
	})
	if err != nil {
		return domain.ReservaDetalle{}, mapInventarioGRPCError(err)
	}
	return toReservaDetalle(resp), nil
}

func (a *InventarioGRPCAdapter) ConfirmarVentaAsiento(ctx context.Context, reservaID, asientoID string) error {
	ctx = propagateCorrelation(ctx)
	_, err := resilience.DoIdempotent(ctx, a.retryCfg, resilience.IsTransientGRPCError, func(callCtx context.Context) (*ticketerav1.OperacionInventarioResponse, error) {
		tCtx, cancel := context.WithTimeout(callCtx, a.mutTimeout)
		defer cancel()
		return a.client.ConfirmarVentaAsiento(tCtx, &ticketerav1.ConfirmarVentaAsientoRequest{
			ReservaId: reservaID,
			AsientoId: asientoID,
		})
	})
	return mapInventarioGRPCError(err)
}

func (a *InventarioGRPCAdapter) LiberarAsiento(ctx context.Context, reservaID, asientoID string) error {
	ctx = propagateCorrelation(ctx)
	_, err := resilience.DoIdempotent(ctx, a.retryCfg, resilience.IsTransientGRPCError, func(callCtx context.Context) (*ticketerav1.OperacionInventarioResponse, error) {
		tCtx, cancel := context.WithTimeout(callCtx, a.mutTimeout)
		defer cancel()
		return a.client.LiberarAsiento(tCtx, &ticketerav1.LiberarAsientoRequest{
			ReservaId: reservaID,
			AsientoId: asientoID,
		})
	})
	return mapInventarioGRPCError(err)
}
