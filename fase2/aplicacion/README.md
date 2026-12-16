# Capa de Aplicación — Microservicios, Saga Distribuida y Resiliencia (Fase 2)

Implementación del **Integrante 2** sobre la base de la Fase 1 (sin reescritura desde cero), manteniendo las variantes del Grupo 3 (**Estadio con Asientos Numerados** y **Saga Orquestada**).

## Servicios y Puertos

| Servicio | Lenguaje | Base de Datos | Puerto gRPC | Puerto Métricas | Responsabilidad |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `monolito` | Go 1.24 | `ticketera` (`catalogo`, `ordenes`, `notificaciones`) | `50051` | `9090` (`/metrics`, `/healthz`) | Catálogo, Orquestador Saga, Compensación por timeout, Boletos QR |
| `inventario-svc` | Rust (`tonic` + `sqlx`) | `inventario_db` (`inventario`) | `50052` | `9091` (`/metrics`, `/healthz`) | Disponibilidad, Reservas optimistas (`version`), Expiración y Outbox |
| `pagos-svc` | Spring Boot 3.4 / Java 21 | `pagos_db` (`pagos`) | `50053` | `9092` (`/actuator/prometheus`) | Simulación de cobros idempotente (Redis + DB), Outbox y Consumer Kafka |

## Estructura

- `../contratos/proto/ticketera/v1/ticketera.proto`: Contrato gRPC retrocompatible + `InventarioInternalService` + `PagosService`.
- `../contratos/avro/*.avsc`: Esquemas Avro idénticos a Fase 1.
- `sql/`: Scripts DDL e inicialización independiente por base de datos (`01-monolito-ticketera.sql`, `02-inventario-db.sql` con 1,000 asientos para `evt-flash-2026`, `03-pagos-db.sql`).
- `monolito/`: Monolito vivo en Go con `internal/shared/resilience` (Retry+Jitter, Circuit Breaker, Bulkhead, Backpressure) y `internal/shared/metrics`.
- `inventario-svc/`: Microservicio en Rust con bloqueo optimista, expiración de reservas y Outbox Relay Avro.
- `pagos-svc/`: Microservicio en Spring Boot 3.4 con Resilience4j, Redis, Outbox Relay y métricas Micrometer.
- `docs/`: Diagramas crudos Mermaid (`c4-nivel2-contenedores-fase2.mmd`, `secuencia-saga-distribuida.mmd`) y ADRs (`ADR-001`, `ADR-002`, `ADR-003`).

## Verificación Local

```bash
# 1. Monolito Go
cd fase2/aplicacion/monolito && go test ./... && go build ./cmd/monolito

# 2. Microservicio Inventario (Rust)
cd fase2/aplicacion/inventario-svc && cargo test

# 3. Microservicio Pagos (Spring Boot / Java 21)
cd fase2/aplicacion/pagos-svc && mvn -B test
```

## Requisitos de Integración con Plataforma y Helm

1. **Etiquetas para `PodDisruptionBudget` (`plataforma/ha/pdb.yaml`):**
   - `monolito`: `app: monolito`
   - `inventario-svc`: `app: inventario`
   - `pagos-svc`: `app: pagos`
2. **Puertos gRPC y `ticketera-platform-config`:**
   - El ConfigMap compartido define `GRPC_PORT: "50051"`. Al usar `envFrom` en los Deployments de Helm, `inventario-svc` debe sobrescribir `GRPC_PORT: "50052"` y `pagos-svc` debe sobrescribir `GRPC_PORT: "50053"` en `env:` para coincidir con `envoy-configmap.yaml`.
3. **Pod Security Admission (`restricted` en namespace `aplicacion`):**
   - Los 3 `Dockerfile` ejecutan con `USER 1000:1000` (no-root numérico). Los charts de Helm deben declarar `runAsNonRoot: true`, `runAsUser: 1000`, `allowPrivilegeEscalation: false`, `capabilities: { drop: ["ALL"] }` y `seccompProfile: { type: RuntimeDefault }`.

