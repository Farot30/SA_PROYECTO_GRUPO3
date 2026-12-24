use crate::trazas::{inyectar_traceparent_kafka, obtener_trace_id_span};
use apache_avro::{types::Record, types::Value, Decimal, Schema};
use chrono::Utc;
use reqwest::Client;
use rskafka::client::{
    partition::{PartitionClient, UnknownTopicHandling},
    ClientBuilder,
};
use rskafka::record::Record as KafkaRecord;
use serde::Deserialize;
use sqlx::{PgPool, Row};
use std::collections::{BTreeMap, HashMap};
use std::hash::{Hash, Hasher};
use std::sync::Arc;
use tokio::sync::RwLock;

#[derive(Clone)]
pub struct SchemaRegistryCodec {
    base_url: String,
    http: Client,
    cache: Arc<RwLock<HashMap<String, (i32, Schema)>>>,
}

#[derive(Deserialize)]
struct SchemaLatestResponse {
    id: i32,
    schema: String,
}

impl SchemaRegistryCodec {
    pub fn new(base_url: String) -> Self {
        Self {
            base_url: base_url.trim_end_matches('/').to_string(),
            http: Client::new(),
            cache: Arc::new(RwLock::new(HashMap::new())),
        }
    }

    pub async fn get_latest_schema(&self, subject: &str) -> Result<(i32, Schema), String> {
        {
            let guard = self.cache.read().await;
            if let Some(found) = guard.get(subject) {
                return Ok(found.clone());
            }
        }

        let url = format!("{}/subjects/{subject}/versions/latest", self.base_url);
        let resp: SchemaLatestResponse = self
            .http
            .get(&url)
            .send()
            .await
            .map_err(|e| format!("schema registry request failed: {e}"))?
            .error_for_status()
            .map_err(|e| format!("schema registry status error: {e}"))?
            .json()
            .await
            .map_err(|e| format!("schema registry decode error: {e}"))?;

        let schema = Schema::parse_str(&resp.schema)
            .map_err(|e| format!("invalid avro schema from registry: {e}"))?;

        let mut guard = self.cache.write().await;
        guard.insert(subject.to_string(), (resp.id, schema.clone()));
        Ok((resp.id, schema))
    }

    /// Serializa un payload JSON de outbox al Confluent Wire Format:
    /// [0x00][4 bytes big-endian schemaID][payload binario Avro].
    pub fn encode_wire_format(
        schema_id: i32,
        schema: &Schema,
        event_type: &str,
        payload: &serde_json::Value,
    ) -> Result<Vec<u8>, String> {
        let mut record = Record::new(schema).ok_or_else(|| "schema is not a Record".to_string())?;
        match event_type {
            "ReservaCreada" => {
                record.put("reservaId", payload["reservaId"].as_str().unwrap_or_default());
                record.put("ordenId", payload["ordenId"].as_str().unwrap_or_default());
                record.put("eventoId", payload["eventoId"].as_str().unwrap_or_default());
                record.put("asientoId", payload["asientoId"].as_str().unwrap_or_default());
                record.put("fila", payload["fila"].as_str().unwrap_or_default());
                record.put("numero", payload["numero"].as_i64().unwrap_or_default() as i32);
                record.put("zonaId", payload["zonaId"].as_str().unwrap_or_default());
                let precio = payload["precio"].as_f64().unwrap_or_default();
                record.put("precio", float_to_avro_decimal(precio));
                record.put("compradorId", payload["compradorId"].as_str().unwrap_or_default());
                record.put("expiraEn", Value::TimestampMillis(payload["expiraEn"].as_i64().unwrap_or_default()));
                record.put("creadoEn", Value::TimestampMillis(payload["creadoEn"].as_i64().unwrap_or_default()));
            }
            "ReservaExpirada" => {
                record.put("reservaId", payload["reservaId"].as_str().unwrap_or_default());
                record.put("asientoId", payload["asientoId"].as_str().unwrap_or_default());
                record.put("eventoId", payload["eventoId"].as_str().unwrap_or_default());
                record.put("expiradoEn", Value::TimestampMillis(payload["expiradoEn"].as_i64().unwrap_or_default()));
            }
            other => return Err(format!("event_type no soportado: {other}")),
        }

        let avro_bytes = apache_avro::to_avro_datum(schema, record)
            .map_err(|e| format!("error serializando Avro {event_type}: {e}"))?;

        let mut out = Vec::with_capacity(5 + avro_bytes.len());
        out.push(0x00);
        out.extend_from_slice(&(schema_id as u32).to_be_bytes());
        out.extend_from_slice(&avro_bytes);
        Ok(out)
    }
}

fn float_to_avro_decimal(v: f64) -> Value {
    let cents = (v * 100.0).round() as i64;
    let bytes = cents.to_be_bytes();
    // Recorte mínimo big-endian two's complement
    let mut start = 0;
    while start + 1 < bytes.len() {
        let sign_ext = if bytes[start] == 0x00 && (bytes[start + 1] & 0x80) == 0 {
            true
        } else {
            bytes[start] == 0xff && (bytes[start + 1] & 0x80) != 0
        };
        if sign_ext {
            start += 1;
        } else {
            break;
        }
    }
    Value::Decimal(Decimal::from(bytes[start..].to_vec()))
}

