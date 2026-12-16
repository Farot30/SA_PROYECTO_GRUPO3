package com.ticketera.pagos.infrastructure;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.ticketera.pagos.config.PagosProperties;
import org.apache.avro.LogicalTypes;
import org.apache.avro.Schema;
import org.apache.avro.generic.GenericData;
import org.apache.avro.generic.GenericDatumReader;
import org.apache.avro.generic.GenericDatumWriter;
import org.apache.avro.generic.GenericRecord;
import org.apache.avro.io.DecoderFactory;
import org.apache.avro.io.EncoderFactory;
import org.springframework.core.io.ClassPathResource;
import org.springframework.stereotype.Component;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.RoundingMode;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

@Component
public class AvroSchemaRegistryCodec {

    private final String registryUrl;
    private final HttpClient http;
    private final ObjectMapper mapper = new ObjectMapper();
    private final Map<String, SchemaEntry> subjectCache = new ConcurrentHashMap<>();
    private final Map<Integer, Schema> idCache = new ConcurrentHashMap<>();
    private final Map<String, Schema> localSchemas = new ConcurrentHashMap<>();

    public record SchemaEntry(int id, Schema schema) {}

    public record OrdenCreadaData(
        String ordenId,
        String reservaId,
        String eventoId,
        String compradorId,
        double total,
        String metodoPago
    ) {}

