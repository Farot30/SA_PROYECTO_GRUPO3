# Recursos de Google Cloud Platform — Ticketera (Fase 3)

Inventario de infraestructura aprovisionada con **Terraform** en Google Cloud Platform para coordinación entre los **3 integrantes** del equipo (Plataforma, Aplicación y Operación).

> **Seguridad:** Este documento no contiene llaves privadas, contraseñas ni archivos de credenciales. Las credenciales locales (`kubeconfig.yaml`, `id_ed25519_ticketera_f3`, `backend.hcl`, `terraform.tfvars`) se mantienen fuera de Git.

---

## 1. Proyecto y Ubicación

| Parámetro | Valor |
| :--- | :--- |
| **Project ID** | `project-f5fd43b0-c7aa-47ec-89f` |
| **Project Number** | `371311684756` |
| **Región** | `us-central1` |
| **Zona (Compute Engine)** | `us-central1-a` |
| **Prefijo / Clúster** | `ticketera-f3` |
| **Ambiente** | `prod` |
| **Estado remoto Terraform (GCS)** | `gs://project-f5fd43b0-c7aa-47ec-89f-tfstate` (prefijo `ticketera/fase3/prod`, versionado activo) |

---

## 2. Red (VPC, Subred e IP Estática Pública)

| Recurso | Nombre / Valor | Detalle |
| :--- | :--- | :--- |
| **VPC** | `ticketera-f3-vpc` | Modo personalizado (`REGIONAL`), sin subredes automáticas |
| **Subred** | `ticketera-f3-subnet` | CIDR `10.20.0.0/24` · `us-central1` · Private Google Access habilitado |
| **IP Estática Pública (Ingress)** | **`34.173.247.9`** | Recurso `ticketera-f3-ingress-ip` asignado a `ticketera-f3-cp-0` |
| **Subdominio gratuito sugerido** | **`34.173.247.9.sslip.io`** | Para Ingress, TLS (Let's Encrypt / cert-manager), Keycloak y cliente móvil |

---

## 3. Reglas de Firewall (Mínimo Privilegio)

| Regla | Dirección | Origen (`sourceRanges`) | Puertos / Protocolos | Target Tags | Propósito |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `ticketera-f3-allow-ingress-http-https` | `INGRESS` | `0.0.0.0/0` | `tcp:80`, `tcp:443` | `k8s-ingress` | Tráfico público HTTPS del celular y reto HTTP-01 de Let's Encrypt |
| `ticketera-f3-allow-internal` | `INGRESS` | `10.20.0.0/24` | `tcp:0-65535`, `udp:0-65535`, `icmp` | `k8s-node` | Comunicación interna entre nodos K8s (Calico, kubelet, etcd, DNS, NodePort) |
| `ticketera-f3-allow-k8s-api` | `INGRESS` | IPs `/32` autorizadas del equipo | `tcp:6443` | `k8s-control-plane` | Acceso restringido al API de Kubernetes (`kubectl`) |
| `ticketera-f3-allow-ssh` | `INGRESS` | IPs `/32` autorizadas del equipo | `tcp:22` | `k8s-node` | Acceso SSH restringido para Ansible y administración |

> **Para los demás integrantes:** Si necesitan acceder por `ssh` o `kubectl` desde su IP pública, compartan su IP `/32` al Integrante 1 para agregarla en `allowed_ssh_cidrs` y `allowed_k8s_api_cidrs` de `terraform.tfvars` y aplicar con `terraform apply`.

---

## 4. Máquinas Virtuales (Compute Engine)

| Nombre | Rol | Tipo | vCPU / RAM | Disco | SO | IP Interna | IP Externa | Tags |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`ticketera-f3-cp-0`** | Control Plane + Ingress | `e2-standard-2` | 2 vCPU / 8 GB | 40 GB `pd-standard` | Ubuntu 22.04 LTS | `10.20.0.2` | **`34.173.247.9`** *(estática)* | `k8s-control-plane`, `k8s-ingress`, `k8s-node` |
| **`ticketera-f3-worker-0`** | Worker | `e2-standard-2` | 2 vCPU / 8 GB | 40 GB `pd-standard` | Ubuntu 22.04 LTS | `10.20.0.4` | `34.136.135.138` *(efímera)* | `k8s-node`, `k8s-worker` |
| **`ticketera-f3-worker-1`** | Worker | `e2-standard-2` | 2 vCPU / 8 GB | 40 GB `pd-standard` | Ubuntu 22.04 LTS | `10.20.0.3` | `35.253.104.236` *(efímera)* | `k8s-node`, `k8s-worker` |

- **Usuario SSH:** `ubuntu`
- **Etiqueta Kubernetes del nodo de borde (post-Ansible):** `ticketera.io/ingress=true` en `ticketera-f3-cp-0`
- **CIDRs internos de Kubernetes (Ansible):**
  - Pod CIDR (Calico): `192.168.0.0/16`
  - Service CIDR: `10.96.0.0/12`
  - Versiones: Kubernetes `v1.31`, Calico `v3.28.2`, Helm `3`

---

## 5. Artifact Registry e Identidad (IAM)

| Recurso | Valor | Rol / Permisos |
| :--- | :--- | :--- |
| **Repositorio Docker** | `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera` | Formato `DOCKER` (`STANDARD_REPOSITORY`) |
| **SA Nodos Kubernetes** | `ticketera-f3-nodes-sa@project-f5fd43b0-c7aa-47ec-89f.iam.gserviceaccount.com` | `roles/artifactregistry.writer` (pull de nodos y push de Kaniko vía GCE Metadata Server, sin llaves JSON) |
| **SA Jenkins CI/CD** | `ticketera-f3-jenkins-sa@project-f5fd43b0-c7aa-47ec-89f.iam.gserviceaccount.com` | `roles/artifactregistry.writer` (build/push con Kaniko) |
| **SA Kill Switch** | `ticketera-f3-killswitch-sa@project-f5fd43b0-c7aa-47ec-89f.iam.gserviceaccount.com` | `roles/compute.instanceAdmin.v1` (apagado automático de VMs) |

### Nombres de imágenes esperados en Artifact Registry
- `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/jenkins:fase3`
- `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/monolito:<GIT_SHA>`
- `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/inventario:<GIT_SHA>`
- `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/pagos:<GIT_SHA>`
- *(Para Integrante 2)*: `.../ticketera/cliente-web:<TAG>` y `.../ticketera/detector-rcf:<TAG>`

---

## 6. Control de Costos y Apagado Automático

| Recurso | Nombre | Configuración |
| :--- | :--- | :--- |
| **Presupuesto Bruto (Créditos)** | `ticketera-f3-credits-15usd-prod` | **$15 USD** (`EXCLUDE_ALL_CREDITS`) · alertas al 50%, 80%, 95%, 100% |
| **Presupuesto Neto (Cobro real)** | `ticketera-f3-net-cost-2usd-prod` | **$2 USD** (`INCLUDE_ALL_CREDITS`) · alertas al 50% ($1), 80%, 100% |
| **Tópico Pub/Sub** | `ticketera-f3-budget-alerts` | Recibe notificaciones de ambos presupuestos |
| **Cloud Function (Gen2)** | `ticketera-f3-budget-kill-switch` | Python 3.12 (`us-central1`) · detiene todas las VMs `RUNNING` al dispararse el umbral |
| **Bucket código función** | `project-f5fd43b0-c7aa-47ec-89f-ticketera-f3-fn-src` | Código empaquetado de `kill_switch` |

### Comandos para apagar / encender las VMs (ahorro de créditos)

```bash
# Apagar las 3 VMs fuera de sesiones de trabajo
gcloud compute instances stop ticketera-f3-cp-0 ticketera-f3-worker-0 ticketera-f3-worker-1 \
  --project=project-f5fd43b0-c7aa-47ec-89f --zone=us-central1-a

# Encender las 3 VMs para trabajar o calificar
gcloud compute instances start ticketera-f3-cp-0 ticketera-f3-worker-0 ticketera-f3-worker-1 \
  --project=project-f5fd43b0-c7aa-47ec-89f --zone=us-central1-a
```

---

## 7. Guía Rápida para los Demás Integrantes

### Para el Integrante 2 (Borde, TLS, Envoy, Keycloak, Cliente Web y RCF/MLflow)
- **IP pública fija:** `34.173.247.9`
- **Dominio base gratuito:** `34.173.247.9.sslip.io` (ejemplos de hosts sugeridos):
  - App Web / Borde: `app.34.173.247.9.sslip.io`
  - Keycloak (OIDC + PKCE): `auth.34.173.247.9.sslip.io`
  - Envoy gRPC-Web: `api.34.173.247.9.sslip.io`
  - MLflow: `mlflow.34.173.247.9.sslip.io` *(o acceso vía port-forward)*
- **Nodo donde fijar el Ingress Controller:** usar `nodeSelector: { ticketera.io/ingress: "true" }` (apunta a `ticketera-f3-cp-0`, que tiene la IP estática y puertos `80`/`443` abiertos).
- **Registry para publicar `cliente-web` y `detector-rcf`:** `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera`.

### Para el Integrante 3 (Observabilidad: Prometheus, Loki, OTel, Jaeger, Grafana y Alertmanager)
- **Namespace sugerido:** `observabilidad`.
- **Métricas ya expuestas por Plataforma/Aplicación:**
  - `monolito`: `:9090/metrics` (anotación `prometheus.io/scrape: "true"`)
  - `inventario-svc`: `:9091/metrics`
  - `pagos-svc`: `:9092/actuator/prometheus`
  - **Kafka Exporter (Strimzi):** `ticketera-kafka-kafka-exporter.plataforma.svc.cluster.local:9404/metrics`
- **Bootstrap interno de Kafka:** `ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092`
- **Schema Registry interno:** `http://schema-registry.plataforma.svc.cluster.local:8081`

---

## 8. Diagrama de Referencia
- Archivo editable Draw.io: [infraestructura-gcp.drawio](./diagramas/infraestructura-gcp.drawio)
