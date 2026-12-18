# Guía de Despliegue — Fase 2 (Ticketera de Conciertos y Eventos)

Guía consolidada para desplegar paso a paso los componentes de la **Fase 2** sobre Kubernetes (`kubeadm` o `kind` para pruebas locales).

> **Estado actual del repositorio:**
> - **Plataforma e Infraestructura (`fase2/plataforma/`):** completa (incluye manifiestos K8s, Strimzi, Envoy, `helm/`, `jenkins/`, `observabilidad/` y `pruebas-carga/`).
> - **Aplicación (`fase2/aplicacion/`):** contiene el código fuente, `Dockerfile`s, scripts SQL y pruebas unitarias de `monolito`, `inventario-svc` y `pagos-svc`.
> - **Documentación Técnica consolidada:** [`fase2/docs/documento-tecnico.md`](docs/documento-tecnico.md) (índice, introducción, diagramas, ADRs, enlace al reporte de venta flash, runbook y conclusiones).

---

## 0. Prerrequisitos

- Clúster Kubernetes funcionando (`kubectl cluster-info`) con `StorageClass` por defecto (por ejemplo `local-path` en `plataforma/bootstrap/storage-local-path.yaml`).
- Si se parte desde cero en VMs con `kubeadm`, ejecutar primero los scripts en `fase2/plataforma/bootstrap/`:
  1. `01-prereqs-nodos.sh` (en todos los nodos)
  2. `02-init-control-plane.sh` (en el control-plane)
  3. `03-join-worker.sh` (en cada worker)
  4. `kubectl apply -f fase2/plataforma/bootstrap/storage-local-path.yaml`

---

## 1. Namespaces y Seguridad de Runtime

Crear los namespaces por capa (`aplicacion`, `datos`, `plataforma`, `observabilidad`) y aplicar los estándares de seguridad (**Pod Security Admission**):

```bash
kubectl apply -f fase2/plataforma/namespaces/namespaces.yaml
kubectl apply -f fase2/plataforma/runtime/security-standards.yaml
```

---

## 2. ConfigMaps y Secrets

1. Aplicar los `ConfigMap` compartidos (`ticketera-platform-config` en `aplicacion` y `postgres-config` en `datos`):
   ```bash
   kubectl apply -f fase2/plataforma/config/configmaps.yaml
   ```

2. Crear `fase2/plataforma/config/secrets.yaml` a partir de la plantilla `secrets.example.yaml` (ignorado por Git en `fase2/.gitignore`) y reemplazar las contraseñas `CAMBIAR_*`:
   ```bash
   cp fase2/plataforma/config/secrets.example.yaml fase2/plataforma/config/secrets.yaml
   # Editar fase2/plataforma/config/secrets.yaml con contraseñas reales
   kubectl apply -f fase2/plataforma/config/secrets.yaml
   ```

---

## 3. Capa de Datos (`PostgreSQL` y `Redis`)

Desplegar los `StatefulSet` con almacenamiento persistente y los scripts de inicialización de bases de datos (`ticketera`, `inventario_db`, `pagos_db`):

```bash
kubectl apply -f fase2/plataforma/datos/postgres-init-configmap.yaml
kubectl apply -f fase2/plataforma/datos/postgres-statefulset.yaml
kubectl apply -f fase2/plataforma/datos/redis-statefulset.yaml

kubectl rollout status statefulset/postgres -n datos --timeout=180s
kubectl rollout status statefulset/redis -n datos --timeout=180s
```

Verificación rápida:
```bash
kubectl exec -n datos postgres-0 -- psql -U ticketera_admin -d ticketera -c "\l"
kubectl exec -n datos redis-0 -- sh -c 'redis-cli -a "$REDIS_PASSWORD" ping'
```

---

## 4. Identidad (`Keycloak`)

Reutiliza el realm exportado de la Fase 1 (`fase1/keycloak/realm-export.json`):

```bash
kubectl create configmap keycloak-realm-config \
  --from-file=realm-export.json=fase1/keycloak/realm-export.json \
  -n plataforma --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f fase2/plataforma/identidad/keycloak.yaml
kubectl rollout status deployment/keycloak -n plataforma --timeout=300s
```

