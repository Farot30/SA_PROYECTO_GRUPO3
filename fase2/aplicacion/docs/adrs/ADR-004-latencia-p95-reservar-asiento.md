# ADR-004: Objetivo de latencia p95 para ReservarAsiento

- **Estado:** Aceptado (a validar con venta flash)
- **Fecha:** 2026-12-16
- **Autor:** Integrante 3 (Operacion)
- **Contexto:** Fase 2 - venta flash de 500 VUs / 2 min / 1,000 asientos

## Contexto

La rubrica exige que el grupo defina un objetivo de latencia p95 para `ReservarAsiento`
y demuestre si lo cumplio durante la venta flash. Este ADR fija el objetivo antes
de ejecutar la carga, para evitar sesgo de interpretacion posterior.

`ReservarAsiento` es el punto de entrada de la Saga: recibe la solicitud del cliente
(enrutada por Envoy hacia Ordenes/monolito), valida disponibilidad contra Inventario
(gRPC), persiste la reserva y publica eventos en Kafka. Su latencia incluye:
- red + Envoy + gRPC al monolito
- llamada gRPC a Inventario (deadline configurado)
- escritura en PostgreSQL de Ordenes
- publicacion de evento en Kafka (outbox o directa)

## Decision

**Objetivo p95: 500 ms** para `ReservarAsiento` **exitoso** (HTTP 2xx / gRPC OK).

Objetivos secundarios:
- **p95 <= 200 ms** para rechazos rapidos (asiento ya vendido 409, rate limit 429)
- **p99 <= 1500 ms** para exitosos (colas de la Saga permiten mayor latencia)
- **Tasa de error 5xx < 1%** bajo la carga definida

## Justificacion

- 500 ms es alcanzable con cacheo de disponibilidad en Redis y escritura directa
  en PostgreSQL con indice unico sobre `(evento_id, asiento_id)`.
- 200 ms para rechazos porque no requieren escribir en DB ni publicar eventos.
- 1500 ms p99 porque un pago fallido o reintento con backoff puede agregar latencia
  pero la Saga debe compensar dentro de ese margen.
- Cifras mas agresivas (p95 <= 100 ms) no son realistas con consistencia fuerte en
  PostgreSQL y publicacion a Kafka en el camino critico.

## Consecuencias

- Si p95 > 500 ms durante la venta flash: **no cumple**, se documenta en el reporte
  con la causa (HPA tardio, contencion de locks, saturacion de Kafka).
- Si p95 <= 500 ms: **cumple**, se adjunta captura de Grafana con la serie
  `histogram_quantile(0.95, ...)` para `ReservarAsiento`.
- El monitoreo se hace con histograma Prometheus en el monolito, expuesto en
  `/metrics` como `http_request_duration_seconds_bucket{endpoint="reservar_asiento"}`.

## Alternativas consideradas

1. **p95 <= 300 ms:** descartado, poco margen para reintentos de la Saga.
2. **p95 <= 1000 ms:** descartado, demasiado permisivo, no refleja calidad esperada.
3. **Medir p99 en vez de p95:** descartado, la rubrica pide p95 explicitamente.

## Referencias

- Enunciado Fase 2: "Objetivo de latencia: el grupo define su objetivo de p95 para
  ReservarAsiento en un ADR y muestra si lo cumplio."
- ADR-002 (timeouts, reintentos, circuit breaker)