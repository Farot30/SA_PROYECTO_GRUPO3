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

Despliegue efectuado en el namespace `observabilidad` con Helm. La primera instalación quedó en estado `failed` porque la configuración personalizada repetía el job `prometheus` que ya aporta el chart. Al quitar esa definición, Helm rechazó un `scrape_configs` vacío; se resolvió eliminando completamente esa clave en el archivo de la VM para dejar que el chart gestione sus jobs predeterminados. La release quedó finalmente en estado `deployed` (revisión 2). El archivo local versionado `values.yaml` se sincronizó ahora con esa decisión: conserva `rule_files`, pero ya no redefine `scrape_configs`, dejando que el chart administre sus jobs predeterminados. Verifica que el render siga correcto antes de futuras actualizaciones. Comando aplicado:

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

En las primeras comprobaciones Prometheus devolvió `ticketera_asientos_disponibles`, `ticketera_asientos_vendidos_total` y `ticketera_reservas_conflicto_total` con valor `0` en ambos pods. Luego se consultó directamente `/metrics` en los dos pods y el endpoint respondió `200`, pero solo expuso esas métricas de inventario; no mostró nombres gRPC. Prometheus confirmó `up=1` para ambos targets `inventario-svc` en `:9091`, por lo que el scrape HTTP está activo. Los gauges y contadores locales en cero no permiten concluir que el inventario se encuentre correctamente inicializado ni que representen actividad real. El código local actualiza `asientos_disponibles`/`asientos_reservados` desde PostgreSQL; `asientos_vendidos_total` y `reservas_conflicto_total` son contadores locales por proceso. Los paneles usan `max` para no sumar una disponibilidad global replicada, y `max(rate(...))` para representar el máximo por pod, no un total exacto del clúster. Interpretar cifras de negocio solo después de validar el esquema y una operación autorizada.

Las métricas HTTP confirmadas para `pagos` incluyen `GET /actuator/health` y `GET /actuator/prometheus`: por pod se observaron respuestas 200 y dos respuestas 503 en `/actuator/health` durante el historial acumulado. Esas cifras son contadores acumulados, no una tasa actual. Después, ambos pods reportaron `Ready`, sin eventos actuales; `describe` muestra reinicios históricos (exit 137 en uno y 143 en otro), así que no atribuir automáticamente todos los 503 a probes ni asumir que el problema continúa. El dashboard técnico incluye paneles de tasa HTTP y 5xx de pagos excluyendo `/actuator/health` y `/actuator/prometheus`, con labels de series confirmadas. Se aplicó el ConfigMap y ambos paneles aparecen visualmente en Grafana; actualmente muestran `No data`, coherente con ausencia de tráfico reciente en endpoints de aplicación (los contadores observados pertenecían a health/scrape). No generar tráfico artificial ni asumir una ruta de negocio; validar cuando exista tráfico normal o el equipo autorice un endpoint de solo lectura.

Las consultas para `ticketera_grpc_requests_total` y `ticketera_grpc_request_duration_seconds_bucket` devolvieron vectores vacíos. Se transfirió el `.proto` al control-plane y se invocó `ticketera.v1.TicketeraService/ObtenerDisponibilidad` con `evt-estadio-2026`; según el código, el método es de solo lectura. La RPC llegó al servicio, pero falló con `relation "inventario.asientos" does not exist`, así que no se obtuvo una respuesta exitosa y no quedó validado el camino de métricas gRPC. El pod diagnóstico se eliminó automáticamente y el ConfigMap temporal `proto-diagnostico` fue borrado. No se modificaron reservas ni ventas.

La inspección por SSH confirmó que `ticketera-platform-config` apunta inventario a `inventario_db`, mientras `postgres-config` inicializa con `POSTGRES_DB=ticketera`. El ConfigMap `postgres-init-scripts` contiene solo `01-databases-and-schemas.sql`: crea las bases `inventario_db`/`pagos_db` y schemas legacy en `ticketera`, pero no las tablas de aplicación. El StatefulSet monta ese único archivo en `/docker-entrypoint-initdb.d`; no monta `02-inventario-db.sql`, `03-pagos-db.sql` ni el SQL de tablas del monolito. El catálogo confirmó que existen `ticketera`, `inventario_db` y `pagos_db`. La consulta `pg_tables` sin esquemas de sistema no devolvió tablas de usuario en ninguna de las tres bases. El PVC `postgres-data-postgres-0` está `Bound` (5 GiB, `local-path`, worker-1). Los logs actuales muestran relaciones ausentes `inventario.asientos`, `inventario.outbox`, `inventario.reservas`, `pagos.outbox` y relaciones legacy de `ordenes`/`notificaciones`; en consultas de ventana de 10 minutos hubo miles de líneas de error, que no equivalen a requests únicos. No había eventos en `datos` en la consulta realizada.

