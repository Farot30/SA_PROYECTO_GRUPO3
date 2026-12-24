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
    #[serde(rename = "resultType")]
    result_type: String,
    result: Vec<SeriePrometheus>,
}

#[derive(Deserialize)]
struct SeriePrometheus {
    value: Option<(f64, String)>,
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
            return Err(format!(
                "Prometheus respondio estado {}",
                respuesta.status()
            ));
        }

        let cuerpo: RespuestaPrometheus = respuesta
            .json()
            .await
            .map_err(|e| format!("error leyendo JSON de Prometheus: {e}"))?;

        validar_respuesta(cuerpo, consulta)
    }
}

fn validar_respuesta(cuerpo: RespuestaPrometheus, consulta: &str) -> Result<f64, String> {
    if cuerpo.status != "success" {
        return Err(format!(
            "estado inesperado de Prometheus: {}",
            cuerpo.status
        ));
    }

    if cuerpo.data.result_type != "vector" {
        return Err(format!(
            "tipo de resultado inesperado de Prometheus: {}",
            cuerpo.data.result_type
        ));
    }

    if cuerpo.data.result.is_empty() {
        return Err(format!(
            "Prometheus no devolvio series para la consulta: {consulta}"
        ));
    }

    if cuerpo.data.result.len() != 1 {
        return Err(format!(
            "se esperaba una serie de Prometheus y se recibieron {} para la consulta: {consulta}",
            cuerpo.data.result.len()
        ));
    }

    let serie = &cuerpo.data.result[0];
    let (_, valor_str) = serie
        .value
        .as_ref()
        .ok_or_else(|| "Prometheus devolvio una serie sin valor instantaneo".to_string())?;

    let valor = valor_str
        .parse::<f64>()
        .map_err(|e| format!("valor no numerico en respuesta de Prometheus: {e}"))?;
    if !valor.is_finite() {
        return Err("Prometheus devolvio un valor no finito".to_string());
    }
    if valor < 0.0 {
        return Err(format!("Prometheus devolvio un valor negativo: {valor}"));
    }
    Ok(valor)
}

#[cfg(test)]
mod pruebas {
    use super::*;
    use serde_json::json;

    fn parsear_respuesta(valor: serde_json::Value) -> RespuestaPrometheus {
        serde_json::from_value(valor).expect("respuesta de Prometheus valida")
    }

    #[test]
    fn rechaza_vector_vacio_en_vez_de_usar_cero() {
        let cuerpo = parsear_respuesta(json!({
            "status": "success",
            "data": {"resultType": "vector", "result": []}
        }));

        let error = validar_respuesta(cuerpo, "metrica_ausente").unwrap_err();
        assert!(error.contains("no devolvio series"));
    }

    #[test]
    fn acepta_una_serie_escalar_finita() {
        let cuerpo = parsear_respuesta(json!({
            "status": "success",
            "data": {
                "resultType": "vector",
                "result": [{"metric": {}, "value": [1.0, "2.5"]}]
            }
        }));

        assert_eq!(validar_respuesta(cuerpo, "metrica").unwrap(), 2.5);
    }

    #[test]
    fn rechaza_resultado_que_no_es_vector() {
        let cuerpo = parsear_respuesta(json!({
            "status": "success",
            "data": {"resultType": "scalar", "result": []}
        }));

        let error = validar_respuesta(cuerpo, "metrica").unwrap_err();
        assert!(error.contains("tipo de resultado inesperado"));
    }

    #[test]
    fn rechaza_respuestas_con_multiples_series() {
        let cuerpo = parsear_respuesta(json!({
            "status": "success",
            "data": {
                "resultType": "vector",
                "result": [
                    {"metric": {"pod": "a"}, "value": [1.0, "1"]},
                    {"metric": {"pod": "b"}, "value": [1.0, "2"]}
                ]
            }
        }));

        assert!(validar_respuesta(cuerpo, "metrica").is_err());
    }
}
