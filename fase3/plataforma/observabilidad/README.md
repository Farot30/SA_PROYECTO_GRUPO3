# Stack completo de Observabilidad en Fase 3

Este directorio contiene la configuracion completa de observabilidad en el namespace `observabilidad`:

- **Prometheus y Alertmanager**: chart `prometheus-community/prometheus` configurado en `values.yaml` con `prometheus-node-exporter`, 5 reglas de alerta en `alerting_rules.yml` y receptor webhook en `alertmanager-secret.yaml.example`.
- **Loki y Promtail**: almacenamiento de logs JSON de `aplicacion` con etiquetas `nivel` y `correlation_id`, mas extraccion de `trace_id` en `loki.yaml` y `promtail.yaml`.
- **OpenTelemetry Collector y Jaeger**: recepcion OTLP en `4317` gRPC y `4318` HTTP y visualizacion de trazas distribuidas de punta a punta en `otel-collector.yaml` y `jaeger.yaml`.
- **Grafana**: datasources correlacionados en `grafana/configmap-datasource.yaml` y dashboards exportados en `grafana/dashboards/`.

## Orden de despliegue en el cluster

1. Crear el secreto de Alertmanager con la URL real del canal gratuito Discord, Telegram o correo:

```bash
cp fase3/plataforma/observabilidad/alertmanager-secret.yaml.example /tmp/alertmanager-secret.yaml
kubectl apply -f /tmp/alertmanager-secret.yaml
```

2. Desplegar Jaeger, OpenTelemetry Collector, Loki y Promtail:

```bash
kubectl apply -f fase3/plataforma/observabilidad/jaeger.yaml
kubectl apply -f fase3/plataforma/observabilidad/otel-collector.yaml
kubectl apply -f fase3/plataforma/observabilidad/loki.yaml
kubectl apply -f fase3/plataforma/observabilidad/promtail.yaml
```

3. Actualizar Prometheus y Alertmanager con Helm:

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
helm upgrade --install prometheus prometheus-community/prometheus \
  -n observabilidad --create-namespace \
  -f fase3/plataforma/observabilidad/values.yaml
```

4. Aplicar datasources y dashboards de Grafana y reiniciar el despliegue para recargar archivos:

```bash
kubectl apply -f fase3/plataforma/observabilidad/grafana/configmap-datasource.yaml
kubectl apply -f fase3/plataforma/observabilidad/grafana/configmap-dashboards.yaml
kubectl rollout restart deployment/grafana -n observabilidad
```

5. Verificar estado del stack completo:

```bash
kubectl get pods -n observabilidad
kubectl port-forward -n observabilidad svc/grafana 3000:3000
kubectl port-forward -n observabilidad svc/jaeger 16686:16686
```