Esto confirma que faltan tablas de usuario y que la configuración de init actual no instala los esquemas de aplicación. PostgreSQL solo ejecuta `/docker-entrypoint-initdb.d` cuando inicializa un directorio de datos vacío: cambiar el ConfigMap o reiniciar no migra este PVC; borrarlo puede destruir datos. No se ejecutó DDL, seed ni reinicio. El estado de las series gRPC sigue sin validar, no se atribuye a un fallo confirmado de instrumentación. `kafka_consumergroup_members` sí mostró cuatro grupos activos (`schema-registry` 2, `ticketera-ordenes-aprobado` 2, `ticketera-ordenes-rechazado` 2 y `ticketera-pagos` 4); Kafka fue validado visualmente en Grafana. El panel de reinicios se quitó porque `kube-state-metrics` está deshabilitado. Los paneles que dependen de tráfico gRPC/HTTP pertinente pueden mostrar `No data`; no generar tráfico artificial. La versión local del dashboard etiqueta `max(rate(...))` como máximo por pod, no como total exacto; confirmar sincronía con el ConfigMap activo si se retoma ese trabajo.

## Grafana (desplegado en el clúster Fase 3)

Grafana se desplegó en `observabilidad` desde los manifiestos de `fase2/plataforma/observabilidad/grafana/`, adaptados para Fase 3. El datasource apunta a `http://prometheus-server.observabilidad.svc.cluster.local:80`. El Deployment `grafana` usa la imagen `grafana/grafana:11.2.0`, una réplica fijada a `ticketera-f3-worker-1`, requests `100m` CPU/`128Mi` y límites `500m` CPU/`512Mi`. El PVC `grafana-data` usa `local-path`, 2 GiB y `ReadWriteOnce`; como Prometheus, el almacenamiento es local al worker y no compartido entre nodos. El Service `grafana` es `ClusterIP` en puerto 3000, sin exposición pública.

El Secret `grafana-admin` se creó directamente en el clúster; nunca copiar su valor al repositorio ni compartirlo. Los ConfigMaps montan el datasource y provisionan los dashboards técnico y de negocio desde `/etc/grafana/provisioning/dashboards/ticketera`. Posteriormente se retiró el panel de reinicios del dashboard técnico porque requiere `kube-state-metrics`; el ConfigMap se volvió a aplicar en el clúster.

Despliegue aplicado en control-plane: ConfigMaps `grafana-datasource`, `grafana-dashboard-provider`, `grafana-dashboards`; PVC `grafana-data`; Deployment y Service `grafana`. El rollout terminó correctamente y las comprobaciones mostraron pod `1/1 Running`, PVC `Bound` (2 GiB), y Service `ClusterIP` sin IP externa.

Para acceder, crea un port-forward temporal en una terminal SSH:

```bash
kubectl port-forward -n observabilidad svc/grafana 3000:3000
```

Luego abre `http://localhost:3000` en el host del túnel o configura un túnel SSH local. Inicia sesión como `admin` con la contraseña que se creó localmente. Detén el túnel con `Ctrl+C`; no publiques Grafana con Ingress, NodePort o LoadBalancer.

## Estado de trabajo y pendientes

### Completado y verificado

