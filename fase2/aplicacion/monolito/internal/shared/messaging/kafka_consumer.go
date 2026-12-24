package messaging

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	ordapp "github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/modules/ordenes/application"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/trazas"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// KafkaConsumers ejecuta los consumidores idempotentes de la Saga en el Monolito (Órdenes)
// aplicando backpressure mediante un semáforo de concurrencia máxima en vuelo.
type KafkaConsumers struct {
	brokers     []string
	codec       *AvroCodec
	ordenes     *ordapp.SagaOrchestrator
	logger      *slog.Logger
	maxInflight int
}

func NewKafkaConsumers(
	brokers []string,
	codec *AvroCodec,
	ordenes *ordapp.SagaOrchestrator,
	logger *slog.Logger,
	maxInflight int,
) *KafkaConsumers {
	if maxInflight <= 0 {
		maxInflight = 32
	}
	return &KafkaConsumers{
		brokers:     brokers,
		codec:       codec,
		ordenes:     ordenes,
		logger:      logger,
		maxInflight: maxInflight,
	}
}

// Run inicia los loops de consumo de pago-aprobado y pago-rechazado.
func (c *KafkaConsumers) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Add(2)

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

	// Semáforo de backpressure para controlar cuántos mensajes se procesan a la vez.
	sem := make(chan struct{}, c.maxInflight)
	var workers sync.WaitGroup
	defer workers.Wait()

	for {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			return
		}

		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			<-sem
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

		workers.Add(1)
		go func(m kafka.Message) {
			defer workers.Done()
			defer func() { <-sem }()

			msgCtx, corrID := extractCorrelation(ctx, m.Headers)
			msgCtx = trazas.ExtraerDeCabecerasKafka(msgCtx, m.Headers)
			trazador := otel.Tracer("monolito-kafka")
			msgCtx, span := trazador.Start(
				msgCtx,
				"kafka.consumir."+topic,
				trace.WithSpanKind(trace.SpanKindConsumer),
				trace.WithAttributes(
					attribute.String("messaging.system", "kafka"),
					attribute.String("messaging.destination.name", topic),
					attribute.String("ticketera.correlation_id", corrID),
				),
			)
			traceID := trazas.ObtenerTraceID(msgCtx)
			eventID := extractHeader(m.Headers, EventIDHeader)
			if eventID == "" {
				eventID = fmt.Sprintf("%s-%d-%d", m.Topic, m.Partition, m.Offset)
			}

			if err := handler(msgCtx, eventID, m); err != nil {
				span.RecordError(err)
				if c.logger != nil {
					c.logger.Error("error procesando evento kafka",
						slog.String("topic", topic),
						slog.String("event_id", eventID),
						slog.String("correlation_id", corrID),
						slog.String("trace_id", traceID),
						slog.String("error", err.Error()),
					)
				}
				span.End()
				return
			}
			span.End()

			if err := reader.CommitMessages(ctx, m); err != nil && ctx.Err() == nil && c.logger != nil {
				c.logger.Error("error haciendo commit de offset kafka",
					slog.String("topic", topic),
					slog.String("event_id", eventID),
					slog.String("correlation_id", corrID),
					slog.String("error", err.Error()),
				)
			}
		}(msg)
	}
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
			slog.String("trace_id", trazas.ObtenerTraceID(ctx)),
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
		c.logger.Info("evento pago-rechazado procesado con compensacion",
			slog.String("topic", msg.Topic),
			slog.String("event_id", eventID),
			slog.String("correlation_id", correlation.FromContext(ctx)),
			slog.String("trace_id", trazas.ObtenerTraceID(ctx)),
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
