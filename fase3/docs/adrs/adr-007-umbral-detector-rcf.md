# ADR-007: Seleccion de Umbral y Parametros del Detector Random Cut Forest

- **Estado:** Aceptado
- **Fecha:** 2026-12-22
- **Autor:** Integrante 2 - Aplicacion y Borde

## Contexto

El sistema requiere detectar anomalias en latencia, errores y trafico antes de que se agote el presupuesto de error de los SLOs definidos para compra y reserva de asientos. Se necesita un algoritmo no supervisado capaz de operar en streaming sobre una ventana deslizante sin requerir etiquetas manuales de incidentes pasados.

## Decision

Se implementa el microservicio `detector-rcf` en Rust utilizando Random Cut Forest con los siguientes parametros base:

- `cantidad_arboles = 40`
- `tamano_muestra = 256` puntos a intervalos de 5 segundos
- `umbral_anomalia = 8.0` sobre el puntaje normalizado de desplazamiento colusivo
- Ventana de sostenimiento de alerta `for: 30s` en `PrometheusRule`

## Alternativas Consideradas

1. **Umbral fijo bajo de `4.0`:** descartado porque en pruebas de calibracion eleva los falsos positivos ante fluctuaciones normales de trafico entre 10 y 30 RPS.
2. **Umbral fijo alto de `15.0`:** descartado porque retrasaria la deteccion cuando se inyecta latencia moderada de 400 ms a 600 ms, acercando el incidente a la violacion del SLO.

## Consecuencias

- El puntaje normalizado mantiene el percentil 95 de linea base por debajo de `8.0` y supera `8.0` de forma sostenida ante inyecciones de latencia o picos de error.
- La regla `AnomaliaDetectadaRCF` se dispara en 30 segundos, dando margen operativo antes de afectar la ventana de evaluacion del SLO.
- Todos los parametros y resultados de calibracion quedan auditables en MLflow bajo el experimento `ticketera-detector-rcf`.