pub async fn run_outbox_relay(
    pool: PgPool,
    brokers: Vec<String>,
    codec: SchemaRegistryCodec,
    interval_ms: u64,
    mut shutdown: tokio::sync::watch::Receiver<bool>,
) {
    let mut ticker = tokio::time::interval(std::time::Duration::from_millis(interval_ms.max(100)));
    let mut kafka_client: Option<rskafka::client::Client> = None;
    let mut topic_partitions: HashMap<String, i32> = HashMap::new();
    let mut partition_clients: HashMap<(String, i32), Arc<PartitionClient>> = HashMap::new();

    loop {
        tokio::select! {
            _ = shutdown.changed() => {
                if *shutdown.borrow() {
                    return;
                }
            }
            _ = ticker.tick() => {
                if kafka_client.is_none() {
                    match ClientBuilder::new(brokers.clone()).build().await {
                        Ok(c) => kafka_client = Some(c),
                        Err(e) => {
                            tracing::warn!(error = %e, "esperando conexión a Kafka para outbox relay");
                            continue;
                        }
                    }
                }
                if let Some(ref client) = kafka_client {
                    if let Err(e) = flush_outbox_batch(&pool, client, &codec, &mut topic_partitions, &mut partition_clients).await {
                        tracing::error!(error = %e, "error en flush de inventario.outbox");
                        partition_clients.clear();
                    }
                }
            }
        }
    }
}

fn select_partition(key: &str, num_partitions: i32) -> i32 {
    if num_partitions <= 1 {
        return 0;
    }
    let mut hasher = std::collections::hash_map::DefaultHasher::new();
    key.hash(&mut hasher);
    (hasher.finish() % (num_partitions as u64)) as i32
}

async fn flush_outbox_batch(
    pool: &PgPool,
    client: &rskafka::client::Client,
    codec: &SchemaRegistryCodec,
    topic_partitions: &mut HashMap<String, i32>,
    partition_clients: &mut HashMap<(String, i32), Arc<PartitionClient>>,
) -> Result<(), String> {
    let rows = sqlx::query(
        r#"
        SELECT id, aggregate_id, event_type, topic, payload, correlation_id
        FROM inventario.outbox
        WHERE published = FALSE
        ORDER BY created_at ASC
        LIMIT 50
        "#,
    )
    .fetch_all(pool)
    .await
    .map_err(|e| e.to_string())?;

    for row in rows {
        let id: String = row.get("id");
        let aggregate_id: String = row.get("aggregate_id");
        let event_type: String = row.get("event_type");
        let topic: String = row.get("topic");
        let payload: serde_json::Value = row.get("payload");
        let correlation_id: String = row.get("correlation_id");

        let subject = format!("{event_type}-value");
        let (schema_id, schema) = codec.get_latest_schema(&subject).await?;
        let wire_bytes = SchemaRegistryCodec::encode_wire_format(schema_id, &schema, &event_type, &payload)?;

        let num_partitions = if let Some(&n) = topic_partitions.get(&topic) {
            n
        } else {
            let n = match client.list_topics().await {
                Ok(topics) => topics
                    .into_iter()
                    .find(|t| t.name == topic)
                    .map(|t| t.partitions.len().max(1) as i32)
                    .unwrap_or(1),
                Err(_) => 1,
            };
            topic_partitions.insert(topic.clone(), n);
            n
        };

        let partition = select_partition(&aggregate_id, num_partitions);
        let cache_key = (topic.clone(), partition);
        if !partition_clients.contains_key(&cache_key) {
            let pc = client
                .partition_client(&topic, partition, UnknownTopicHandling::Retry)
                .await
                .map_err(|e| e.to_string())?;
            partition_clients.insert(cache_key.clone(), Arc::new(pc));
        }
        let p_client = partition_clients.get(&cache_key).expect("cached partition client");

        let mut headers = BTreeMap::new();
        headers.insert("event_id".to_string(), id.as_bytes().to_vec());
        if !correlation_id.is_empty() {
            headers.insert("x-correlation-id".to_string(), correlation_id.as_bytes().to_vec());
        }
        let span_publicacion = tracing::info_span!(
            "kafka.publicar.inventario",
            topic = %topic,
            evento = %event_type,
            correlation_id = %correlation_id
        );
        inyectar_traceparent_kafka(&mut headers, &span_publicacion);
        let trace_id = obtener_trace_id_span(&span_publicacion);
        tracing::info!(
            topic = %topic,
            evento = %event_type,
            correlation_id = %correlation_id,
            trace_id = %trace_id,
            "evento publicado en kafka desde outbox"
        );

        let record = KafkaRecord {
            key: Some(aggregate_id.into_bytes()),
            value: Some(wire_bytes),
            headers,
            timestamp: Utc::now(),
        };

        p_client
            .produce(vec![record], rskafka::client::partition::Compression::NoCompression)
            .await
            .map_err(|e| e.to_string())?;

        sqlx::query("UPDATE inventario.outbox SET published = TRUE, published_at = NOW() WHERE id = $1")
            .bind(&id)
            .execute(pool)
            .await
            .map_err(|e| e.to_string())?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn encode_wire_format_reserva_creada_con_magic_byte_y_schema_id() {
        let raw_schema = include_str!("../../../contratos/avro/ReservaCreada.avsc");
        let schema = Schema::parse_str(raw_schema).expect("parse ReservaCreada.avsc");
        let payload = json!({
            "reservaId": "res-1",
            "ordenId": "",
            "eventoId": "evt-1",
            "asientoId": "a1",
            "fila": "A",
            "numero": 1,
            "zonaId": "zona-vip",
            "precio": 1200.50,
            "compradorId": "usr-1",
            "expiraEn": 1766260800000_i64,
            "creadoEn": 1766260200000_i64,
        });

        let wire = SchemaRegistryCodec::encode_wire_format(42, &schema, "ReservaCreada", &payload)
            .expect("encode wire format");
        assert_eq!(wire[0], 0x00);
        assert_eq!(u32::from_be_bytes([wire[1], wire[2], wire[3], wire[4]]), 42);
        assert!(wire.len() > 10);
    }
}
