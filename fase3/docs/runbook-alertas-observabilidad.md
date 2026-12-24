# Runbook de observabilidad — Fase 3

## Estado operativo conocido

- Prometheus release `prometheus` (`prometheus-community/prometheus` 31.3.1) y Grafana están desplegados en `observabilidad` con Services `ClusterIP`.
- Acceder por túnel SSH temporal; no exponer UIs públicamente.
- Prometheus scrapeó dos réplicas de inventario (`up=1`).
- PostgreSQL tiene las bases pero no las tablas de aplicación; la llamada `ObtenerDisponibilidad` falló con `relation "inventario.asientos" does not exist`.
- Prometheus registró el fallo como `ticketera_grpc_requests_total{method="ObtenerDisponibilidad",code="Internal"}`. El p95 sigue no disponible/`NaN` por insuficiencia de muestras.
- No hay reglas cargadas (`/api/v1/rules` devolvió `groups: []`) ni Alertmanager activo. El detector RCF y MLflow no están desplegados.
- No ejecutar compras, reservas, semillas o SQL como prueba sin aprobación del responsable.
- Verificación SSH de solo lectura más reciente: `pagos-svc` estaba `0/2 Ready` con reinicios por probes; sus logs reportaron autenticación PostgreSQL fallida para `ticketera_admin` y relaciones ausentes. La rotación de credencial fue reportada por el usuario, pero no se inspeccionaron Secrets y no se confirma cuál configuración quedó desincronizada.

## Acceso seguro

Desde la estación de trabajo, conectar al control-plane por SSH con la clave local autorizada y abrir solo un port-forward durante la sesión. No imprimir Secrets, `env` de contenedores ni credenciales. No guardar kubeconfig o contraseñas en Git.

```bash
kubectl port-forward -n observabilidad svc/prometheus-server 9090:80
kubectl port-forward -n observabilidad svc/grafana 3000:3000
```

Usa una terminal por túnel y detenerlo con `Ctrl+C` al terminar.

## Diagnóstico: target Prometheus ausente o `up=0`

1. Consultar targets: `http://localhost:9090/api/v1/targets`.
2. Consultar los pods anotados y su estado sin exponer configuración secreta:

   ```bash
   kubectl get pods -n aplicacion -o wide
   kubectl describe pod -n aplicacion <pod>
   ```

3. Verificar que el pod tenga anotaciones `prometheus.io/scrape`, `prometheus.io/path` y `prometheus.io/port` correctas.
4. Si está `up=0`, revisar `kubectl logs` y eventos del pod; no reiniciar por rutina.
5. Distinguir target caído de ausencia de métricas de aplicación: `up=1` solo confirma que Prometheus scrapea el endpoint.

## Diagnóstico: pagos no Ready o reiniciándose

1. Revisar estado y eventos sin imprimir variables de entorno ni Secrets: `kubectl get pods -n aplicacion -l app.kubernetes.io/name=pagos` y `kubectl describe pod -n aplicacion <pod>`.
2. Consultar logs recientes y anteriores, filtrando/señalando únicamente errores no sensibles. Si aparece `password authentication failed`, escalar al responsable para sincronizar el valor rotado en el Secret autorizado y la configuración consumidora; nunca revertir la rotación ni mostrar el secreto. Confirmar con el dueño del Deployment si el Secret se consume como variable de entorno: en ese caso, actualizar el Secret no cambia las variables de pods ya existentes y se requiere un rollout controlado autorizado para que lo vuelvan a leer.
3. Si aparecen `relation ... does not exist`, es un problema separado de esquema. No ejecutar DDL o semillas sin decisión del responsable y plan aprobado.
4. Tras los cambios autorizados por sus responsables, confirmar ambos pods `Ready` y probes estables; no reiniciar repetidamente como sustituto de resolver la causa.

## Diagnóstico: gRPC Internal / esquema ausente

1. Confirmar el método, `code` y target con PromQL o `/api/v1/query`.
2. `code="Internal"` junto a `relation ... does not exist` apunta a error de aplicación/DB; no es un fallo de scrape.
3. Confirmar con el responsable de PostgreSQL el estado de esquemas/tablas y quién coordina la recuperación.
4. No borrar PVC, reiniciar esperando que se reprocesen init scripts, aplicar seeds ni ejecutar DDL sin autorización. Si se aprueban escrituras, acordar el respaldo verificable y el alcance antes de ejecutarlas.
5. Tras la recuperación aprobada, repetir solo una RPC de lectura con evento aprobado. Confirmar respuesta y después comprobar métricas.

## Diagnóstico: p95 `NaN` o sin datos

1. Verificar si la serie de buckets existe y tiene muestras en la ventana.
2. Una consulta válida con resultado `NaN` no implica error de sintaxis; puede faltar volumen suficiente para `rate()`.
3. Confirmar todos los `le` esperados y el contador `_count` si existe.
4. No imputar `NaN` o vector vacío como latencia 0. El Detector RCF actual rechaza valores no finitos y omite esa evaluación.
5. No generar tráfico de negocio artificial para forzar el panel.

## Diagnóstico: tasas de errores y tráfico

- Label de tonic: `code="Ok"` para éxito; los demás códigos representan respuestas no exitosas.
- Filtro de errores gRPC local: `code!="Ok"`; el ConfigMap remoto aún puede conservar la consulta anterior hasta que se apruebe su sincronización.
- Asegurar que error rate tenga denominador suficiente y que no cuente probes/scrapes como negocio.
- Si no hay muestras, no tratar un resultado vacío como cero errores.

## SLO y alertas

- ADR-008 es propuesto; los SLO de compra y reserva no son medibles hasta tener métricas de resultado y muestras válidas.
- No hay Alertmanager ni reglas cargadas en la instalación activa. No afirmar entrega de notificaciones.
- La regla RCF local no se debe activar hasta que detector e imagen estén desplegados y validados.
- El chart no instala Prometheus Operator: no aplicar `PrometheusRule` sin CRD/controlador.
- Para cambios de Prometheus: renderizar Helm con el chart/versionado y revisar diff; aplicar solo con autorización, y después verificar `/api/v1/rules`, `/api/v1/alertmanagers`, pods y logs.

## Recuperación y escalamiento

- PostgreSQL: escalar al responsable de DB. Para diagnóstico de solo lectura no se requiere backup; antes de DDL o semillas se recomienda coordinar un respaldo verificable y un procedimiento aprobado.
- Instrumentación/contratos: escalar a Integrante 2.
- Prometheus/Grafana, reglas y paneles: Integrante 3.
- Nodes, storage, red y scheduling: Integrante 1.
- Registrar hora, componente, evidencia no sensible, hipótesis separadas de hechos y acciones realizadas.
