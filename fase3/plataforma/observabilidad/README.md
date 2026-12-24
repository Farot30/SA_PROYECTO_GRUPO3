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

Las primeras consultas para `ticketera_grpc_requests_total` y `ticketera_grpc_request_duration_seconds_bucket` devolvieron vectores vacíos. Se transfirió el `.proto` al control-plane y se invocó `ticketera.v1.TicketeraService/ObtenerDisponibilidad` con `evt-estadio-2026`; según el código, el método es de solo lectura. La RPC llegó al servicio, pero falló con `relation "inventario.asientos" does not exist`, así que no se obtuvo una respuesta exitosa. En una comprobación remota posterior, Prometheus mostró `up=1` en ambos pods de inventario y ya registró el intento con `code="Internal"` para `ObtenerDisponibilidad`; también aparecieron los 11 buckets del histograma en una réplica. Las tres expresiones PromQL del detector fueron aceptadas por Prometheus: la latencia p95 devolvió `NaN` por falta de muestras suficientes para `rate(...[5m])`, mientras las tasas agregadas de errores y tráfico devolvieron `0` en la consulta puntual. El cliente RCF exige un valor finito para cada señal, así que descarta con error ese punto que contiene `NaN` y no evalúa el modelo; no sustituye latencia ausente por cero. Esto confirma que la instrumentación y el scrape reciben al menos el intento fallido, pero no valida una RPC exitosa ni el comportamiento con datos de negocio. El pod diagnóstico se eliminó automáticamente y el ConfigMap temporal `proto-diagnostico` fue borrado. No se modificaron reservas ni ventas. El panel técnico local de errores gRPC filtra `code!="Ok"`, coherente con tonic; el ConfigMap remoto aún conserva el filtro previo `code!~"OK|Ok"`.

La inspección por SSH confirmó que `ticketera-platform-config` apunta inventario a `inventario_db`, mientras `postgres-config` inicializa con `POSTGRES_DB=ticketera`. El ConfigMap `postgres-init-scripts` contiene solo `01-databases-and-schemas.sql`: crea las bases `inventario_db`/`pagos_db` y schemas legacy en `ticketera`, pero no las tablas de aplicación. El StatefulSet monta ese único archivo en `/docker-entrypoint-initdb.d`; no monta `02-inventario-db.sql`, `03-pagos-db.sql` ni el SQL de tablas del monolito. El catálogo confirmó que existen `ticketera`, `inventario_db` y `pagos_db`. El inventario detallado posterior del responsable confirmó los esquemas y objetos: `ticketera` contiene `catalogo`, `notificaciones`, `ordenes` y `public`, todos sin tablas; `inventario_db` solo contiene `public` y no tiene esquema `inventario`; `pagos_db` solo contiene `public` y no tiene esquema `pagos`. En las tres bases hay cero tablas de usuario. Esto confirma que faltan los DDL de aplicación, no solo las semillas. Los tamaños de base observados anteriormente fueron 7,591 kB cada una; incluyen catálogos/overhead y no permiten inferir filas de aplicación. La última revisión de solo lectura confirmó que `postgres-0` está `Running` y el PVC `postgres-data-postgres-0` sigue `Bound` (5 GiB, `local-path`, worker-1); no se ejecutó SQL ni reinicio. El tamaño por base no permite deducir si hay filas de aplicación ni sustituye un respaldo. Los logs previamente observados reportaron relaciones ausentes `inventario.asientos`, `inventario.outbox`, `inventario.reservas`, `pagos.outbox` y relaciones legacy de `ordenes`/`notificaciones`; en consultas de ventana de 10 minutos hubo miles de líneas de error, que no equivalen a requests únicos. Una verificación remota posterior encontró deployments de aplicación con pods `Ready`, sin eventos recientes, pero con reinicios históricos (inventario exit 1/255, monolito exit 255, pagos exit 137/143); no se atribuyen esos reinicios a PostgreSQL sin logs correlacionados. La consulta de logs más reciente no pudo recoger salida confiable por problemas de quoting SSH/PowerShell y no se interpreta como ausencia de errores actuales. No había eventos en `datos` en la consulta realizada.

