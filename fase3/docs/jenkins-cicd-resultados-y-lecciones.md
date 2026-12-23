# Jenkins CI/CD — Resultados en Producción y Errores Resueltos (Fase 3)

Documentación de la puesta en marcha de **Jenkins en Kubernetes**, el pipeline declarativo **`ticketera-fase3`**, el despliegue continuo con **Helm** hacia **Artifact Registry** (sin llaves JSON) y el registro de todos los errores reales encontrados y corregidos.

---

## 1. Qué se Logró (Build `#10` — `SUCCESS`)

- **Pipeline:** `ticketera-fase3` (build **`#10`**, resultado **`SUCCESS`**, tag **`18fecf0`**).
- **Agentes efímeros en Kubernetes:** pod multi-contenedor (`golang:1.24`, `rust:1.90`, `maven:3.9-eclipse-temurin-21`, `kaniko:v1.23.2-debug`, `alpine/helm:3.14.0`, `alpine/git`) creado dinámicamente en `plataforma` y destruido al finalizar.
- **Pruebas automatizadas ejecutadas en verde:**
  - `Test Go (Monolito)`: `go test ./...` y `go build -buildvcs=false ./cmd/monolito`.
  - `Test Rust (Inventario)`: `cargo test --locked` con `protobuf-compiler` (`protoc`).
  - `Test Java (Pagos)`: `mvn -B test` y `mvn -B -DskipTests package`.
- **Imágenes publicadas en Artifact Registry sin llaves JSON:**
  - `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/jenkins:fase3`
  - `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/monolito:18fecf0`
  - `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/inventario:18fecf0`
  - `us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera/pagos:18fecf0`
- **Despliegue continuo con Helm (`--atomic --timeout 5m`):**
  - Release: `ticketera` · Chart: `ticketera-0.2.0` · `appVersion: 3.0.0` · Revisión: `1` · Estado: `deployed`.
  - Namespace `aplicacion`: **6/6 pods `1/1 Running` con `0` reinicios**:
    - `monolito`: 2 réplicas + `Service` (`50051/8080/9090`) + `PDB (minAvailable: 1)`.
    - `inventario-svc`: 2 réplicas + `Service` (`50052/8081/9091`) + `PDB (minAvailable: 1)`.
    - `pagos-svc`: 2 réplicas + `Service` (`50053/8082/9092`) + `PDB (minAvailable: 1)`.

---

## 2. Registro de Errores Encontrados y Soluciones Aplicadas

