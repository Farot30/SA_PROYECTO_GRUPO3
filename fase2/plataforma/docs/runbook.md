# Runbook de operacion - Ticketera Fase 2

Guia de diagnostico para fallas tipicas durante operacion y venta flash.
Comandos asumen namespace `aplicacion` salvo indicacion.

**Nota sobre placeholders:** en los comandos de abajo, `<node>`, `<pod>`,
`<secret-name>`, `<release>`, `<revision-anterior>`, `<cluster>` son
placeholders que se sustituyen por el nombre real al ejecutar.
En Windows PowerShell usar `Select-String` en lugar de `grep`.

## 1. Pods de Pagos eliminados en plena venta

**Sintoma:** tasa de exito cae en Grafana; errores 5xx suben; ReservarAsiento con
latencia creciente; logs de Ordenes muestran `circuit breaker OPEN` hacia pagos.

**Diagnostico:**
```bash
kubectl get pods -n aplicacion -l app.kubernetes.io/name=pagos -o wide
kubectl describe pod <pod-pagos> -n aplicacion | tail -30
kubectl logs -n aplicacion -l app.kubernetes.io/name=pagos --tail=100
kubectl get events -n aplicacion --sort-by=.lastTimestamp | tail -20
```

**Que mirar:**
- Si los pods se re-crearon solos (deployment los reemplaza): `kubectl get pods -w`.
- Si quedaron en Pending por falta de recursos: `kubectl describe pod` muestra
  `Insufficient cpu/memory`.
- Logs de Ordenes: buscar `circuitbreaker open` o `deadline exceeded`.

**Mitigacion:**
- Circuit breaker abierto: comportamiento esperado. Ordenes deja la orden en PENDING
  o compensa. Verificar que el bulkhead aislo las llamadas.
- Pods no arrancan: `kubectl rollout restart deployment/ticketera-pagos -n aplicacion`.
- Falta capacidad: `kubectl get hpa -n aplicacion` y confirmar que HPA escala.

**Prevencion:** PodDisruptionBudget minAvailable: 1 + 2 replicas + HPA.

## 2. Nodo drenado

**Sintoma:** `kubectl get nodes` muestra un worker SchedulingDisabled;
pods migrando; pico de latencia durante la migracion.

**Diagnostico:**
```bash
kubectl get nodes
kubectl get pods -n aplicacion -o wide
kubectl drain <node> --ignore-daemonsets --delete-emptydir-data --dry-run=client
```

**Que mirar:**
- `kubectl get pdb -n aplicacion`: PDBs respetando minAvailable.
- `kubectl describe deployment ... | Select-String -Context 0,5 affinity`.

**Mitigacion:**
- Drenar con --delete-emptydir-data para permitir que pods con emptyDir
  (Prometheus) se recreen.
- Confirmar 2 replicas de cada servicio Ready en otros nodos.
- Post-drain: `kubectl uncordon <node>`.

**Prevencion:** antiafinidad (topologyKey kubernetes.io/hostname) + 2+ workers.

## 3. Secret o probe roto

**Sintoma:** pod en CrashLoopBackOff o CreateContainerConfigError;
logs con `secret not found` o `permission denied`.

**Diagnostico:**
```bash
kubectl describe pod <pod> -n aplicacion
kubectl get secret <secret-name> -n aplicacion
kubectl get secret <secret-name> -n aplicacion -o jsonpath='{.data}'
```

**Que mirar:**
- CreateContainerConfigError con `secret X not found` -> Secret no existe o
  esta en otro namespace.
- CrashLoopBackOff con `invalid password` -> secret existe pero valor incorrecto.
- Probe failure: Liveness probe failed: 404 o connection refused.

**Mitigacion:**
```bash
kubectl create secret generic <name> -n aplicacion \
  --from-literal=key=value --dry-run=client -o yaml | kubectl apply -f -
kubectl rollout restart deployment/<name> -n aplicacion
```
- Si es probe HTTP: confirmar path correcto (ej. Pagos /actuator/health vs /healthz).

**Prevencion:** initialDelaySeconds suficiente; startupProbe para Java/Rust.

## 4. Broker de Kafka caido

**Sintoma:** productores con NotLeaderOrFollowerException o timeouts; consumidores
con lag creciente; dashboard tecnico con kafka_consumergroup_lag en aumento.

**Diagnostico:**
```bash
kubectl get kafka -n datos
kubectl get kafkatopic -n datos
kubectl get pods -n datos -l strimzi.io/cluster=<cluster>
kubectl logs -n datos <kafka-pod> --tail=200
kubectl describe kafka <name> -n datos
```

