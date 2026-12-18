# ADR-003: Patrones de Resiliencia (Timeouts, Reintentos, Circuit Breaker, Bulkhead y Backpressure)

- **Estado:** Aceptado
- **Fecha:** 2026-12-15
- **Capa:** Aplicación (Integrante 2)

## Contexto

Al distribuir la Saga entre Monolito (Go), Inventario (Rust) y Pagos (Spring Boot), las llamadas de red gRPC y el consumo de eventos en Kafka pueden sufrir latencias elevadas, caídas parciales de pods o picos de tráfico durante la venta flash (500 VUs).

## Decisión

Se establecen los siguientes parámetros de resiliencia en la capa de aplicación:

| Patrón | Ubicación | Parámetros Elegidos | Justificación |
| :--- | :--- | :--- | :--- |
| **gRPC Deadlines (Timeouts)** | Monolito -> Inventario<br/>Monolito -> Pagos | Lecturas (`ValidarReservaActiva`, `ObtenerReserva`): `1500ms`<br/>Mutaciones (`ConfirmarVentaAsiento`, `LiberarAsiento`): `2000ms`<br/>Cobro (`ProcesarPago`): `3000ms` | Evita que goroutines del monolito queden bloqueadas indefinidamente si un pod destino se degrada; respeta el timeout de Envoy (`5s`/`10s`). |
| **Reintentos con Backoff + Full Jitter** | Monolito -> Inventario (solo operaciones idempotentes) | `MaxAttempts = 3`, `BaseDelay = 100ms`, `MaxDelay = 2000ms`, solo códigos `Unavailable`, `DeadlineExceeded`, `ResourceExhausted`, `Aborted` | Todas las operaciones de `InventarioInternalService` son idempotentes (`WHERE estado <> ...`); el *full jitter* evita tormentas de reintentos (*thundering herd*). No se reintenta ciegamente sobre errores de negocio ni cobros no idempotentes. |
| **Circuit Breaker** | Monolito -> Pagos (`PagosGRPCAdapter`) y Pagos interno (`Resilience4j`) | Umbral: `5` fallos consecutivos (o `50%` tasa de fallo), `OpenTimeout = 15s`, `HalfOpenSuccess = 2` | Si Pagos falla o se ralentiza, el circuito abre rápido, dejando la orden en `PENDIENTE_PAGO` para resolución asíncrona o compensación por timeout (`30s`). |
| **Bulkhead** | Monolito -> Pagos (`PagosGRPCAdapter`) | Máximo `20` llamadas concurrentes (`waitTimeout = 100ms`) | Aísla los recursos de llamadas a Pagos para que una saturación en cobros no agote las goroutines de Catálogo o Consulta de Órdenes. |
| **Backpressure** | Entrada gRPC (Go, Rust, Java) y Kafka Consumers | Monolito gRPC: `200` reqs concurrentes<br/>Inventario gRPC: `300` reqs concurrentes<br/>Pagos gRPC: `150` reqs concurrentes<br/>Kafka Monolito: `32` mensajes en vuelo<br/>Kafka Pagos: `max.poll.records = 20`, ack manual | Rechaza tempranamente con `RESOURCE_EXHAUSTED` cuando el pod alcanza su capacidad segura y regula la tasa de extracción desde Kafka para no desbordar memoria ni conexiones PostgreSQL. |

## Consecuencias

- **Positivas:** Degradación elegante ante fallos de Pagos (el usuario recibe estado `PENDIENTE_PAGO` y el asiento se libera automáticamente si vence el timeout de `30s`), cero cascadas de fallos y protección contra saturación en venta flash.
- **Negativas:** Bajo saturación extrema (>300 concurrentes por pod en Inventario), los clientes reciben `RESOURCE_EXHAUSTED` y deben ser absorbidos por el escalamiento horizontal (HPA) configurado en Operación.
