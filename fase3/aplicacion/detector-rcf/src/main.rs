mod bosque_corte_aleatorio;
mod cliente_mlflow;
mod cliente_prometheus;
mod configuracion;
mod metricas;

use axum::extract::State;
use axum::http::StatusCode;
use axum::response::IntoResponse;
use axum::routing::get;
use axum::{Json, Router};
use bosque_corte_aleatorio::{ejecutar_calibracion, BosqueCorteAleatorio};
use cliente_mlflow::ClienteMlflow;
use cliente_prometheus::ClientePrometheus;
use configuracion::ConfiguracionDetector;
use metricas::MetricasDetector;
use serde::Serialize;
use std::sync::Arc;
use std::time::Duration;
use tokio::sync::RwLock;
use tracing::{error, info, warn};

#[derive(Clone, Serialize)]
struct EstadoActual {
    version_modelo: String,
    umbral_anomalia: f64,
    ultimo_puntaje: f64,
    anomalia_activa: bool,
    mlflow_run_id: String,
}

struct EstadoCompartido {
    metricas: MetricasDetector,
    estado: RwLock<EstadoActual>,
}

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt().json().init();

    let cfg = ConfiguracionDetector::desde_entorno();
    let metricas = MetricasDetector::nuevo(cfg.umbral_anomalia);
    let calibracion = ejecutar_calibracion(
        cfg.cantidad_arboles,
        cfg.tamano_muestra,
        cfg.umbral_anomalia,
    );

    info!(
        arboles = cfg.cantidad_arboles,
        muestra = cfg.tamano_muestra,
        umbral = cfg.umbral_anomalia,
        puntaje_base_p95 = calibracion.puntaje_base_p95,
        puntaje_anomalia_promedio = calibracion.puntaje_anomalia_promedio,
        tasa_deteccion = calibracion.tasa_deteccion,
        "Calibracion inicial de Random Cut Forest completada"
    );

    let estado = Arc::new(EstadoCompartido {
        metricas,
        estado: RwLock::new(EstadoActual {
            version_modelo: cfg.version_modelo.clone(),
            umbral_anomalia: cfg.umbral_anomalia,
            ultimo_puntaje: 0.0,
            anomalia_activa: false,
            mlflow_run_id: "pendiente".to_string(),
        }),
    });

    let cfg_mlflow = cfg.clone();
    let estado_mlflow = estado.clone();
    let cal_mlflow = calibracion.clone();
    tokio::spawn(async move {
        let cliente = ClienteMlflow::nuevo(cfg_mlflow.url_mlflow.clone());
        for intento in 1..=30 {
            match cliente
                .registrar_calibracion(&cfg_mlflow, &cal_mlflow)
                .await
            {
                Ok(id_run) => {
                    info!(run_id = %id_run, intento, "Modelo y calibracion registrados en MLflow");
                    let mut guardia = estado_mlflow.estado.write().await;
                    guardia.mlflow_run_id = id_run;
                    return;
                }
                Err(err) => {
                    warn!(intento, error = %err, "No se pudo registrar calibracion en MLflow, reintentando");
                    tokio::time::sleep(Duration::from_secs(15)).await;
                }
            }
        }
        error!("Se agotaron los reintentos para registrar calibracion en MLflow");
    });

    let cfg_ciclo = cfg.clone();
    let estado_ciclo = estado.clone();
    tokio::spawn(async move {
        ejecutar_ciclo_deteccion(cfg_ciclo, estado_ciclo).await;
    });

    let rutas = Router::new()
        .route("/metrics", get(obtener_metricas))
        .route("/salud", get(obtener_salud))
        .route("/estado", get(obtener_estado))
        .with_state(estado);

    let direccion = format!("0.0.0.0:{}", cfg.puerto_http);
    info!(direccion = %direccion, "Iniciando servidor HTTP del detector RCF");
    let listener = tokio::net::TcpListener::bind(&direccion)
        .await
        .expect("No se pudo abrir el puerto del detector");
    axum::serve(listener, rutas)
        .await
        .expect("Error ejecutando servidor HTTP del detector");
}

async fn ejecutar_ciclo_deteccion(cfg: ConfiguracionDetector, compartido: Arc<EstadoCompartido>) {
    let cliente = ClientePrometheus::nuevo(cfg.url_prometheus.clone());
    let mut bosque = BosqueCorteAleatorio::nuevo(cfg.cantidad_arboles, cfg.tamano_muestra, 1024);
    bosque.sembrar_linea_base(2026);
    info!(
        muestras_linea_base = cfg.tamano_muestra,
        "Bosque RCF pre-sembrado con linea base operativa"
    );
    let intervalo = Duration::from_secs(cfg.intervalo_segundos);

    loop {
        match cliente
            .consultar_punto(
                &cfg.consulta_latencia_p95,
                &cfg.consulta_tasa_errores,
                &cfg.consulta_trafico_rps,
            )
            .await
        {
            Ok(punto) => {
                let puntaje = bosque.calcular_puntaje(&punto.a_vector_normalizado());
                let es_anomalia = puntaje >= cfg.umbral_anomalia;
                if !es_anomalia {
                    bosque.evaluar_e_ingresar(&punto);
                }

                compartido.metricas.evaluaciones_total.inc();
                compartido.metricas.puntaje_anomalia.set(puntaje);
                compartido.metricas.latencia_p95_ms.set(punto.latencia_ms);
                compartido.metricas.tasa_errores.set(punto.tasa_errores);
                compartido.metricas.trafico_rps.set(punto.trafico_rps);
                compartido
                    .metricas
                    .anomalia_detectada
                    .set(if es_anomalia { 1.0 } else { 0.0 });

                if es_anomalia {
                    compartido.metricas.anomalias_total.inc();
                    warn!(
                        puntaje,
                        umbral = cfg.umbral_anomalia,
                        latencia_ms = punto.latencia_ms,
                        tasa_errores = punto.tasa_errores,
                        trafico_rps = punto.trafico_rps,
                        "Anomalia detectada por Random Cut Forest"
                    );
                }

                let mut guardia = compartido.estado.write().await;
                guardia.ultimo_puntaje = puntaje;
                guardia.anomalia_activa = es_anomalia;
            }
            Err(err) => {
                compartido.metricas.errores_consulta_total.inc();
                compartido.metricas.anomalia_detectada.set(0.0);
                let mut guardia = compartido.estado.write().await;
                guardia.anomalia_activa = false;
                warn!(error = %err, "Error consultando metricas de Prometheus; se omite esta evaluacion");
            }
        }
        tokio::time::sleep(intervalo).await;
    }
}

async fn obtener_metricas(State(compartido): State<Arc<EstadoCompartido>>) -> impl IntoResponse {
    (
        StatusCode::OK,
        [("content-type", "text/plain; version=0.0.4")],
        compartido.metricas.renderizar_prometheus(),
    )
}

async fn obtener_salud() -> impl IntoResponse {
    (StatusCode::OK, "ok")
}

async fn obtener_estado(State(compartido): State<Arc<EstadoCompartido>>) -> impl IntoResponse {
    let guardia = compartido.estado.read().await;
    Json(guardia.clone())
}