> **Nota para entornos locales (`kind` / pocos recursos):** el primer arranque ejecuta compilación de Quarkus (`QuarkusAugmentor`) + importación del realm y puede superar los 300 s; si el `startupProbe` reinicia el pod, aumenta `failureThreshold` en `fase2/plataforma/identidad/keycloak.yaml`.

Para abrir la consola web de administración en `http://localhost:8080`:
```bash
kubectl port-forward -n plataforma svc/keycloak 8080:8080
```

Verificar endpoint OIDC/JWKS dentro del clúster:
```bash
kubectl run curl-check --rm -it --restart=Never --image=curlimages/curl:8.10.1 -n plataforma -- \
  curl -sf http://keycloak.plataforma.svc.cluster.local:8080/realms/ticketera/protocol/openid-connect/certs
```

---

## 5. Mensajería (`Strimzi Kafka KRaft` y `Schema Registry`)

1. Instalar el operador Strimzi en el namespace `plataforma`:
   ```bash
   kubectl create -f "https://strimzi.io/install/latest?namespace=plataforma" -n plataforma
   kubectl wait --for=condition=Available deployment/strimzi-cluster-operator -n plataforma --timeout=300s
   ```

2. Desplegar los `KafkaNodePool`, el clúster `ticketera-kafka` y los `KafkaTopic`:
   ```bash
   kubectl apply -f fase2/plataforma/kafka/kafka-nodepools.yaml
   kubectl apply -f fase2/plataforma/kafka/kafka-cluster.yaml
   kubectl wait kafka/ticketera-kafka --for=condition=Ready -n plataforma --timeout=300s

   kubectl apply -f fase2/plataforma/kafka/kafka-topics.yaml
   kubectl get kafkatopic -n plataforma
   ```

3. Desplegar `Schema Registry` y registrar los esquemas Avro de Fase 1 (`fase1/contratos/avro`):
   ```bash
   kubectl apply -f fase2/plataforma/kafka/schema-registry.yaml
   kubectl rollout status deployment/schema-registry -n plataforma --timeout=180s

   kubectl create configmap ticketera-avro-schemas \
     --from-file=fase1/contratos/avro \
     -n plataforma --dry-run=client -o yaml | kubectl apply -f -

   kubectl apply -f fase2/plataforma/kafka/avro-init-job.yaml
   kubectl wait --for=condition=complete job/avro-schema-init -n plataforma --timeout=120s
   ```

---

## 6. Gateway Strangler Fig (`Envoy` + `Ingress gRPC`)

```bash
kubectl apply -f fase2/plataforma/gateway/envoy-configmap.yaml
kubectl apply -f fase2/plataforma/gateway/envoy-deployment.yaml
kubectl apply -f fase2/plataforma/gateway/ingress-grpc.yaml
kubectl rollout status deployment/envoy-gateway -n plataforma --timeout=120s
```

---

## 7. Políticas de Alta Disponibilidad y Red

```bash
kubectl apply -f fase2/plataforma/ha/pdb.yaml
kubectl patch deployment schema-registry -n plataforma --patch-file fase2/plataforma/ha/antiaffinity-patch.yaml
kubectl apply -f fase2/plataforma/runtime/network-policies.yaml
```

Auditoría de runtime (requiere `chmod +x` en Linux/WSL):
```bash
./fase2/plataforma/runtime/audit-runtime.sh
```

---

## 8. Capa de Aplicación (`monolito`, `inventario-svc`, `pagos-svc`)

1. **Verificación local (pruebas unitarias):**
   ```bash
   # Monolito (Go)
   cd fase2/aplicacion/monolito && go test ./...

   # Inventario (Rust - requiere protoc instalado)
   cd fase2/aplicacion/inventario-svc && cargo test

   # Pagos (Spring Boot / Java 21)
   cd fase2/aplicacion/pagos-svc && mvn -B test
   ```

2. **Despliegue en Kubernetes:**
   Construir las imágenes desde los `Dockerfile` de cada servicio y desplegarlas en el namespace `aplicacion` usando los charts de **Helm** (ver requisitos de etiquetas, puertos y `securityContext` en `fase2/aplicacion/README.md`).
