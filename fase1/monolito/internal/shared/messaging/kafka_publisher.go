package messaging

import (
	"context"
	"time"

	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/correlation"
	"github.com/SA-PROYECTO-GRUPO3/ticketera-monolito/internal/shared/outbox"
	"github.com/segmentio/kafka-go"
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
	value, err := p.codec.EncodeFromOutboxJSON(ctx, msg.EventType, msg.Payload)
	if err != nil {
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

	return p.writer.WriteMessages(ctx, kafka.Message{
		Topic:   msg.Topic,
		Key:     []byte(msg.AggregateID),
		Value:   value,
		Headers: headers,
	})
}

func (p *KafkaPublisher) Close() error {
	return p.writer.Close()
}
