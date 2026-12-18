package com.ticketera.pagos.infrastructure;

import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.common.header.internals.RecordHeader;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;
import java.util.concurrent.TimeUnit;

@Component
public class OutboxRelayWorker {

    private static final Logger log = LoggerFactory.getLogger(OutboxRelayWorker.class);

    private final JdbcTemplate jdbc;
    private final KafkaTemplate<byte[], byte[]> kafkaTemplate;
    private final AvroSchemaRegistryCodec codec;

    private record OutboxRow(
        String id,
        String aggregateId,
        String eventType,
        String topic,
        String payload,
        String correlationId
    ) {}

    public OutboxRelayWorker(
        JdbcTemplate jdbc,
        KafkaTemplate<byte[], byte[]> kafkaTemplate,
        AvroSchemaRegistryCodec codec
    ) {
        this.jdbc = jdbc;
        this.kafkaTemplate = kafkaTemplate;
        this.codec = codec;
    }

    @Scheduled(fixedDelayString = "${pagos.outbox-interval-ms:500}")
    public void flushOutbox() {
        List<OutboxRow> rows = jdbc.query("""
            SELECT id, aggregate_id, event_type, topic, payload::text AS payload, correlation_id
            FROM pagos.outbox
            WHERE published = FALSE
            ORDER BY created_at ASC
            LIMIT 50
            """,
            (rs, idx) -> new OutboxRow(
                rs.getString("id"),
                rs.getString("aggregate_id"),
                rs.getString("event_type"),
                rs.getString("topic"),
                rs.getString("payload"),
                rs.getString("correlation_id")
            )
        );

        for (OutboxRow row : rows) {
            try {
                byte[] wire = codec.encodeFromOutboxJson(row.eventType(), row.payload());
                ProducerRecord<byte[], byte[]> record = new ProducerRecord<>(
                    row.topic(),
                    row.aggregateId().getBytes(StandardCharsets.UTF_8),
                    wire
                );
                record.headers().add(new RecordHeader("event_id", row.id().getBytes(StandardCharsets.UTF_8)));
                if (row.correlationId() != null && !row.correlationId().isBlank()) {
                    record.headers().add(new RecordHeader("x-correlation-id", row.correlationId().getBytes(StandardCharsets.UTF_8)));
                }

                kafkaTemplate.send(record).get(5, TimeUnit.SECONDS);

                jdbc.update(
                    "UPDATE pagos.outbox SET published = TRUE, published_at = ? WHERE id = ?",
                    Timestamp.from(Instant.now()),
                    row.id()
                );
            } catch (Exception ex) {
                log.error("Error publicando evento outbox id={} topic={}: {}", row.id(), row.topic(), ex.getMessage());
            }
        }
    }
}