| # | Componente / Build | Error real observado | Causa raíz | Solución aplicada (código / infraestructura) |
| :-: | :--- | :--- | :--- | :--- |
| **1** | GCP IAM (`sa-key`) | `FAILED_PRECONDITION: constraints/iam.disableServiceAccountKeyCreation` | Política de organización de GCP bloquea creación de llaves JSON de Service Account. | Se asignó `roles/artifactregistry.writer` a la SA de las VMs (`ticketera-f3-nodes-sa` en `iam.tf`) y Kaniko usa `{"credHelpers":{"us-central1-docker.pkg.dev":"gcr"}}` contra el **GCE Metadata Server** (cero llaves JSON). |
| **2** | Pull en `kubeadm` (`jenkins`) | `ImagePullBackOff` (`403 Forbidden: failed to fetch anonymous token`) | Un clúster `kubeadm` autogestionado no trae el credential provider de GKE para Artifact Registry privado. | Se desplegó [`gar-token-refresher.yaml`](../plataforma/jenkins/gar-token-refresher.yaml) (`CronJob` cada 25 min con `alpine/k8s:1.31.4`) que obtiene un token temporal del GCE Metadata Server y actualiza `gar-pull-secret` en `plataforma` y `aplicacion`. |
| **3** | `gar-token-refresher` | `wget: command not found` en `bitnami/kubectl:latest` | La imagen `bitnami/kubectl` no incluye `wget` ni `jq`. | Se migró el `CronJob` a `alpine/k8s:1.31.4` usando `curl -sf -H "Metadata-Flavor: Google"` + `jq -r '.access_token'`. |
| **4** | Jenkins builds `#1` y `#2` | `fatal: could not read Username for 'https://github.com': terminal prompts disabled` | El repositorio `SA_PROYECTO_GRUPO3` es privado y el job `ticketera-fase3` no tenía credencial GitHub vinculada. | Se creó una credencial *Username with password* (PAT read-only) en Jenkins y se asoció en el SCM de `ticketera-fase3`. |
| **5** | Jenkins build `#3` | `Pod [Pending][Unschedulable]: 2 Insufficient cpu` | `agent-pod.yaml` sumaba `950m` de CPU `requests` entre 6 contenedores secuenciales, excediendo la CPU libre por worker (`e2-standard-2`). | Se redujeron los `requests` en [`agent-pod.yaml`](../plataforma/jenkins/agent-pod.yaml) a **`250m` CPU total** manteniendo `limits` altos (`1500m`) porque los contenedores corren en serie. |
| **6** | Jenkins build `#4` | `Expected HTTP 101 response but was '403 Forbidden'` (`Failed to start websocket connection`) | En **Kubernetes 1.31**, `pods/exec` por WebSocket exige verbo `get` además de `create`. | Se agregó `"get"` a `pods/exec` en [`rbac.yaml`](../plataforma/jenkins/rbac.yaml) (`verbs: ["create", "get"]`). |
| **7** | Jenkins build `#5` | `fatal: detected dubious ownership in repository at '/home/jenkins/agent/workspace/ticketera-fase3'` | El contenedor `alpine/git` corre como UID `0` sobre el workspace creado por `jnlp` (UID `1000`). | Se agregó `git config --global --add safe.directory '*'` antes de `git rev-parse --short HEAD` en [`Jenkinsfile`](../plataforma/jenkins/Jenkinsfile). |
| **8** | Jenkins build `#6` | `Container [golang] terminated [OOMKilled]` | El límite de memoria del contenedor `golang` era `512Mi` (`1Gi` en Rust/Maven/Kaniko), insuficiente al compilar dependencias. | Se subieron `limits.memory` en [`agent-pod.yaml`](../plataforma/jenkins/agent-pod.yaml) (`golang: 2Gi`, `rust: 3Gi`, `maven: 2Gi`, `kaniko: 4Gi`) manteniendo `requests` bajos. |
| **9** | Jenkins build `#7` | `go build`: `error obtaining VCS status: exit status 128` | `go build` consulta `.git` para estampar VCS y falla por el mismo ownership entre UIDs. | Se cambió a `go build -buildvcs=false ./cmd/monolito` en [`Jenkinsfile`](../plataforma/jenkins/Jenkinsfile) y se añadió `protobuf-compiler` (`protoc`) para `Test Rust`. |
| **10** | Jenkins build `#8` | `Container [kaniko] terminated [OOMKilled]` al empaquetar `inventario` | `cargo test` dejaba ~1.5 GB en `target/` dentro del workspace y Kaniko intentaba copiar y hacer snapshot de todo `target/` en RAM. | Se agregó `rm -rf target` al finalizar `Test Rust` y `Test Java`, más flags `--cleanup --snapshot-mode=redo --use-new-run` en `/kaniko/executor`. |
| **11** | Jenkins build `#9` | `protobuf-maven-plugin: Protoc invocation failed` en `pagos-svc/Dockerfile` | El stage `builder` usaba `maven:3.9-eclipse-temurin-21-alpine` (musl), incompatible con el binario `protoc` (glibc) descargado por Maven. | Se cambió el stage `builder` de [`pagos-svc/Dockerfile`](../../fase2/aplicacion/pagos-svc/Dockerfile) a `maven:3.9-eclipse-temurin-21` (Debian/glibc), manteniendo el runtime ligero `eclipse-temurin:21-jre-alpine`. |

---

## 3. Comandos de Verificación Rápida (con VMs encendidas)

```bash
export KUBECONFIG="$(pwd)/fase3/plataforma/ansible/kubeconfig.yaml"

# Ver pods, servicios y PDBs desplegados por Helm
kubectl get pods,svc,pdb -n aplicacion

# Ver historial de releases de Helm y probar rollback si se requiere
helm history ticketera -n aplicacion

# Ver imágenes publicadas en Artifact Registry
gcloud artifacts docker images list \
  us-central1-docker.pkg.dev/project-f5fd43b0-c7aa-47ec-89f/ticketera \
  --include-tags --project=project-f5fd43b0-c7aa-47ec-89f
```
