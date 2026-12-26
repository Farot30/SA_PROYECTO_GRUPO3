# Calibracion del Detector de Anomalias con Random Cut Forest

## 1. Objetivo y Senales Monitoreadas

El microservicio `detector-rcf`, implementado en Rust en [detector-rcf](../aplicacion/detector-rcf/), consulta cada 5 segundos tres series temporales en Prometheus para detectar degradaciones antes de que se consuma el presupuesto de error de los SLOs:

1. **Latencia p95 en milisegundos**: calculada sobre el histograma `ticketera_grpc_request_duration_seconds_bucket` en ventana de 1 minuto.
2. **Tasa de errores gRPC**: proporcion de peticiones con codigo distinto de `Ok` sobre el total de peticiones en ventana de 1 minuto.
3. **Trafico en peticiones por segundo**: tasa global de `ticketera_grpc_requests_total` en ventana de 1 minuto.

## 2. Normalizacion de Caracteristicas

Dado que la latencia se mide en decenas o cientos de milisegundos mientras que la tasa de errores oscila entre 0 y 1, cada punto se normaliza antes de ingresar al bosque:

- Dimension 1: `latencia_ms / 100.0`
- Dimension 2: `tasa_errores * 20.0`
- Dimension 3: `trafico_rps / 50.0`

Esta escala evita que variaciones menores de latencia opaquen picos de errores HTTP/gRPC o caidas bruscas de trafico.

## 3. Parametros del Modelo en Produccion

| Parametro | Valor | Justificacion |
| :--- | :--- | :--- |
| `cantidad_arboles` | `40` | Equilibrio entre estabilidad del puntaje de desplazamiento colusivo y consumo bajo de CPU |
| `tamano_muestra` | `256` | Ventana deslizante de aproximadamente 21 minutos a intervalos de 5 segundos |
| `umbral_anomalia` | `8.0` | Separa la variabilidad normal de operacion de picos reales de latencia o error |
| `intervalo_segundos` | `5` | Permite disparar la alerta en 30 segundos tras 6 evaluaciones consecutivas |
| `version_modelo` | `v1.0.0` | Version inicial trazada en MLflow |

## 4. Resultados de Calibracion

Durante el arranque del servicio se ejecuta la rutina `ejecutar_calibracion`, alimentando el bosque con 256 muestras de linea base operativa, latencia entre 18 ms y 48 ms, errores menores al 0.8 por ciento y trafico entre 8 y 28 RPS, y evaluando 60 muestras normales frente a 6 escenarios de anomalia inducida, incluyendo latencias de 420 ms a 1200 ms y tasas de error de hasta 40 por ciento:

- `puntaje_base_promedio`: debajo de `2.5`
- `puntaje_base_p95`: menor al umbral `8.0`
- `puntaje_anomalia_promedio`: superior a `12.0`
- `tasa_deteccion`: mayor o igual a `0.83`
- `tasa_falsos_positivos`: menor a `0.05`

## 5. Registro en MLflow

Cada inicio del detector registra automaticamente el experimento `ticketera-detector-rcf` en MLflow mediante su API REST, almacenando todos los hiperparametros, la version en uso y las metricas de calibracion.

- **URL publica de MLflow en produccion:** `https://mlflow.34.173.247.9.sslip.io`
- **Experimento:** `ticketera-detector-rcf`
- **Metrica expuesta a Prometheus:** `ticketera_rcf_puntaje_anomalia` en `:9095/metrics`
- **Regla de alerta:** `AnomaliaDetectadaRCF` cuando `ticketera_rcf_puntaje_anomalia >= ticketera_rcf_umbral_anomalia` durante 30 segundos.