- Prometheus desplegado con Helm `prometheus-community/prometheus` `31.3.1`, release `deployed` revisión 2; PVC 4 GiB y Service interno `ClusterIP`.
- Grafana desplegado con PVC 2 GiB y Service `ClusterIP`; acceso privado por túnel SSH comprobado. Dashboards de negocio y técnico provisionados; Kafka validado visualmente. La lectura remota confirma los títulos de paneles gRPC, Kafka y HTTP de pagos, además de los paneles de negocio con máximos entre réplicas; el datasource activo apunta a `http://prometheus-server.observabilidad.svc.cluster.local:80`. Logs de Grafana confirman provisioning finalizado y canales para ambos UIDs. Hubo advertencias de plugin `xychart` duplicado y locks SQLite durante el arranque, pero no se observaron errores en los últimos 15 minutos.
- Prometheus scrapea pods anotados; los dos pods de inventario reportaron `up=1`, al igual que los targets de infraestructura previamente listados en esta guía.
- `/metrics` de ambos pods de inventario devuelve HTTP 200. Se revisó su contenido y no mostró métricas gRPC.
- Se probó una llamada gRPC de disponibilidad de solo lectura con `.proto`; llegó a la aplicación y falló porque falta `inventario.asientos`. El pod y ConfigMap de diagnóstico ya fueron eliminados.
- Por SSH se confirmó que existen las tres bases PostgreSQL, no hay tablas de usuario en ninguna de ellas, el init ConfigMap monta solo `01-databases-and-schemas.sql`, y el PVC PostgreSQL está `Bound`. Logs confirman errores persistentes por tablas ausentes.
- No se ejecutó SQL de escritura, migración, seed, reserva/compra ni reinicio de PostgreSQL.
- El `values.yaml` local de Prometheus quedó sincronizado para no redefinir `scrape_configs` del chart. También enlaza la regla local `AnomaliaDetectadaRCF` bajo `serverFiles.alerting_rules.yml`; se copió temporalmente a la VM y `helm template` con chart `31.3.1` renderizó la regla correctamente conservando los scrape jobs predeterminados. Los archivos temporales de render/revisión se eliminaron de la VM. Estos cambios locales no se han aplicado a la release activa.
- La revisión local del repositorio de Grafana coincide en los títulos/consultas relevantes con el ConfigMap activo. No se hizo una inspección del navegador en esta etapa; queda para cuando existan datos de negocio tras la recuperación de PostgreSQL.
- Preparación local del Detector RCF: tanto `PROMETHEUS_URL` del manifiesto como su valor por defecto en código apuntan a `:80` (puerto real del Service); el cliente ahora deserializa `resultType` correctamente y rechaza vectores vacíos, múltiples series, tipos inesperados, valores no finitos o negativos en vez de tratarlos como cero. Se añadieron pruebas unitarias para respuestas vacías, válidas, múltiples y tipo inesperado. El ciclo de detección omite la evaluación en errores de consulta y limpia el indicador de anomalía activa para no dejar una alarma obsoleta. Las definiciones locales de alerta nativa Prometheus y `PrometheusRule` usan `ticketera_rcf_anomalia_detectada == 1`, que se limpia al fallar una consulta; la nativa está enlazada en el values local y renderizada correctamente, pero aún no se cargó en el clúster.

### Pendientes priorizados

1. **PostgreSQL (bloqueante para inventario, pagos, monolito y RCF):** responsable de DB debe confirmar propietario, tomar/verificar respaldo del PVC y proponer/aprobar migración no destructiva para `inventario_db`, `pagos_db` y `ticketera`. No borrar PVC ni confiar en reiniciar init scripts: solo corren con data directory vacío.
2. **Revalidar aplicación tras migración autorizada:** confirmar nombres de tablas por catálogo; hacer únicamente lectura de disponibilidad con `.proto` y `evento_id` aprobado; validar métricas `ticketera_grpc_requests_total` y `ticketera_grpc_request_duration_seconds_bucket` en endpoint y Prometheus.
3. **Detector RCF:** mantener sin desplegar hasta que las series gRPC estén validadas y MLflow/imagen estén listos. Ya se corrigió localmente `PROMETHEUS_URL` de `:9090` a `:80`, se endureció el parseo y se enlazó una regla nativa en `values.yaml`; los cambios no se han desplegado. El chart soporta reglas nativas sin Operator y el render local con `31.3.1` pasó. No aplicar el recurso `PrometheusRule` porque no existe CRD/controlador. Alertmanager sigue deshabilitado: la regla no enviaría notificaciones.
4. **Alertas y observabilidad extendida:** Alertmanager no está habilitado, por lo que la regla nativa puede evaluarse una vez cargada, pero no hay notificaciones. Loki, Jaeger y OpenTelemetry Collector tampoco están desplegados. Acordar su alcance/recursos y destinatarios antes de incorporarlos.
5. **Dashboards:** los paneles HTTP de pagos pueden seguir en `No data` sin tráfico de negocio; no generar transacciones artificiales. Confirmar si el ConfigMap desplegado coincide con las consultas locales de máximo por pod.
6. **Validación local del chart tras cambios:** renderizar Helm con `values.yaml` actualizado antes de cualquier `helm upgrade`; no aplicar al clúster sin revisar el diff.
7. **Pruebas de RCF:** `cargo test --locked` no pudo compilar en Windows porque falta el linker MSVC `link.exe`; solo está instalado el target `x86_64-pc-windows-msvc`, y la VM de control-plane tampoco tiene `cargo`/`rustc`. Docker local tampoco está disponible porque el daemon Docker Desktop no está iniciado; no intenté iniciarlo ni instalar toolchains. Validar los tests en el pipeline Linux/Jenkins o en un entorno de desarrollo con toolchain Rust antes de publicar la imagen.
8. **Calibración/MLflow:** el código ejecuta una calibración sintética al iniciar y registra esos resultados en MLflow. Antes de producción, acordar con Integrante 2 cómo etiquetar claramente esos runs como sintéticos o impedir que se confundan con calibraciones basadas en datos operativos.
9. **Validación visual de Grafana:** provisioning y datasource están comprobados por API/logs, pero los paneles gRPC/HTTP pueden mostrar `No data` por la base sin tablas y por falta de tráfico válido. Cuando la base se repare, abrir dashboards Negocio y Técnico por el túnel SSH, confirmar que las consultas muestran series y reportar cualquier error visual.
8. **Validación visual de Grafana:** provisioning y ConfigMap están comprobados por API/logs, pero los paneles gRPC/HTTP pueden mostrar `No data` por la base sin tablas y por falta de tráfico válido. Cuando la base se repare, abrir los dashboards Negocio y Técnico por el túnel SSH, confirmar que las consultas muestran las series esperadas y reportar cualquier error visual.

