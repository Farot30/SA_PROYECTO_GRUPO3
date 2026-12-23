# Jenkins — CI/CD en Kubernetes con Artifact Registry y Helm (Fase 3)

Pipeline declarativo de integración y entrega continua para la Ticketera en **Google Cloud Platform**, usando agentes dinámicos en Kubernetes, **Kaniko** hacia **Artifact Registry** y despliegues con **Helm** sin secretos en el repositorio.

## Archivos

| Archivo | Función |
| :--- | :--- |
| `Dockerfile` | Imagen custom `jenkins/jenkins:lts-jdk21` con plugins (`workflow-aggregator`, `kubernetes`, `git`, `credentials-binding`, `pipeline-stage-view`, `timestamper`). |
| `init-configure.groovy` | Configura usuario administrador (desde variables de entorno), nube Kubernetes (`plataforma`) y el job `ticketera-fase3`. Sin contraseñas quemadas. |
| `rbac.yaml` | `ServiceAccount`, `Role` y `RoleBinding` (`jenkins-agent`) en el namespace `plataforma`. |
| `secret-admin.yaml.example` | Plantilla del `Secret` de administrador (`secret-admin.yaml` está ignorado por Git). |
| `jenkins-deployment.yaml` | `Deployment` (usuario no root, probes, límites) y `Service` (`ClusterIP` en `8080` y `50000`). |
| `agent-pod.yaml` | Pod de agente efímero con contenedores `golang`, `rust`, `maven`, `kaniko`, `helm` y `git`. |
| `Jenkinsfile` | Pipeline CI/CD: Checkout, tests Go/Rust/Java, build & push a Artifact Registry con Kaniko, `helm lint`/`template`, `helm upgrade --install --atomic` y verificación. |

## Seguridad (cero secretos en el repositorio)

- La contraseña de administrador se lee desde el Secret de Kubernetes **`jenkins-admin-secret`** (`JENKINS_ADMIN_USER` / `JENKINS_ADMIN_PASSWORD`).
- **Autenticación sin llaves JSON hacia Artifact Registry:** debido a la política `constraints/iam.disableServiceAccountKeyCreation` de GCP, los agentes Kaniko se autentican automáticamente mediante el **GCE Metadata Server** usando la Service Account de las VMs (`ticketera-f3-nodes-sa` con rol `roles/artifactregistry.writer`) y `{"credHelpers":{"us-central1-docker.pkg.dev":"gcr"}}`.
- En **Manage Jenkins → Credentials** solo se requiere:
  1. **`kubeconfig-prod`** (*Secret file*): `kubeconfig.yaml` generado por Ansible para el clúster de producción.
  2. **`kubeconfig-staging`** (*Secret file*, opcional): solo si usas el entorno `staging`.

## Despliegue en el clúster

### 1. Construir y publicar la imagen de Jenkins en Artifact Registry

```bash
export PROJECT_ID="tu-gcp-project-id"
export REGION="us-central1"
export REGISTRY="${REGION}-docker.pkg.dev/${PROJECT_ID}/ticketera-f3"

gcloud auth configure-docker "${REGION}-docker.pkg.dev"

docker build -t "${REGISTRY}/jenkins:fase3" fase3/plataforma/jenkins
docker push "${REGISTRY}/jenkins:fase3"
```

### 2. Crear namespace, Secret y aplicar manifiestos

```bash
kubectl create namespace plataforma --dry-run=client -o yaml | kubectl apply -f -

# Opción recomendada: crear el Secret directamente (sin archivo local)
kubectl create secret generic jenkins-admin-secret -n plataforma \
  --from-literal=username=admin \
  --from-literal=password='CAMBIA_ESTA_CONTRASENA_SEGURA'

kubectl apply -f fase3/plataforma/jenkins/rbac.yaml

# Antes de aplicar, reemplaza PROJECT_ID en jenkins-deployment.yaml por tu proyecto real
kubectl apply -f fase3/plataforma/jenkins/jenkins-deployment.yaml
kubectl rollout status deployment/jenkins -n plataforma
```

> **Persistencia:** `jenkins-deployment.yaml` usa `emptyDir` por defecto para no quedar en `Pending` en clústeres `kubeadm` sin `StorageClass`. Si ya instalaste un provisioner (p. ej. `local-path` o GCE PD CSI), cámbialo por un `PersistentVolumeClaim` (`ReadWriteOnce`, `5Gi`) para conservar el historial de ejecuciones.

### 3. Acceder a Jenkins y cargar credenciales

```bash
kubectl port-forward -n plataforma svc/jenkins 8080:8080
```

Abre `http://localhost:8080`, inicia sesión con el usuario/contraseña de `jenkins-admin-secret` y crea únicamente la credencial `kubeconfig-prod` (*Secret file*). Para Artifact Registry no hace falta credencial JSON porque Kaniko usa el GCE Metadata Server de las VMs (`ticketera-f3-nodes-sa`).

### 4. Ejecutar el pipeline `ticketera-fase3`

Parámetros principales:
- **`REGISTRY`**: `us-central1-docker.pkg.dev/<PROJECT_ID>/ticketera-f3` (output `artifact_registry_url` de Terraform).
- **`DEPLOY_ENV`**: `none` (solo CI), `staging` o `prod`.
- **`BASE_DIR`**: `fase2` (por defecto) o `fase3` cuando el código se consolide allí.
- **`HELM_CHART_PATH`**: `fase3/plataforma/helm/ticketera` (por defecto).

> **Rollback rápido si un despliegue falla:** `helm upgrade --install` usa `--atomic`, así que Helm revierte automáticamente si los pods no quedan saludables. También puedes revertir manualmente con `helm rollback ticketera <REVISION> -n aplicacion`.

## Nota sobre build contexts de Dockerfiles

El `Jenkinsfile` respeta el contexto que espera cada `Dockerfile`:
- `monolito`: `${BASE_DIR}/aplicacion/monolito`
- `inventario-svc`: `${BASE_DIR}` (requiere `contratos/`)
- `pagos-svc`: `${BASE_DIR}` (requiere `contratos/`)
