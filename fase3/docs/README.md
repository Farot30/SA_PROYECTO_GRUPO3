# Documentación de Fase 3 — Ticketera de Conciertos y Eventos

**Documento Técnico Consolidado:** [documento-tecnico.md](documento-tecnico.md)  
**Guía de Despliegue Fase 3:** [../README.md](../README.md)

---

## URLs Públicas en Producción

- **Cliente Web Móvil:** https://app.34.173.247.9.sslip.io
- **API gRPC-Web (Envoy):** https://api.34.173.247.9.sslip.io
- **Identidad (Keycloak OIDC + PKCE):** https://auth.34.173.247.9.sslip.io
- **MLflow:** https://mlflow.34.173.247.9.sslip.io

---

## Diagramas (Archivos Crudos)

- **Infraestructura en Google Cloud:** [infraestructura-gcp.drawio](diagramas/infraestructura-gcp.drawio) · [infraestructura-gcp.png](diagramas/infraestructura-gcp.png)
- **Contenedores C4 Nivel 2 (Final):** [c4-nivel2-contenedores-fase3.mmd](diagramas/c4-nivel2-contenedores-fase3.mmd)
- **Flujo de Observabilidad y Alertas:** [flujo-observabilidad-fase3.mmd](diagramas/flujo-observabilidad-fase3.mmd)

---

## Registros de Decisión de Arquitectura (ADRs)

1. [ADR-005: Dominio público con sslip.io y TLS automático con cert-manager](adrs/adr-005-dominio-y-tls.md)
2. [ADR-006: Puente gRPC-Web mediante Envoy en el borde](adrs/adr-006-puente-grpc-envoy.md)
3. [ADR-007: Umbral y calibración del detector Random Cut Forest](adrs/adr-007-umbral-detector-rcf.md)
4. [ADR-008: SLOs y estrategia de alertas](adrs/adr-008-slos-y-estrategia-alertas.md)

---

## Documentación por Capa

### Plataforma (IaC, Kubernetes y CI/CD)
- [Recursos de infraestructura en Google Cloud](infraestructura-gcp-recursos.md)
- [Estado y funcionamiento de Ansible](ansible-estado-y-funcionamiento.md)
- [Estado de Strimzi Kafka y Schema Registry](strimzi-kafka-estado.md)
- [Imagen de Jenkins y CI/CD en GCP](jenkins-imagen-y-cicd-gcp.md)
- [Resultados y lecciones de Jenkins CI/CD](jenkins-cicd-resultados-y-lecciones.md)
- [Guía operativa para Integrantes 2 y 3](guia-integrantes-2-y-3.md)

### Aplicación (Borde, Acceso Móvil y RCF/MLflow)
- [Despliegue de borde (Ingress, TLS, Envoy, Keycloak)](../borde/README.md)
- [Calibración del detector Random Cut Forest y MLflow](calibracion-rcf.md)

### Operación (Observabilidad, SLOs y SRE)
- [Stack de observabilidad (Prometheus, Alertmanager, Loki, Promtail, OpenTelemetry, Jaeger, Grafana)](../plataforma/observabilidad/README.md)
- [Catálogo de métricas de observabilidad](catalogo-metricas-observabilidad.md)
- [Runbook de alertas y escenarios de troubleshooting en vivo](runbook-alertas-observabilidad.md)
- [Postmortem: esquema PostgreSQL ausente](postmortem-postgresql-esquema-ausente.md)
