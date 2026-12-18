# Guía para levantar Fase 2 en Linux

Guía de arranque para el equipo que prepara la plataforma en Linux. Ejecuta los comandos desde la raíz del repositorio, dentro de `fase2`:

```bash
cd /ruta/al/SA_PROYECTO_GRUPO3/fase2
```

> Esta guía separa el despliegue en un clúster Linux con `kubeadm` (objetivo de plataforma) de la alternativa local de desarrollo `kind`. No ejecutes ambos procedimientos sobre el mismo contexto por accidente. Verifica siempre `kubectl config current-context` antes de aplicar manifiestos.
>
> Los recursos de Kafka usan PVCs persistentes con `deleteClaim: false`. No borres PVCs ni ejecutes `kind delete cluster` si necesitas conservar los datos.

## 1. Requisitos

Para Kubernetes Linux (kubeadm):

- Nodos Linux accesibles por SSH, con conectividad entre nodos y nombres/IPs estables.
- Runtime de contenedores compatible con Kubernetes (por ejemplo, containerd).
- `kubeadm`, `kubelet`, `kubectl`, CNI y una `StorageClass` funcional.
- Acceso de administrador al control-plane para inicializar el clúster y aplicar los recursos base.
- Acceso a Internet o un registry accesible para descargar imágenes.

Para desarrollo local con kind, además de lo anterior del lado de la máquina local, instala Docker y `kind`.

Comprueba las herramientas:

```bash
kubectl version --client
kubeadm version
containerd --version
```

Los scripts de `plataforma/bootstrap/` son una base de configuración; revisa sus variables, interfaces, CIDR y versiones antes de ejecutarlos en los nodos. No copies los CIDR de ejemplo sin compararlos con la red del entorno.

## 2. Arranque de un clúster Linux con kubeadm

Los siguientes pasos son una secuencia orientativa. Los comandos privilegiados se ejecutan en cada nodo indicado y deben ajustarse a la distribución Linux, runtime, red y versiones aprobadas por el equipo. Primero confirma la versión de Kubernetes y el procedimiento de instalación definido para el laboratorio.

### 2.1 Preparar nodos

En cada nodo, sigue el procedimiento del sistema operativo para instalar y configurar containerd, kubelet y kubeadm. Revisa el script de preparación antes de ejecutarlo:

```bash
sed -n '1,240p' plataforma/bootstrap/01-prereqs-nodos.sh
```

Después de verificar que coincide con el sistema y la red del entorno, ejecútalo como administrador en cada nodo que corresponda:

```bash
sudo bash plataforma/bootstrap/01-prereqs-nodos.sh
```

No continúes si el runtime o kubelet no están activos en todos los nodos.

### 2.2 Inicializar control-plane

Revisa primero la configuración y el script:

```bash
cat plataforma/bootstrap/kubeadm-config.yaml
sed -n '1,240p' plataforma/bootstrap/02-init-control-plane.sh
```

Ajusta los valores de red/dirección según el entorno. Inicializa el control-plane siguiendo el procedimiento del proyecto. Si el script realiza esa inicialización, ejecútalo en el control-plane:

```bash
sudo bash plataforma/bootstrap/02-init-control-plane.sh
```

Configura `kubectl` para el usuario administrador siguiendo la salida de `kubeadm init` y la política del equipo. No copies el kubeconfig administrativo a ubicaciones compartidas.

Valida acceso y estado antes de seguir:

```bash
kubectl config current-context
kubectl get nodes -o wide
kubectl get --raw='/readyz?verbose'
```

El API debe responder correctamente y el control-plane debe estar `Ready`. Si etcd aparece como no listo, detente y revisa los logs del control-plane; no despliegues Kafka sobre un API inestable.

### 2.3 Instalar CNI y añadir workers

Instala el CNI aprobado para el clúster y espera a que los nodos estén `Ready`. Después, usa el comando `kubeadm join` generado por `kubeadm init`. Revisa el script antes de usarlo:

```bash
sed -n '1,200p' plataforma/bootstrap/03-join-worker.sh
```

Ejecuta el comando de unión en cada worker con el token vigente, manteniéndolo fuera de Git y de chats. Confirma los nodos:

```bash
kubectl get nodes -o wide
```

### 2.4 Configurar almacenamiento

