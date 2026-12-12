package messaging

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	pagosapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/pagos/application"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/segmentio/kafka-go"
)

// KafkaConsumers ejecuta los consumidores idempotentes de la Saga (Pagos y Órdenes).
type KafkaConsumers struct {
	brokers []string
	codec   *AvroCodec
	pagos   *pagosapp.Service
	ordenes *ordapp.SagaOrchestrator
	logger  *slog.Logger
}

func NewKafkaConsumers(
	brokers []string,
	codec *AvroCodec,
	pagos *pagosapp.Service,
	ordenes *ordapp.SagaOrchestrator,
	logger *slog.Logger,
) *KafkaConsumers {
	return &KafkaConsumers{
		brokers: brokers,
		codec:   codec,
		pagos:   pagos,
		ordenes: ordenes,
		logger:  logger,
	}
}

// Run inicia los loops de consumo y espera a que el contexto sea cancelado.
func (c *KafkaConsumers) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		c.consumeLoop(ctx, "orden-creada", "ticketera-pagos", c.handleOrdenCreada)
	}()
	go func() {
		defer wg.Done()
		c.consumeLoop(ctx, "pago-aprobado", "ticketera-ordenes-aprobado", c.handlePagoAprobado)
	}()
	go func() {
		defer wg.Done()
		c.consumeLoop(ctx, "pago-rechazado", "ticketera-ordenes-rechazado", c.handlePagoRechazado)
	}()

	wg.Wait()
}

func (c *KafkaConsumers) consumeLoop(
	ctx context.Context,
	topic, groupID string,
	handler func(ctx context.Context, eventID string, msg kafka.Message) error,
) {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        c.brokers,
		Topic:          topic,
		GroupID:        groupID,
		MinBytes:       1,
		MaxBytes:       10e6,
		CommitInterval: 0, // commit explícito tras procesar
	})
	defer reader.Close()

	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if c.logger != nil {
				c.logger.Error("error leyendo mensaje kafka",
					slog.String("topic", topic),
					slog.String("error", err.Error()),
				)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}

		msgCtx, corrID := extractCorrelation(ctx, msg.Headers)
		eventID := extractHeader(msg.Headers, EventIDHeader)
		if eventID == "" {
			eventID = fmt.Sprintf("%s-%d-%d", msg.Topic, msg.Partition, msg.Offset)
		}

		if err := handler(msgCtx, eventID, msg); err != nil {
			if c.logger != nil {
				c.logger.Error("error procesando evento kafka",
					slog.String("topic", topic),
					slog.String("event_id", eventID),
					slog.String("correlation_id", corrID),
					slog.String("error", err.Error()),
				)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}

		if err := reader.CommitMessages(ctx, msg); err != nil && ctx.Err() == nil && c.logger != nil {
			c.logger.Error("error haciendo commit de offset kafka",
				slog.String("topic", topic),
				slog.String("event_id", eventID),
				slog.String("correlation_id", corrID),
				slog.String("error", err.Error()),
			)
		}
	}
}

func (c *KafkaConsumers) handleOrdenCreada(ctx context.Context, eventID string, msg kafka.Message) error {
	var evt OrdenCreadaAvro
	if err := c.codec.DecodeEnvelope(ctx, msg.Value, &evt); err != nil {
		return err
	}
	monto, _ := evt.Total.Float64()
	pago, procesado, err := c.pagos.ProcesarOrdenCreada(ctx, pagosapp.OrdenCreadaEvent{
		EventID:    eventID,
		OrdenID:    evt.OrdenID,
		Monto:      monto,
		MetodoPago: evt.MetodoPago,
	})
	if err != nil {
		return err
	}
	if c.logger != nil {
		c.logger.Info("evento orden-creada procesado",
			slog.String("topic", msg.Topic),
			slog.String("event_id", eventID),
			slog.String("correlation_id", correlation.FromContext(ctx)),
			slog.String("orden_id", evt.OrdenID),
			slog.Bool("procesado", procesado),
			slog.String("estado_pago", string(pago.Estado)),
		)
	}
	return nil
}

func (c *KafkaConsumers) handlePagoAprobado(ctx context.Context, eventID string, msg kafka.Message) error {
	var evt PagoAprobadoAvro
	if err := c.codec.DecodeEnvelope(ctx, msg.Value, &evt); err != nil {
		return err
	}
	if err := c.ordenes.ManejarPagoAprobado(ctx, ordapp.PagoAprobadoEvent{
		EventID: eventID,
		OrdenID: evt.OrdenID,
	}); err != nil {
		return err
	}
	if c.logger != nil {
		c.logger.Info("evento pago-aprobado procesado",
			slog.String("topic", msg.Topic),
			slog.String("event_id", eventID),
			slog.String("correlation_id", correlation.FromContext(ctx)),
			slog.String("orden_id", evt.OrdenID),
		)
	}
	return nil
}

func (c *KafkaConsumers) handlePagoRechazado(ctx context.Context, eventID string, msg kafka.Message) error {
	var evt PagoRechazadoAvro
	if err := c.codec.DecodeEnvelope(ctx, msg.Value, &evt); err != nil {
		return err
	}
	if err := c.ordenes.ManejarPagoRechazado(ctx, ordapp.PagoRechazadoEvent{
		EventID: eventID,
		OrdenID: evt.OrdenID,
		Motivo:  evt.Motivo,
	}); err != nil {
		return err
	}
	if c.logger != nil {
		c.logger.Info("evento pago-rechazado procesado (compensación)",
			slog.String("topic", msg.Topic),
			slog.String("event_id", eventID),
			slog.String("correlation_id", correlation.FromContext(ctx)),
			slog.String("orden_id", evt.OrdenID),
			slog.String("motivo", evt.Motivo),
		)
	}
	return nil
}

func extractHeader(headers []kafka.Header, key string) string {
	for _, h := range headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func extractCorrelation(ctx context.Context, headers []kafka.Header) (context.Context, string) {
	if id := extractHeader(headers, correlation.HeaderKey); id != "" {
		return correlation.WithID(ctx, id), id
	}
	return correlation.EnsureID(ctx)
}