Esto confirma que faltan tablas de usuario y que la configuración de init actual no instala los esquemas de aplicación. PostgreSQL solo ejecuta `/docker-entrypoint-initdb.d` cuando inicializa un directorio de datos vacío: cambiar el ConfigMap o reiniciar no migra este PVC; borrarlo puede destruir datos. No se ejecutó DDL, seed ni reinicio. El estado de las series gRPC sigue sin validar, no se atribuye a un fallo confirmado de instrumentación. `kafka_consumergroup_members` sí mostró cuatro grupos activos (`schema-registry` 2, `ticketera-ordenes-aprobado` 2, `ticketera-ordenes-rechazado` 2 y `ticketera-pagos` 4); Kafka fue validado visualmente en Grafana. El panel de reinicios se quitó porque `kube-state-metrics` está deshabilitado. Los paneles que dependen de tráfico gRPC/HTTP pertinente pueden mostrar `No data`; no generar tráfico artificial. La versión local del dashboard etiqueta `max(rate(...))` como máximo por pod, no como total exacto del clúster; confirmar sincronía con el ConfigMap activo si se retoma ese trabajo. La consulta remota del ConfigMap confirmó que el dashboard técnico aún usa `code!~"OK|Ok"`, mientras el archivo local ya fue corregido a `code!="Ok"`; no se sincronizó.

Los DDL versionados que deben revisar los responsables son `fase2/aplicacion/sql/01-monolito-ticketera.sql` (`ticketera`: `catalogo.eventos`, `catalogo.zonas`, `ordenes.ordenes`, `ordenes.outbox`, `notificaciones.boletos`, `notificaciones.outbox`), `02-inventario-db.sql` (`inventario_db`: `inventario.asientos`, `inventario.reservas`, `inventario.outbox`, además de semilla de asientos) y `03-pagos-db.sql` (`pagos_db`: `pagos.pagos`, `pagos.outbox`). El responsable confirmó que actualmente esas tablas no existen en ninguna de las tres bases. Las semillas de los scripts 01 y 02 son operaciones de escritura: el primero inserta 2 eventos y 3 zonas; el segundo inserta 10 asientos iniciales y genera 1,000 asientos de Venta Flash. El 03 no incluye semilla. No deben ejecutarse sin aprobación explícita de datos iniciales. El ConfigMap `postgres-init-scripts` actual instala solo bases/esquemas iniciales, no estos DDL. No se localizó un respaldo verificable en el repositorio ni en los Jobs/CronJobs revisados; no se confirmó si existe uno en almacenamiento externo. No se generó ni verificó ningún backup y no se ejecutó migración. Si el equipo decide realizar DDL o semillas, el responsable de PostgreSQL debe coordinar antes un respaldo verificable y aprobar explícitamente el alcance. No ejecutar cambios a PostgreSQL como parte del trabajo de observabilidad. Antes de cualquier escritura DDL/semilla se recomienda generar y verificar un respaldo fuera del pod/PVC conforme al procedimiento aprobado por el responsable. No se generó ni verificó ningún backup, y una ubicación propuesta no debe interpretarse como artefacto existente.a copia local. La credencial anterior debe rotarse por la exposición accidental descrita arriba; después, usar únicamente `secretKeyRef` en un Job temporal y nunca imprimir el entorno del pod. La consulta de inventario solo devuelve metadatos, nunca contenido de filas. El siguiente paso no es aplicar DDL/semillas, sino acordar destino y autorización explícita del respaldo. Después se decide el alcance de DDL frente a semillas. El respaldo es una etapa separada: no iniciar `pg_dump` hasta que se autoricen y confirmen destino, cobertura y manejo seguro de credenciales.

## Documentación operativa de Integrante 3

- [ADR-008: SLOs y estrategia de alertas](../../docs/adrs/adr-008-slos-y-estrategia-alertas.md): objetivos propuestos, criterios de medición y límites de activación.
- [Catálogo de métricas](../../docs/catalogo-metricas-observabilidad.md): métricas observadas frente a definidas localmente y reglas de interpretación.
- [Runbook de alertas y observabilidad](../../docs/runbook-alertas-observabilidad.md): diagnóstico seguro de scraping, gRPC, p95, alertas y escalamiento.
- [Postmortem: esquema PostgreSQL ausente](../../docs/postmortem-postgresql-esquema-ausente.md): evidencia confirmada, impacto y acciones pendientes sin afirmar que hubo recuperación.
- [Diagrama de flujo de observabilidad](../../docs/diagramas/flujo-observabilidad-fase3.mmd): componentes activos y no desplegados.