Revisa y aplica la configuración de almacenamiento local solo si corresponde a la topología y al provisionador instalado:

```bash
cat plataforma/bootstrap/storage-local-path.yaml
kubectl apply -f plataforma/bootstrap/storage-local-path.yaml
kubectl get storageclass
```

Confirma que exista una `StorageClass` predeterminada o que los PVC indiquen explícitamente la clase correcta antes de crear workloads con estado.

## 3. Recursos base de Kubernetes

Comprueba el contexto y crea los namespaces:

```bash
kubectl config current-context
kubectl apply -f plataforma/namespaces/namespaces.yaml
kubectl get namespaces
```

Crea los Secrets a partir de la plantilla; cambia todos los valores de ejemplo por credenciales únicas, almacenadas de forma segura. No subas el archivo con credenciales reales al repositorio:

```bash
cp plataforma/config/secrets.example.yaml plataforma/config/secrets.local.yaml
chmod 600 plataforma/config/secrets.local.yaml
$EDITOR plataforma/config/secrets.local.yaml
kubectl apply -f plataforma/config/secrets.local.yaml
```

La plantilla también puede aplicarse desde un fichero temporal protegido o con `kubectl create secret`; no escribas contraseñas reales en el historial del shell. `secrets.local.yaml` debe permanecer ignorado por Git.

Aplica los ConfigMaps y datos. Verifica primero los nombres y referencias del manifiesto; el StatefulSet de PostgreSQL espera los ConfigMaps `postgres-config` y `postgres-init-scripts` y el Secret `ticketera-db-secrets` en `datos`:

```bash
kubectl apply -f plataforma/config/configmaps.yaml
kubectl apply -f plataforma/datos/postgres-init-configmap.yaml
kubectl apply -f plataforma/datos/postgres-statefulset.yaml
kubectl apply -f plataforma/datos/redis-statefulset.yaml
kubectl get pods,pvc -n datos
```

Espera a que los pods estén `Ready` y a que los PVC estén `Bound` antes de continuar. Si el nombre/referencia de un ConfigMap no coincide con el StatefulSet, corrige la configuración con el responsable antes de aplicar; no borres PVCs para resolver problemas de arranque.

## 4. Instalar Strimzi y Kafka

Usa la versión de Strimzi acordada para el proyecto; evita `latest` en entornos reproducibles. El documento del directorio Kafka explica la instalación y los recursos. Ejecuta los comandos desde `fase2/plataforma/kafka`:

```bash
cd plataforma/kafka
```

Si se usa la instalación oficial del operador, verifica primero la versión y el namespace que corresponde. El ejemplo versionado como `latest` en `strimzi-install.md` es orientativo, no garantiza una instalación reproducible:

```bash
kubectl create namespace plataforma --dry-run=client -o yaml | kubectl apply -f -
kubectl create -f 'https://strimzi.io/install/latest?namespace=plataforma' -n plataforma
kubectl wait --for=condition=Available deployment/strimzi-cluster-operator -n plataforma --timeout=5m
```

Si el operador y las CRDs ya están instalados, no repitas la instalación; verifica primero:

```bash
kubectl get deployment strimzi-cluster-operator -n plataforma
kubectl get crd kafkas.kafka.strimzi.io kafkanodepools.kafka.strimzi.io kafkatopics.kafka.strimzi.io
```

Aplica los pools y el clúster en ese orden:

```bash
kubectl apply -f kafka-nodepools.yaml
kubectl apply -f kafka-cluster.yaml
kubectl wait kafka/ticketera-kafka --for=condition=Ready -n plataforma --timeout=15m
kubectl get kafka,kafkanodepool,pods,pvc -n plataforma -o wide
```

No avances mientras el recurso Kafka no esté `Ready=True`, sus brokers/controladores no estén listos o el API presente errores de etcd. Kafka tiene volúmenes persistentes: no uses `kubectl delete pvc` como reparación.

El bootstrap interno configurado es:

```text
ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092
```

Crea los tópicos después de que Kafka esté listo:

```bash
kubectl apply -f kafka-topics.yaml
kubectl get kafkatopics -n plataforma
```

Espera a que cada `KafkaTopic` muestre `READY=True` (la columna `READY` puede aparecer vacía mientras el operador lo reconcilia).

## 5. Schema Registry y esquemas Avro

Desde `fase2/plataforma/kafka`:

