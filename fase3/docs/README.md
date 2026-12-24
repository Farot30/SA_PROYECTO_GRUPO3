# Documentación de Fase 3

## Operación y observabilidad — Integrante 3

- [Estado operativo de Prometheus y Grafana](../plataforma/observabilidad/README.md)
- [ADR-008: SLOs y estrategia de alertas](adrs/adr-008-slos-y-estrategia-alertas.md)
- [Catálogo de métricas de observabilidad](catalogo-metricas-observabilidad.md)
- [Runbook de alertas y observabilidad](runbook-alertas-observabilidad.md)
- [Postmortem: esquema PostgreSQL ausente](postmortem-postgresql-esquema-ausente.md)
- [Diagrama de flujo de observabilidad](diagramas/flujo-observabilidad-fase3.mmd)

### Estado al cierre documental

Prometheus y Grafana están desplegados. Hay evidencia de scraping de targets y Kafka; la única llamada gRPC de disponibilidad probada falló por ausencia de `inventario.asientos`, por lo que no hay una operación de negocio exitosa ni datos suficientes para medir los SLOs. Las propuestas de SLO y alertas no están aprobadas ni activas. No se ejecutaron DDL, semillas ni reinicios de PostgreSQL; no hay respaldos válidos conocidos. El respaldo es previo a cualquier cambio de escritura, no un requisito para cerrar la documentación de observabilidad.

Loki, Alloy/OpenTelemetry Collector, Jaeger, Alertmanager, Detector RCF y MLflow permanecen no desplegados según las verificaciones disponibles. La revisión visual de los dashboards de negocio y técnico queda para después de recuperar el esquema y obtener telemetría válida; no hace falta para cerrar esta documentación.