Estado: Prometheus y Grafana están desplegados parcialmente; scrape de infraestructura y Kafka validado. SLOs y alertas siguen propuestos/no activos. Loki, Collector/Alloy, Jaeger, Alertmanager, RCF y MLflow no están desplegados. La inspección visual de Grafana para métricas de negocio queda pendiente hasta disponer de telemetría válida; no es necesaria para este cierre documental.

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

- Verificación SSH de solo lectura más reciente: los tres nodos están `Ready`; Prometheus y Grafana están `Running`. En `aplicacion`, `inventario-svc` y `monolito` están `2/2`, pero `pagos-svc` está `0/2` con reinicios recientes; los eventos muestran fallos de probes de salud.
- Logs recientes de `pagos-svc` muestran `password authentication failed` al conectar como `ticketera_admin` y errores por relaciones de aplicación ausentes. Esto coincide temporalmente con una rotación de contraseña reportada por el usuario, pero no confirma qué Secret/credencial está desincronizado. No se leyó ningún Secret ni se modificó configuración. Escalar al responsable de DB/Aplicación para sincronizar la credencial nueva de forma segura y resolver las relaciones ausentes; no revertir la rotación ni pegar credenciales en logs o Git.
- Prometheus desplegado con Helm `prometheus-community/prometheus` `31.3.1`, release `deployed` revisión 2; PVC 4 GiB y Service interno `ClusterIP`. En la comprobación remota posterior, dos targets de inventario aparecen `up=1`; Prometheus ya ingiere `ticketera_grpc_requests_total{method="ObtenerDisponibilidad",code="Internal"}` y buckets de latencia desde al menos un pod, resultado del intento de lectura que falló por relación inexistente. Las tres expresiones PromQL del detector fueron aceptadas; las tasas agregadas de errores y tráfico dieron `0` en la consulta puntual, pero la latencia p95 dio `NaN` por falta de muestras suficientes en `rate(...[5m])`. El cliente RCF rechaza valores no finitos y omite esa evaluación. La lectura remota del ConfigMap `prometheus-server` mostró `alerting_rules.yml: {}`, y `/api/v1/rules` devolvió `groups: []`, por lo que no hay reglas activas en el release.
- Grafana desplegado con PVC 2 GiB y Service `ClusterIP`; acceso privado por túnel SSH comprobado. Dashboards de negocio y técnico provisionados; Kafka validado visualmente. La lectura remota confirma los títulos de paneles gRPC, Kafka y HTTP de pagos, además de los paneles de negocio con máximos entre réplicas; el datasource activo apunta a `http://prometheus-server.observabilidad.svc.cluster.local:80`. Logs de Grafana confirman provisioning finalizado y canales para ambos UIDs. Hubo advertencias de plugin `xychart` duplicado y locks SQLite durante el arranque, pero no se observaron errores en los últimos 15 minutos.
- Prometheus scrapea pods anotados; los dos pods de inventario reportaron `up=1`, al igual que los targets de infraestructura previamente listados en esta guía.
- `/metrics` de ambos pods de inventario devuelve HTTP 200. Se revisó su contenido y no mostró métricas gRPC.
- Se probó una llamada gRPC de disponibilidad de solo lectura con `.proto`; llegó a la aplicación y falló porque falta `inventario.asientos`. Prometheus registró ese intento como `code="Internal"` y obtuvo buckets en una réplica; el p95 no es calculable aún. El pod y ConfigMap de diagnóstico ya fueron eliminados.
- Por SSH se confirmó que existen las tres bases PostgreSQL, no hay tablas de usuario en ninguna de ellas, el init ConfigMap monta solo `01-databases-and-schemas.sql`, y el PVC PostgreSQL está `Bound`. Logs confirman errores por tablas ausentes. En una consulta posterior, PostgreSQL estaba `Running`, el PVC seguía `Bound` y Prometheus ya registró el intento gRPC fallido con `code="Internal"` y buckets de histograma; el p95 aún devuelve `NaN` por falta de muestras.
- No se ejecutó SQL de escritura, migración, seed, reserva/compra ni reinicio de PostgreSQL.
- El `values.yaml` local de Prometheus no redefine `scrape_configs` del chart y deja `serverFiles.alerting_rules.yml` vacío mientras el Detector RCF no esté desplegado ni validado. `helm template` con chart `31.3.1` renderiza correctamente los scrape jobs predeterminados y la configuración sin reglas activas. Este archivo local no se ha aplicado a la release activa.
- La revisión local del repositorio de Grafana coincide en títulos y consultas salvo el filtro local pendiente de error gRPC `code!="Ok"`; el ConfigMap remoto aún usa `code!~"OK|Ok"`. No se aplicó la diferencia. No se hizo una inspección del navegador en esta etapa; queda para cuando existan resultados de operaciones válidas tras la recuperación de PostgreSQL.
- Preparación local del Detector RCF: tanto `PROMETHEUS_URL` del manifiesto como su valor por defecto en código apuntan a `:80` (puerto real del Service); el cliente ahora deserializa `resultType` correctamente y rechaza vectores vacíos, múltiples series, tipos inesperados, valores no finitos o negativos en vez de tratarlos como cero. Se añadieron pruebas unitarias de respuestas Prometheus y de manejo seguro de errores de búsqueda de experimento MLflow (solo crea el experimento ante `RESOURCE_DOES_NOT_EXIST`). El ciclo de detección omite la evaluación en errores de consulta y limpia el indicador de anomalía activa para no dejar una alarma obsoleta. Las definiciones de alerta nativa Prometheus y `PrometheusRule` usan `ticketera_rcf_anomalia_detectada == 1`, que el detector limpia al fallar una consulta. La regla nativa existe como archivo separado, pero se mantiene fuera del `values.yaml` hasta que RCF esté desplegado y validado.