```bash
kubectl apply -f schema-registry.yaml
kubectl rollout status deployment/schema-registry -n plataforma --timeout=5m
```

Los esquemas existentes están en `fase2/contratos/avro`. Crea o actualiza el ConfigMap con esos seis archivos:

```bash
kubectl create configmap ticketera-avro-schemas \
  --from-file=../../contratos/avro \
  -n plataforma --dry-run=client -o yaml | kubectl apply -f -
```

Luego registra los esquemas con el Job y espera su finalización:

```bash
kubectl apply -f avro-init-job.yaml
kubectl wait --for=condition=complete job/avro-schema-init -n plataforma --timeout=3m
kubectl logs job/avro-schema-init -n plataforma
```

Verifica que los sujetos estén registrados consultando Schema Registry desde un pod temporal dentro del clúster:

```bash
kubectl run curl-sr --rm -i --restart=Never \
  --image=curlimages/curl:8.10.1 -n plataforma -- \
  curl -fsS http://schema-registry.plataforma.svc.cluster.local:8081/subjects
```

La URL interna para los servicios es `http://schema-registry.plataforma.svc.cluster.local:8081`.

## 6. Identidad y gateway

Aplica Keycloak solo después de confirmar que el Secret y ConfigMap referenciados por su manifiesto existen:

```bash
kubectl apply -f plataforma/identidad/keycloak.yaml
kubectl rollout status deployment/keycloak -n plataforma --timeout=10m
```

Revisa `plataforma/gateway/README.md` antes de instalar Envoy/Gateway API. Aplica únicamente los recursos correspondientes al controlador y a la versión instalada; no des por sentado que instalar un `Ingress` instala también su controlador:

```bash
kubectl apply -f plataforma/gateway/envoy-configmap.yaml
kubectl apply -f plataforma/gateway/envoy-deployment.yaml
kubectl apply -f plataforma/gateway/ingress-grpc.yaml
kubectl get pods,svc -n plataforma
```

## 7. Observabilidad

Observabilidad se instala en `observabilidad`. Si Grafana requiere el Secret `grafana-admin`, créalo mediante un gestor de secretos o la herramienta aprobada por el equipo; no pongas la contraseña en este documento ni en Git. Revisa los manifiestos y aplica:

```bash
kubectl apply -f plataforma/observabilidad/prometheus/
kubectl apply -f plataforma/observabilidad/grafana/
kubectl get pods -n observabilidad
```

Cuando los servicios de aplicación y el exporter estén desplegados, verifica targets desde la API de Prometheus o con port-forward. Los targets de servicios que todavía no existen aparecerán `DOWN` por DNS y eso no prueba un fallo de Prometheus. Para monitoreo de Kafka, verifica que el servicio exporter esté creado y que el target esté `UP`.

## 8. Verificación final

Ejecuta desde cualquier directorio del repositorio:

```bash
kubectl config current-context
kubectl get nodes
kubectl get pods -A
kubectl get kafka -n plataforma
kubectl get kafkatopics -n plataforma
kubectl get pvc -A
```

Antes de declarar terminado el arranque, confirma:

- API de Kubernetes listo y todos los nodos requeridos `Ready`.
- PVC necesarios `Bound`; conserva los PVC existentes al reiniciar cargas.
- Strimzi operator disponible y Kafka `Ready=True`.
- Tópicos y Schema Registry listos; el Job Avro completado y los sujetos visibles.
- Workloads `Ready` (no basta con que el estado muestre `Running`).
- Prometheus accesible y targets esperados `UP` para componentes desplegados.

Para consultar fallos sin imprimir configuraciones enormes:

```bash
kubectl get pods -A -o wide
kubectl get events -n plataforma --field-selector type=Warning --sort-by=.lastTimestamp
kubectl describe pod -n plataforma <pod>
kubectl logs -n plataforma <pod> --all-containers --previous --tail=100
```

Sustituye `<pod>` por el nombre real. No compartas la salida de Secrets ni logs que contengan credenciales.

## 9. Consideraciones operativas y decisiones del proyecto

Esta sección resume los aprendizajes de las pruebas locales y los puntos que deben revisarse antes de repetirlas en Linux. Los resultados obtenidos en `kind` no garantizan por sí solos el mismo comportamiento en un clúster `kubeadm`.

### Salud de Kubernetes y sobrecarga

