# Guía Operativa para Integrante 2 e Integrante 3 (Fase 3 — GCP)

Todo lo que necesitan **Integrante 2 (Aplicación / Borde / Móvil / RCF)** e **Integrante 3 (Observabilidad / SLOs / Alertas)** para encender el clúster, conectarse, obtener contraseñas de forma segura (sin secretos en Git) y desplegar sus componentes sobre la plataforma ya operativa.

---

## 1. Encender y Apagar las VMs (Autónomo para los 3 Integrantes)

Los correos autorizados con el rol mínimo **`ticketeraVmOperator`** (solo `start`/`stop`/`list`) son:
- `alejandrovasq0803@gmail.com` (Integrante 1)
- `carlosdelcidramirez@gmail.com`
- `3057983670301@ingenieria.usac.edu.gt`

### Configuración única
1. Instalar `gcloud` CLI.
2. Iniciar sesión con tu correo autorizado:
   ```bash
   gcloud auth login
   ```

### Comandos diarios (desde `fase3/plataforma/scripts/`)
- **Windows (PowerShell):**
  ```powershell
  .\vm-status.ps1   # Ver estado e IPs
  .\vm-start.ps1    # Encender las 3 VMs antes de trabajar
  .\vm-stop.ps1     # Apagar las 3 VMs al terminar (OBLIGATORIO para ahorrar créditos)
  ```
- **Linux / macOS / WSL2:**
  ```bash
  chmod +x vm-start.sh vm-stop.sh vm-status.sh
  ./vm-status.sh
  ./vm-start.sh
  ./vm-stop.sh
  ```

> **Consola Web GCP (solo ver/encender/apagar VMs):**
> `https://console.cloud.google.com/compute/instances?project=project-f5fd43b0-c7aa-47ec-89f`

---

## 2. Conectarse al Clúster con `kubectl`

1. Pide al **Integrante 1** que agregue tu IP pública `/32` a `allowed_k8s_api_cidrs` (y `allowed_ssh_cidrs` si necesitas SSH) en `terraform.tfvars` y aplique con `terraform apply`.
2. Pide el archivo **`kubeconfig.yaml`** por canal privado (nunca por Git) y guárdalo en `fase3/plataforma/ansible/kubeconfig.yaml` (ignorado por `.gitignore`).
3. Activa `KUBECONFIG`:
   - **PowerShell:**
     ```powershell
     $env:KUBECONFIG = "$(Get-Location)\fase3\plataforma\ansible\kubeconfig.yaml"
     kubectl get nodes -o wide
     ```
   - **Linux / macOS / WSL2:**
     ```bash
     export KUBECONFIG="$(pwd)/fase3/plataforma/ansible/kubeconfig.yaml"
     kubectl get nodes -o wide
     ```

---

## 3. Cómo Obtener las Contraseñas (Desde Kubernetes Secrets — Cero Secretos en Git)

Todas las contraseñas viven **únicamente** como `Secret` en el clúster (nunca en el repositorio).

### Contraseña de Jenkins (`admin`)
- **PowerShell:**
  ```powershell
  [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String((kubectl get secret jenkins-admin-secret -n plataforma -o jsonpath='{.data.password}')))
  ```
- **Linux / macOS / WSL2:**
  ```bash
  kubectl get secret jenkins-admin-secret -n plataforma -o jsonpath='{.data.password}' | base64 -d; echo
  ```
- **Abrir UI de Jenkins (`http://localhost:8080`):**
  ```bash
  kubectl port-forward -n plataforma svc/jenkins 8080:8080
  ```

### Contraseñas de PostgreSQL y Redis (`ticketera-db-secrets` / `ticketera-app-secrets`)
- **PowerShell:**
  ```powershell
  # Usuario PostgreSQL: ticketera_admin
  [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String((kubectl get secret ticketera-db-secrets -n datos -o jsonpath='{.data.POSTGRES_PASSWORD}')))
  [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String((kubectl get secret ticketera-db-secrets -n datos -o jsonpath='{.data.REDIS_PASSWORD}')))
  ```
- **Linux / macOS / WSL2:**
  ```bash
  kubectl get secret ticketera-db-secrets -n datos -o jsonpath='{.data.POSTGRES_PASSWORD}' | base64 -d; echo
  kubectl get secret ticketera-db-secrets -n datos -o jsonpath='{.data.REDIS_PASSWORD}' | base64 -d; echo
  ```

---

## 4. Qué ya Está Desplegado y Corriendo en el Clúster

