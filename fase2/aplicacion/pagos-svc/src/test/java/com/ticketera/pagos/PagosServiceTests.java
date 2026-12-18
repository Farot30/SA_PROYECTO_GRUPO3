package com.ticketera.pagos;

import com.ticketera.pagos.config.PagosProperties;
import com.ticketera.pagos.domain.PagoModels.EstadoPago;
import com.ticketera.pagos.domain.PagoModels.Pago;
import com.ticketera.pagos.infrastructure.AvroSchemaRegistryCodec;
import org.apache.avro.Schema;
import org.apache.avro.generic.GenericData;
import org.apache.avro.generic.GenericDatumWriter;
import org.apache.avro.generic.GenericRecord;
import org.apache.avro.io.EncoderFactory;
import org.junit.jupiter.api.Test;

import java.io.ByteArrayOutputStream;
import java.math.BigDecimal;
import java.nio.ByteBuffer;
import java.time.Instant;

import static org.junit.jupiter.api.Assertions.*;

class PagosServiceTests {

    @Test
    void simulacionPagos_RespetaReglasDeFase1YForzarFalla() {
        Instant now = Instant.now();

        Pago aprobado = Pago.simular("ord-1", 1200.0, "TARJETA_CREDITO", "", now);
        assertEquals(EstadoPago.APROBADO, aprobado.estado());
        assertTrue(aprobado.referencia().startsWith("AUTH-"));

        Pago sinFondos = Pago.simular("ord-2", 650.0, "TARJETA_SIN_FONDOS", "", now);
        assertEquals(EstadoPago.RECHAZADO, sinFondos.estado());
        assertEquals("FONDOS_INSUFICIENTES", sinFondos.motivoRechazo());

        Pago forzado = Pago.simular("ord-3", 500.0, "TARJETA_CREDITO", "TIMEOUT", now);
        assertEquals(EstadoPago.RECHAZADO, forzado.estado());
        assertEquals("TIMEOUT", forzado.motivoRechazo());
    }

    @Test
    void avroCodec_CodificaYDecodificaConfluentWireFormat() throws Exception {
        var codec = new AvroSchemaRegistryCodec(new PagosProperties());
        Schema pagoAprobadoSchema = codec.getLocalSchema("PagoAprobado");
        assertNotNull(pagoAprobadoSchema);

        String json = """
            {"pagoId":"p-1","ordenId":"ord-1","monto":1200.50,"referencia":"AUTH-12345678","aprobadoEn":1766260800000}
            """;
        byte[] wire = codec.encodeWithSchema(7, pagoAprobadoSchema, "PagoAprobado", json);
        assertEquals(0x00, wire[0]);
        assertEquals(7, ByteBuffer.wrap(wire, 1, 4).getInt());

        // Round-trip de decodificación de OrdenCreada
        Schema ordenSchema = codec.getLocalSchema("OrdenCreada");
        GenericRecord rec = new GenericData.Record(ordenSchema);
        rec.put("ordenId", "ord-99");
        rec.put("reservaId", "res-99");
        rec.put("eventoId", "evt-flash-2026");
        rec.put("compradorId", "usr-99");
        rec.put("total", ByteBuffer.wrap(BigDecimal.valueOf(500.00).setScale(2).unscaledValue().toByteArray()));
        rec.put("metodoPago", "TARJETA_CREDITO");
        rec.put("creadoEn", 1766260800000L);

        ByteArrayOutputStream out = new ByteArrayOutputStream();
        out.write(0x00);
        out.write(ByteBuffer.allocate(4).putInt(11).array());
        var writer = new GenericDatumWriter<GenericRecord>(ordenSchema);
        var enc = EncoderFactory.get().binaryEncoder(out, null);
        writer.write(rec, enc);
        enc.flush();

        var decoded = codec.decodeOrdenCreadaWithSchema(ordenSchema, out.toByteArray());
        assertEquals("ord-99", decoded.ordenId());
        assertEquals(500.00, decoded.total(), 0.001);
        assertEquals("TARJETA_CREDITO", decoded.metodoPago());
    }

    @Test
    void redisConfig_ParseaRedisAddrDeConfigMap() {
        var hp = com.ticketera.pagos.config.RedisConfig.parseRedisEndpoint(
            "redis.datos.svc.cluster.local:6379", "localhost", 6379);
        assertEquals("redis.datos.svc.cluster.local", hp.host());
        assertEquals(6379, hp.port());

        var fb = com.ticketera.pagos.config.RedisConfig.parseRedisEndpoint("", "localhost", 6379);
        assertEquals("localhost", fb.host());
        assertEquals(6379, fb.port());
    }
}