**Que mirar:**
- `kubectl get kafka -n datos` -> Status Ready.
- kafkatopic debe mostrar replicas: 3 (o factor justificado).
- Lag: kafka_consumergroup_lag_sum por consumer group en Prometheus.

**Mitigacion:**
- Strimzi reconecta automaticamente; esperar 30-60s y re-verificar.
- Si un broker persiste caido: `kubectl delete pod <kafka-pod> -n datos` (Strimzi recrea).
- Si es KRaft controller: `kubectl logs` del controller muestra quorum.

**Prevencion:** KafkaTopic con replicas: 3 y min.insync.replicas: 2;
KafkaNodePool con al menos 3 brokers.

## 5. Deploy defectuoso con Helm + rollback

**Sintoma:** tras helm upgrade --install, pods en ImagePullBackOff o
CrashLoopBackOff; readiness falla; tasa de error sube.

**Diagnostico:**
```bash
helm list -n aplicacion
helm history <release> -n aplicacion
helm status <release> -n aplicacion
kubectl get pods -n aplicacion -l app.kubernetes.io/instance=<release>
kubectl describe pod <pod> -n aplicacion | tail -30
```

**Mitigacion (rollback):**
```bash
helm rollback <release> <revision-anterior> -n aplicacion
helm history <release> -n aplicacion | tail -5
kubectl get pods -n aplicacion -l app.kubernetes.io/instance=<release> -w
```

**Que confirmar post-rollback:**
- helm history muestra la nueva revision con STATUS: deployed.
- Pods Ready, endpoints de servicio con IPs.

**Prevencion:** --atomic --wait --timeout 5m en helm upgrade --install
(rollback automatico si falla).

## 6. Latencia inyectada

**Sintoma:** p95/p99 suben en dashboard tecnico; ReservarAsiento supera el
objetivo del ADR-004 (500 ms p95); errores por deadline en logs.

**Diagnostico:**
```bash
kubectl port-forward -n observabilidad svc/prometheus 9090:9090
# Query: histogram_quantile(0.95,
#   sum(rate(http_request_duration_seconds_bucket{endpoint="reservar_asiento"}[1m])) by (le))

# Si hay Chaos Mesh instalado:
kubectl get networkchaos,stresschaos -A
```

**Que mirar:**
- Dashboard tecnico p50/p95/p99 por servicio.
- Logs de Ordenes: deadline exceeded o context deadline exceeded.
- Circuit breaker: si se abrio, Ordenes compensa o deja la orden en PENDING.

**Mitigacion:**
- Timeouts de gRPC configurados (deadline); valor exacto en ADR-002.
- Si es backpressure: max.poll.records limitado en consumidores;
  verificar lag en Kafka.
- HPA: `kubectl get hpa -n aplicacion` y confirmar que escalo.
- Si la latencia es en Pagos: circuit breaker debe abrir y aislar.

**Prevencion:** deadlines en toda llamada gRPC; reintentos solo en idempotentes
con backoff + jitter; circuit breaker + bulkhead.

Write-Host "OK: runbook creado."
```

## Validación

```powershell
# Tamaño y conteo de secciones
(Get-Item plataforma/docs/runbook.md).Length
(Get-Content plataforma/docs/runbook.md | Select-String "^## ").Count
Get-Content plataforma/docs/runbook.md | Select-String "^## "
```

**Esperado:**
- Tamaño ~5500 bytes
- 6 secciones `## 1.` a `## 6.`
- Los nombres: "1. Pods de Pagos...", "2. Nodo drenado", "3. Secret o probe roto", "4. Broker de Kafka caido", "5. Deploy defectuoso con Helm + rollback", "6. Latencia inyectada"

## Aclaración sobre los comandos del runbook

Si en algún momento querés **ejecutar** los comandos del runbook (por ejemplo, durante un simulacro de troubleshooting), tenés que:

1. **Sustituir los placeholders:** `<node>` por el nombre real (`desktop-worker`), `<pod-pagos>` por el pod real (`ticketera-pagos-xxxxx`), etc.
2. **Usar `Select-String` en vez de `grep`:**
   ```powershell
   kubectl get pods -n aplicacion -o wide | Select-String "desktop-worker"
   ```
3. **Para drenar un nodo:**
   ```powershell
   kubectl drain desktop-worker --ignore-daemonsets --delete-emptydir-data --dry-run=client
   ```
   El `<node>` no es parte del comando; es un placeholder que se reemplaza.
