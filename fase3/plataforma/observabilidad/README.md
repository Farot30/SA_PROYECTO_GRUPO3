# Prometheus — Observabilidad Fase 3

Prometheus para la Ticketera en el clúster Kubernetes de Fase 3. Se usa el chart `prometheus-community/prometheus` (no Prometheus Operator); por ello esta instalación no procesa CRDs `ServiceMonitor` ni `PrometheusRule`. La release `prometheus` se instala en `observabilidad` y crea el Service interno `prometheus-server`.

> El clúster de tres VMs (control-plane y dos workers) ya fue aprovisionado por Integrante 1. Esta guía parte de ese clúster existente: no crea ni modifica VMs, Terraform, Ansible, firewall ni kubeadm. Antes de instalar, confirma acceso autorizado con `kubectl`/`helm`, que el clúster esté encendido y que Integrante 1 no esté instalando otro Prometheus. Renderiza y revisa los manifiestos antes del despliegue; el stack consume CPU, memoria y almacenamiento del clúster.

## Qué incluye

- Chart `prometheus-community/prometheus` versión `31.3.1`, Prometheus `v3.17.0`.
- Configuración base del chart: autodiscovery de pods y Services anotados, API de Kubernetes, nodos y cAdvisor. Los trabajos se administran mediante `scrapeConfigs` predeterminados del chart; no declares un segundo job `prometheus` en `serverFiles.prometheus.yml`.
- Scrape por anotaciones compatible con `prometheus.io/scrape`, `prometheus.io/path` y `prometheus.io/port`.
- Persistencia `local-path` de 4 GiB y retención de 24 horas.
- Requests de 100m CPU/256 MiB, límites de 500m CPU/768 MiB; una réplica fijada a `ticketera-f3-worker-1`.
- Alertmanager, Pushgateway, kube-state-metrics y node-exporter deshabilitados como subcharts. Esto no desactiva el scrape de nodos ni cAdvisor incluido por el chart.
- Service `prometheus-server` de tipo `ClusterIP`, puerto de Service 80 hacia el puerto 9090 de Prometheus. No está expuesto públicamente.

## Requisitos

- El clúster Kubernetes de Fase 3 creado por Integrante 1 debe estar encendido y accesible.
- Solicitar a Integrante 1 acceso autorizado y kubeconfig por canal privado; nunca guardar kubeconfig en Git.
- Confirmar los tres nodos con `kubectl get nodes` y que estén `Ready`.
- Kubernetes accesible con `kubectl`.
- Helm 3.
- Acceso al repositorio Helm `prometheus-community`.
- Los namespaces `observabilidad`, `aplicacion` y `plataforma`.
- Métricas de la aplicación que correspondan al build desplegado. Las anotaciones de scraping no garantizan que los endpoints existan o estén accesibles.

## Validación local del chart

`values.yaml` vive en este repositorio local. No está en las VMs hasta que se copie explícitamente. Desde PowerShell, en la raíz del repo, el chart `prometheus` versión `31.3.1` se renderizó localmente con:

```powershell
helm template prometheus prometheus-community/prometheus --version 31.3.1 --namespace observabilidad -f fase3/plataforma/observabilidad/values.yaml
```

La plantilla renderizó sin error. Se corrigió `prometheus-pushgateway.enabled: false` usando el nombre real del subchart; `pushgateway.enabled` no lo desactivaba. Esto valida renderizado Helm local, pero no instala ni cambia el clúster. Repite el render tras cambios al values. No ejecutes `helm lint` sobre una ruta local: este proyecto no contiene una copia del chart.

## Despliegue realizado

El archivo de valores versionado vive en este repositorio; no se sincroniza automáticamente con las VMs. Para reproducir el despliegue, copia el archivo al control-plane autorizado con `scp` y la llave privada local (no subir la llave ni kubeconfig al repositorio):

```powershell
scp -i "<ruta-local-a-la-llave-privada>" `
  .\\fase3\\plataforma\\observabilidad\\values.yaml `
  ubuntu@<IP-del-control-plane>:/home/ubuntu/prometheus-values.yaml
```

En el control-plane, revisa nodos y renderiza antes de aplicar:

```bash
kubectl get nodes -o wide
helm template prometheus prometheus-community/prometheus \\
  --version 31.3.1 \\
  --namespace observabilidad \\
  -f /home/ubuntu/prometheus-values.yaml
```

