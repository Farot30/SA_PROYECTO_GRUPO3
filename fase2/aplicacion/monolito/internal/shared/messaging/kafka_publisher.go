package messaging

import (
	"context"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/trazas"
	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const EventIDHeader = "x-event-id"

// KafkaPublisher implementa outbox.Publisher publicando eventos Avro en Kafka con headers de correlación.
type KafkaPublisher struct {
	writer *kafka.Writer
	codec  *AvroCodec
}

func NewKafkaPublisher(brokers []string, codec *AvroCodec) *KafkaPublisher {
	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
	}
	return &KafkaPublisher{
		writer: writer,
		codec:  codec,
	}
}

func (p *KafkaPublisher) Publish(ctx context.Context, msg outbox.Message) error {
	trazador := otel.Tracer("monolito-kafka")
	ctxSpan, span := trazador.Start(
		ctx,
		"kafka.publicar."+msg.Topic,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", msg.Topic),
			attribute.String("ticketera.evento", msg.EventType),
			attribute.String("ticketera.correlation_id", msg.CorrelationID),
		),
	)
	defer span.End()

	value, err := p.codec.EncodeFromOutboxJSON(ctxSpan, msg.EventType, msg.Payload)
	if err != nil {
		span.RecordError(err)
		return err
	}

	headers := []kafka.Header{
		{Key: EventIDHeader, Value: []byte(msg.ID)},
	}
	if msg.CorrelationID != "" {
		headers = append(headers, kafka.Header{
			Key:   correlation.HeaderKey,
			Value: []byte(msg.CorrelationID),
		})
	}
	trazas.InyectarEnCabecerasKafka(ctxSpan, &headers)

	return p.writer.WriteMessages(ctxSpan, kafka.Message{
		Topic:   msg.Topic,
		Key:     []byte(msg.AggregateID),
		Value:   value,
		Headers: headers,
	})
}

func (p *KafkaPublisher) Close() error {
	return p.writer.Close()
}
