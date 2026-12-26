# Jenkins — Construcción y Publicación de Imagen en Artifact Registry (Fase 3)

Registro de la construcción y publicación de la imagen custom de **Jenkins (`jenkins:fase3`)** ejecutada directamente sobre las VMs de Google Cloud (vía **Kaniko** en el clúster Kubernetes) y los ajustes de seguridad sin llaves JSON.

---

## 1. Imagen Publicada y Verificada en Artifact Registry

| Campo | Valor |
| :--- | :--- |
| **Imagen** | `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/jenkins:fase3` |
| **Digest (SHA-256)** | `sha256:398ae026ee4f9fe3856b1eabb5c0488fe40c3bec3290ab5f19acb29a8398f369` |
| **Tamaño** | `339.7 MB` (339,757,537 bytes) |
| **Caché de capas** | `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/jenkins/cache` |
| **Base** | `jenkins/jenkins:lts-jdk21` |
| **Plugins preinstalados** | `workflow-aggregator`, `kubernetes`, `git`, `credentials-binding`, `pipeline-stage-view`, `timestamper` |
| **Init script incluido** | `init-configure.groovy` → `/usr/share/jenkins/ref/init.groovy.d/01-configure.groovy` |

---

## 2. Cómo se Construyó en las VMs sin Llaves JSON

Debido a la política de organización **`constraints/iam.disableServiceAccountKeyCreation`** en GCP, no se generan ni almacenan llaves JSON de Service Account:

1. **IAM (`fase3/plataforma/terraform/iam.tf`):**
   - Se actualizó el rol de la Service Account de los nodos (`ticketera-f3-nodes-sa@project-f5fd43b0-c7aa-47ec-89f.iam.gserviceaccount.com`) a **`roles/artifactregistry.writer`** mediante `terraform apply`.
   - Esto permite tanto el `pull` de imágenes por `containerd` como el `push` desde pods **Kaniko** (build inicial y agentes del `Jenkinsfile`) autenticándose vía **GCE Metadata Server**.
2. **Build en el clúster (Job temporal de Kaniko):**
   - Se montaron `Dockerfile` e `init-configure.groovy` desde un `ConfigMap` temporal (`jenkins-build-ctx`) y un `config.json` con `{"credHelpers":{"us-central1-docker.pkg.dev":"gcr"}}` (`kaniko-ar-config`).
   - El Job `build-jenkins-image` (`gcr.io/kaniko-project/executor:v1.23.2`) construyó y publicó la imagen en **57 segundos** y luego se limpiaron el Job y los ConfigMaps temporales.
3. **Actualización de manifiestos de Jenkins:**
   - [`jenkins-deployment.yaml`](../plataforma/jenkins/jenkins-deployment.yaml): actualizado para apuntar a `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/jenkins:fase3`.
   - [`Jenkinsfile`](../plataforma/jenkins/Jenkinsfile): actualizado con `REGISTRY` por defecto hacia `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera` y autenticación automática de Kaniko mediante `credHelpers: gcr` (sin requerir credencial `gcp-artifact-registry-sa`).

---

## 3. Verificación en Artifact Registry

```bash
gcloud artifacts docker images list \
  us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera \
  --include-tags \
  --project=project-f5fd43b0-c7aa-47ec-89f
```

---

## 4. Siguiente Paso: Desplegar Jenkins en el Clúster

```bash
export KUBECONFIG="$(pwd)/fase3/plataforma/ansible/kubeconfig.yaml"

# 1. Crear el Secret de administrador (fuera de Git)
kubectl create secret generic jenkins-admin-secret -n plataforma \
  --from-literal=username=admin \
  --from-literal=password='CAMBIA_ESTA_CONTRASENA_SEGURA'

# 2. Aplicar RBAC y Deployment de Jenkins
kubectl apply -f fase3/plataforma/jenkins/rbac.yaml
kubectl apply -f fase3/plataforma/jenkins/jenkins-deployment.yaml
kubectl rollout status deployment/jenkins -n plataforma

# 3. Acceder a la UI y cargar únicamente la credencial 'kubeconfig-prod' (Secret file)
kubectl port-forward -n plataforma svc/jenkins 8080:8080
```