- Un nodo `Ready` no basta para afirmar que el API está sano. Si `kubectl get --raw='/readyz?verbose'` muestra fallos `etcd` o `etcd-readiness`, detén los despliegues y estabiliza el control-plane primero.
- Hubo errores de timeout y `connection refused` en sondas de Strimzi, Kafka, Keycloak, Envoy y Entity Operator. Cuando varios componentes fallan al mismo tiempo, revisa primero API/etcd, presión de CPU/memoria del host, estado de los nodos y eventos; no aumentes sondas ni reinicies todo a ciegas.
- Los límites actuales de Kafka son modestos para un entorno real (broker: `1 CPU`/`1 GiB`, controller: `500m`/`512 MiB`). Dimensiona con el equipo y con recursos reales del clúster. No uses `kubectl top` como requisito si Metrics API no está instalada.
- Espera `Ready=True` en el recurso Kafka y `READY` en los pods; `Running` por sí solo no significa que el servicio esté listo.

### Persistencia y recuperación

- Los `KafkaNodePool` están configurados con PVCs persistentes y `deleteClaim: false`. No elimines PVCs ni recrees el clúster como una forma de solucionar un pod atascado: primero identifica el fallo y conserva los datos.
- Se observó un `FailedMount` donde el nodo no podía leer el PVC, junto con fallos de sincronización de ConfigMap y problemas del API. Si vuelve a ocurrir, captura `describe pod`, eventos del nodo, PVC/PV y salud del API antes de cambiar o borrar almacenamiento.
- Confirma la `StorageClass` y el provisionador en el clúster Linux. Un PVC `Pending` no se resuelve aumentando el timeout del pod.

### Kafka, Strimzi y topics

- Instala una versión de Strimzi compatible con las CRDs y manifiestos del repositorio. El ejemplo upstream con `latest` sirve para pruebas, pero no es reproducible para la entrega. Registra la versión exacta elegida.
- Primero deben estar saludables operador/CRDs, después `KafkaNodePool` y Kafka, y solo entonces los topics, exporter y dependientes. Reaplicar un YAML es normalmente idempotente, pero no arregla un operador/API inestable.
- `spec.kafkaExporter` aparece deprecado en Strimzi 1.4.0 y el operador anunció `spec.extraMetrics` como alternativa. La configuración actual sí permitió desplegar el exporter y Prometheus llegó a mostrar su target `UP`; no migres la configuración sin validar el formato requerido por esa versión y comprobar las métricas después.
- El query `kafka_consumergroup_lag` puede devolver un vector vacío si no existe un consumer group activo o si todavía no hay métricas para él. Eso no equivale automáticamente a que el exporter esté caído. Comprueba target, nombre de la métrica y presencia de grupos antes de concluir.
- Los seis `KafkaTopic` configurados son `reserva-creada`, `orden-creada`, `pago-aprobado`, `pago-rechazado`, `boleto-emitido` y `reserva-expirada`; la configuración local usa 6 particiones y factor de replicación 3. Revisa que el clúster tenga suficientes brokers y confirma `READY=True` en todos.

### Schema Registry y contratos Avro

- Schema Registry usa el bootstrap interno `ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092`, el topic `_schemas`, factor de replicación 3 y compatibilidad `BACKWARD`. Con tres brokers, verifica que `_schemas` pueda alcanzar ese factor.
- Los seis `.avsc` usados están en `fase2/contratos/avro`, no en `fase1/contratos/avro`. Desde `fase2/plataforma/kafka`, la ruta del ConfigMap es `../../contratos/avro`.
- El ConfigMap `ticketera-avro-schemas` debe crearse antes de aplicar el Job `avro-schema-init`. Confirma que el Job termine y que los seis subjects aparezcan en `/subjects`.
- El Job construye los subjects usando el nombre de archivo más `-value`; conserva esa convención o coordina cualquier cambio con el Integrante 2, que mantiene compatibilidad de contratos.
- Si la imagen de Schema Registry o del Job no está disponible en el registry del entorno, planifica acceso a Internet o un mirror aprobado. No sustituyas versiones sin probar compatibilidad.

### Prometheus y Grafana

