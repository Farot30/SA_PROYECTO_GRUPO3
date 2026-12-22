# Helm Charts — Ticketera Producción (Fase 3 / Artifact Registry)

Umbrella chart y subcharts (`monolito`, `inventario`, `pagos`) adaptados para el clúster Kubernetes en **Google Cloud Platform** y las imágenes publicadas por Jenkins en **Artifact Registry**.

## Estructura

| Ruta | Descripción |
| :--- | :--- |
| `ticketera/Chart.yaml` | Umbrella chart v`0.2.0` (`appVersion: "3.0.0"`). |
| `ticketera/values.yaml` | Valores base apuntando a `us-central1-docker.pkg.dev/PROJECT_ID/ticketera-f3`. |
| `ticketera/values-prod.yaml` | Overrides de producción (2 réplicas, HPA activo `2..6`, PDB `minAvailable: 1`). |
| `ticketera/charts/monolito/` | Subchart Go (`monolito`, gRPC `50051`, métricas `9090`). |
| `ticketera/charts/inventario/` | Subchart Rust (`inventario-svc`, gRPC `50052`, métricas `9091`). |
| `ticketera/charts/pagos/` | Subchart Java (`pagos-svc`, gRPC `50053`, métricas `9092`). |

## Cambios clave respecto a Fase 2
- **Imágenes en Artifact Registry:** `image.repository` usa `monolito`, `inventario` y `pagos` (sin prefijo `ticketera/`) para coincidir exactamente con `${REGISTRY}/<servicio>:<tag>` publicado por Kaniko en Jenkins.
- **Alta disponibilidad:** `podAntiAffinity` preferida por `kubernetes.io/hostname` para distribuir réplicas entre nodos worker.
- **Observabilidad:** anotaciones `prometheus.io/scrape`, `prometheus.io/path` y `prometheus.io/port` habilitadas en cada pod.
- **Pull opcional con Secret:** soporte para `global.imagePullSecrets` en caso de no usar autenticación automática de la Service Account del nodo.
- **Sin secretos en el repositorio:** se referencian `ticketera-platform-config` y `ticketera-app-secrets`, creados en el clúster fuera de Git.

## Validación y despliegue

```bash
# Lint y render local
helm lint fase3/plataforma/helm/ticketera -f fase3/plataforma/helm/ticketera/values-prod.yaml
helm template ticketera fase3/plataforma/helm/ticketera \
  -f fase3/plataforma/helm/ticketera/values-prod.yaml \
  --set global.registry="us-central1-docker.pkg.dev/<PROJECT_ID>/ticketera-f3" \
  --set global.imageTag="<GIT_COMMIT_SHORT>"

# Despliegue a producción
helm upgrade --install ticketera fase3/plataforma/helm/ticketera \
  -n aplicacion --create-namespace \
  -f fase3/plataforma/helm/ticketera/values-prod.yaml \
  --atomic --timeout 5m \
  --set global.registry="us-central1-docker.pkg.dev/<PROJECT_ID>/ticketera-f3" \
  --set global.imageTag="<GIT_COMMIT_SHORT>"

# Rollback manual
helm history ticketera -n aplicacion
helm rollback ticketera <REVISION> -n aplicacion
```

## Integración con Jenkins
Una vez fusionada esta rama en `develop`, ejecuta el pipeline `ticketera-fase3` usando el parámetro:
```text
HELM_CHART_PATH = fase3/plataforma/helm/ticketera
```
