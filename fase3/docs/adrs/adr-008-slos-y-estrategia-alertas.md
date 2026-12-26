# ADR-008: SLOs y estrategia de alertas

- **Estado:** Aprobado para produccion
- **Fecha:** 2026-12-23
- **Autor:** Equipo Grupo 3

## Contexto

La Fase 3 requiere al menos dos objetivos de nivel de servicio con presupuesto de error, alertas activas en Alertmanager hacia un canal gratuito y un microservicio detector de anomalias con Random Cut Forest que anticipe degradaciones antes de agotar el presupuesto de error.

## Decision

Adoptar una ventana movil de 30 dias para los SLOs criticos del flujo de compra y utilizar reglas nativas de Prometheus en `values.yaml` y `alerting_rules.yml`, enrutadas hacia Alertmanager mediante un receptor webhook almacenado en Secret fuera de Git.

### SLO 1: Disponibilidad de compra

- **Indicador:** proporcion de llamadas gRPC a `CrearOrden` cuyo codigo de respuesta es `OK` sobre el total de llamadas elegibles.
- **Objetivo:** disponibilidad mayor o igual al 99 por ciento en ventana de 30 dias.
- **Presupuesto de error:** 1 por ciento de solicitudes fallidas sobre el total de compras intentadas.
- **Alerta asociada:** `DisponibilidadCompraSloEnRiesgo` cuando la tasa de error en 5 minutos supera 0.01.

### SLO 2: Latencia p95 de ReservarAsiento

- **Indicador:** percentil 95 de duracion del metodo `ReservarAsiento` calculado sobre `ticketera_grpc_request_duration_seconds_bucket`.
- **Objetivo:** p95 menor o igual a 500 ms en ventana de 30 dias.
- **Presupuesto de error:** maximo 5 por ciento de reservas por encima de 500 ms en la ventana.
- **Alerta asociada:** `LatenciaReservaSloExcedida` cuando el p95 en 5 minutos supera 0.5 segundos.

## Estrategia de alertas en Alertmanager

1. `DisponibilidadCompraSloEnRiesgo`: severidad `critical`, notifica consumo del presupuesto de error de compra.
2. `LatenciaReservaSloExcedida`: severidad `warning`, notifica degradacion de latencia en reservas.
3. `ServicioCriticoCaido`: severidad `critical`, detecta `up == 0` por mas de 2 minutos en servicios criticos.
4. `KafkaConsumerLagAlto`: severidad `warning`, detecta `kafka_consumergroup_lag > 100` durante 3 minutos.
5. `AnomaliaDetectadaRCF`: severidad `warning`, detecta `ticketera_rcf_anomalia_detectada == 1` durante 30 segundos antes de comprometer los SLOs.

Las notificaciones se envian mediante `alertmanager-webhook-secret` montado en `/etc/alertmanager/secrets/webhook-url` sin exponer credenciales en el repositorio.

## Consecuencias

- Las reglas se gestionan de forma declarativa en Helm mediante `fase3/plataforma/observabilidad/values.yaml` y `alerting_rules.yml`.
- Grafana correlaciona metricas de Prometheus, logs JSON en Loki mediante `correlation_id` y `trace_id`, y trazas distribuidas en Jaeger.