- El target de Kafka Exporter llegó a estar `UP`. Los targets `inventario`, `monolito` y `pagos` aparecieron `DOWN` con `no such host` porque sus Services no existían en ese momento; vuelve a evaluarlos después de desplegar la aplicación.
- El Service `ticketera-kafka-kafka-exporter` usa puerto 9404 en la configuración actual. Comprueba que el Service tenga endpoints y que Prometheus lo scrapee antes de depurar el dashboard.
- Los pods de Prometheus/Grafana y sus rollouts también sufrieron demoras durante la inestabilidad del API. Evita aplicar varias carpetas a la vez; valida un componente por vez.
- Un `port-forward` debe permanecer ejecutándose en una terminal abierta mientras haces las consultas desde otra. Si se cierra, `localhost:9090`/`localhost:3000` dejarán de responder.

### Alcance local frente a entrega Linux

- El clúster local probado fue `kind-ticketera` con nodos contenedorizados. El clúster de entrega se espera Linux/kubeadm; redes, almacenamiento, balanceo, permisos y recursos serán diferentes.
- `kind` no equivale a alta disponibilidad real aunque permita varios nodos: todos comparten el host local. Repite verificaciones en el entorno aprobado antes de presentar evidencia.
- `kubectl get --raw='/readyz?verbose'` puede devolver texto diagnóstico junto con un código no exitoso. Comprueba las líneas individuales; `etcd` debe estar saludable antes de proceder.
- Los archivos de `fase2/definicion/` están ignorados por Git. Esta guía reside en `fase2/aplicacion/docs/`; confirma que esa ubicación esté versionada y sea accesible para el Integrante 1 antes de depender de ella.

## 10. Preguntas frecuentes para el Integrante 1

**¿A quién le toca instalar Kafka y Schema Registry?**  
Según la distribución de trabajo, al Integrante 1 le corresponden Kubernetes/plataforma, Strimzi/Kafka, Schema Registry y los recursos con estado. El Integrante 2 debe coordinar compatibilidad de los `.avsc`; el Integrante 3 integra Prometheus/Grafana y observa el exporter.

**¿Qué significa que `kubectl get kafka` muestre `READY=True`?**  
Que Strimzi considera reconciliado y listo el recurso Kafka en ese momento. Aun así, comprueba pods y topics; la condición puede cambiar si vuelve a fallar el API o un broker.

**¿Por qué `curl localhost:8080` dice `Connection refused`?**  
Ese puerto local solo responde si existe un proceso escuchando allí, por ejemplo un `kubectl port-forward` activo hacia un Service que exponga ese puerto. El API de Kubernetes no se publica automáticamente en `localhost:8080`. Verifica el comando de port-forward, el Service/puerto y deja esa terminal abierta.

**¿Por qué los pods dicen `Running` pero no `Ready`?**  
`Running` describe el estado del contenedor; `Ready` indica que sus probes pasan y puede recibir tráfico. Inspecciona eventos y logs recientes, además de dependencias (API, PVC, Kafka, credenciales y memoria). No declares el servicio operativo hasta tener readiness.

**¿Qué hacer si `/readyz` muestra error de etcd?**  
No desplegar ni reiniciar componentes de aplicación. Revisar el control-plane y sus logs, salud del disco/recursos, conectividad y logs de etcd siguiendo el procedimiento del administrador. Reanudar solo cuando `etcd` y el API estén sanos.

**¿Qué significa `FailedMount` con “no relationship found between node and PVC”?**  
El kubelet no pudo validar/acceder al PVC desde ese nodo; puede ser efecto de un API/informer inestable o de asociación/almacenamiento. Recopila `describe pod`, PVC/PV, eventos del nodo y estado de etcd. No borres el claim para probar.

**¿Por qué los seis KafkaTopic se crearon, pero `READY` aparece vacío?**  
La creación del objeto solo confirma que el API aceptó el manifiesto. El Topic Operator aún debe reconciliarlo. Revisa `kubectl get kafkatopic -n plataforma`, `describe kafkatopic`, eventos y Entity Operator; espera `READY=True`.

**¿Por qué Prometheus muestra targets de aplicación `DOWN` con `no such host`?**  
El DNS del Service no existe en ese namespace, normalmente porque aún no se desplegó ese servicio o porque el nombre/namespace configurado no coincide. No es prueba de que Prometheus esté roto. Comprueba `kubectl get svc,endpoints -n aplicacion` y contrasta con la configuración del scrape.

