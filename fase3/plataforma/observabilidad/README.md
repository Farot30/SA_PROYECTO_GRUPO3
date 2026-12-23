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
- HTTP/Micrometer: `http_server_requests_seconds_count`, `_sum`, `_max` y `http_server_requests_active_seconds_count`, `_sum`, `_max`.
- Kafka Exporter: `kafka_broker_info`, `kafka_brokers` y `kafka_consumergroup_members`.

Esta salida confirma que existen nombres de métricas, pero no demuestra por sí sola que haya series con muestras recientes ni que las consultas de dashboard tengan labels correctos. Consultar series concretas con PromQL y verificar `/api/v1/query` antes de fijar paneles. El inventario observado no mostró `kafka_consumergroup_lag`, `http_requests_total` ni `http_server_requests_seconds_bucket`; no asumir que están disponibles. Tampoco se observaron nombres de métricas específicas de pagos en el filtro usado; revisar su endpoint directamente si se necesitan paneles por servicio.

Consultas puntuales confirmaron las siguientes series de inventario en dos pods (dos réplicas): `ticketera_asientos_disponibles`, `ticketera_asientos_vendidos_total` y `ticketera_reservas_conflicto_total`; las tres reportaron valor `0` en ambas réplicas durante la observación. En `fase2/aplicacion/inventario-svc/src/metrics.rs` los asientos disponibles/reservados están definidos como gauges y vendidos/conflictos como contadores. No se localizó en el repositorio una actualización de esos instrumentos, por lo que no afirmar que sean valores de negocio representativos sin validarlo con una operación de prueba controlada. Para gauges posiblemente compartidos no sumar las réplicas; usar una agregación como `max` solo si el equipo confirma que cada instancia refleja el mismo estado global.

Las consultas ejecutadas para `sum by (service, method) (rate(ticketera_grpc_requests_total[5m]))` y para el p95 basado en `ticketera_grpc_request_duration_seconds_bucket` devolvieron vectores vacíos. Aunque esos nombres aparecieron en el inventario de series, no hay muestras observadas que permitan validar esos paneles todavía; pueden requerir tráfico gRPC y generación de series. En cambio, `kafka_consumergroup_members` devolvió cuatro grupos activos: `schema-registry` (2), `ticketera-ordenes-aprobado` (2), `ticketera-ordenes-rechazado` (2) y `ticketera-pagos` (4). El dashboard técnico local muestra miembros de grupos y `kafka_brokers`; los paneles gRPC están rotulados como dependientes de tráfico. El dashboard de negocio se adaptó a nombres explícitos de inventario, pero sus valores siguen en cero y no se ha validado la semántica de actualización. Los JSON no se han importado ni verificado en Grafana del clúster.

## Grafana (manifiestos locales, no desplegados)

Hay manifiestos de Grafana en `fase2/plataforma/observabilidad/grafana/`; no se han aplicado al clúster de Fase 3. Se corrigieron localmente el datasource para usar el Service real `prometheus-server.observabilidad.svc.cluster.local:80`, la copia embebida de dashboards y el montaje `emptyDir` que ocultaba el directorio donde Grafana lee dashboards provisionados. El Deployment actual no tiene PVC para la base de Grafana; sus preferencias/usuarios/dashboards creados desde UI no deben considerarse persistentes ante recreación del pod. Los dashboards provisionados por archivos vienen del ConfigMap y se leen desde `/etc/grafana/provisioning/dashboards`.

Antes de desplegar Grafana hay que crear un Secret `grafana-admin` con una contraseña fuerte fuera de Git; el archivo `.example` contiene una contraseña de ejemplo y no se debe aplicar tal cual. El Service planeado es `ClusterIP`; usar `kubectl port-forward` para acceso temporal. No instalar hasta confirmar recursos disponibles y acuerdo con Integrante 1.

Procedimiento previsto, únicamente después de acordar el despliegue y confirmar capacidad del worker:

1. Crear el Secret `grafana-admin` interactivamente con `kubectl create secret generic` (no escribir la contraseña en un manifiesto versionado ni pegarla en el chat).
2. Copiar los manifiestos actualizados y dashboard ConfigMap desde el repositorio al control-plane.
3. Revisar el YAML y el Secret existente; no aplicar `secret-admin.yaml.example` sin sustituir su contraseña.
4. Aplicar datasource, dashboard provider, dashboards ConfigMap, Deployment y Service en el namespace `observabilidad`.
5. Esperar `kubectl rollout status deployment/grafana -n observabilidad`, consultar logs y comprobar que el datasource responde.
6. Acceder solo mediante `kubectl port-forward -n observabilidad svc/grafana 3000:3000` y probar los paneles.

No ejecutar este procedimiento hasta tener aprobación explícita; Grafana agrega consumo de CPU/memoria y actualmente no tiene PVC para su base de datos.

## Límites y siguientes tareas

- Esta instalación inicial **no** incluye Grafana, Loki, Jaeger, OpenTelemetry Collector ni Alertmanager; Grafana tiene manifiestos preparados localmente, pero aún no está desplegado.
- No incluye `ServiceMonitor`/`PrometheusRule` CRDs. El manifiesto RCF de tipo `PrometheusRule` no será procesado por sí mismo; debe traducirse a reglas nativas de Prometheus o acordar deliberadamente otro stack.
- El scrape por anotaciones depende de las anotaciones y rutas efectivas de pods/Services. La validación inicial confirmó targets `up`, no la corrección semántica de cada métrica de negocio.
- Las consultas deben revisarse contra las métricas reales. En particular, no asumir compatibilidad del Detector RCF: este chart no instala Prometheus Operator ni procesa `PrometheusRule`; confirmar también qué endpoint/puerto espera el detector antes de integrarlo.
- Los dashboards adaptados son archivos locales todavía no importados ni validados en Grafana. Los paneles HPA/restarts requieren `kube-state-metrics`, actualmente deshabilitado; las consultas gRPC devolvieron vectores vacíos al momento de la prueba y requieren generar tráfico y volver a verificar. El dashboard de negocio usa métricas de inventario observadas, pero hay que validar su actualización y significado con una operación de prueba controlada.
- La retención y PVC son deliberadamente reducidos; revisar espacio libre y recursos del clúster antes de extenderlos.
- No almacenar credenciales ni secretos de notificación en este directorio.
