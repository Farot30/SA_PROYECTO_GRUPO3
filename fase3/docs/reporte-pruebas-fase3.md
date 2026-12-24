# Reporte de Pruebas Integrales — Fase 3

**Fecha de ejecución:** 2026-12-24  
**Proyecto GCP:** `project-f5fd43b0-c7aa-47ec-89f` (`us-central1-a`)  
**IP Estática / Dominio base:** `34.173.247.9` / `*.34.173.247.9.sslip.io`  
**Rama evaluada:** `develop` (HEAD `2e5a15f`)

---

## 1. Resumen Ejecutivo

| Sección | Prueba | Estado | Hallazgo principal |
| :--- | :--- | :---: | :--- |
| **1. Bloqueantes** | Esquemas y tablas en PostgreSQL | **PASS** | Todas las tablas existen (`ticketera`, `inventario_db` con 1,010 asientos, `pagos_db`). |
| **1. Bloqueantes** | Credenciales y estado de `pagos-svc` | **PASS** | `2/2` pods `Running` y `Ready` sin errores de autenticación. |
| **1. Bloqueantes** | Sincronización de Terraform | **PARCIAL** | Cambios en `compute.tf`, `iam.tf` y `variables.tf` ya están aplicados en GCP, pero sin commit en Git. |
| **2. Plataforma** | Terraform sin drift | **PASS** | 0 drift en VPC, firewall, VMs, IAM, Artifact Registry e IP estática. |
| **2. Plataforma** | Estado de K8s, Strimzi/Kafka y Jenkins | **PASS** | 3 nodos `Ready`, Kafka 3 brokers + 3 controllers + Schema Registry + Jenkins `Ready`. |
| **2. Plataforma** | Costos y presupuestos GCP | **PARCIAL** | Presupuestos de $2 y $15 USD activos con Pub/Sub; falta adjuntar captura web de créditos en `documento-tecnico.md`. |
| **2. Plataforma** | Sin secretos en el repositorio | **PASS** | 0 credenciales reales rastreadas en Git (solo plantillas `.example`). |
| **3. Aplicación** | HTTPS/TLS en los 4 dominios | **PASS** | `app`, `api`, `auth` y `mlflow` con certificado Let's Encrypt válido (`SSL:0`). |
| **3. Aplicación** | E2E Keycloak PKCE + Envoy gRPC-Web + Saga + QR | **PASS** | Login PKCE (`comprador1` y `staff1`), `ListarEventos`, `ObtenerDisponibilidad`, `ReservarAsiento`, `CrearOrden` y Saga Kafka completada con emisión de QR (`TICKET|...`). |
| **3. Aplicación** | Validación idempotente de QR (`ValidarBoleto`) | **FAIL** | `grpc-status=12: unknown method ValidarBoleto`. La imagen desplegada (`monolito:18fecf0`) es anterior a PR #30 y PR #33. |
| **3. Aplicación** | Detector RCF + MLflow | **FAIL** | `detector-rcf` expone métricas en `:9095`, pero el experimento `ticketera-detector-rcf` en MLflow tiene **0 runs** (se agotaron los 5 reintentos mientras MLflow arrancaba). |
| **4. Operación** | Métricas Prometheus (`up=1`, p95 sin `NaN`) | **PASS** | Targets `up=1`, `ticketera_grpc_requests_total` con series reales y p95 = `340.8 ms` (sin `NaN`). |
| **4. Operación** | Logs Loki + Promtail (`nivel`, `correlation_id`, `trace_id`) | **PARCIAL** | `nivel` y `correlation_id` funcionan (`e2e-fase3-1798148814` encontrado en `monolito` y `pagos`), pero falta `trace_id` y logs JSON en `pagos-svc` porque corre imagen vieja `18fecf0`. |
| **4. Operación** | Trazas distribuidas OpenTelemetry + Jaeger | **FAIL** | Jaeger solo reporta `jaeger-all-in-one` (0 trazas de `monolito`, `inventario-svc`, `pagos-svc`) por imagen vieja `18fecf0`. |
| **4. Operación** | Correlación y dashboards en Grafana | **PASS** | 3 datasources correlacionados (`Prometheus`, `Loki`, `Jaeger`) y 3 dashboards aprovisionados (`negocio`, `tecnico`, `slos-y-rcf`). |
| **4. Operación** | Alertmanager (5 reglas + canal webhook) | **FAIL** | Las 5 reglas están cargadas en Prometheus, pero Alertmanager corre con `default-receiver` vacío (ignora `alertmanagerFiles:` en chart v31.3.1). |
| **5. Troubleshooting** | Escenario 1: VM apagada en GCP | **PASS** | `ticketera-f3-worker-1` detectado `NotReady` al detenerse; recuperación validada con `vm-start.ps1`. |
| **5. Troubleshooting** | Escenario 2: Secret TLS borrado | **PASS** | Al borrar `tls-app-ticketera`, `cert-manager` reemitió el certificado en 5 s (`HTTP:200 SSL:0`). |
| **5. Troubleshooting** | Escenario 3: `redirect_uri` de Keycloak | **PASS** | Reproducido `HTTP 400 Invalid parameter: redirect_uri` con URI no autorizada. |
| **5. Troubleshooting** | Escenario 4: Inyección de errores → `AnomaliaDetectadaRCF` | **FAIL** | 40/40 errores inyectados (`ticketera_rcf_tasa_errores = 1`), pero el puntaje quedó en `0.275` (< `8.0`) porque el bosque en vivo arranca vacío sin la línea base. |
| **5. Troubleshooting** | Escenario 5: Drift de firewall en Terraform | **PASS** | Cambio manual detectado con `terraform plan` y revertido en 12 s con `terraform apply`. |

