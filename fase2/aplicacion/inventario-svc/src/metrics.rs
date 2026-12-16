use axum::{http::StatusCode, routing::get, Router};
use prometheus::{
    Encoder, Gauge, HistogramOpts, HistogramVec, IntCounter, IntCounterVec, Opts, Registry,
    TextEncoder,
};
use std::sync::Arc;
use tokio::net::TcpListener;

#[derive(Clone)]
pub struct AppMetrics {
    pub registry: Arc<Registry>,
    pub grpc_requests_total: IntCounterVec,
    pub grpc_request_duration_seconds: HistogramVec,
    pub asientos_vendidos_total: IntCounter,
    pub asientos_disponibles: Gauge,
    pub asientos_reservados: Gauge,
    pub reservas_conflicto_total: IntCounter,
    pub backpressure_rejected_total: IntCounterVec,
}

impl AppMetrics {
    pub fn new() -> Self {
        let registry = Registry::new();

        let grpc_requests_total = IntCounterVec::new(
            Opts::new(
                "ticketera_grpc_requests_total",
                "Total de peticiones gRPC atendidas por servicio, método y código.",
            ),
            &["service", "method", "code"],
        )
        .expect("metric grpc_requests_total");

        let grpc_request_duration_seconds = HistogramVec::new(
            HistogramOpts::new(
                "ticketera_grpc_request_duration_seconds",
                "Latencia de peticiones gRPC en segundos.",
            )
            .buckets(vec![0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0]),
            &["service", "method"],
        )
        .expect("metric grpc_request_duration_seconds");

        let asientos_vendidos_total = IntCounter::new(
            "ticketera_asientos_vendidos_total",
            "Total acumulado de asientos confirmados como VENDIDO.",
        )
        .expect("metric asientos_vendidos_total");

        let asientos_disponibles = Gauge::new(
            "ticketera_asientos_disponibles",
            "Cantidad actual de asientos en estado DISPONIBLE.",
        )
        .expect("metric asientos_disponibles");

        let asientos_reservados = Gauge::new(
            "ticketera_asientos_reservados",
            "Cantidad actual de asientos en estado RESERVADO.",
        )
        .expect("metric asientos_reservados");

        let reservas_conflicto_total = IntCounter::new(
            "ticketera_reservas_conflicto_total",
            "Conflictos de concurrencia (bloqueo optimista) al intentar reservar asiento.",
        )
        .expect("metric reservas_conflicto_total");

        let backpressure_rejected_total = IntCounterVec::new(
            Opts::new(
                "ticketera_backpressure_rejected_total",
                "Peticiones rechazadas por backpressure.",
            ),
            &["service"],
        )
        .expect("metric backpressure_rejected_total");

        registry.register(Box::new(grpc_requests_total.clone())).ok();
        registry
            .register(Box::new(grpc_request_duration_seconds.clone()))
            .ok();
        registry
            .register(Box::new(asientos_vendidos_total.clone()))
            .ok();
        registry.register(Box::new(asientos_disponibles.clone())).ok();
        registry.register(Box::new(asientos_reservados.clone())).ok();
        registry
            .register(Box::new(reservas_conflicto_total.clone()))
            .ok();
        registry
            .register(Box::new(backpressure_rejected_total.clone()))
            .ok();

        Self {
            registry: Arc::new(registry),
            grpc_requests_total,
            grpc_request_duration_seconds,
            asientos_vendidos_total,
            asientos_disponibles,
            asientos_reservados,
            reservas_conflicto_total,
            backpressure_rejected_total,
        }
    }

    pub fn render(&self) -> String {
        let encoder = TextEncoder::new();
        let metric_families = self.registry.gather();
        let mut buf = Vec::new();
        if encoder.encode(&metric_families, &mut buf).is_ok() {
            String::from_utf8_lossy(&buf).to_string()
        } else {
            String::new()
        }
    }
}

pub async fn serve_metrics(metrics: AppMetrics, port: u16) {
    let app = Router::new()
        .route(
            "/metrics",
            get(move || {
                let m = metrics.clone();
                async move { (StatusCode::OK, m.render()) }
            }),
        )
        .route("/healthz", get(|| async { (StatusCode::OK, "ok") }));

    let addr = format!("0.0.0.0:{port}");
    match TcpListener::bind(&addr).await {
        Ok(listener) => {
            if let Err(e) = axum::serve(listener, app).await {
                tracing::error!(error = %e, "metrics http server stopped");
            }
        }
        Err(e) => tracing::error!(error = %e, addr = %addr, "failed to bind metrics port"),
    }
}
