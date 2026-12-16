# ADR-001: Servicios Extraídos y Selección de Lenguajes (Strangler Fig)

- **Estado:** Aceptado
- **Fecha:** 2026-12-15
- **Capa:** Aplicación (Integrante 2)

## Contexto

En la Fase 1 el sistema operaba como un monolito modular en Go. Al pasar a la Fase 2 debemos soportar una venta flash de 500 usuarios concurrentes sobre 1,000 asientos numerados con alta disponibilidad en Kubernetes y extraer al menos **dos módulos en lenguajes distintos** aplicando el patrón **Strangler Fig** sin reescribir el sistema completo.

## Decisión

1. **Mantener el Monolito vivo en Go (`fase2/aplicacion/monolito`):**
   - Conserva los módulos **Catálogo**, **Órdenes (Orquestador de la Saga)** y **Notificaciones**.
   - Se reutiliza el 100 % de la lógica de dominio, interceptor JWT de Keycloak, Outbox Relay y consumidores Kafka de la Fase 1, reemplazando únicamente las llamadas en memoria a Inventario y Pagos por adaptadores gRPC resilientes.
2. **Extraer Inventario a Rust (`inventario-svc` con `tonic` + `sqlx` + `rskafka`):**
   - Inventario concentra la mayor contención de la venta flash (`ObtenerDisponibilidad` y `ReservarAsiento` con bloqueo optimista por `version`).
   - Rust ofrece latencia predecible sin pausas de *garbage collector*, bajo consumo de memoria en pods con límites estrictos y tipado fuerte para concurrencia segura.
3. **Extraer Pagos a Spring Boot 3.4 / Java 21 (`pagos-svc` con `grpc-java` + `spring-kafka` + `Resilience4j`):**
   - Pagos encapsula la simulación de pasarela, idempotencia en Redis y publicación de resultados (`PagoAprobado` / `PagoRechazado`).
   - Spring Boot + Resilience4j + Micrometer provee soporte maduro para Kafka manual-ack, transacciones JDBC y métricas Prometheus listas para producción.

## Alternativas Consideradas

- **Extraer Catálogo en lugar de Pagos:** descartado porque Catálogo es mayormente de solo lectura y no presenta la misma criticidad transaccional ni necesidad de aislamiento ante fallos que Pagos.
- **Usar Go para los nuevos servicios:** descartado porque la rúbrica exige al menos dos lenguajes distintos para los microservicios extraídos.

## Consecuencias

- **Positivas:** Desacople físico de los dos cuellos de botella (Inventario y Pagos), escalamiento independiente vía HPA, y cero cambios en los contratos públicos de `TicketeraService` gracias a Envoy.
- **Negativas:** Mayor complejidad operativa al mantener tres *toolchains* (Go, Rust, Maven/Java 21), mitigada con Dockerfiles multi-stage y contratos `.proto`/`.avsc` centralizados en `fase2/contratos/`.