    public AvroSchemaRegistryCodec(PagosProperties props) {
        this.registryUrl = props.getSchemaRegistryUrl().replaceAll("/+$", "");
        this.http = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3)).build();
        loadLocalSchema("OrdenCreada");
        loadLocalSchema("PagoAprobado");
        loadLocalSchema("PagoRechazado");
    }

    private void loadLocalSchema(String name) {
        try (InputStream is = new ClassPathResource("avro/" + name + ".avsc").getInputStream()) {
            String raw = new String(is.readAllBytes(), StandardCharsets.UTF_8);
            localSchemas.put(name, new Schema.Parser().parse(raw));
        } catch (IOException e) {
            throw new IllegalStateException("No se pudo cargar esquema Avro local: " + name, e);
        }
    }

    public SchemaEntry getLatestSchema(String subject) throws IOException, InterruptedException {
        SchemaEntry cached = subjectCache.get(subject);
        if (cached != null) {
            return cached;
        }
        HttpRequest req = HttpRequest.newBuilder()
            .uri(URI.create(registryUrl + "/subjects/" + subject + "/versions/latest"))
            .timeout(Duration.ofSeconds(5))
            .GET()
            .build();
        HttpResponse<String> resp = http.send(req, HttpResponse.BodyHandlers.ofString());
        if (resp.statusCode() >= 400) {
            throw new IOException("Schema Registry error HTTP " + resp.statusCode() + ": " + resp.body());
        }
        JsonNode root = mapper.readTree(resp.body());
        int id = root.get("id").asInt();
        Schema schema = new Schema.Parser().parse(root.get("schema").asText());
        SchemaEntry entry = new SchemaEntry(id, schema);
        subjectCache.put(subject, entry);
        idCache.put(id, schema);
        return entry;
    }

    public Schema getSchemaById(int id) throws IOException, InterruptedException {
        Schema cached = idCache.get(id);
        if (cached != null) {
            return cached;
        }
        HttpRequest req = HttpRequest.newBuilder()
            .uri(URI.create(registryUrl + "/schemas/ids/" + id))
            .timeout(Duration.ofSeconds(5))
            .GET()
            .build();
        HttpResponse<String> resp = http.send(req, HttpResponse.BodyHandlers.ofString());
        if (resp.statusCode() >= 400) {
            throw new IOException("Schema Registry error HTTP " + resp.statusCode());
        }
        JsonNode root = mapper.readTree(resp.body());
        Schema schema = new Schema.Parser().parse(root.get("schema").asText());
        idCache.put(id, schema);
        return schema;
    }

    public byte[] encodeFromOutboxJson(String eventType, String rawJson) throws IOException, InterruptedException {
        SchemaEntry entry = getLatestSchema(eventType + "-value");
        return encodeWithSchema(entry.id(), entry.schema(), eventType, rawJson);
    }

    public byte[] encodeWithSchema(int schemaId, Schema schema, String eventType, String rawJson) throws IOException {
        JsonNode node = mapper.readTree(rawJson);
        GenericRecord record = new GenericData.Record(schema);

        if ("PagoAprobado".equals(eventType)) {
            record.put("pagoId", node.path("pagoId").asText());
            record.put("ordenId", node.path("ordenId").asText());
            record.put("monto", doubleToDecimalBytes(node.path("monto").asDouble()));
            record.put("referencia", node.path("referencia").asText());
            record.put("aprobadoEn", node.path("aprobadoEn").asLong());
        } else if ("PagoRechazado".equals(eventType)) {
            record.put("pagoId", node.path("pagoId").asText());
            record.put("ordenId", node.path("ordenId").asText());
            Schema enumSchema = schema.getField("motivo").schema();
            record.put("motivo", new GenericData.EnumSymbol(enumSchema, node.path("motivo").asText()));
            record.put("rechazadoEn", node.path("rechazadoEn").asLong());
        } else {
            throw new IllegalArgumentException("Evento no soportado en pagos-svc: " + eventType);
        }

        ByteArrayOutputStream out = new ByteArrayOutputStream();
        out.write(0x00);
        out.write(ByteBuffer.allocate(4).putInt(schemaId).array());
        var writer = new GenericDatumWriter<GenericRecord>(schema);
        var encoder = EncoderFactory.get().binaryEncoder(out, null);
        writer.write(record, encoder);
        encoder.flush();
        return out.toByteArray();
    }

    public OrdenCreadaData decodeOrdenCreada(byte[] wireBytes) throws IOException, InterruptedException {
        if (wireBytes == null || wireBytes.length < 6 || wireBytes[0] != 0x00) {
            throw new IOException("Payload Avro inválido (magic byte o longitud)");
        }
        int schemaId = ByteBuffer.wrap(wireBytes, 1, 4).getInt();
        Schema writerSchema = getSchemaById(schemaId);
        return decodeOrdenCreadaWithSchema(writerSchema, wireBytes);
    }

    public OrdenCreadaData decodeOrdenCreadaWithSchema(Schema writerSchema, byte[] wireBytes) throws IOException {
        Schema readerSchema = localSchemas.get("OrdenCreada");
        var reader = new GenericDatumReader<GenericRecord>(writerSchema, readerSchema);
        var decoder = DecoderFactory.get().binaryDecoder(wireBytes, 5, wireBytes.length - 5, null);
        GenericRecord rec = reader.read(null, decoder);

        double total = decimalBytesToDouble((ByteBuffer) rec.get("total"), 2);
        Object metodoObj = rec.get("metodoPago");
        String metodoPago = metodoObj == null ? "TARJETA_CREDITO" : metodoObj.toString();

        return new OrdenCreadaData(
            rec.get("ordenId").toString(),
            rec.get("reservaId").toString(),
            rec.get("eventoId").toString(),
            rec.get("compradorId").toString(),
            total,
            metodoPago
        );
    }

    public Schema getLocalSchema(String name) {
        return localSchemas.get(name);
    }

    private static ByteBuffer doubleToDecimalBytes(double val) {
        BigDecimal bd = BigDecimal.valueOf(val).setScale(2, RoundingMode.HALF_UP);
        return ByteBuffer.wrap(bd.unscaledValue().toByteArray());
    }

    private static double decimalBytesToDouble(ByteBuffer buf, int scale) {
        byte[] bytes = new byte[buf.remaining()];
        buf.duplicate().get(bytes);
        BigInteger unscaled = new BigInteger(bytes);
        return new BigDecimal(unscaled, scale).doubleValue();
    }
}