Despliegue efectuado en el namespace `observabilidad` con Helm. La primera instalación quedó en estado `failed` porque la configuración personalizada repetía el job `prometheus` que ya aporta el chart. Al quitar esa definición, Helm rechazó un `scrape_configs` vacío; se resolvió eliminando completamente esa clave en el archivo de la VM para dejar que el chart gestione sus jobs predeterminados. La release quedó finalmente en estado `deployed` (revisión 2). **El archivo local versionado `values.yaml` debe actualizarse y transferirse de nuevo antes de repetir este despliegue**, ya que su copia local puede conservar el bloque personalizado anterior. Comando aplicado:

```bash
helm upgrade prometheus prometheus-community/prometheus \\
  --version 31.3.1 \\
  --namespace observabilidad \\
  -f /home/ubuntu/prometheus-values.yaml \\
  --wait --timeout 5m
```

El PVC `prometheus-server` quedó `Bound` con 4 GiB mediante `local-path`. Como el volumen es local al nodo, no es almacenamiento compartido y el pod queda fijado a `ticketera-f3-worker-1`; volver a validar capacidad y scheduling si cambian las cargas.

## Verificación

Comprobaciones ejecutadas en el control-plane tras el despliegue:

```bash
kubectl get pods,pvc,svc -n observabilidad
kubectl get nodes
helm status prometheus -n observabilidad
```

Resultado confirmado: release `deployed`; pod `prometheus-server` `2/2 Running`; PVC `Bound` (4 GiB); Service `ClusterIP` sin IP externa. Para abrir la interfaz o API solo durante una verificación, usa un port-forward y mantenlo activo en esa terminal:

```bash
kubectl port-forward -n observabilidad svc/prometheus-server 9090:80
```

Desde otra terminal del control-plane consulta `http://localhost:9090`. Detén el túnel con `Ctrl+C` al terminar. No publiques Prometheus por Ingress, NodePort o LoadBalancer ni abras un puerto público para su UI.

Si el rollout falla, diagnostica antes de borrar recursos:

```bash
kubectl get pods,pvc,svc -n observabilidad -o wide
kubectl get events -n observabilidad --sort-by=.lastTimestamp
kubectl logs -n observabilidad <POD> -c prometheus-server --previous
helm status prometheus -n observabilidad
```

## Validación de scraping y consultas

Validación realizada con el port-forward activo y la API `/api/v1/targets`:

- `kubernetes-api-servers`: `up`.
- `kubernetes-nodes` y `kubernetes-nodes-cadvisor`: 3 targets cada uno, todos `up`.
- `kubernetes-pods` del namespace `aplicacion`: 6 targets `up` (dos réplicas cada una de monolito, inventario y pagos).
- `kubernetes-service-endpoints`: Kafka Exporter `ticketera-kafka-kafka-exporter` en `plataforma`, puerto 9404, `up`; además dos endpoints CoreDNS en 9153 `up`.
- `prometheus` local: `up`.

Consultas de comprobación:

```promql
up
```

```promql
kafka_brokers
```

La consulta `kafka_brokers` devolvió valor `3` para el target de Kafka Exporter. Para contar los targets activos por job y namespace:

```promql
count by (job, namespace) (up)
```

### Inventario de métricas observado

La API `/api/v1/label/__name__/values` mostró, entre otras, estas métricas:

- Ticketera: `ticketera_asientos_disponibles`, `ticketera_asientos_reservados`, `ticketera_asientos_vendidos_total`, `ticketera_circuit_breaker_state` y `ticketera_reservas_conflicto_total`.
- gRPC: `grpc_client_started_total`, `grpc_client_handled_total`, `grpc_client_msg_sent_total` y `grpc_client_msg_received_total`.
- HTTP/Micrometer: `http_server_requests_seconds_count`, `_sum`, `_max` y `http_server_requests_active_seconds_count`, `_sum`, `_max`. En consultas posteriores se confirmaron series del servicio `pagos` con labels `uri`, `method`, `status` y `outcome`.
- Kafka Exporter: `kafka_broker_info`, `kafka_brokers` y `kafka_consumergroup_members`.