| Namespace | Servicios Activos | Endpoints Internos (ClusterIP) |
| :--- | :--- | :--- |
| **`plataforma`** | Strimzi Kafka (KRaft: 3 ctrl + 3 brokers, 6 tópicos) | `ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092` |
| **`plataforma`** | Schema Registry (2 réplicas, 6 esquemas Avro `BACKWARD`) | `http://schema-registry.plataforma.svc.cluster.local:8081` |
| **`plataforma`** | Kafka Exporter (métricas Prometheus) | `http://ticketera-kafka-kafka-exporter.plataforma.svc.cluster.local:9404/metrics` |
| **`plataforma`** | Jenkins CI/CD + `gar-token-refresher` (CronJob 25 min) | `http://jenkins.plataforma.svc.cluster.local:8080` |
| **`datos`** | PostgreSQL 16 (`ticketera`, `inventario_db`, `pagos_db`) | `postgres.datos.svc.cluster.local:5432` |
| **`datos`** | Redis 7 | `redis.datos.svc.cluster.local:6379` |
| **`aplicacion`** | `monolito` (Go, 2 réplicas, PDB) | gRPC `:50051` · HTTP `:8080` · Métricas `:9090/metrics` (`monolito.aplicacion.svc.cluster.local`) |
| **`aplicacion`** | `inventario-svc` (Rust, 2 réplicas, PDB) | gRPC `:50052` · HTTP `:8081` · Métricas `:9091/metrics` (`inventario-svc.aplicacion.svc.cluster.local`) |
| **`aplicacion`** | `pagos-svc` (Java, 2 réplicas, PDB) | gRPC `:50053` · HTTP `:8082` · Métricas `:9092/actuator/prometheus` (`pagos-svc.aplicacion.svc.cluster.local`) |

- **StorageClass por defecto:** `local-path` (`local-path-provisioner`), ya listo para cualquier PVC nuevo (MLflow, Prometheus, Loki, Grafana, Keycloak, etc.).
- **Pull automático de imágenes privadas de Artifact Registry:** el CronJob `gar-token-refresher` mantiene actualizado `gar-pull-secret` en los `ServiceAccount/default` de `plataforma` y `aplicacion`. Si despliegan imágenes privadas en `datos` u `observabilidad`, agreguen esos namespaces al `for NS in ...` de [`gar-token-refresher.yaml`](../plataforma/jenkins/gar-token-refresher.yaml).

---

## 5. Checklist Rápido por Integrante

### Integrante 2 — Borde, Acceso Móvil, Keycloak y Detector RCF + MLflow
- **IP Pública Estática (puertos `80` y `443` abiertos al mundo):** **`34.173.247.9`**
- **Subdominio gratuito sugerido:** **`34.173.247.9.sslip.io`**
  - App móvil: `app.34.173.247.9.sslip.io`
  - Keycloak (PKCE): `auth.34.173.247.9.sslip.io`
  - Envoy (gRPC-Web): `api.34.173.247.9.sslip.io`
- **Fijar el Ingress Controller al nodo con la IP pública:**
  ```yaml
  nodeSelector:
    ticketera.io/ingress: "true"
  ```
  *(Corresponde a `ticketera-f3-cp-0`; si el Ingress corre en `cp-0`, agrega también la toleration `node-role.kubernetes.io/control-plane:NoSchedule` o expón `hostNetwork: true` / `hostPort: 80,443` en `cp-0`).*
- **Artifact Registry para publicar `cliente-web` y `detector-rcf`:**
  `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera`
- **Actualizar `ticketera-platform-config`** (`aplicacion`) cuando Keycloak tenga URL pública HTTPS si cambia el `KEYCLOAK_ISSUER`.

### Integrante 3 — Observabilidad, SLOs y Alertas

Documentación operativa y estado detallado: [`docs/README.md`](README.md) y [`plataforma/observabilidad/README.md`](../plataforma/observabilidad/README.md). Incluye ADR de SLO/alertas, catálogo de métricas, runbook, postmortem y diagrama.

Estado conocido: Prometheus/Grafana desplegados; objetivos SLO propuestos, aún no medibles; reglas/Alertmanager no activos; Loki, Collector/Alloy y Jaeger no desplegados. La validación de negocio está bloqueada por tablas PostgreSQL ausentes. No realizar cambios destructivos ni pruebas que escriban datos sin aprobación.

- **Namespace listo:** `observabilidad`.
- **Scraping de métricas ya habilitado con anotaciones `prometheus.io/scrape: "true"` en:**
  - `monolito.aplicacion.svc.cluster.local:9090/metrics`
  - `inventario-svc.aplicacion.svc.cluster.local:9091/metrics`
  - `pagos-svc.aplicacion.svc.cluster.local:9092/actuator/prometheus`
  - `ticketera-kafka-kafka-exporter.plataforma.svc.cluster.local:9404/metrics`
  - *(Pendiente de Integrante 2)*: endpoint de métricas del **Detector RCF**.
- **Logs JSON:** los pods en `aplicacion` escriben logs estructurados en stdout con `correlation-id` listos para recolectar con **Promtail / Alloy → Loki**.
- **Trazas:** desplegar **OpenTelemetry Collector + Jaeger** en `observabilidad` y apuntar `OTEL_EXPORTER_OTLP_ENDPOINT` en `ticketera-platform-config`.
