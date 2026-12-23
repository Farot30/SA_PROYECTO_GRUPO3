use crate::bosque_corte_aleatorio::PuntoMetrica;
use reqwest::Client;
use serde::Deserialize;
use std::time::Duration;

#[derive(Clone)]
pub struct ClientePrometheus {
    http: Client,
    url_base: String,
}

#[derive(Deserialize)]
struct RespuestaPrometheus {
    status: String,
    data: DatosPrometheus,
}

#[derive(Deserialize)]
struct DatosPrometheus {
    result: Vec<SeriePrometheus>,
}

#[derive(Deserialize)]
struct SeriePrometheus {
    value: (f64, String),
}

impl ClientePrometheus {
    pub fn nuevo(url_base: String) -> Self {
        let http = Client::builder()
            .timeout(Duration::from_secs(4))
            .build()
            .unwrap_or_else(|_| Client::new());
        Self {
            http,
            url_base: url_base.trim_end_matches('/').to_string(),
        }
    }

    pub async fn consultar_punto(
        &self,
        promql_latencia: &str,
        promql_errores: &str,
        promql_trafico: &str,
    ) -> Result<PuntoMetrica, String> {
        let latencia_ms = self.consultar_escalar(promql_latencia).await?;
        let tasa_errores = self.consultar_escalar(promql_errores).await?;
        let trafico_rps = self.consultar_escalar(promql_trafico).await?;

        Ok(PuntoMetrica {
            latencia_ms,
            tasa_errores,
            trafico_rps,
        })
    }

    async fn consultar_escalar(&self, consulta: &str) -> Result<f64, String> {
        let url = format!("{}/api/v1/query", self.url_base);
        let respuesta = self
            .http
            .get(&url)
            .query(&[("query", consulta)])
            .send()
            .await
            .map_err(|e| format!("error HTTP consultando Prometheus: {e}"))?;

        if !respuesta.status().is_success() {
            return Err(format!("Prometheus respondio estado {}", respuesta.status()));
        }

        let cuerpo: RespuestaPrometheus = respuesta
            .json()
            .await
            .map_err(|e| format!("error leyendo JSON de Prometheus: {e}"))?;

        if cuerpo.status != "success" {
            return Err(format!("estado inesperado de Prometheus: {}", cuerpo.status));
        }

        let valor_str = cuerpo
            .data
            .result
            .first()
            .map(|s| s.value.1.as_str())
            .unwrap_or("0");

        let valor = valor_str.parse::<f64>().unwrap_or(0.0);
        if valor.is_nan() || valor.is_infinite() {
            return Ok(0.0);
        }
        Ok(valor.max(0.0))
    }
}
