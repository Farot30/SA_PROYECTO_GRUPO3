# Terraform — Infraestructura GCP (Fase 3)

Aprovisionamiento de la infraestructura de la Ticketera en **Google Cloud Platform (prueba gratuita)** sin pasos manuales.

## Qué crea este stack

| Archivo | Recursos |
| :--- | :--- |
| `versions.tf` | Versión mínima de Terraform (`>= 1.5.0`) y providers `google` / `local`. |
| `backend.tf` | Backend remoto en **Cloud Storage (GCS)** parametrizado vía `backend.hcl`. |
| `apis.tf` | Habilita `compute`, `artifactregistry`, `iam`, `cloudresourcemanager` y `storage`. |
| `network.tf` | VPC dedicada, subred privada (`10.20.0.0/24`) e IP estática pública para Ingress/`sslip.io`. |
| `firewall.tf` | Reglas mínimas: interno (subred), SSH (`22`), API K8s (`6443`) restringidos y HTTP/HTTPS (`80/443`) público solo hacia `k8s-ingress`. |
| `registry.tf` | Repositorio Docker en **Artifact Registry**. |
| `iam.tf` | Service Accounts con mínimo privilegio para nodos (`artifactregistry.writer` para pull + Kaniko sin llaves JSON), Jenkins y `ticketeraVmOperator`. Sin llaves JSON en el estado. |
| `compute.tf` | VMs Ubuntu 22.04 LTS (`control-plane` + `workers`) y generación automática de `../ansible/inventory.ini`. |
| `billing.tf` | Doble presupuesto (**$2 netos** + **$70 brutos** de Google Developer Program) conectado por **Pub/Sub** a una **Cloud Function** que apaga todas las VMs (y opcionalmente desvincula facturación si `auto_disable_billing = true`). |
| `functions/kill_switch/` | Cloud Function en Python 3.12 que detiene todas las VMs `RUNNING` al alcanzar el 95% de los $70 brutos o el 50% ($1) de los $2 netos. |
| `outputs.tf` | IP pública estática, sugerencia `sslip.io`, IPs de nodos, URL de Artifact Registry y correos de SAs. |

## Validación local (sin Google Cloud)

```bash
cd fase3/plataforma/terraform
terraform fmt -check -recursive
terraform init -backend=false
terraform validate
```

## Uso con Google Cloud activo

### 1. Crear el bucket del estado remoto (una sola vez)

```bash
export PROJECT_ID="tu-gcp-project-id"
export BUCKET="${PROJECT_ID}-tfstate"

gcloud storage buckets create "gs://${BUCKET}" \
  --project="${PROJECT_ID}" \
  --location="us-central1" \
  --uniform-bucket-level-access

gcloud storage buckets update "gs://${BUCKET}" --versioning
```

### 2. Preparar archivos locales (ignorados por Git)

```bash
cp backend.hcl.example backend.hcl
cp terraform.tfvars.example terraform.tfvars
# Editar ambos archivos con PROJECT_ID, bucket, tu IP /32 y llave pública SSH.
```

### 3. Inicializar, planificar y aplicar

```bash
terraform init -backend-config=backend.hcl
terraform plan -out=tfplan
terraform apply tfplan
```

> **Presupuesto y costos:** apaga las VMs fuera de las sesiones de trabajo y calificación:
> ```bash
> gcloud compute instances stop $(gcloud compute instances list --filter="labels.project=ticketera-f3" --format="value(name)") --zone=us-central1-a
> ```
> Para encenderlas de nuevo usa `gcloud compute instances start`.

### 4. Troubleshooting — Drift de Terraform (firewall modificado a mano)

Si alguien altera una regla de firewall manualmente en la consola de GCP:

```bash
# Detectar el drift sin cambiar nada
terraform plan

# Corregir devolviendo la regla al estado declarado en código
terraform apply
```

### 5. Limpieza post-calificación

```bash
terraform destroy
```
