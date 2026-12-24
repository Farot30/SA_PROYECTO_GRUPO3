use opentelemetry::global;
use opentelemetry::propagation::{Extractor, Injector};
use opentelemetry::trace::TraceContextExt;
use opentelemetry::Context;
use opentelemetry_otlp::WithExportConfig;
use opentelemetry_sdk::propagation::TraceContextPropagator;
use opentelemetry_sdk::trace::TracerProvider;
use opentelemetry_sdk::Resource;
use opentelemetry::KeyValue;
use std::collections::BTreeMap;
use tonic::metadata::MetadataMap;
use tracing::Span;
use tracing_opentelemetry::OpenTelemetrySpanExt;

struct ExtractorMetadataGrpc<'a>(&'a MetadataMap);

impl<'a> Extractor for ExtractorMetadataGrpc<'a> {
    fn get(&self, clave: &str) -> Option<&str> {
        self.0.get(clave).and_then(|v| v.to_str().ok())
    }

    fn keys(&self) -> Vec<&str> {
        self.0
            .keys()
            .filter_map(|k| match k {
                tonic::metadata::KeyRef::Ascii(nombre) => Some(nombre.as_str()),
                tonic::metadata::KeyRef::Binary(_) => None,
            })
            .collect()
    }
}

struct InyectorCabecerasKafka<'a>(&'a mut BTreeMap<String, Vec<u8>>);

impl<'a> Injector for InyectorCabecerasKafka<'a> {
    fn set(&mut self, clave: &str, valor: String) {
        self.0.insert(clave.to_string(), valor.into_bytes());
    }
}

// Configura OpenTelemetry OTLP HTTP o modo sin efecto si no hay endpoint configurado.
pub fn iniciar_proveedor_trazas(nombre_servicio: &str) -> Option<TracerProvider> {
    global::set_text_map_propagator(TraceContextPropagator::new());

    let endpoint_crudo = std::env::var("OTEL_EXPORTER_OTLP_HTTP_ENDPOINT")
        .or_else(|_| std::env::var("OTEL_EXPORTER_OTLP_ENDPOINT"))
        .unwrap_or_default();
    let endpoint = endpoint_crudo.trim();
    if endpoint.is_empty() {
        return None;
    }

    let endpoint_http = if endpoint.ends_with(":4317") {
        endpoint.replace(":4317", ":4318")
    } else {
        endpoint.to_string()
    };
    let endpoint_trazas = format!("{}/v1/traces", endpoint_http.trim_end_matches('/'));

    let exportador = match opentelemetry_otlp::SpanExporter::builder()
        .with_http()
        .with_endpoint(endpoint_trazas)
        .build()
    {
        Ok(exp) => exp,
        Err(err) => {
            tracing::warn!(error = %err, "no se pudo iniciar exportador OTLP de inventario");
            return None;
        }
    };

    let recurso = Resource::new(vec![KeyValue::new(
        "service.name",
        nombre_servicio.to_string(),
    )]);

    let proveedor = TracerProvider::builder()
        .with_batch_exporter(exportador, opentelemetry_sdk::runtime::Tokio)
        .with_resource(recurso)
        .build();

    global::set_tracer_provider(proveedor.clone());
    Some(proveedor)
}

pub fn extraer_contexto_grpc(metadata: &MetadataMap) -> Context {
    global::get_text_map_propagator(|propagador| propagador.extract(&ExtractorMetadataGrpc(metadata)))
}

pub fn adjuntar_contexto_a_span(span: &Span, contexto: Context) {
    span.set_parent(contexto);
}

pub fn obtener_trace_id_span(span: &Span) -> String {
    let ctx = span.context();
    let span_ref = ctx.span();
    let span_ctx = span_ref.span_context();
    if span_ctx.is_valid() {
        span_ctx.trace_id().to_string()
    } else {
        String::new()
    }
}

pub fn inyectar_traceparent_kafka(cabeceras: &mut BTreeMap<String, Vec<u8>>, span: &Span) {
    let contexto = span.context();
    global::get_text_map_propagator(|propagador| {
        propagador.inject_context(&contexto, &mut InyectorCabecerasKafka(cabeceras));
    });
}
