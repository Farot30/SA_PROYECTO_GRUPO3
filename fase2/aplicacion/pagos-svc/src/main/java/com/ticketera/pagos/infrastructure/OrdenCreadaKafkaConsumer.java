package com.ticketera.pagos.infrastructure;

import com.ticketera.pagos.application.PagosApplicationService;
import com.ticketera.pagos.config.TrazasConfiguracion;
import io.opentelemetry.api.trace.Span;
import io.opentelemetry.api.trace.SpanKind;
import io.opentelemetry.context.Context;
import io.opentelemetry.context.Scope;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.common.header.Header;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.support.Acknowledgment;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.util.UUID;

@Component
public class OrdenCreadaKafkaConsumer {

    private static final Logger log = LoggerFactory.getLogger(OrdenCreadaKafkaConsumer.class);

    private final AvroSchemaRegistryCodec codec;
    private final PagosApplicationService pagosService;
    private final TrazasConfiguracion trazas;

    public OrdenCreadaKafkaConsumer(
        AvroSchemaRegistryCodec codec,
        PagosApplicationService pagosService,
        TrazasConfiguracion trazas
    ) {
        this.codec = codec;
        this.pagosService = pagosService;
        this.trazas = trazas;
    }

    @KafkaListener(topics = "orden-creada", groupId = "ticketera-pagos", containerFactory = "kafkaListenerContainerFactory")
    public void onOrdenCreada(ConsumerRecord<byte[], byte[]> record, Acknowledgment ack) throws Exception {
        String eventId = extractHeader(record, "event_id");
        if (eventId.isEmpty()) {
            eventId = record.topic() + "-" + record.partition() + "-" + record.offset();
        }
        String correlationId = extractHeader(record, "x-correlation-id");
        if (correlationId.isEmpty()) {
            correlationId = UUID.randomUUID().toString();
        }

        Context ctxRemoto = trazas.extraerDeCabecerasKafka(record);
        Span span = trazas.obtenerTrazador()
            .spanBuilder("kafka.consumir.orden-creada")
            .setParent(ctxRemoto)
            .setSpanKind(SpanKind.CONSUMER)
            .setAttribute("messaging.system", "kafka")
            .setAttribute("messaging.destination.name", record.topic())
            .setAttribute("ticketera.correlation_id", correlationId)
            .startSpan();
        String traceId = TrazasConfiguracion.obtenerTraceId(span);

        try (Scope scope = span.makeCurrent()) {
            var data = codec.decodeOrdenCreada(record.value());
            var res = pagosService.procesarPago(
                eventId,
                data.ordenId(),
                data.total(),
                data.metodoPago(),
                correlationId
            );

            log.info("OrdenCreada procesada orden_id={} event_id={} correlation_id={} trace_id={} procesado={} estado={}",
                data.ordenId(), eventId, correlationId, traceId, res.procesado(), res.pago().estado());

            ack.acknowledge();
        } catch (Exception ex) {
            span.recordException(ex);
            log.error("Error procesando OrdenCreada event_id={} correlation_id={} trace_id={} error={}",
                eventId, correlationId, traceId, ex.getMessage());
            throw ex;
        } finally {
            span.end();
        }
    }

    private static String extractHeader(ConsumerRecord<?, ?> record, String key) {
        Header h = record.headers().lastHeader(key);
        if (h == null || h.value() == null) {
            return "";
        }
        return new String(h.value(), StandardCharsets.UTF_8);
    }
}