---

## 2. Detalle de Evidencia por Sección

### Sección 1: Pruebas bloqueantes previas
- **PostgreSQL (`datos/postgres-0`):**
  - `ticketera`: `catalogo.eventos`, `catalogo.zonas`, `notificaciones.boletos`, `notificaciones.outbox`, `ordenes.ordenes`, `ordenes.outbox`.
  - `inventario_db`: `inventario.asientos` (`1010` filas), `inventario.reservas`, `inventario.outbox`.
  - `pagos_db`: `pagos.pagos`, `pagos.outbox`.
- **`pagos-svc`:** Ambos pods (`pagos-svc-5449486c9-4qnmw` y `pagos-svc-5449486c9-vspg4`) llegaron a `1/1 Running` escuchando gRPC en `:50053` y consumiendo Kafka (`ticketera-pagos` estabilizado con 2 miembros). No se presentaron errores de `password authentication failed`.
- **Terraform local vs remoto:** Hay cambios sin commit en `fase3/plataforma/terraform/compute.tf`, `iam.tf` y `variables.tf` (`additional_ssh_public_keys` y `teammates_ar_reader`), los cuales ya están aplicados en GCP.

### Sección 2: Plataforma (IaC, Kubernetes y CI/CD)
- **Terraform plan:** 0 drift real en infraestructura. Solo muestra 2 diffs cosméticos en `google_billing_budget` (GCP normaliza `project_id` a número de proyecto `371311684756`) y `local_file.ansible_inventory` cuando las VMs están apagadas.
- **Clúster K8s:** `ticketera-f3-cp-0`, `ticketera-f3-worker-0`, `ticketera-f3-worker-1` (`v1.31.14`, `containerd 2.4.3`) todos `Ready`.
- **Strimzi / Kafka:** `ticketera-kafka` (`4.4.0`) `Ready=True`, 6 tópicos `Ready=True`, Schema Registry `2/2`, `kafka-exporter` `1/1`.
- **Jenkins:** `jenkins-6db944d459-7mwnt` `1/1 Running`.
- **Presupuestos GCP:** `ticketera-f3-net-cost-2usd-prod` ($2 USD) y `ticketera-f3-credits-15usd-prod` ($15 USD) activos en cuenta `011A58-B0E717-84747F` con Pub/Sub `ticketera-f3-budget-alerts`.
- **Auditoría de secretos:** Sin archivos `.tfvars`, `.env`, llaves privadas ni webhooks reales en Git.

