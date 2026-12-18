# Documento Técnico — Proyecto Fase 2: Ticketera de Conciertos y Eventos (Grupo 3)

**Curso:** Software Avanzado (Vacaciones de Diciembre 2026)  
**Universidad de San Carlos de Guatemala — Facultad de Ingeniería**  
**Sistema:** Ticketera de Conciertos y Eventos (Strangler Fig, Kubernetes HA, Strimzi KRaft, Saga Distribuida, CI/CD y Observabilidad)

> **Guía de despliegue:** para levantar la infraestructura y los servicios paso a paso en Kubernetes, consultar [`fase2/README.md`](../README.md).

---

## Índice

1. [Introducción](#1-introducción)
2. [Desarrollo y Diagramas](#2-desarrollo-y-diagramas)
   - [2.1 Diagrama de Contenedores (C4 Nivel 2 Actualizado)](#21-diagrama-de-contenedores-c4-nivel-2-actualizado)
   - [2.2 Diagrama de Despliegue en Kubernetes](#22-diagrama-de-despliegue-en-kubernetes)
   - [2.3 Diagrama del Patrón Strangler Fig (Antes y Después)](#23-diagrama-del-patrón-strangler-fig-antes-y-después)
   - [2.4 Diagrama de Secuencia: Saga Distribuida (Pago Fallido y Timeout)](#24-diagrama-de-secuencia-saga-distribuida-pago-fallido-y-timeout)
   - [2.5 Diagrama del Pipeline de Jenkins](#25-diagrama-del-pipeline-de-jenkins)
3. [Registros de Decisión de Arquitectura (ADRs)](#3-registros-de-decisión-de-arquitectura-adrs)
   - [3.1 ADR-001: Servicios Extraídos y Lenguajes](#31-adr-001-servicios-extraídos-y-lenguajes)
   - [3.2 ADR-002: Base de Datos por Servicio y Migración](#32-adr-002-base-de-datos-por-servicio-y-migración)
   - [3.3 ADR-003: Timeouts, Reintentos, Circuit Breaker, Bulkhead y Backpressure](#33-adr-003-timeouts-reintentos-circuit-breaker-bulkhead-y-backpressure)
   - [3.4 ADR-004: Objetivo de Latencia p95 para `ReservarAsiento`](#34-adr-004-objetivo-de-latencia-p95-para-reservarasiento)
4. [Reporte de la Venta Flash](#4-reporte-de-la-venta-flash)
5. [Runbook de Operación](#5-runbook-de-operación)
6. [Conclusiones](#6-conclusiones)

---

## 1. Introducción

La **Fase 2** evoluciona el monolito modular de la Fase 1 hacia una arquitectura distribuida desplegada sobre **Kubernetes** (`kubeadm`), manteniendo compatibilidad con los contratos públicos gRPC (`.proto`) y los esquemas de eventos Avro (`.avsc`).

Los ejes principales de esta fase son:

- **Extracción con Strangler Fig:** se mantienen activos los módulos **Catálogo**, **Órdenes (Saga)** y **Notificaciones** en el monolito en **Go**, y se extraen dos microservicios en lenguajes distintos:
  - **`inventario-svc` (Rust / `tonic`):** disponibilidad, reservas con bloqueo optimista y expiración.
  - **`pagos-svc` (Spring Boot 3.4 / Java 21):** cobros idempotentes con Redis y `Resilience4j`.
- **Enrutamiento de borde:** **Envoy** actúa como fachada gRPC método por método, permitiendo migrar rutas sin romper clientes.
- **Base de datos por servicio:** separación lógica y física en `ticketera`, `inventario_db` y `pagos_db` sobre PostgreSQL con almacenamiento persistente.
- **Mensajería y estado en Kubernetes:** **Apache Kafka** en modo **KRaft** gestionado por **Strimzi** (`Kafka`, `KafkaNodePool`, `KafkaTopic`), **Schema Registry**, **PostgreSQL**, **Redis** y **Keycloak**.
- **CI/CD y Observabilidad:** pipeline en **Jenkins** con despliegue mediante **Helm** (incluyendo *rollback*), métricas RED y de negocio recolectadas por **Prometheus** y visualizadas en **Grafana**, y prueba de estrés de **venta flash** (`k6`, 500 VUs / 2 min / 1,000 asientos).

---

## 2. Desarrollo y Diagramas

Todos los archivos fuente/crudos (`.mmd` y `.drawio`) se encuentran versionados en el repositorio y enlazados en cada subsección.

### 2.1 Diagrama de Contenedores (C4 Nivel 2 Actualizado)

- **Archivo fuente (Mermaid):** [`c4-nivel2-contenedores-fase2.mmd`](../aplicacion/docs/diagramas/c4-nivel2-contenedores-fase2.mmd)

```mermaid
flowchart TB
    Buyer(["Comprador / k6 Venta Flash"])
    Keycloak["Keycloak (OIDC / JWKS)<br/>[plataforma:8080]"]
    Envoy["Envoy Strangler Fig Gateway<br/>[plataforma:50051]<br/>Enrutamiento gRPC método por método"]

    subgraph Aplicacion["Namespace: aplicacion"]
        Monolito["Monolito Vivo (Go)<br/>Catálogo + Órdenes (Saga) + Notificaciones<br/>gRPC :50051 | Metrics :9090"]
        Inventario["inventario-svc (Rust / tonic)<br/>Disponibilidad + Reservas + Expiración<br/>gRPC :50052 | Metrics :9091"]
        Pagos["pagos-svc (Spring Boot / Java 21)<br/>Cobro Idempotente + Resilience4j<br/>gRPC :50053 | Metrics :9092"]
    end

    subgraph Datos["Namespace: datos (Database per Service)"]
        PgTicketera[("PostgreSQL: ticketera<br/>(catalogo, ordenes, notificaciones)")]
        PgInventario[("PostgreSQL: inventario_db<br/>(inventario.asientos, reservas, outbox)")]
        PgPagos[("PostgreSQL: pagos_db<br/>(pagos.pagos, outbox)")]
        Redis[("Redis<br/>Idempotencia distribuida")]
    end

    subgraph Mensajeria["Namespace: plataforma (Strimzi KRaft)"]
        Kafka["Apache Kafka (KRaft)<br/>orden-creada, pago-aprobado,<br/>pago-rechazado, reserva-creada"]
        SchemaReg["Schema Registry<br/>Contratos Avro .avsc"]
    end

    Prom["Prometheus<br/>[observabilidad]<br/>Scrape :9090 / :9091 / :9092"]

    Buyer -->|1. Token JWT| Keycloak
    Buyer -->|2. gRPC| Envoy

    Envoy -->|ListarEventos, CrearOrden, ConsultarOrden| Monolito
    Envoy -->|ObtenerDisponibilidad, ReservarAsiento| Inventario
    Envoy -->|PagosService/*| Pagos

    Monolito -->|gRPC Interno + Deadline + Retry Jitter| Inventario
    Monolito -->|gRPC + Bulkhead + Circuit Breaker| Pagos

    Monolito --> PgTicketera
    Inventario --> PgInventario
    Pagos --> PgPagos

    Monolito --> Redis
    Pagos --> Redis

    Monolito <-->|Outbox / Consumers Avro| Kafka
    Inventario -->|Outbox Avro| Kafka
    Pagos <-->|Outbox / Consumer Avro| Kafka
    Kafka --- SchemaReg

    Prom -.->|"/metrics"| Monolito
    Prom -.->|"/metrics"| Inventario
    Prom -.->|"/actuator/prometheus"| Pagos
```

---

### 2.2 Diagrama de Despliegue en Kubernetes

![Diagrama de Despliegue en Kubernetes](../plataforma/docs/despliegue-kubernetes.drawio.png)

- **Archivo fuente (Draw.io):** [`despliegue-kubernetes.drawio`](../plataforma/docs/despliegue-kubernetes.drawio)
- **Detalle adicional (nodos, namespaces, HA, PDB, antiafinidad y runtime):** [`plataforma-arquitectura.md`](../plataforma/docs/plataforma-arquitectura.md#1-diagrama-de-despliegue-en-kubernetes)

**Resumen:** clúster `kubeadm` (1 `control-plane` + ≥2 `workers`) organizado en los namespaces `plataforma`, `aplicacion` (PSA `restricted`), `datos` (`NetworkPolicy` aislada) y `observabilidad`, con **Strimzi Kafka KRaft** (3 controllers y 3 brokers), `PodDisruptionBudget`, `podAntiAffinity` y ejecución sin usuario `root`.

---

### 2.3 Diagrama del Patrón Strangler Fig (Antes y Después)

![Diagrama Strangler Fig](../plataforma/docs/strangler-fig.drawio.png)

- **Archivo fuente (Draw.io):** [`strangler-fig.drawio`](../plataforma/docs/strangler-fig.drawio)
- **Tabla completa de rutas Envoy:** [`plataforma-arquitectura.md`](../plataforma/docs/plataforma-arquitectura.md#2-diagrama-del-patrón-strangler-fig-antes-y-después)

| Método gRPC (`ticketera.v1`) | Destino Fase 1 | Destino Fase 2 (Strangler Fig) |
| :--- | :--- | :--- |
| `ListarEventos` | Monolito | `monolito.aplicacion.svc.cluster.local:50051` |
| `ObtenerDisponibilidad` | Monolito | `inventario-svc.aplicacion.svc.cluster.local:50052` |
| `ReservarAsiento` | Monolito | `inventario-svc.aplicacion.svc.cluster.local:50052` |
| `CrearOrden` | Monolito | `monolito.aplicacion.svc.cluster.local:50051` |
| `ConsultarOrden` | Monolito | `monolito.aplicacion.svc.cluster.local:50051` |
| `PagosService/*` | Monolito (interno) | `pagos-svc.aplicacion.svc.cluster.local:50053` |

---

### 2.4 Diagrama de Secuencia: Saga Distribuida (Pago Fallido y Timeout)

- **Archivo fuente (Mermaid):** [`secuencia-saga-distribuida.mmd`](../aplicacion/docs/diagramas/secuencia-saga-distribuida.mmd)

```mermaid
sequenceDiagram
    autonumber
    actor C as Comprador
    participant E as Envoy Gateway
    participant I as inventario-svc (Rust)
    participant M as Monolito / Órdenes (Go)
    participant K as Kafka (Strimzi KRaft)
    participant P as pagos-svc (Spring Boot)

    Note over C,P: Escenario 1: Flujo Exitoso (Compra y Emisión de Boleto QR)
    C->>E: ReservarAsiento(evt, asiento, usr)
    E->>I: ReservarAsiento (gRPC :50052)
    I->>I: UPDATE inventario.asientos WHERE version=$v<br/>+ INSERT reserva + outbox(ReservaCreada)
    I-->>C: reserva_id (ACTIVA, 10 min)

    C->>E: CrearOrden(reserva_id, usr, TARJETA_CREDITO)
    E->>M: CrearOrden (gRPC :50051)
    M->>I: ValidarReservaActiva (deadline 1.5s, retry jitter)
    I-->>M: ReservaDetalleResponse
    M->>M: INSERT orden(PENDIENTE_PAGO) + outbox(OrdenCreada)
    M-->>C: orden_id (PENDIENTE_PAGO)
    M->>K: Publica OrdenCreada (Avro)

    K->>P: Consume OrdenCreada (backpressure max.poll=20)
    P->>P: Redis SET NX (idempotencia) + INSERT pagos + outbox(PagoAprobado)
    P->>K: Publica PagoAprobado (Avro)

    K->>M: Consume PagoAprobado (semáforo maxInflight=32)
    M->>I: ConfirmarVentaAsiento (deadline 2s, retry jitter)
    I-->>M: OK (VENDIDO)
    M->>M: Notificaciones.EmitirBoleto(QR) + Orden COMPLETADA

    Note over C,P: Escenario 2: Pago Fallido y Compensación Distribuida
    K->>P: Consume OrdenCreada (TARJETA_SIN_FONDOS)
    P->>P: INSERT pagos(RECHAZADO) + outbox(PagoRechazado)
    P->>K: Publica PagoRechazado (FONDOS_INSUFICIENTES)
    K->>M: Consume PagoRechazado
    M->>M: Orden.Cancelar(FONDOS_INSUFICIENTES)
    M->>I: LiberarAsiento (deadline 2s, retry jitter)
    I->>I: UPDATE asientos SET estado='DISPONIBLE'
    I-->>M: OK (DISPONIBLE)

    Note over C,P: Escenario 3: Timeout / Circuit Breaker Abierto en Pagos
    M->>P: ProcesarPago (Bulkhead=20, CB=5 fallos, Deadline=3s)
    P--xM: Timeout / 5xx (Circuito pasa a OPEN 15s)
    M->>M: Orden queda en PENDIENTE_PAGO (no bloquea Catálogo ni Inventario)
    loop Worker Compensación Timeout (cada 10s, TTL 30s)
        M->>M: Detecta orden PENDIENTE_PAGO vencida
        M->>M: Orden.Cancelar("TIMEOUT")
        M->>I: LiberarAsiento (retry jitter)
        I-->>M: Asiento liberado -> DISPONIBLE
    end
```

---

### 2.5 Diagrama del Pipeline de Jenkins

![Diagrama del pipeline de Jenkins](../plataforma/docs/Diagrama%20del%20pipeline%20de%20Jenkins.png)

- **Archivo fuente (Draw.io):** [`Diagrama del pipeline de Jenkins.drawio`](../plataforma/docs/Diagrama%20del%20pipeline%20de%20Jenkins.drawio)
- **Definición del pipeline:** [`fase2/plataforma/jenkins/`](../plataforma/jenkins/) y charts de **Helm** en [`fase2/plataforma/helm/`](../plataforma/helm/).

---

## 3. Registros de Decisión de Arquitectura (ADRs)

Los cuatro ADRs nuevos de Fase 2 se encuentran completos en [`fase2/aplicacion/docs/adrs/`](../aplicacion/docs/adrs/).

### 3.1 ADR-001: Servicios Extraídos y Lenguajes

- **Documento completo:** [`ADR-001-servicios-extraidos-y-lenguajes.md`](../aplicacion/docs/adrs/ADR-001-servicios-extraidos-y-lenguajes.md)
- **Decisión:** mantener vivo el monolito en **Go** (`Catálogo`, `Órdenes/Saga`, `Notificaciones`), extraer **`inventario-svc` en Rust (`tonic` + `sqlx` + `rskafka`)** para latencia predecible bajo contención, y extraer **`pagos-svc` en Spring Boot 3.4 / Java 21 (`grpc-java` + `spring-kafka` + `Resilience4j`)** para cobro idempotente y tolerancia a fallos.

### 3.2 ADR-002: Base de Datos por Servicio y Migración

- **Documento completo:** [`ADR-002-base-de-datos-por-servicio-y-migracion.md`](../aplicacion/docs/adrs/ADR-002-base-de-datos-por-servicio-y-migracion.md)
- **Decisión:** aplicar **Database per Service** sobre PostgreSQL (`ticketera`, `inventario_db`, `pagos_db`) mediante la estrategia **Expand-and-Contract**, eliminando el acceso directo del monolito a las tablas de Inventario y Pagos.

### 3.3 ADR-003: Timeouts, Reintentos, Circuit Breaker, Bulkhead y Backpressure

- **Documento completo:** [`ADR-003-resiliencia-timeouts-reintentos-circuit-breaker.md`](../aplicacion/docs/adrs/ADR-003-resiliencia-timeouts-reintentos-circuit-breaker.md)
- **Decisión:**
  - **Deadlines gRPC:** `1500 ms` lecturas a Inventario, `2000 ms` mutaciones a Inventario y `3000 ms` cobro en Pagos.
  - **Reintentos con backoff + full jitter:** `MaxAttempts = 3` (`100 ms`–`2000 ms`) solo en operaciones idempotentes de Inventario.
  - **Circuit Breaker:** `5` fallos consecutivos (o `50%`), `OpenTimeout = 15 s`, `HalfOpenSuccess = 2`.
  - **Bulkhead:** máximo `20` llamadas concurrentes hacia Pagos (`waitTimeout = 100 ms`).
  - **Backpressure:** límites de concurrencia en gRPC (`200` / `300` / `150`), `32` mensajes en vuelo en Kafka del monolito y `max.poll.records = 20` en Pagos.

### 3.4 ADR-004: Objetivo de Latencia p95 para `ReservarAsiento`

- **Documento completo:** [`ADR-004-latencia-p95-reservar-asiento.md`](../aplicacion/docs/adrs/ADR-004-latencia-p95-reservar-asiento.md)
- **Decisión:** objetivo **p95 ≤ 500 ms** para `ReservarAsiento` exitoso, **p95 ≤ 200 ms** para rechazos rápidos (`409`/`429`), **p99 ≤ 1500 ms** para exitosos y tasa de error 5xx `< 1%` durante la venta flash.

---

## 4. Reporte de la Venta Flash

- **Documento completo:** [`reporte-venta-flash.md`](../plataforma/docs/reporte-venta-flash.md)
- **Script de carga:** [`fase2/plataforma/pruebas-carga/`](../plataforma/pruebas-carga/)
- **Dashboards de Grafana (JSON):** [`tecnico.json`](../plataforma/observabilidad/grafana/dashboards/tecnico.json) y [`negocio.json`](../plataforma/observabilidad/grafana/dashboards/negocio.json)

> **Estado actual:** [`reporte-venta-flash.md`](../plataforma/docs/reporte-venta-flash.md) está preparado como **plantilla**. Antes de la entrega final se debe completar con:
> 1. Salida real de `k6` (500 VUs, 2 min, 1,000 asientos) y métricas `p95`/`p99`.
> 2. Capturas de los dashboards técnico y de negocio en Grafana.
> 3. Resultado de la consulta SQL en PostgreSQL verificando **cero sobreventa**.

---

## 5. Runbook de Operación

- **Documento completo:** [`runbook.md`](../plataforma/docs/runbook.md)

El runbook documenta síntomas, comandos de diagnóstico, mitigación y prevención para las fallas operativas típicas del clúster, incluyendo:

1. Pods de `pagos-svc` eliminados en plena venta flash.
2. Nodo `worker` drenado (`kubectl drain`).
3. Fallas adicionales de infraestructura, mensajería, probes y *rollback* con Helm (detalladas en [`runbook.md`](../plataforma/docs/runbook.md)).

---

## 6. Conclusiones

1. La transición de monolito modular (Fase 1) a microservicios parciales mediante **Strangler Fig** permitió extraer los dos dominios de mayor riesgo operativo (**Inventario** en Rust y **Pagos** en Spring Boot/Java 21) sin reescribir Catálogo, Órdenes ni Notificaciones ni romper los contratos gRPC/Avro existentes.
2. El aislamiento de datos (**Database per Service**) combinado con **Outbox transaccional**, idempotencia en Redis, compensación distribuida y patrones de resiliencia (deadlines, reintentos con *jitter*, *circuit breaker*, *bulkhead* y *backpressure*) evita fallos en cascada durante picos de concurrencia.
3. La arquitectura desplegada en **Kubernetes** con **Strimzi KRaft**, **Helm**, **Jenkins**, **Prometheus** y **Grafana** sienta una base auditable y de alta disponibilidad para soportar la venta flash y responder a escenarios de *troubleshooting* en vivo.
4. Como cierre previo a la calificación, resta únicamente ejecutar la venta flash real sobre el clúster y volcar los resultados, capturas de Grafana y evidencia de cero sobreventa en [`reporte-venta-flash.md`](../plataforma/docs/reporte-venta-flash.md).
