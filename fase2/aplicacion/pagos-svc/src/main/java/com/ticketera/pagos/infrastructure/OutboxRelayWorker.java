package com.ticketera.pagos.infrastructure;

import com.ticketera.pagos.config.TrazasConfiguracion;
import io.opentelemetry.api.trace.Span;
import io.opentelemetry.api.trace.SpanKind;
import io.opentelemetry.context.Context;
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
    private final TrazasConfiguracion trazas;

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
        AvroSchemaRegistryCodec codec,
        TrazasConfiguracion trazas
    ) {
        this.jdbc = jdbc;
        this.kafkaTemplate = kafkaTemplate;
        this.codec = codec;
        this.trazas = trazas;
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
            Span span = trazas.obtenerTrazador()
                .spanBuilder("kafka.publicar." + row.topic())
                .setSpanKind(SpanKind.PRODUCER)
                .setAttribute("messaging.system", "kafka")
                .setAttribute("messaging.destination.name", row.topic())
                .setAttribute("ticketera.evento", row.eventType())
                .setAttribute("ticketera.correlation_id", row.correlationId() == null ? "" : row.correlationId())
                .startSpan();
            String traceId = TrazasConfiguracion.obtenerTraceId(span);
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
                trazas.inyectarEnCabecerasKafka(Context.current().with(span), record.headers());

                kafkaTemplate.send(record).get(5, TimeUnit.SECONDS);

                jdbc.update(
                    "UPDATE pagos.outbox SET published = TRUE, published_at = ? WHERE id = ?",
                    Timestamp.from(Instant.now()),
                    row.id()
                );
                log.info("Evento outbox publicado id={} topic={} correlation_id={} trace_id={}",
                    row.id(), row.topic(), row.correlationId(), traceId);
            } catch (Exception ex) {
                span.recordException(ex);
                log.error("Error publicando evento outbox id={} topic={} trace_id={} error={}",
                    row.id(), row.topic(), traceId, ex.getMessage());
            } finally {
                span.end();
            }
        }
    }
}