Esta salida confirma que existen nombres de métricas, pero no demuestra por sí sola que haya series con muestras recientes ni que las consultas de dashboard tengan labels correctos. Consultar series concretas con PromQL y verificar `/api/v1/query` antes de fijar paneles. El inventario observado no mostró `kafka_consumergroup_lag`, `http_requests_total` ni `http_server_requests_seconds_bucket`; no asumir que están disponibles. Tampoco se observaron nombres de métricas específicas de pagos en el filtro usado; revisar su endpoint directamente si se necesitan paneles por servicio.

Consultas puntuales confirmaron las siguientes series de inventario en dos pods (dos réplicas): `ticketera_asientos_disponibles`, `ticketera_asientos_vendidos_total` y `ticketera_reservas_conflicto_total`; las tres reportaron valor `0` en ambas réplicas en dos comprobaciones. Esto confirma el scrape, pero no permite concluir por sí solo si la base está vacía o si esas métricas corresponden a actividad de negocio representativa. El código muestra que `asientos_disponibles`/`asientos_reservados` son gauges actualizados periódicamente desde PostgreSQL en cada réplica; `asientos_vendidos_total` y `reservas_conflicto_total` son contadores locales de proceso. Los paneles de asientos usan `max` para no sumar una misma disponibilidad global replicada. La tasa de ventas/conflictos usa `max(rate(...))` por pod en vez de sumar procesos; es una visualización conservadora, no un total exacto del clúster. Para un total correcto, instrumentar una métrica agregada desde una fuente compartida o consolidar los contadores con una estrategia que evite doble conteo. Validar estas métricas con una operación de prueba autorizada antes de interpretarlas como cifras de negocio.

Las métricas HTTP confirmadas para `pagos` incluyen `GET /actuator/health` y `GET /actuator/prometheus`: por pod se observaron respuestas 200 y dos respuestas 503 en `/actuator/health` durante el historial acumulado. Esas cifras son contadores acumulados, no una tasa actual. Después, ambos pods reportaron `Ready`, sin eventos actuales; `describe` muestra reinicios históricos (exit 137 en uno y 143 en otro), así que no atribuir automáticamente todos los 503 a probes ni asumir que el problema continúa. El dashboard técnico incluye paneles de tasa HTTP y 5xx de pagos excluyendo `/actuator/health` y `/actuator/prometheus`, con labels de series confirmadas. Se aplicó el ConfigMap y ambos paneles aparecen visualmente en Grafana; actualmente muestran `No data`, coherente con ausencia de tráfico reciente en endpoints de aplicación (los contadores observados pertenecían a health/scrape). No generar tráfico artificial ni asumir una ruta de negocio; validar cuando exista tráfico normal o el equipo autorice un endpoint de solo lectura.

Las consultas ejecutadas para `sum by (service, method) (rate(ticketera_grpc_requests_total[5m]))` y para el p95 basado en `ticketera_grpc_request_duration_seconds_bucket` devolvieron vectores vacíos. Aunque esos nombres aparecieron en el inventario de series, no hay muestras observadas que permitan validar esos paneles todavía; pueden requerir tráfico gRPC y generación de series. Una prueba con pod efímero `grpcurl` no alcanzó a invocar el método: el servidor no habilita gRPC reflection y no se proporcionó el `.proto` al cliente. El pod temporal se eliminó y no se modificaron datos. En cambio, `kafka_consumergroup_members` devolvió cuatro grupos activos: `schema-registry` (2), `ticketera-ordenes-aprobado` (2), `ticketera-ordenes-rechazado` (2) y `ticketera-pagos` (4). El dashboard técnico muestra miembros de grupos y `kafka_brokers`, confirmado visualmente en Grafana. Los paneles gRPC muestran `No data`; falta una llamada gRPC válida de lectura, usando un cliente configurado con el contrato `.proto` y un `evento_id` autorizado, para validar la instrumentación. Se quitó el panel de reinicios del dashboard técnico porque requiere `kube-state-metrics`, que está deshabilitado en esta instalación. El dashboard de negocio usa nombres explícitos de inventario. La captura visual más reciente muestra cero en vendidos/disponibles y los títulos anteriores para las tasas; la última versión local cambia esas tasas a `max(rate(...))` y las rotula como métrica local/máximo por pod. Esa revisión local aún debe copiarse y aplicarse al ConfigMap del clúster para que Grafana la refleje.

## Grafana (desplegado en el clúster Fase 3)

