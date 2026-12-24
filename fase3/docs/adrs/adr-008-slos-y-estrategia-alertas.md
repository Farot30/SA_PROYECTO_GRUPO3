# ADR-008: SLOs y estrategia de alertas

- **Estado:** Propuesto; pendiente de aprobación del equipo
- **Fecha:** 2026-12-23
- **Autor:** Integrante 3 — Operación y Observabilidad

## Contexto

La Fase 3 requiere objetivos medibles para disponibilidad de compra y latencia de reserva, presupuestos de error y alertas operables. Prometheus y Grafana están desplegados, pero al redactar este ADR:

- No se ha validado una compra completa ni una respuesta exitosa de `ObtenerDisponibilidad`.
- La RPC de lectura de disponibilidad falló por `relation "inventario.asientos" does not exist`.
- Prometheus registró el intento fallido como gRPC `Internal`; el p95 todavía devuelve `NaN` por falta de muestras suficientes.
- PostgreSQL no tiene las tablas de aplicación. Por ello, no hay una fuente válida para medir el SLO de negocio.
- No existe Prometheus Operator/CRD `PrometheusRule`; Alertmanager está deshabilitado.

Los objetivos siguientes son una propuesta de diseño, no resultados medidos ni alertas activas.

## Decisión propuesta

Adoptar una ventana móvil de 30 días para los SLOs de servicio. No declararlos operativos hasta validar tráfico de negocio y la semántica de las métricas.

### SLO 1 — Disponibilidad de compra

- **Indicador:** proporción de intentos de compra elegibles que terminan con resultado exitoso del flujo de compra.
- **Objetivo inicial propuesto:** ≥ 99% en 30 días.
- **Presupuesto de error:** 1% de los intentos elegibles; en 30 días equivale al 1% del total de intentos elegibles de esa ventana.
- **Estado de medición:** bloqueado. No se ha confirmado una métrica que cuente intentos de compra elegibles y resultados finales. No sustituirla por `up`, porque `up` mide el scrape del target, no el éxito del negocio.

### SLO 2 — Latencia de reserva

- **Indicador:** p95 de duración de `ReservarAsiento`, calculado desde un histograma de duración instrumentado para ese método y solo sobre respuestas que forman parte del flujo de servicio.
- **Objetivo inicial propuesto:** p95 ≤ 500 ms en 30 días; validar o ajustar el umbral con el responsable de Aplicación y una línea base operativa.
- **Presupuesto de error:** fracción de eventos de reserva que exceden 500 ms respecto del total de eventos elegibles; objetivo inicial de ≤ 5% sobre la ventana.
- **Estado de medición:** bloqueado. Se observaron buckets para `ObtenerDisponibilidad`, no una muestra suficiente ni una medición exitosa de `ReservarAsiento`. No afirmar cumplimiento mientras el histograma no tenga muestras válidas.

## Estrategia de alertas

La instalación actual usa el chart `prometheus-community/prometheus`, no Prometheus Operator. Las reglas deben ser nativas de Prometheus, integradas en `serverFiles.alerting_rules.yml` y revisadas con `promtool`; no se debe aplicar el manifiesto `PrometheusRule` del Operator porque no existe su CRD/controlador.

Alertas propuestas, pendientes de instrumentación y aprobación:

1. **Target de aplicación no disponible:** `up == 0` sostenido durante 2 minutos para targets de servicios críticos. Enrutamiento y labels deben ajustarse a las series reales.
2. **Error rate elevado:** proporción de códigos gRPC distintos de `Ok` mayor al 5% durante 5 minutos, solo si el denominador tiene muestras suficientes y la serie pertenece a tráfico de aplicación.
3. **Latencia de reserva elevada:** p95 de `ReservarAsiento` superior al SLO durante 5 minutos, solo después de confirmar histograma, buckets y volumen suficiente.
4. **Anomalía RCF:** `ticketera_rcf_anomalia_detectada == 1` sostenido durante 30 segundos, solo cuando detector e imagen estén desplegados y validados.
5. **Kafka consumer lag:** pendiente de una métrica de lag; la métrica `kafka_consumergroup_members` cuenta miembros, no lag.

No crear alertas de negocio accionables mientras no existan datos/series validados. Las tasas con `NaN`, vectores vacíos o denominadores cero deben considerarse “no hay datos”, no éxito ni cero errores.

### Notificaciones

Alertmanager está deshabilitado y `/api/v1/alertmanagers` devolvió una lista vacía. Por tanto, no hay entrega a correo, Discord o Telegram. Antes de habilitar un canal, acordar destinatarios, severidades, agrupación, secretos y política de guardias. No almacenar tokens ni direcciones privadas en Git.

## Alternativas consideradas

1. **`up` como SLO de compra:** rechazado; mide scraping y salud de endpoints, no el resultado de la compra.
2. **Aplicar `PrometheusRule`:** rechazado en el clúster actual; falta el CRD y controlador de Prometheus Operator.
3. **Declarar objetivos como cumplidos basándose en calibración sintética RCF:** rechazado; la calibración sintética no es tráfico real ni evidencia del SLO de negocio.

## Consecuencias

- Los objetivos y presupuestos quedan explícitos para revisión, pero no deben presentarse como medidos ni cumplidos.
- Se requiere coordinación con Integrante 2 para definir métricas de intentos/resultados de compra, buckets de duración y labels de baja cardinalidad.
- Antes de activar reglas hay que resolver la ausencia de tablas PostgreSQL, obtener muestras válidas, validar expresiones PromQL y acordar Alertmanager.
- El cambio local de regla o valores no implica que estén cargados en el release activo.

## Criterios de revisión/aprobación

La aprobación no requiere que PostgreSQL ya esté recuperado, pero la medición y activación sí requieren telemetría válida. El equipo puede aprobar el diseño propuesto ahora y conservar el estado de medición como bloqueado.

- Integrante 2 confirma las métricas y qué cuenta como intento elegible/éxito de compra.
- Equipo aprueba o modifica objetivos, ventanas y umbrales.
- Se valida PromQL contra muestras reales y se calcula el presupuesto de error antes de marcar SLOs medibles.
- Se decide si Alertmanager se habilita y qué canal utilizar; esto requiere revisar recursos, destinatarios y manejo seguro de secretos.

### Registro de decisión pendiente

| Decisión | Propuesta actual | Responsable de aprobar | Estado |
|---|---|---|---|
| Disponibilidad de compra | ≥99% en ventana móvil de 30 días | Equipo + Aplicación | Pendiente |
| Latencia de reserva | p95 ≤500 ms en ventana de 30 días | Equipo + Aplicación | Pendiente |
| Alertas Prometheus | Mantener reglas de negocio desactivadas hasta validar señales; evaluar alerta de target por separado | Operación + equipo | Pendiente |
| Notificaciones | Alertmanager deshabilitado hasta acordar canal, destinatarios y guardia | Equipo | Pendiente |

No cambiar el estado de este ADR a “Aprobado” hasta registrar las decisiones anteriores. La aprobación del diseño no implica que se hayan medido o cumplido los SLOs.
