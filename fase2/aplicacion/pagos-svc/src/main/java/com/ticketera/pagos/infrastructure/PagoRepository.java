package com.ticketera.pagos.infrastructure;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.ticketera.pagos.domain.PagoModels.EstadoPago;
import com.ticketera.pagos.domain.PagoModels.Pago;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.annotation.Transactional;

import java.sql.Timestamp;
import java.time.Instant;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;

@Repository
public class PagoRepository {

    private final JdbcTemplate jdbc;
    private final ObjectMapper mapper = new ObjectMapper();

    public PagoRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Transactional
    public Pago guardarConOutbox(Pago pago, String correlationId) {
        int inserted = jdbc.update("""
            INSERT INTO pagos.pagos (id, orden_id, monto, metodo_pago, estado, motivo_rechazo, referencia, creado_en)
            VALUES (?, ?, ?, ?, ?, ?, ?, ?)
            ON CONFLICT (orden_id) DO NOTHING
            """,
            pago.id(),
            pago.ordenId(),
            pago.monto(),
            pago.metodoPago(),
            pago.estado().name(),
            pago.motivoRechazo(),
            pago.referencia(),
            Timestamp.from(pago.creadoEn())
        );

        if (inserted == 0) {
            return obtenerPorOrdenId(pago.ordenId()).orElse(pago);
        }

        String eventType;
        String topic;
        Map<String, Object> payloadMap;
        if (pago.estado() == EstadoPago.APROBADO) {
            eventType = "PagoAprobado";
            topic = "pago-aprobado";
            payloadMap = Map.of(
                "pagoId", pago.id(),
                "ordenId", pago.ordenId(),
                "monto", pago.monto(),
                "referencia", pago.referencia(),
                "aprobadoEn", pago.creadoEn().toEpochMilli()
            );
        } else {
            eventType = "PagoRechazado";
            topic = "pago-rechazado";
            payloadMap = Map.of(
                "pagoId", pago.id(),
                "ordenId", pago.ordenId(),
                "motivo", pago.motivoRechazo(),
                "rechazadoEn", pago.creadoEn().toEpochMilli()
            );
        }

        String payloadJson;
        try {
            payloadJson = mapper.writeValueAsString(payloadMap);
        } catch (JsonProcessingException e) {
            throw new IllegalStateException("Error serializando payload outbox", e);
        }

        jdbc.update("""
            INSERT INTO pagos.outbox (id, aggregate_type, aggregate_id, event_type, topic, payload, correlation_id, published, created_at)
            VALUES (?, 'Pago', ?, ?, ?, ?::jsonb, ?, FALSE, ?)
            """,
            UUID.randomUUID().toString(),
            pago.ordenId(),
            eventType,
            topic,
            payloadJson,
            correlationId == null ? "" : correlationId,
            Timestamp.from(Instant.now())
        );

        return pago;
    }

    public Optional<Pago> obtenerPorOrdenId(String ordenId) {
        var list = jdbc.query("""
            SELECT id, orden_id, monto, metodo_pago, estado, motivo_rechazo, referencia, creado_en
            FROM pagos.pagos
            WHERE orden_id = ?
            """,
            (rs, rowNum) -> new Pago(
                rs.getString("id"),
                rs.getString("orden_id"),
                rs.getDouble("monto"),
                rs.getString("metodo_pago"),
                EstadoPago.valueOf(rs.getString("estado")),
                rs.getString("motivo_rechazo"),
                rs.getString("referencia"),
                rs.getTimestamp("creado_en").toInstant()
            ),
            ordenId
        );
        return list.stream().findFirst();
    }
}