Grafana se desplegó en `observabilidad` desde los manifiestos de `fase2/plataforma/observabilidad/grafana/`, adaptados para Fase 3. El datasource apunta a `http://prometheus-server.observabilidad.svc.cluster.local:80`. El Deployment `grafana` usa la imagen `grafana/grafana:11.2.0`, una réplica fijada a `ticketera-f3-worker-1`, requests `100m` CPU/`128Mi` y límites `500m` CPU/`512Mi`. El PVC `grafana-data` usa `local-path`, 2 GiB y `ReadWriteOnce`; como Prometheus, el almacenamiento es local al worker y no compartido entre nodos. El Service `grafana` es `ClusterIP` en puerto 3000, sin exposición pública.

El Secret `grafana-admin` se creó directamente en el clúster; nunca copiar su valor al repositorio ni compartirlo. Los ConfigMaps montan el datasource y provisionan los dashboards técnico y de negocio desde `/etc/grafana/provisioning/dashboards/ticketera`. Posteriormente se retiró el panel de reinicios del dashboard técnico porque requiere `kube-state-metrics`; el ConfigMap se volvió a aplicar en el clúster.

Despliegue aplicado en control-plane: ConfigMaps `grafana-datasource`, `grafana-dashboard-provider`, `grafana-dashboards`; PVC `grafana-data`; Deployment y Service `grafana`. El rollout terminó correctamente y las comprobaciones mostraron pod `1/1 Running`, PVC `Bound` (2 GiB), y Service `ClusterIP` sin IP externa.

Para acceder, crea un port-forward temporal en una terminal SSH:

```bash
kubectl port-forward -n observabilidad svc/grafana 3000:3000
```

Luego abre `http://localhost:3000` en el host del túnel o configura un túnel SSH local. Inicia sesión como `admin` con la contraseña que se creó localmente. Detén el túnel con `Ctrl+C`; no publiques Grafana con Ingress, NodePort o LoadBalancer.

## Límites y siguientes tareas

- Esta instalación inicial **no** incluye Loki, Jaeger, OpenTelemetry Collector ni Alertmanager. Grafana sí está desplegado en el clúster.
- No incluye `ServiceMonitor`/`PrometheusRule` CRDs. El clúster confirmó que `prometheusrules.monitoring.coreos.com` no existe y que no hay detector RCF ni MLflow desplegados en `aplicacion`. El manifiesto `fase3/aplicacion/detector-rcf/k8s/regla-alerta-rcf.yaml` define un `PrometheusRule`, por lo que no se puede aplicar sin ese CRD/controlador. Se preparó la regla equivalente en formato nativo Prometheus en `fase3/plataforma/observabilidad/alerting_rules.yml`, pero aún no está enlazada a `serverFiles`/`ruleFiles` del release activo ni cargada por Prometheus. Habilitarla solo después de desplegar y validar el detector, corregir su URL Prometheus y revisar la sintaxis con `promtool`.
- El Deployment versionado del detector RCF apunta `PROMETHEUS_URL` al puerto 9090 del Service, pero `prometheus-server` expone el puerto 80. Corregir el manifiesto a `http://prometheus-server.observabilidad.svc.cluster.local:80` antes de desplegar el detector. Además, sus consultas dependen de series gRPC que todavía no se validan con tráfico real.
- El scrape por anotaciones depende de las anotaciones y rutas efectivas de pods/Services. La validación inicial confirmó targets `up`, no la corrección semántica de cada métrica de negocio.
- Las consultas deben revisarse contra las métricas reales. En particular, no asumir compatibilidad del Detector RCF: este chart no instala Prometheus Operator ni procesa `PrometheusRule`; confirmar también qué endpoint/puerto espera el detector antes de integrarlo.
- Los dashboards están provisionados en Grafana; Kafka fue validado visualmente y el panel de reinicios se quitó porque `kube-state-metrics` está deshabilitado. Las consultas gRPC continúan sin datos: la prueba tentativa requirió reflection, que no está habilitada. Revalidar cuando haya tráfico gRPC normal o una prueba de lectura autorizada con el `.proto` y un `evento_id` válido. El dashboard de negocio usa métricas de inventario observadas, pero hay que validar su actualización y significado con una operación de prueba controlada.
- La retención y PVC son deliberadamente reducidos; revisar espacio libre y recursos del clúster antes de extenderlos.
- No almacenar credenciales ni secretos de notificación en este directorio.
