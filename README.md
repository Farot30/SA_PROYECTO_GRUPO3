# SA_PROYECTO_GRUPO3 — Ticketera de Conciertos y Eventos

**Curso:** Software Avanzado — Vacaciones de Diciembre 2026  
**Universidad de San Carlos de Guatemala — Facultad de Ingeniería**  
**Grupo:** 3  
**Variante del grupo:** Estadio con asientos numerados y Saga orquestada

---

## URLs Públicas en Producción (Fase 3)

| Servicio | URL |
| :--- | :--- |
| **Cliente Web Móvil (Compra y Validación QR)** | https://app.34.173.247.9.sslip.io |
| **API gRPC-Web (Envoy Gateway)** | https://api.34.173.247.9.sslip.io |
| **Identidad (Keycloak OIDC + PKCE)** | https://auth.34.173.247.9.sslip.io |
| **Registro de Experimentos (MLflow)** | https://mlflow.34.173.247.9.sslip.io |

---

## Estructura del Repositorio

| Carpeta | Fase | Descripción | Guía / Documentación |
| :--- | :--- | :--- | :--- |
| [`fase1/`](fase1/) | **Fase 1** | Monolito modular en Go, contratos gRPC/Avro, PostgreSQL, Redis, Kafka y Keycloak local con Docker Compose. | [fase1/README.md](fase1/README.md) · [Documento Técnico Fase 1](fase1/docs/documento-tecnico.md) |
| [`fase2/`](fase2/) | **Fase 2** | Extracción de microservicios (`inventario-svc` en Rust, `pagos-svc` en Java), Strimzi Kafka KRaft, Envoy, Kubernetes, Helm, Jenkins y pruebas de carga k6. | [fase2/README.md](fase2/README.md) · [Documento Técnico Fase 2](fase2/docs/documento-tecnico.md) |
| [`fase3/`](fase3/) | **Fase 3** | Producción en Google Cloud (Terraform + Ansible), acceso móvil con TLS (Let's Encrypt + PKCE + QR idempotente), observabilidad completa (Prometheus, Loki, OpenTelemetry, Jaeger, Grafana, Alertmanager) y detector de anomalías (Random Cut Forest + MLflow). | [fase3/README.md](fase3/README.md) · [Documento Técnico Fase 3](fase3/docs/documento-tecnico.md) |

---

## Documentación Principal de Fase 3

- **Documento Técnico Consolidado:** [fase3/docs/documento-tecnico.md](fase3/docs/documento-tecnico.md)
- **Índice de Documentación Fase 3:** [fase3/docs/README.md](fase3/docs/README.md)
- **Runbook de Alertas y Troubleshooting en Vivo:** [fase3/docs/runbook-alertas-observabilidad.md](fase3/docs/runbook-alertas-observabilidad.md)
- **Postmortem:** [fase3/docs/postmortem-postgresql-esquema-ausente.md](fase3/docs/postmortem-postgresql-esquema-ausente.md)
- **Calibración Random Cut Forest y MLflow:** [fase3/docs/calibracion-rcf.md](fase3/docs/calibracion-rcf.md)
- **ADRs de Fase 3:**
  - [ADR-005: Dominio público y TLS con cert-manager](fase3/docs/adrs/adr-005-dominio-y-tls.md)
  - [ADR-006: Puente gRPC-Web mediante Envoy](fase3/docs/adrs/adr-006-puente-grpc-envoy.md)
  - [ADR-007: Umbral y calibración del detector RCF](fase3/docs/adrs/adr-007-umbral-detector-rcf.md)
  - [ADR-008: SLOs y estrategia de alertas](fase3/docs/adrs/adr-008-slos-y-estrategia-alertas.md)
