use std::env;

#[derive(Clone, Debug)]
pub struct AppConfig {
    pub grpc_port: u16,
    pub metrics_port: u16,
    pub database_url: String,
    pub kafka_brokers: Vec<String>,
    pub schema_registry_url: String,
    pub outbox_interval_ms: u64,
    pub expiration_interval_sec: u64,
    pub max_concurrent_requests: usize,
    pub db_query_timeout_ms: u64,
}

impl AppConfig {
    pub fn from_env() -> Self {
        let grpc_port = env_parse("GRPC_PORT", 50052);
        let metrics_port = env_parse("METRICS_PORT", 9091);
        let database_url = build_database_url();
        let kafka_brokers = env_string("KAFKA_BROKERS", "localhost:29092")
            .split(',')
            .map(|s| s.trim().to_string())
            .filter(|s| !s.is_empty())
            .collect();
        let schema_registry_url = env_string("SCHEMA_REGISTRY_URL", "http://localhost:8081");
        let outbox_interval_ms = env_parse("OUTBOX_INTERVAL_MS", 500);
        let expiration_interval_sec = env_parse("EXPIRATION_INTERVAL_SEC", 15);
        let max_concurrent_requests = env_parse("MAX_CONCURRENT_REQUESTS", 300);
        let db_query_timeout_ms = env_parse("DB_QUERY_TIMEOUT_MS", 2000);

        Self {
            grpc_port,
            metrics_port,
            database_url,
            kafka_brokers,
            schema_registry_url,
            outbox_interval_ms,
            expiration_interval_sec,
            max_concurrent_requests,
            db_query_timeout_ms,
        }
    }
}

fn build_database_url() -> String {
    if let Ok(url) = env::var("DATABASE_URL") {
        let trimmed = url.trim();
        if !trimmed.is_empty() {
            return trimmed.to_string();
        }
    }
    let host = env_string("POSTGRES_HOST", "localhost");
    let port = env_string("POSTGRES_PORT", "5432");
    let db = env_string("POSTGRES_INVENTARIO_DB", "inventario_db");
    let user = env_string("POSTGRES_USER", "ticketera_admin");
    let pass = env_string("POSTGRES_PASSWORD", "cambia_esta_clave");
    format!("postgres://{user}:{pass}@{host}:{port}/{db}")
}

fn env_string(key: &str, default: &str) -> String {
    env::var(key)
        .ok()
        .map(|v| v.trim().to_string())
        .filter(|v| !v.is_empty())
        .unwrap_or_else(|| default.to_string())
}

fn env_parse<T: std::str::FromStr>(key: &str, default: T) -> T {
    env::var(key)
        .ok()
        .and_then(|v| v.trim().parse::<T>().ok())
        .unwrap_or(default)
}