**¿Por qué `kafka_consumergroup_lag` no devuelve datos?**  
Puede no haber un grupo de consumidores activo o una serie de lag todavía. Confirma primero que el exporter esté `UP`, consulta las métricas expuestas y genera tráfico con un consumer group de prueba solo si el equipo lo autoriza.

**¿Es correcto usar `latest` para instalar Strimzi?**  
Es cómodo para una prueba inicial, pero no fija una versión y puede cambiar CRDs o comportamiento. Para reproducibilidad, acuerda y registra una versión exacta compatible con el manifiesto Kafka y la Kubernetes del entorno.

**¿Puedo borrar un pod o PVC para que arranque de nuevo?**  
Borrar un pod gestionado puede ser una acción de recuperación controlada, pero no es el primer diagnóstico y puede aumentar la interrupción. No borres PVCs ni Kafka; los PVCs contienen datos. Antes identifica causa, confirma réplicas/quórum y acuerda la acción con el responsable.

**¿Qué se debe enviar para pedir ayuda sin compartir demasiados datos?**  
Contexto (`kubectl config current-context`), `kubectl get nodes`, `kubectl get pods -n plataforma -o wide`, `kubectl get kafka -n plataforma`, condición `readyz` resumida y los últimos eventos Warning relevantes. Para un pod específico, `describe` y logs recientes limitados a unas 100 líneas. No envíes Secrets, tokens, kubeconfig ni contraseñas.

## 11. Integración con el trabajo del Integrante 3

El Integrante 3 se encarga de Jenkins/Helm, Prometheus/Grafana, la prueba de venta flash y documentación operativa. En el repositorio actual ya existen artefactos para esas áreas; su presencia no sustituye la validación de ejecución ni la evidencia final.

### Artefactos disponibles

- Pipeline y agente Jenkins: `plataforma/jenkins/Jenkinsfile`, `agent-pod.yaml` y `rbac.yaml`.
- Chart Helm: `plataforma/helm/ticketera/Chart.yaml`, `values.yaml` y `templates/`.
- Prometheus: ConfigMap, Deployment y Service bajo `plataforma/observabilidad/prometheus/`.
- Grafana: manifiestos y dashboards `tecnico.json` y `negocio.json` bajo `plataforma/observabilidad/grafana/`.
- Kafka Exporter: configuración en `plataforma/kafka/kafka-cluster.yaml`, Service `plataforma/kafka/kafka-exporter-service.yaml` y scrape job `kafka-exporter` en Prometheus.
- Pruebas: `plataforma/pruebas-carga/venta-flash.js` y `venta-flash-smoke.js`.
- Documentación: diagrama de pipeline, `plataforma/docs/reporte-venta-flash.md`, `runbook.md`, ADRs y diagramas.

**Importante sobre el estado:** los manifiestos, scripts, dashboards y plantillas están presentes, pero no todos prueban por sí solos que el entregable esté finalizado. Por ejemplo, `reporte-venta-flash.md` todavía indica `PLANTILLA - llenar tras ejecucion real`; hay que agregar resultados, capturas, verificación de cero sobreventa y condiciones del entorno autorizado. También debe conservarse evidencia de ejecución exitosa de Jenkins, `helm lint/template`, despliegue y rollback.

### Qué necesita revisar o coordinar el Integrante 1

