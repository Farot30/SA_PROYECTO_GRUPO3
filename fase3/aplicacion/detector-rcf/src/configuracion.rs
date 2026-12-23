use std::env;

#[derive(Clone, Debug)]
pub struct ConfiguracionDetector {
    pub puerto_http: u16,
    pub url_prometheus: String,
    pub url_mlflow: String,
    pub nombre_experimento_mlflow: String,
    pub intervalo_segundos: u64,
    pub cantidad_arboles: usize,
    pub tamano_muestra: usize,
    pub umbral_anomalia: f64,
    pub version_modelo: String,
    pub consulta_latencia_p95: String,
    pub consulta_tasa_errores: String,
    pub consulta_trafico_rps: String,
}

impl ConfiguracionDetector {
    pub fn desde_entorno() -> Self {
        Self {
            puerto_http: leer_u16("DETECTOR_PORT", 9095),
            url_prometheus: leer_cadena(
                "PROMETHEUS_URL",
                "http://prometheus-server.observabilidad.svc.cluster.local:9090",
            ),
            url_mlflow: leer_cadena(
                "MLFLOW_TRACKING_URI",
                "http://mlflow.aplicacion.svc.cluster.local:5000",
            ),
            nombre_experimento_mlflow: leer_cadena(
                "MLFLOW_EXPERIMENT_NAME",
                "ticketera-detector-rcf",
            ),
            intervalo_segundos: leer_u64("RCF_INTERVALO_SEGUNDOS", 5),
            cantidad_arboles: leer_usize("RCF_CANTIDAD_ARBOLES", 40),
            tamano_muestra: leer_usize("RCF_TAMANO_MUESTRA", 256),
            umbral_anomalia: leer_f64("RCF_UMBRAL_ANOMALIA", 8.0),
            version_modelo: leer_cadena("RCF_VERSION_MODELO", "v1.0.0"),
            consulta_latencia_p95: leer_cadena(
                "PROMQL_LATENCIA_P95",
                "histogram_quantile(0.95, sum(rate(ticketera_grpc_request_duration_seconds_bucket[1m])) by (le)) * 1000",
            ),
            consulta_tasa_errores: leer_cadena(
                "PROMQL_TASA_ERRORES",
                "sum(rate(ticketera_grpc_requests_total{code!=\"Ok\"}[1m])) / clamp_min(sum(rate(ticketera_grpc_requests_total[1m])), 0.001)",
            ),
            consulta_trafico_rps: leer_cadena(
                "PROMQL_TRAFICO_RPS",
                "sum(rate(ticketera_grpc_requests_total[1m]))",
            ),
        }
    }
}

fn leer_cadena(clave: &str, defecto: &str) -> String {
    env::var(clave)
        .ok()
        .map(|v| v.trim().to_string())
        .filter(|v| !v.is_empty())
        .unwrap_or_else(|| defecto.to_string())
}

fn leer_u16(clave: &str, defecto: u16) -> u16 {
    env::var(clave)
        .ok()
        .and_then(|v| v.trim().parse::<u16>().ok())
        .unwrap_or(defecto)
}

fn leer_u64(clave: &str, defecto: u64) -> u64 {
    env::var(clave)
        .ok()
        .and_then(|v| v.trim().parse::<u64>().ok())
        .filter(|&v| v > 0)
        .unwrap_or(defecto)
}

fn leer_usize(clave: &str, defecto: usize) -> usize {
    env::var(clave)
        .ok()
        .and_then(|v| v.trim().parse::<usize>().ok())
        .filter(|&v| v > 0)
        .unwrap_or(defecto)
}

fn leer_f64(clave: &str, defecto: f64) -> f64 {
    env::var(clave)
        .ok()
        .and_then(|v| v.trim().parse::<f64>().ok())
        .filter(|&v| v > 0.0)
        .unwrap_or(defecto)
}