### Pendientes priorizados

1. **Base PostgreSQL (fuera del alcance operativo inmediato de Integrante 3):** se confirmó que no hay tablas de usuario; la RPC de disponibilidad está bloqueada por esquema ausente. No se aplicaron DDL, semillas ni reinicios, y no existe backup verificado conocido. El responsable de PostgreSQL y Aplicación debe decidir alcance y ejecutar una recuperación controlada; si se realizarán escrituras, preparar antes un respaldo verificable fuera del pod/PVC. No se necesita para completar los entregables documentales de observabilidad.
2. **Aprobar alcance de esquema/datos:** después del backup, el responsable de aplicación debe confirmar si se autorizan los scripts completos o si se separan DDL y semillas. Los scripts versionados 01 y 02 mezclan DDL con inserts; ejecutar esos archivos completos también insertaría 2 eventos/3 zonas y 1,010 asientos. Para aplicar solo DDL, preparar y revisar un cambio de scripts separado (no existe aún). Verificar dependencias de aplicación y compatibilidad con `CREATE ... IF NOT EXISTS`; no asumir que esto migra o reconcilia objetos preexistentes. No borrar/recrear el PVC ni confiar en reiniciar para reprocesar init scripts.
3. **Revalidar aplicación tras migración autorizada:** confirmar esquemas, tablas, índices/restricciones y conteos semilla aprobados por catálogo; ejecutar solo lectura de disponibilidad con `.proto` y `evento_id` aprobado; validar métricas gRPC en endpoint y Prometheus.
4. **Detector RCF:** mantener sin desplegar hasta validar series gRPC, imagen y MLflow. `PROMETHEUS_URL` local apunta a `:80`; el cliente rechaza vectores vacíos/no finitos. No hay reglas activas en el `values.yaml` local ni en el release del clúster; revisar y agregar la regla RCF solo después de desplegar y validar el detector. No aplicar `PrometheusRule`: el CRD no existe. Alertmanager está deshabilitado.
5. **Dashboards:** el filtro local de errores gRPC usa `code!="Ok"`; aún no se aplicó al ConfigMap activo. Los paneles HTTP de pagos pueden mostrar `No data` sin tráfico normal; no generar transacciones artificiales.
6. **Pruebas RCF:** `cargo test --locked` no compiló en Windows por falta de MSVC `link.exe`; la VM no tiene Rust y Docker Desktop no está iniciado. Validar en Jenkins Linux o un entorno con toolchain antes de publicar.
7. **Calibración/MLflow:** acordar con Integrante 2 cómo distinguir la calibración sintética de runs operativos. MLflow usa SQLite en PVC RWO, 1 réplica; documentar respaldo/restauración antes de escalar.
8. **Verificación visual Grafana:** hacerla después de recuperar PostgreSQL y obtener una RPC exitosa con muestras válidas; revisar dashboards Negocio y Técnico por túnel SSH.

