mod config;
mod domain;
mod grpc_server;
mod messaging;
mod metrics;
mod repository;
mod trazas;

use crate::config::AppConfig;
use crate::grpc_server::pb::inventario_internal_service_server::InventarioInternalServiceServer;
use crate::grpc_server::pb::ticketera_service_server::TicketeraServiceServer;
use crate::grpc_server::InventarioGrpcService;
use crate::messaging::{run_outbox_relay, SchemaRegistryCodec};
use crate::metrics::{serve_metrics, AppMetrics};
use crate::repository::PostgresInventarioRepo;
use crate::trazas::iniciar_proveedor_trazas;
use chrono::Utc;
use opentelemetry::trace::TracerProvider as _;
use sqlx::postgres::PgPoolOptions;
use std::time::Duration;
use tokio::sync::watch;
use tonic::transport::Server;
use tracing_subscriber::layer::SubscriberExt;
use tracing_subscriber::util::SubscriberInitExt;

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let filtro_entorno = tracing_subscriber::EnvFilter::try_from_default_env()
        .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info"));

    let proveedor_trazas = iniciar_proveedor_trazas("inventario-svc");
    if let Some(ref proveedor) = proveedor_trazas {
        let trazador = proveedor.tracer("inventario-svc");
        let capa_otel = tracing_opentelemetry::layer().with_tracer(trazador);
        tracing_subscriber::registry()
            .with(filtro_entorno)
            .with(tracing_subscriber::fmt::layer().json())
            .with(capa_otel)
            .init();
    } else {
        tracing_subscriber::registry()
            .with(filtro_entorno)
            .with(tracing_subscriber::fmt::layer().json())
            .init();
    }

    let cfg = AppConfig::from_env();
    let metrics = AppMetrics::new();

    let pool = PgPoolOptions::new()
        .max_connections(30)
        .acquire_timeout(Duration::from_secs(5))
        .connect(&cfg.database_url)
        .await?;

    let repo = PostgresInventarioRepo::new(pool.clone());
    let codec = SchemaRegistryCodec::new(cfg.schema_registry_url.clone());

    let (shutdown_tx, shutdown_rx) = watch::channel(false);

    // Servidor HTTP de métricas Prometheus (/metrics y /healthz)
    tokio::spawn(serve_metrics(metrics.clone(), cfg.metrics_port));

    // Worker Outbox Relay (inventario.outbox -> Kafka reserva-creada / reserva-expirada)
    tokio::spawn(run_outbox_relay(
        pool.clone(),
        cfg.kafka_brokers.clone(),
        codec,
        cfg.outbox_interval_ms,
        shutdown_rx.clone(),
    ));

    // Worker de expiración de reservas + actualización periódica de gauges de inventario
    let exp_repo = repo.clone();
    let exp_metrics = metrics.clone();
    let exp_interval = cfg.expiration_interval_sec;
    let mut exp_shutdown = shutdown_rx.clone();
    tokio::spawn(async move {
        let mut ticker = tokio::time::interval(Duration::from_secs(exp_interval.max(5)));
        loop {
            tokio::select! {
                _ = exp_shutdown.changed() => {
                    if *exp_shutdown.borrow() {
                        return;
                    }
                }
                _ = ticker.tick() => {
                    match exp_repo.expirar_reservas_vencidas(Utc::now()).await {
                        Ok(n) if n > 0 => tracing::info!(count = n, "reservas expiradas automáticamente"),
                        Err(e) => tracing::error!(error = %e, "error expirando reservas vencidas"),
                        _ => {}
                    }
                    if let Ok((disp, res)) = exp_repo.contar_estados_asientos().await {
                        exp_metrics.asientos_disponibles.set(disp as f64);
                        exp_metrics.asientos_reservados.set(res as f64);
                    }
                }
            }
        }
    });

    let (mut health_reporter, health_service) = tonic_health::server::health_reporter();
    health_reporter
        .set_serving::<TicketeraServiceServer<InventarioGrpcService>>()
        .await;
    health_reporter
        .set_serving::<InventarioInternalServiceServer<InventarioGrpcService>>()
        .await;

    let svc = InventarioGrpcService::new(
        repo,
        metrics,
        cfg.max_concurrent_requests,
        cfg.db_query_timeout_ms,
    );

    let addr = format!("0.0.0.0:{}", cfg.grpc_port).parse()?;
    tracing::info!(
        grpc_port = cfg.grpc_port,
        metrics_port = cfg.metrics_port,
        "inventario-svc (Rust) listening"
    );

    let shutdown_signal = async move {
        let _ = tokio::signal::ctrl_c().await;
        tracing::info!("shutting down inventario-svc");
        let _ = shutdown_tx.send(true);
    };

    Server::builder()
        .add_service(health_service)
        .add_service(TicketeraServiceServer::new(svc.clone()))
        .add_service(InventarioInternalServiceServer::new(svc))
        .serve_with_shutdown(addr, shutdown_signal)
        .await?;

    if let Some(proveedor) = proveedor_trazas {
        let _ = proveedor.shutdown();
    }

    Ok(())
}
