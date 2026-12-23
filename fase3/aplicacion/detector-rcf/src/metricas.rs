use prometheus::{Encoder, Gauge, IntCounter, Registry, TextEncoder};

#[derive(Clone)]
pub struct MetricasDetector {
    pub registro: Registry,
    pub puntaje_anomalia: Gauge,
    pub umbral_anomalia: Gauge,
    pub anomalia_detectada: Gauge,
    pub latencia_p95_ms: Gauge,
    pub tasa_errores: Gauge,
    pub trafico_rps: Gauge,
    pub evaluaciones_total: IntCounter,
    pub anomalias_total: IntCounter,
    pub errores_consulta_total: IntCounter,
}

impl MetricasDetector {
    pub fn nuevo(umbral: f64) -> Self {
        let registro = Registry::new();

        let puntaje_anomalia = Gauge::new(
            "ticketera_rcf_puntaje_anomalia",
            "Puntaje actual de anomalia calculado por Random Cut Forest",
        )
        .expect("metrica puntaje_anomalia");
        let umbral_anomalia = Gauge::new(
            "ticketera_rcf_umbral_anomalia",
            "Umbral configurado para disparar alerta de anomalia",
        )
        .expect("metrica umbral_anomalia");
        let anomalia_detectada = Gauge::new(
            "ticketera_rcf_anomalia_detectada",
            "Indicador binario 1 si el puntaje supera el umbral y 0 si es normal",
        )
        .expect("metrica anomalia_detectada");
        let latencia_p95_ms = Gauge::new(
            "ticketera_rcf_latencia_p95_ms",
            "Ultima latencia p95 consultada en milisegundos",
        )
        .expect("metrica latencia_p95_ms");
        let tasa_errores = Gauge::new(
            "ticketera_rcf_tasa_errores",
            "Ultima tasa de errores gRPC consultada",
        )
        .expect("metrica tasa_errores");
        let trafico_rps = Gauge::new(
            "ticketera_rcf_trafico_rps",
            "Ultimo trafico consultado en peticiones por segundo",
        )
        .expect("metrica trafico_rps");
        let evaluaciones_total = IntCounter::new(
            "ticketera_rcf_evaluaciones_total",
            "Total de evaluaciones ejecutadas por el detector",
        )
        .expect("metrica evaluaciones_total");
        let anomalias_total = IntCounter::new(
            "ticketera_rcf_anomalias_total",
            "Total de anomalias detectadas sobre el umbral",
        )
        .expect("metrica anomalias_total");
        let errores_consulta_total = IntCounter::new(
            "ticketera_rcf_errores_consulta_total",
            "Total de errores consultando Prometheus",
        )
        .expect("metrica errores_consulta_total");

        umbral_anomalia.set(umbral);

        registro.register(Box::new(puntaje_anomalia.clone())).ok();
        registro.register(Box::new(umbral_anomalia.clone())).ok();
        registro.register(Box::new(anomalia_detectada.clone())).ok();
        registro.register(Box::new(latencia_p95_ms.clone())).ok();
        registro.register(Box::new(tasa_errores.clone())).ok();
        registro.register(Box::new(trafico_rps.clone())).ok();
        registro.register(Box::new(evaluaciones_total.clone())).ok();
        registro.register(Box::new(anomalias_total.clone())).ok();
        registro.register(Box::new(errores_consulta_total.clone())).ok();

        Self {
            registro,
            puntaje_anomalia,
            umbral_anomalia,
            anomalia_detectada,
            latencia_p95_ms,
            tasa_errores,
            trafico_rps,
            evaluaciones_total,
            anomalias_total,
            errores_consulta_total,
        }
    }

    pub fn renderizar_prometheus(&self) -> String {
        let codificador = TextEncoder::new();
        let familias = self.registro.gather();
        let mut salida = Vec::new();
        if codificador.encode(&familias, &mut salida).is_ok() {
            String::from_utf8(salida).unwrap_or_default()
        } else {
            String::new()
        }
    }
}
