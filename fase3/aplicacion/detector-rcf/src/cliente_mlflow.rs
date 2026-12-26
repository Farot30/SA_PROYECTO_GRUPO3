use crate::bosque_corte_aleatorio::ResultadoCalibracion;
use crate::configuracion::ConfiguracionDetector;
use chrono::Utc;
use reqwest::Client;
use serde::Deserialize;
use serde_json::json;
use std::time::Duration;

pub struct ClienteMlflow {
    http: Client,
    url_base: String,
}

#[derive(Deserialize)]
struct RespuestaExperimento {
    experiment: Option<ExperimentoMlflow>,
}

#[derive(Deserialize)]
struct ErrorMlflow {
    error_code: Option<String>,
}

#[derive(Deserialize)]
struct ExperimentoMlflow {
    experiment_id: String,
}

#[derive(Deserialize)]
struct RespuestaCrearExperimento {
    experiment_id: String,
}

#[derive(Deserialize)]
struct RespuestaCrearRun {
    run: RunMlflow,
}

#[derive(Deserialize)]
struct RunMlflow {
    info: InfoRunMlflow,
}

#[derive(Deserialize)]
struct InfoRunMlflow {
    run_id: String,
}

impl ClienteMlflow {
    pub fn nuevo(url_base: String) -> Self {
        let http = Client::builder()
            .timeout(Duration::from_secs(6))
            .build()
            .unwrap_or_else(|_| Client::new());
        Self {
            http,
            url_base: url_base.trim_end_matches('/').to_string(),
        }
    }

    pub async fn registrar_calibracion(
        &self,
        cfg: &ConfiguracionDetector,
        calibracion: &ResultadoCalibracion,
    ) -> Result<String, String> {
        let id_experimento = self
            .asegurar_experimento(&cfg.nombre_experimento_mlflow)
            .await?;

        let id_run = self.crear_run(&id_experimento, &cfg.version_modelo).await?;

        let parametros = [
            ("cantidad_arboles", cfg.cantidad_arboles.to_string()),
            ("tamano_muestra", cfg.tamano_muestra.to_string()),
            ("umbral_anomalia", cfg.umbral_anomalia.to_string()),
            ("intervalo_segundos", cfg.intervalo_segundos.to_string()),
            ("version_modelo", cfg.version_modelo.clone()),
            ("algoritmo", "RandomCutForest".to_string()),
        ];

        for (clave, valor) in parametros {
            self.registrar_parametro(&id_run, clave, &valor).await?;
        }

        let metricas = [
            ("puntaje_base_promedio", calibracion.puntaje_base_promedio),
            ("puntaje_base_p95", calibracion.puntaje_base_p95),
            (
                "puntaje_anomalia_promedio",
                calibracion.puntaje_anomalia_promedio,
            ),
            ("tasa_deteccion", calibracion.tasa_deteccion),
            ("tasa_falsos_positivos", calibracion.tasa_falsos_positivos),
        ];

        for (clave, valor) in metricas {
            self.registrar_metrica(&id_run, clave, valor).await?;
        }

        self.finalizar_run(&id_run).await?;
        Ok(id_run)
    }

    async fn asegurar_experimento(&self, nombre: &str) -> Result<String, String> {
        let url_buscar = format!("{}/api/2.0/mlflow/experiments/get-by-name", self.url_base);
        let resp = self
            .http
            .get(&url_buscar)
            .query(&[("experiment_name", nombre)])
            .send()
            .await
            .map_err(|e| format!("error buscando experimento en MLflow: {e}"))?;

        if resp.status().is_success() {
            let datos: RespuestaExperimento = resp
                .json()
                .await
                .map_err(|e| format!("error decodificando experimento MLflow: {e}"))?;
            return datos
                .experiment
                .map(|exp| exp.experiment_id)
                .ok_or_else(|| "MLflow respondio sin experimento".to_string());
        }

        if resp.status() != reqwest::StatusCode::NOT_FOUND {
            return Err(format!(
                "MLflow rechazo la busqueda del experimento: {}",
                resp.status()
            ));
        }

        let error: ErrorMlflow = resp
            .json()
            .await
            .map_err(|e| format!("error leyendo error de MLflow: {e}"))?;
        if !es_experimento_inexistente(error.error_code.as_deref()) {
            return Err(
                "MLflow devolvio 404 sin RESOURCE_DOES_NOT_EXIST al buscar el experimento"
                    .to_string(),
            );
        }

        let url_crear = format!("{}/api/2.0/mlflow/experiments/create", self.url_base);
        let resp_crear = self
            .http
            .post(&url_crear)
            .json(&json!({ "name": nombre }))
            .send()
            .await
            .map_err(|e| format!("error creando experimento en MLflow: {e}"))?;

        if !resp_crear.status().is_success() {
            return Err(format!(
                "MLflow rechazo creacion de experimento: {}",
                resp_crear.status()
            ));
        }

        let creado: RespuestaCrearExperimento = resp_crear
            .json()
            .await
            .map_err(|e| format!("error leyendo id de experimento MLflow: {e}"))?;
        Ok(creado.experiment_id)
    }

