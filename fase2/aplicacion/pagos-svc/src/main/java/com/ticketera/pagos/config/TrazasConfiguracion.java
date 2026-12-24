package com.ticketera.pagos.config;

import io.grpc.Metadata;
import io.opentelemetry.api.GlobalOpenTelemetry;
import io.opentelemetry.api.OpenTelemetry;
import io.opentelemetry.api.common.AttributeKey;
import io.opentelemetry.api.common.Attributes;
import io.opentelemetry.api.trace.Span;
import io.opentelemetry.api.trace.Tracer;
import io.opentelemetry.api.trace.propagation.W3CTraceContextPropagator;
import io.opentelemetry.context.Context;
import io.opentelemetry.context.propagation.ContextPropagators;
import io.opentelemetry.context.propagation.TextMapGetter;
import io.opentelemetry.context.propagation.TextMapSetter;
import io.opentelemetry.exporter.otlp.http.trace.OtlpHttpSpanExporter;
import io.opentelemetry.sdk.OpenTelemetrySdk;
import io.opentelemetry.sdk.resources.Resource;
import io.opentelemetry.sdk.trace.SdkTracerProvider;
import io.opentelemetry.sdk.trace.export.BatchSpanProcessor;
import jakarta.annotation.PostConstruct;
import jakarta.annotation.PreDestroy;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.common.header.Header;
import org.apache.kafka.common.header.Headers;
import org.apache.kafka.common.header.internals.RecordHeader;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

@Component
public class TrazasConfiguracion {

    private SdkTracerProvider proveedorTrazas;
    private OpenTelemetry telemetria = OpenTelemetry.noop();

    @PostConstruct
    public void iniciar() {
        String endpoint = System.getenv("OTEL_EXPORTER_OTLP_HTTP_ENDPOINT");
        if (endpoint == null || endpoint.isBlank()) {
            String endpointGrpc = System.getenv("OTEL_EXPORTER_OTLP_ENDPOINT");
            if (endpointGrpc != null && !endpointGrpc.isBlank()) {
                endpoint = endpointGrpc.replace(":4317", ":4318");
            }
        }

        if (endpoint == null || endpoint.isBlank()) {
            telemetria = OpenTelemetrySdk.builder()
                .setPropagators(ContextPropagators.create(W3CTraceContextPropagator.getInstance()))
                .build();
            GlobalOpenTelemetry.resetForTest();
            GlobalOpenTelemetry.set(telemetria);
            return;
        }

        String urlTrazas = endpoint.replaceAll("/+$", "") + "/v1/traces";
        OtlpHttpSpanExporter exportador = OtlpHttpSpanExporter.builder()
            .setEndpoint(urlTrazas)
            .build();

        Resource recurso = Resource.getDefault().merge(
            Resource.create(Attributes.of(AttributeKey.stringKey("service.name"), "pagos-svc"))
        );

        proveedorTrazas = SdkTracerProvider.builder()
            .addSpanProcessor(BatchSpanProcessor.builder(exportador).build())
            .setResource(recurso)
            .build();

        telemetria = OpenTelemetrySdk.builder()
            .setTracerProvider(proveedorTrazas)
            .setPropagators(ContextPropagators.create(W3CTraceContextPropagator.getInstance()))
            .build();

        GlobalOpenTelemetry.resetForTest();
        GlobalOpenTelemetry.set(telemetria);
    }

    @PreDestroy
    public void cerrar() {
        if (proveedorTrazas != null) {
            proveedorTrazas.close();
        }
    }

    public Tracer obtenerTrazador() {
        return telemetria.getTracer("pagos-svc");
    }

    public Context extraerDeMetadataGrpc(Metadata cabeceras) {
        return telemetria.getPropagators().getTextMapPropagator().extract(
            Context.current(),
            cabeceras,
            new TextMapGetter<Metadata>() {
                @Override
                public Iterable<String> keys(Metadata portador) {
                    List<String> claves = new ArrayList<>();
                    for (String clave : portador.keys()) {
                        if (!clave.endsWith(Metadata.BINARY_HEADER_SUFFIX)) {
                            claves.add(clave);
                        }
                    }
                    return claves;
                }

                @Override
                public String get(Metadata portador, String clave) {
                    if (portador == null || clave == null) {
                        return null;
                    }
                    Metadata.Key<String> llave = Metadata.Key.of(clave, Metadata.ASCII_STRING_MARSHALLER);
                    return portador.get(llave);
                }
            }
        );
    }

    public Context extraerDeCabecerasKafka(ConsumerRecord<?, ?> registro) {
        return telemetria.getPropagators().getTextMapPropagator().extract(
            Context.current(),
            registro.headers(),
            new TextMapGetter<Headers>() {
                @Override
                public Iterable<String> keys(Headers portador) {
                    List<String> claves = new ArrayList<>();
                    for (Header cab : portador) {
                        claves.add(cab.key());
                    }
                    return claves;
                }

                @Override
                public String get(Headers portador, String clave) {
                    if (portador == null || clave == null) {
                        return null;
                    }
                    Header cab = portador.lastHeader(clave);
                    if (cab == null || cab.value() == null) {
                        return null;
                    }
                    return new String(cab.value(), StandardCharsets.UTF_8);
                }
            }
        );
    }

    public void inyectarEnCabecerasKafka(Context contexto, Headers cabeceras) {
        telemetria.getPropagators().getTextMapPropagator().inject(
            contexto,
            cabeceras,
            (TextMapSetter<Headers>) (portador, clave, valor) -> {
                if (portador != null && clave != null && valor != null) {
                    portador.remove(clave);
                    portador.add(new RecordHeader(clave, valor.getBytes(StandardCharsets.UTF_8)));
                }
            }
        );
    }

    public static String obtenerTraceId(Span span) {
        if (span == null || !span.getSpanContext().isValid()) {
            return "";
        }
        return span.getSpanContext().getTraceId();
    }
}