1. **Acordar ownership.** El Integrante 1 es responsable de la plataforma y Kafka; el Integrante 3 configura scraping/dashboards. Confirmen quién instala Prometheus/Grafana y el Service del exporter en el clúster final para evitar que dos procesos gestionen el mismo recurso.
2. **Compartir datos de integración:** contexto/cluster autorizado, namespaces, nombres y puertos de Services, endpoints de métricas, versión de Kubernetes/Strimzi, hostname/registry de imágenes y disponibilidad de recursos. No compartir kubeconfig, tokens o contraseñas.
3. **Confirmar el exporter de Kafka.** Debe existir un Service con endpoints en puerto `9404`, y el target `kafka-exporter` en Prometheus debe quedar `UP`. Coordinar cualquier migración de `spec.kafkaExporter` deprecado con la versión exacta de Strimzi y validar las métricas tras el cambio.
4. **Confirmar nombres de tópicos y grupos.** El dashboard de lag depende de las métricas que exporta Kafka Exporter; para observar lag debe haber un consumer group activo. Si no hay consumidores/grupos, una consulta vacía puede ser normal.
5. **Entregar endpoints reales de aplicación.** Prometheus está configurado para los Services `monolito.aplicacion:9090/metrics`, `inventario-svc.aplicacion:9091/metrics` y `pagos-svc.aplicacion:9092/actuator/prometheus`. El Integrante 1 debe validar que los Services/rutas estén disponibles en el despliegue integrado; el Integrante 2 debe confirmar los endpoints que realmente exponen sus servicios.
6. **Revisar limitaciones del entorno.** En las pruebas locales el API/etcd tuvo inestabilidad, las sondas de Kafka/Strimzi fallaron por timeout y se observó un FailedMount de PVC. También faltaba Metrics API para `kubectl top`. Antes de una demo o venta flash, validar salud del clúster, CPU/memoria, PVC/StorageClass y que todos los pods estén `Ready`.
7. **Entregar la ventana segura de pruebas.** La venta flash es una carga significativa. Acordar ambiente autorizado, evento/datos de prueba, estrategia de limpieza o reseed, horario, endpoint, acceso a métricas y responsable de comprobar que no hubo sobreventa. No ejecutarla en producción ni con usuarios/datos reales.

### Verificaciones que puede ejecutar el Integrante 1 junto con el Integrante 3

Desde el contexto autorizado:

```bash
kubectl config current-context
kubectl get nodes
kubectl get pods -n plataforma -o wide
kubectl get kafka -n plataforma
kubectl get svc,endpoints -n plataforma
kubectl get svc,endpoints -n aplicacion
kubectl get pods -n observabilidad
```

Resultado esperado: nodos `Ready`; Kafka `Ready=True`; exporter y componentes de observabilidad listos; Service exporter con endpoint; Services de aplicación presentes cuando la aplicación ya esté desplegada. Confirmar también desde Prometheus que los targets esperados estén `UP`.

Para revisar el chart sin desplegar:

```bash
helm lint plataforma/helm/ticketera
helm template ticketera plataforma/helm/ticketera
```

Antes de un despliegue real, el pipeline requiere que el equipo configure registry/tag, credenciales de `registry-creds` y credencial/kubeconfig de despliegue. En el Jenkinsfile el bloque de kubeconfig está marcado como TODO; por tanto, no asumir que la etapa Deploy está lista para un entorno real hasta cerrar esa configuración y probarla. La selección de entorno del parámetro no debe sustituir una autorización explícita.

Para Prometheus, comprobar `/api/v1/targets`: Kafka Exporter debe estar `UP`; los jobs de aplicación solo cuando sus Services existan y respondan en las rutas configuradas. Para Grafana, verificar que los dos dashboards se carguen y que sus consultas devuelvan series reales, no solo que los JSON estén presentes.

### Criterios de cierre de la parte del Integrante 3

- Pipeline ejecutado exitosamente y evidencia del build/test; registry y credenciales configurados sin exponer secretos.
- `helm lint`/render correctos; despliegue y rollback demostrados en ambiente autorizado.
- Prometheus scrapeando Kafka y servicios de aplicación desplegados; dashboards técnico y de negocio con series reales.
- Prueba k6 autorizada ejecutada y reporte completado con versión, fecha, ambiente, parámetros, resultados, capturas y verificación de cero sobreventa.
- Runbook y diagramas accesibles desde la documentación del proyecto.
- Acuerdos de ownership, namespaces, puertos, recursos y contexto del clúster confirmados con Integrantes 1 y 2.

## 12. Alternativa de desarrollo con kind

Solo para pruebas locales desechables, crea el clúster usando el manifiesto existente:

```bash
kind create cluster --name ticketera --config plataforma/bootstrap/kind-config.yaml
kubectl config use-context kind-ticketera
kubectl get nodes
```

Luego sigue las secciones 3 a 8. En un host con varios proyectos, confirma el contexto antes de cada `kubectl apply`. kind es un clúster de desarrollo en contenedores; no sustituye al clúster Linux/kubeadm del entorno de entrega.

Para volver a usar un clúster existente, no lo recrees: verifica `kind get clusters`, `kubectl config current-context`, nodos, PVCs y el estado de Kafka. Borrar el clúster elimina los workloads y puede destruir los datos que residen en sus volúmenes.