    async fn crear_run(&self, id_experimento: &str, version: &str) -> Result<String, String> {
        let url = format!("{}/api/2.0/mlflow/runs/create", self.url_base);
        let ahora_ms = Utc::now().timestamp_millis();
        let resp = self
            .http
            .post(&url)
            .json(&json!({
                "experiment_id": id_experimento,
                "run_name": format!("rcf-{}", version),
                "start_time": ahora_ms,
                "tags": [
                    { "key": "servicio", "value": "detector-rcf" },
                    { "key": "version_modelo", "value": version }
                ]
            }))
            .send()
            .await
            .map_err(|e| format!("error creando run en MLflow: {e}"))?;

        if !resp.status().is_success() {
            return Err(format!("MLflow rechazo creacion de run: {}", resp.status()));
        }

        let datos: RespuestaCrearRun = resp
            .json()
            .await
            .map_err(|e| format!("error decodificando run MLflow: {e}"))?;
        Ok(datos.run.info.run_id)
    }

    async fn registrar_parametro(
        &self,
        id_run: &str,
        clave: &str,
        valor: &str,
    ) -> Result<(), String> {
        let url = format!("{}/api/2.0/mlflow/runs/log-parameter", self.url_base);
        let resp = self
            .http
            .post(&url)
            .json(&json!({
                "run_id": id_run,
                "key": clave,
                "value": valor
            }))
            .send()
            .await
            .map_err(|e| format!("error registrando parametro en MLflow: {e}"))?;

        if !resp.status().is_success() {
            return Err(format!(
                "MLflow rechazo parametro {clave}: {}",
                resp.status()
            ));
        }
        Ok(())
    }

    async fn registrar_metrica(&self, id_run: &str, clave: &str, valor: f64) -> Result<(), String> {
        let url = format!("{}/api/2.0/mlflow/runs/log-metric", self.url_base);
        let ahora_ms = Utc::now().timestamp_millis();
        let resp = self
            .http
            .post(&url)
            .json(&json!({
                "run_id": id_run,
                "key": clave,
                "value": valor,
                "timestamp": ahora_ms,
                "step": 0
            }))
            .send()
            .await
            .map_err(|e| format!("error registrando metrica en MLflow: {e}"))?;

        if !resp.status().is_success() {
            return Err(format!("MLflow rechazo metrica {clave}: {}", resp.status()));
        }
        Ok(())
    }

    async fn finalizar_run(&self, id_run: &str) -> Result<(), String> {
        let url = format!("{}/api/2.0/mlflow/runs/update", self.url_base);
        let ahora_ms = Utc::now().timestamp_millis();
        let resp = self
            .http
            .post(&url)
            .json(&json!({
                "run_id": id_run,
                "status": "FINISHED",
                "end_time": ahora_ms
            }))
            .send()
            .await
            .map_err(|e| format!("error finalizando run en MLflow: {e}"))?;

        if !resp.status().is_success() {
            return Err(format!("MLflow rechazo cierre de run: {}", resp.status()));
        }
        Ok(())
    }
}

fn es_experimento_inexistente(error_code: Option<&str>) -> bool {
    error_code == Some("RESOURCE_DOES_NOT_EXIST")
}

#[cfg(test)]
mod pruebas {
    use super::es_experimento_inexistente;

    #[test]
    fn solo_reconoce_recurso_inexistente_de_mlflow() {
        assert!(es_experimento_inexistente(Some("RESOURCE_DOES_NOT_EXIST")));
        assert!(!es_experimento_inexistente(Some("PERMISSION_DENIED")));
        assert!(!es_experimento_inexistente(None));
    }
}
