# Catálogo de métricas de observabilidad — Fase 3

Este catálogo distingue las métricas cuyo nombre se observó en Prometheus de las métricas solo definidas en código/configuración. La presencia de una serie no garantiza muestras recientes ni validez del dato de negocio.

## Métricas observadas en Prometheus

| Métrica / familia | Tipo esperado | Labels relevantes observados | Fuente | Estado y notas |
|---|---|---|---|---|
| `up` | Gauge 0/1 | `job`, `namespace`, `pod`, `instance` | Prometheus, targets autodetectados | Dos pods de inventario reportaron `1`. Mide éxito del scrape, no disponibilidad de compra. |
| `ticketera_asientos_disponibles` | Gauge | `namespace`, labels de app/pod | `inventario-svc:9091/metrics` | Se observó `0` por pod. No interpretarlo como inventario real hasta resolver el esquema PostgreSQL. |
| `ticketera_asientos_reservados` | Gauge | `namespace`, labels de app/pod | `inventario-svc:9091/metrics` | Endpoint observado; el valor de negocio requiere validación de la base. |
| `ticketera_asientos_vendidos_total` | Counter local por proceso | `namespace`, labels de app/pod | `inventario-svc:9091/metrics` | El panel usa máximo por pod y no total de clúster; puede reiniciarse con el proceso. |
| `ticketera_reservas_conflicto_total` | Counter local por proceso | `namespace`, labels de app/pod | `inventario-svc:9091/metrics` | Conflictos por bloqueo optimista; el panel representa máximo por pod, no total global. |
| `ticketera_grpc_requests_total` | Counter | `service`, `method`, `code` | `inventario-svc:9091/metrics` | Se observó `ObtenerDisponibilidad` con `code="Internal"` para el intento que falló al consultar una relación inexistente. Labels de código generados por tonic usan nombres como `Ok` e `Internal`. |
| `ticketera_grpc_request_duration_seconds_bucket` | Histogram bucket | `service`, `method`, `le` | `inventario-svc:9091/metrics` | Se observaron los 11 buckets de `ObtenerDisponibilidad` en una réplica tras el intento fallido. Una sola observación no basta para estimar una tasa p95 con `rate(...[5m])`. |
| `http_server_requests_seconds_count` | Counter de Micrometer | `namespace`, `app_kubernetes_io_name`, `uri`, `method`, `status`, `outcome` | `pagos-svc:9092/actuator/prometheus` | Se confirmaron rutas de health y scrape. Excluirlas al calcular tráfico de aplicación. |
| `kafka_brokers` | Gauge | labels del exporter | Kafka Exporter | Se observó valor 3. |
| `kafka_consumergroup_members` | Gauge | `consumergroup` y labels del exporter | Kafka Exporter | Se observaron cuatro grupos activos. Cuenta miembros, no lag. |
| `grpc_client_started_total`, `grpc_client_handled_total`, `grpc_client_msg_sent_total`, `grpc_client_msg_received_total` | Counters | labels de cliente gRPC | Instrumentación de cliente | Sus nombres se observaron; validar labels y distribución antes de usarlos en paneles RED. |

## Métricas definidas localmente, todavía sin validar en producción

| Métrica | Tipo | Productor esperado | Estado |
|---|---|---|---|
| `ticketera_backpressure_rejected_total` | CounterVec (`service`) | `inventario-svc` | Definida y registrada en el código local consultado. No apareció en la salida `/metrics` observada de la imagen desplegada; confirmar que el build desplegado incluya esa definición antes de tratarla como disponible. |
| `ticketera_rcf_puntaje_anomalia` | Gauge | Detector RCF | Código local la define; detector no está desplegado. |
| `ticketera_rcf_anomalia_detectada` | Gauge 0/1 | Detector RCF | Código local la define y la regla nativa la consume; no hay serie activa porque no se desplegó el detector. |
| `ticketera_rcf_latencia_p95_ms` | Gauge | Detector RCF | Definida localmente; el detector no está desplegado. |
| `ticketera_rcf_tasa_errores` | Gauge | Detector RCF | Definida localmente; el detector no está desplegado. |
| `ticketera_rcf_trafico_rps` | Gauge | Detector RCF | Definida localmente; el detector no está desplegado. |
| `ticketera_rcf_evaluaciones_total`, `ticketera_rcf_anomalias_total`, `ticketera_rcf_errores_consulta_total` | Counters | Detector RCF | Definidas localmente; no hay muestras en Prometheus. |

## Reglas de interpretación

- No usar `up` como sustituto de un SLI de negocio.
- No inferir disponibilidad/asientos reales a partir de gauges si PostgreSQL no tiene el esquema de aplicación.
- Un vector vacío o `NaN` significa que el cálculo no está disponible; no reemplazarlo por cero.
- No usar `user_id`, `order_id`, QR, `trace_id` ni valores únicos como labels de Prometheus.
- El p95 de un histograma requiere buckets correctos y suficientes scrapes/muestras en la ventana.
- `kafka_consumergroup_members` no es lag. Para SLO o alerta de lag se necesita exponer una métrica de lag confirmada.
- Revisar catálogo tras nuevos builds y actualizar este documento con commit/tag, instante y evidencia de consulta.