## Límites y siguientes tareas

- Esta instalación inicial **no** incluye Loki, Jaeger, OpenTelemetry Collector ni Alertmanager. Grafana sí está desplegado en el clúster.
- No incluye `ServiceMonitor`/`PrometheusRule` CRDs. El clúster confirmó que `prometheusrules.monitoring.coreos.com` no existe y que no hay detector RCF ni MLflow desplegados en `aplicacion`. El manifiesto `fase3/aplicacion/detector-rcf/k8s/regla-alerta-rcf.yaml` define un `PrometheusRule`, por lo que no se puede aplicar sin ese CRD/controlador. Se preparó la regla equivalente en formato nativo Prometheus en `fase3/plataforma/observabilidad/alerting_rules.yml`; ambas usan `ticketera_rcf_anomalia_detectada == 1`. El `values.yaml` local deja `alerting_rules.yml` vacío mientras RCF no esté disponible; la lectura remota también mostró `alerting_rules.yml: {}` y `/api/v1/rules` devolvió `groups: []`. `/api/v1/alertmanagers` devolvió una lista vacía; Alertmanager está deshabilitado. Habilitarla solo después de desplegar y validar el detector, y revisar sintaxis con `promtool`.
- El Deployment versionado del detector RCF ya apunta localmente a `http://prometheus-server.observabilidad.svc.cluster.local:80`, puerto del Service. Este manifiesto actualizado todavía no se ha desplegado. Sus consultas dependen de series gRPC aún no validadas; además, la única RPC de lectura intentada falló porque PostgreSQL reportó que no existe `inventario.asientos`. La configuración e init scripts inspeccionados sugieren migraciones incompletas en `inventario_db`/`pagos_db` y schemas legacy, respaldado por errores de relaciones ausentes en logs; revisar catálogo y acordar recuperación con el responsable de PostgreSQL antes de reintentar.
- El scrape por anotaciones depende de las anotaciones y rutas efectivas de pods/Services. La validación inicial confirmó targets `up`, no la corrección semántica de cada métrica de negocio.
- Las consultas deben revisarse contra las métricas reales. En particular, no asumir compatibilidad del Detector RCF: este chart no instala Prometheus Operator ni procesa `PrometheusRule`. La etiqueta desplegada `inventario:18fecf0` corresponde, según Integrante 2, al build Jenkins #10 exitoso y contiene el commit de instrumentación. Prometheus sí registró el intento fallido con `code="Internal"` y los buckets; las consultas del detector fueron aceptadas, pero la latencia p95 devolvió `NaN` por falta de muestras y el cliente la rechaza. Aún falta validar una RPC exitosa después de recuperar las tablas PostgreSQL.
- Los dashboards están provisionados en Grafana; Kafka fue validado visualmente y el panel de reinicios se quitó porque `kube-state-metrics` está deshabilitado. La RPC de lectura autorizada con `.proto` y `evento_id` válido ya se intentó, pero falló por ausencia de `inventario.asientos` en la base consultada. La revisión de configuración/init scripts y logs apunta a un problema de inicialización de varias bases, aún pendiente de confirmar mediante catálogo de PostgreSQL. Tras revisión/autorización del responsable, validar el esquema y repetir la lectura para confirmar las métricas gRPC. El dashboard de negocio usa métricas de inventario observadas, pero hay que validar su actualización y significado después de corregir la base.
- La retención y PVC son deliberadamente reducidos; revisar espacio libre y recursos del clúster antes de extenderlos.
- No almacenar credenciales ni secretos de notificación en este directorio.