### Sección 3: Aplicación (Borde, E2E PKCE, QR y RCF/MLflow)
- **Certificados TLS:** Los 4 `Certificate` (`tls-app-ticketera`, `tls-api-ticketera`, `tls-auth-ticketera`, `tls-mlflow-ticketera`) están `READY=True` con `SSL:0`.
- **Flujo E2E ejecutado (`correlation_id=e2e-fase3-1798148814`):**
  1. Login Authorization Code + PKCE (`S256`) en `https://auth.34.173.247.9.sslip.io` para `comprador1` y `staff1`: **OK** (JWT de 1,529 bytes).
  2. `ListarEventos` vía Envoy gRPC-Web (`https://api.34.173.247.9.sslip.io`): **OK** (`evt-estadio-2026`, `evt-flash-2026`).
  3. `ObtenerDisponibilidad(evt-flash-2026)`: **OK** (`1000` asientos `DISPONIBLE`).
  4. `ReservarAsiento(asiento-flash-1)`: **OK** (`reserva_id=eb3508cf-2c99-4ee3-b1e8-e5fb3750fa45`, estado `ACTIVA`).
  5. `CrearOrden`: **OK** (`orden_id=f1b4d4a9-622f-49dc-9047-3c3257944165`, estado inicial `PENDIENTE_PAGO`).
  6. Saga Kafka (`ConsultarOrden` en poll #4): **OK** → estado `COMPLETADA`, QR emitido: `TICKET|2f5bc995-7b08-4dbf-92c5-514ee31e4fda|ORD:f1...`.
  7. `ValidarBoleto` #1 y #2 (`staff1`): **FAIL** → `grpc-status=12: unknown method ValidarBoleto for service ticketera.v1.TicketeraService`.
- **Imágenes desplegadas actualmente en `aplicacion`:**
  - `monolito`: `.../monolito:18fecf0` *(desactualizada)*
  - `inventario-svc`: `.../inventario:18fecf0` *(desactualizada)*
  - `pagos-svc`: `.../pagos:18fecf0` *(desactualizada)*
  - `cliente-web`: `.../cliente-web:fase3`
  - `detector-rcf`: `.../detector-rcf:fase3`
- **MLflow y RCF:**
  - Experimento `ticketera-detector-rcf` (`experiment_id=1`) existe en `https://mlflow.34.173.247.9.sslip.io`, pero `runs/search` devolvió `Runs count: 0`.
  - En los logs de `detector-rcf` se observó: `"Se agotaron los reintentos para registrar calibracion en MLflow"` (5 intentos × 10 s = 50 s mientras `mlflow` sufría reinicios por `livenessProbe` en arranque en frío).

### Sección 4: Operación (Observabilidad, SLOs y Alertas)
- **Prometheus:** Targets `up=1` para `monolito`, `inventario-svc`, `pagos-svc`, `detector-rcf`, `kafka-exporter`, `node-exporter` y nodos K8s. Consultas con datos reales:
  - `ticketera_grpc_requests_total`: 8 series activas.
  - `histogram_quantile(0.95, ...)`: `0.3408 s` (`340.8 ms`).
  - `kafka_consumergroup_lag`: 12 series activas.
  - *Detalle menor:* `detector-rcf` se scrapea por duplicado (`kubernetes-pods` y `kubernetes-service-endpoints`).
- **Loki + Promtail:** Etiquetas activas `["app","container","correlation_id","filename","namespace","nivel","pod","service_name","stream"]`. La búsqueda `{namespace="aplicacion"} |= "e2e-fase3-1798148814"` devolvió logs de `monolito` (JSON con `correlation_id` como etiqueta) y `pagos-svc` (texto plano porque corre imagen `18fecf0`).
- **Jaeger:** `GET /api/services` devolvió únicamente `["jaeger-all-in-one"]`. No llegaron trazas de los microservicios porque las imágenes `18fecf0` no incluyen la instrumentación OpenTelemetry agregada en PR #33.
- **Grafana:** Saludable (`v11.2.0`), 3 datasources correlacionados (`Prometheus`, `Loki` → `Jaeger` por `trace_id`, `Jaeger` → `Loki` por `tracesToLogsV2`) y 3 dashboards cargados (`ticketera-negocio`, `ticketera-tecnico`, `ticketera-slos-rcf`).
- **Alertmanager:** Las 5 reglas de `alerting_rules.yml` están cargadas en Prometheus (`AnomaliaDetectadaRCF`, `ServicioCriticoCaido`, `KafkaConsumerLagAlto`, `DisponibilidadCompraSloEnRiesgo`, `LatenciaReservaSloExcedida`), pero la configuración efectiva de Alertmanager (`GET /api/v2/status`) tiene únicamente `receiver: default-receiver` sin `webhook_configs`.

### Sección 5: Ensayo de los 5 escenarios de troubleshooting
1. **VM apagada en GCP (PASS):** Al detener `ticketera-f3-worker-1`, `kubectl get nodes` reportó `ticketera-f3-worker-1 NotReady`. El encendido masivo con `vm-start.ps1` fue validado al inicio de la sesión.
2. **Secret TLS borrado (PASS):** `kubectl delete secret tls-app-ticketera -n aplicacion` → `cert-manager` creó orden ACME válida y reemitió el certificado en 5 s; `https://app.34.173.247.9.sslip.io` respondió `HTTP:200 SSL:0`.
3. **URL de redirección de Keycloak (PASS):** Petición OIDC con `redirect_uri=https://mal-configurado.example.com/callback` devolvió `HTTP 400` con `Invalid parameter: redirect_uri`.
4. **Inyección de errores → `AnomaliaDetectadaRCF` (FAIL):** Se inyectaron 40/40 errores gRPC-Web en `ReservarAsiento`; `detector-rcf` midió `ticketera_rcf_tasa_errores = 1` (`100%`), pero `ticketera_rcf_puntaje_anomalia` marcó `0.275` (< umbral `8.0`) y `AnomaliaDetectadaRCF` permaneció `inactive`.
5. **Drift de firewall en Terraform (PASS):** Se modificó manualmente `ticketera-f3-allow-ingress-http-https` con `gcloud`, `terraform plan` detectó el drift (`description = "DRIFT-TEST-FASE3" -> null`) y `terraform apply` lo revirtió en 12 s.

---

## 3. Cambios Requeridos para Dar por Concluida la Fase 3

### Prioridad Crítica (Bloquean calificación)

1. **Reconstruir y redesplegar `monolito`, `inventario-svc` y `pagos-svc` desde `develop` vía Jenkins**
   - **Problema que resuelve:** Soluciona simultáneamente el fallo de `ValidarBoleto` (`grpc-status=12`), la ausencia de trazas en Jaeger (OpenTelemetry) y la ausencia de `trace_id`/JSON en logs de `pagos-svc`.
   - **Acción:** Ejecutar el pipeline de Jenkins sobre `develop` para generar nuevas imágenes (reemplazando `:18fecf0`) y aplicar `helm upgrade` en el namespace `aplicacion`. Verificar luego `ValidarBoleto` (1er escaneo `OK`, 2do escaneo rechazado) y una traza completa en Jaeger.

2. **Corregir la configuración de Alertmanager en `fase3/plataforma/observabilidad/values.yaml`**
   - **Problema que resuelve:** El chart `prometheus-31.3.1` ignora el bloque legacy `alertmanagerFiles:`, dejando a Alertmanager con `default-receiver` sin webhook.
   - **Acción:** Migrar el bloque `alertmanagerFiles.alertmanager.yml` hacia `alertmanager.config` (sintaxis vigente del subchart `prometheus-community/alertmanager`), verificar que el secreto `alertmanager-webhook-secret` contenga una URL real de Discord/Telegram/correo y reejecutar `helm upgrade prometheus`. Validar con `GET /api/v2/status` que aparezca `receiver: canal-gratuito` y disparar una alerta de prueba para confirmar recepción en el canal.

3. **Corregir el bosque en vivo y reintentos de MLflow en `fase3/aplicacion/detector-rcf/src/main.rs`**
   - **Problema que resuelve:**
     - En `ejecutar_ciclo_deteccion` (línea 118), se crea un `BosqueCorteAleatorio` **vacío** en vez de inicializarlo con los 256 puntos de línea base de `ejecutar_calibracion`. Al recibir errores en frío, el bosque aprende los errores como normales y nunca supera el umbral `8.0`.
     - El registro en MLflow (línea 72) solo hace 5 intentos × 10 s (50 s), insuficientes durante un arranque en frío.
   - **Acción:**
     - Retornar el `BosqueCorteAleatorio` pre-entrenado con la línea base desde `ejecutar_calibracion` (y evitar insertar puntos en el bosque cuando `puntaje >= umbral`).
     - Aumentar los reintentos de MLflow (ej. 30 intentos cada 15 s) para garantizar que el run aparezca en `ticketera-detector-rcf`.
     - Reconstruir y redesplegar `detector-rcf:fase3`, verificar que aparezca el run con parámetros (`40`, `256`, `8.0`, `v1.0.0`) en MLflow y repetir el Escenario 4 confirmando `AnomaliaDetectadaRCF -> firing`.

### Prioridad Alta (Estabilidad en arranque en frío y entrega)

4. **Agregar `startupProbe` y reducir workers en `fase3/aplicacion/detector-rcf/k8s/mlflow-deployment.yaml`**
   - **Problema que resuelve:** Evita los 8 reinicios de `mlflow` por `livenessProbe` fallida durante el arranque en frío del clúster.
   - **Acción:** Añadir `--workers`, `"2"` al comando de `mlflow server` y configurar `startupProbe` (`path: /health`, `port: 5000`, `periodSeconds: 10`, `failureThreshold: 30`).

5. **Evitar doble scrape de `detector-rcf` en Prometheus**
   - **Acción:** Eliminar las anotaciones `prometheus.io/scrape` del `Service` o del `Pod` en `fase3/aplicacion/detector-rcf/k8s/detector-rcf-deployment.yaml` (dejar solo una de las dos) para que cada métrica `ticketera_rcf_*` tenga una única serie.

6. **Cierre de Git y Documentación**
   - Hacer commit de los cambios pendientes en `fase3/plataforma/terraform/{compute.tf,iam.tf,variables.tf}`.
   - Actualizar `fase3/docs/README.md` (aún indica que Loki, Jaeger, Alertmanager, RCF y MLflow no están desplegados).
   - Adjuntar la captura visual del consumo de créditos de Google Cloud Billing en la sección 10 de `fase3/docs/documento-tecnico.md`.
   - Crear y pushear el tag **`v3.0.0`** una vez revalidadas las correcciones anteriores.
