package com.ticketera.pagos.infrastructure;

import com.ticketera.pagos.application.PagosApplicationService;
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

    public OrdenCreadaKafkaConsumer(AvroSchemaRegistryCodec codec, PagosApplicationService pagosService) {
        this.codec = codec;
        this.pagosService = pagosService;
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

        var data = codec.decodeOrdenCreada(record.value());
        var res = pagosService.procesarPago(
            eventId,
            data.ordenId(),
            data.total(),
            data.metodoPago(),
            correlationId
        );

        log.info("OrdenCreada procesada orden_id={} event_id={} correlation_id={} procesado={} estado={}",
            data.ordenId(), eventId, correlationId, res.procesado(), res.pago().estado());

        ack.acknowledge();
    }

    private static String extractHeader(ConsumerRecord<?, ?> record, String key) {
        Header h = record.headers().lastHeader(key);
        if (h == null || h.value() == null) {
            return "";
        }
        return new String(h.value(), StandardCharsets.UTF_8);
    }
}
