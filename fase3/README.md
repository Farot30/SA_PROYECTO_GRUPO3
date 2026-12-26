# Fase 3 — Sistema en Producción en Google Cloud, Acceso Móvil, Observabilidad y Detección de Anomalías

**Curso:** Software Avanzado — Vacaciones de Diciembre 2026  
**Grupo:** 3  
**Variante del grupo:** Estadio con asientos numerados y Saga orquestada  
**Documento Técnico Consolidado:** [docs/documento-tecnico.md](docs/documento-tecnico.md)

---

## 1. URLs Públicas del Sistema

| Componente | URL Pública |
| :--- | :--- |
| Cliente Web Móvil (Compra y Validación QR) | https://app.34.173.247.9.sslip.io |
| API gRPC-Web (Envoy Gateway) | https://api.34.173.247.9.sslip.io |
| Keycloak (OIDC Authorization Code + PKCE) | https://auth.34.173.247.9.sslip.io |
| MLflow (Experimento `ticketera-detector-rcf`) | https://mlflow.34.173.247.9.sslip.io |

---

## 2. Arquitectura y Alcance Implementado

1. **Infraestructura como Código (`plataforma/`):**
   - **Terraform ([plataforma/terraform/](plataforma/terraform/)):** VPC, subred `10.20.0.0/24`, reglas de firewall de mínimo privilegio, IP estática (`34.173.247.9`), VMs en Compute Engine (`ticketera-f3-cp-0`, `ticketera-f3-worker-0`, `ticketera-f3-worker-1`), Artifact Registry, estado remoto en Cloud Storage y presupuestos con kill-switch automático (`billing.tf`).
   - **Ansible ([plataforma/ansible/](plataforma/ansible/)):** Instalación automatizada de `containerd`, `kubeadm`, `kubelet` y levantamiento del clúster Kubernetes sin pasos manuales.
   - **CI/CD y Orquestación ([plataforma/jenkins/](plataforma/jenkins/), [plataforma/helm/](plataforma/helm/), [plataforma/kafka/](plataforma/kafka/)):** Jenkins construyendo imágenes con Kaniko hacia Artifact Registry y desplegando en Kubernetes con Helm y Strimzi Kafka KRaft + Schema Registry.

2. **Borde y Acceso desde el Celular (`borde/`, `aplicacion/cliente-web/`):**
   - **Ingress NGINX + cert-manager ([borde/ingress/](borde/ingress/), [borde/cert-manager/](borde/cert-manager/)):** Certificados TLS automáticos de Let's Encrypt sobre `sslip.io`.
   - **Envoy ([borde/envoy/](borde/envoy/)):** Puente gRPC-Web hacia `monolito`, `inventario-svc` y `pagos-svc` con política CORS explícita.
   - **Keycloak ([borde/keycloak/](borde/keycloak/)):** Flujo Authorization Code + PKCE (`S256`) para el cliente público `ticketera-web`.
   - **Cliente Web Móvil ([aplicacion/cliente-web/](aplicacion/cliente-web/)):** Aplicación React responsiva para iniciar sesión, consultar eventos, reservar asiento, pagar, generar boleto QR y validarlo en la entrada de forma idempotente (`ValidarBoleto`).

3. **Observabilidad Completa, SLOs y Alertas (`plataforma/observabilidad/`):**
   - **Métricas:** Prometheus recolectando métricas de los microservicios, nodos (`node-exporter`), Kafka (`kafka-exporter`) y `detector-rcf`.
   - **Logs:** Promtail + Loki recolectando logs JSON del namespace `aplicacion` con `nivel` y `correlation_id` como etiquetas consultables y extracción de `trace_id`.
   - **Trazas:** OpenTelemetry Collector + Jaeger propagando W3C TraceContext por gRPC y headers de Kafka a lo largo de la Saga orquestada.
   - **Correlación y Dashboards:** Grafana con saltos configurados **Métrica → Log → Traza** y tableros exportados en JSON ([plataforma/observabilidad/grafana/dashboards/](plataforma/observabilidad/grafana/dashboards/)).
   - **SLOs y Alertmanager:** 2 SLOs con presupuesto de error y 5 reglas de alerta en [plataforma/observabilidad/alerting_rules.yml](plataforma/observabilidad/alerting_rules.yml).

4. **Detección de Anomalías con Random Cut Forest y MLflow (`aplicacion/detector-rcf/`):**
   - Microservicio en Rust que consulta Prometheus (latencia p95, tasa de errores y RPS), calcula el puntaje de anomalía con Random Cut Forest (`40` árboles, muestra `256`, umbral `8.0`, versión `v1.0.0`), expone métricas en `:9095/metrics` y registra parámetros y calibración en MLflow.

---

## 3. Orden de Despliegue y Operación

1. **Aprovisionar infraestructura en GCP:** ver [plataforma/terraform/README.md](plataforma/terraform/README.md).
2. **Instalar clúster Kubernetes con Ansible:** ver [plataforma/ansible/README.md](plataforma/ansible/README.md).
3. **Desplegar Kafka (Strimzi), Jenkins y Helm charts:** ver [plataforma/kafka/strimzi-install.md](plataforma/kafka/strimzi-install.md), [plataforma/jenkins/README.md](plataforma/jenkins/README.md) y [plataforma/helm/README.md](plataforma/helm/README.md).
4. **Desplegar borde (Ingress, TLS, Envoy, Keycloak) y aplicación móvil:** ver [borde/README.md](borde/README.md).
5. **Desplegar stack de observabilidad (Prometheus, Alertmanager, Loki, Promtail, OTel, Jaeger, Grafana):** ver [plataforma/observabilidad/README.md](plataforma/observabilidad/README.md).
6. **Control de costos (encender/apagar VMs fuera de sesiones):** ver [plataforma/scripts/README.md](plataforma/scripts/README.md).

---

## 4. Entregables de Documentación

- **Documento Técnico Final:** [docs/documento-tecnico.md](docs/documento-tecnico.md)
- **Índice completo de documentación y diagramas crudos:** [docs/README.md](docs/README.md)
- **ADRs (005 a 008):** [docs/adrs/](docs/adrs/)
- **Calibración RCF:** [docs/calibracion-rcf.md](docs/calibracion-rcf.md)
- **Runbook de alertas y 5 escenarios de troubleshooting:** [docs/runbook-alertas-observabilidad.md](docs/runbook-alertas-observabilidad.md)
- **Postmortem:** [docs/postmortem-postgresql-esquema-ausente.md](docs/postmortem-postgresql-esquema-ausente.md)