## Límites y siguientes tareas

- Esta instalación inicial **no** incluye Loki, Jaeger, OpenTelemetry Collector ni Alertmanager. Grafana sí está desplegado en el clúster.
- No incluye `ServiceMonitor`/`PrometheusRule` CRDs. El clúster confirmó que `prometheusrules.monitoring.coreos.com` no existe y que no hay detector RCF ni MLflow desplegados en `aplicacion`. El manifiesto `fase3/aplicacion/detector-rcf/k8s/regla-alerta-rcf.yaml` define un `PrometheusRule`, por lo que no se puede aplicar sin ese CRD/controlador. Se preparó la regla equivalente en formato nativo Prometheus en `fase3/plataforma/observabilidad/alerting_rules.yml`; ambas usan `ticketera_rcf_anomalia_detectada == 1`, pero la nativa aún no está enlazada a `serverFiles`/`ruleFiles` del release activo ni cargada. Habilitarla solo después de desplegar y validar el detector, y revisar sintaxis con `promtool`.
- El Deployment versionado del detector RCF ya apunta localmente a `http://prometheus-server.observabilidad.svc.cluster.local:80`, puerto del Service. Este manifiesto actualizado todavía no se ha desplegado. Sus consultas dependen de series gRPC aún no validadas; además, la única RPC de lectura intentada falló porque PostgreSQL reportó que no existe `inventario.asientos`. La configuración e init scripts inspeccionados sugieren migraciones incompletas en `inventario_db`/`pagos_db` y schemas legacy, respaldado por errores de relaciones ausentes en logs; revisar catálogo y acordar recuperación con el responsable de PostgreSQL antes de reintentar.
- El scrape por anotaciones depende de las anotaciones y rutas efectivas de pods/Services. La validación inicial confirmó targets `up`, no la corrección semántica de cada métrica de negocio.
- Las consultas deben revisarse contra las métricas reales. En particular, no asumir compatibilidad del Detector RCF: este chart no instala Prometheus Operator ni procesa `PrometheusRule`. La etiqueta desplegada `inventario:18fecf0` corresponde, según Integrante 2, al build Jenkins #10 exitoso y contiene el commit de instrumentación; aun así, las series gRPC no se validaron porque la RPC de lectura falló al acceder al esquema PostgreSQL ausente.
- Los dashboards están provisionados en Grafana; Kafka fue validado visualmente y el panel de reinicios se quitó porque `kube-state-metrics` está deshabilitado. La RPC de lectura autorizada con `.proto` y `evento_id` válido ya se intentó, pero falló por ausencia de `inventario.asientos` en la base consultada. La revisión de configuración/init scripts y logs apunta a un problema de inicialización de varias bases, aún pendiente de confirmar mediante catálogo de PostgreSQL. Tras revisión/autorización del responsable, validar el esquema y repetir la lectura para confirmar las métricas gRPC. El dashboard de negocio usa métricas de inventario observadas, pero hay que validar su actualización y significado después de corregir la base.
- La retención y PVC son deliberadamente reducidos; revisar espacio libre y recursos del clúster antes de extenderlos.
- No almacenar credenciales ni secretos de notificación en este directorio.
