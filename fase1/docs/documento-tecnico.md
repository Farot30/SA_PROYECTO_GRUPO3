# Documento Técnico — Proyecto Fase 1: Ticketera de Conciertos y Eventos (Grupo 3)

**Curso:** Software Avanzado (Vacaciones de Diciembre 2026)  
**Universidad de San Carlos de Guatemala — Facultad de Ingeniería**  
**Variante asignada (Grupo 3 — Impar):** Estadio con asientos numerados · Saga orquestada  

---

## Índice

1. [Introducción](#1-introducción)
2. [Desarrollo y Arquitectura del Sistema](#2-desarrollo-y-arquitectura-del-sistema)
   - [2.1 Diagrama de Contexto del Sistema (C4 Nivel 1)](#21-diagrama-de-contexto-del-sistema-c4-nivel-1)
   - [2.2 Diagrama de Contenedores y Componentes (C4 Nivel 2)](#22-diagrama-de-contenedores-y-componentes-c4-nivel-2)
   - [2.3 Diagrama de Arquitectura Hexagonal (Módulo Inventario)](#23-diagrama-de-arquitectura-hexagonal-módulo-inventario)
   - [2.4 Diagrama de Secuencia: Compra de Boleto (Saga Orquestada y Compensación)](#24-diagrama-de-secuencia-compra-de-boleto-saga-orquestada-y-compensación)
3. [Catálogo de Eventos](#3-catálogo-de-eventos)
   - [3.1 Resumen de Eventos, Productores y Consumidores](#31-resumen-de-eventos-productores-y-consumidores)
   - [3.2 Estructura de los Esquemas Avro](#32-estructura-de-los-esquemas-avro)
4. [Registros de Decisión de Arquitectura (ADRs)](#4-registros-de-decisión-de-arquitectura-adrs)
   - [4.1 ADR-001: Estilo de arquitectura (Monolito modular hexagonal)](#41-adr-001-estilo-de-arquitectura-monolito-modular-hexagonal)
   - [4.2 ADR-002: Estrategia contra la sobreventa (Bloqueo optimista con `version` en PostgreSQL)](#42-adr-002-estrategia-contra-la-sobreventa-bloqueo-optimista-con-version-en-postgresql)
   - [4.3 ADR-003: Tipo de Saga implementada (Saga orquestada)](#43-adr-003-tipo-de-saga-implementada-saga-orquestada)
   - [4.4 ADR-004: Estrategia de extracción de módulos hacia microservicios para la Fase 2](#44-adr-004-estrategia-de-extracción-de-módulos-hacia-microservicios-para-la-fase-2)
5. [Conclusiones](#5-conclusiones)

---

## 1. Introducción

El presente documento técnico describe la arquitectura, el diseño modular y los flujos de ejecución de la **Fase 1** del sistema **Ticketera de Conciertos y Eventos** desarrollado por el **Grupo 3**.

Una plataforma de venta de boletos enfrenta desafíos críticos de concurrencia y consistencia que no existen en un comercio electrónico convencional: miles de compradores compiten simultáneamente por un mismo asiento al abrirse una venta, los pagos pueden fallar o reintentarse y bajo ninguna circunstancia se puede vender dos veces el mismo lugar. Para resolverlo, el sistema se construyó como un **monolito modular en Go** siguiendo **arquitectura hexagonal**, lo que garantiza un despliegue único en esta fase mientras mantiene el aislamiento necesario para extraer módulos hacia microservicios en fases posteriores sin reescribir la lógica de negocio.

De acuerdo con la asignación para grupos impares, el sistema implementa:
* **Variante de dominio:** Estadio con asientos numerados (gestión de eventos, zonas, filas, números de asiento y reserva temporal con expiración automática a los 10 minutos).
* **Variante técnica:** **Saga orquestada** con flujo de compensación para liberar el asiento cuando un pago es rechazado o cuando la reserva expira.

El ecosistema completo se ejecuta localmente mediante **Docker Compose** con un solo comando e integra:
* **gRPC + Protocol Buffers** para la API del monolito y el endpoint estándar de salud (`grpc.health.v1`).
* **Keycloak (OpenID Connect)** para autenticación y control de acceso basado en roles (`comprador`, `organizador-staff`, `administrador`).
* **PostgreSQL 16** con separación estricta por esquemas independientes (`catalogo`, `inventario`, `ordenes`, `pagos`, `notificaciones`) sin llaves foráneas entre módulos.
* **Apache Kafka (modo KRaft) + Schema Registry + Avro** junto con el patrón **Outbox** transaccional para garantizar la publicación confiable de eventos de dominio.
* **Redis 7** para control de idempotencia en consumidores y operaciones de bloqueo.
* **Observabilidad básica** mediante logs estructurados en JSON (`slog`) y propagación de `x-correlation-id` entre gRPC y Kafka.

---

## 2. Desarrollo y Arquitectura del Sistema

A continuación se detalla el diseño del sistema mediante el modelo C4 (niveles 1 y 2), la vista interna de arquitectura hexagonal aplicada al módulo de inventario y el diagrama de secuencia completo de la compra de boletos. Los archivos fuente editables en formato `.drawio` se encuentran en [`docs/diagramas/`](./diagramas/).

### 2.1 Diagrama de Contexto del Sistema (C4 Nivel 1)

![C4 Nivel 1 — Diagrama de Contexto del Sistema](./diagramas/c4-nivel1-contexto.png)

* **Archivo fuente:** [`c4-nivel1-contexto.drawio`](./diagramas/c4-nivel1-contexto.drawio)

#### Explicación
El diagrama de contexto delimita el sistema **Ticketera (Grupo 3)** frente a sus usuarios y sistemas externos:

* **Personas (roles en Keycloak):**
  * **Comprador (`comprador`):** Consulta el catálogo de eventos y disponibilidad de asientos, realiza reservas temporales de asientos numerados (TTL de 10 minutos), crea órdenes de compra y consulta el estado de su orden junto con el boleto QR emitido.
  * **Organizador / Staff (`organizador-staff`):** Consulta eventos del estadio, zonas, disponibilidad de asientos y el estado de las órdenes.
  * **Administrador (`administrador`):** Cuenta con acceso completo a todas las operaciones de catálogo, inventario y órdenes.
* **Sistemas externos y herramientas:**
  * **Keycloak (OIDC / IAM):** Sistema externo de identidad que administra el realm `ticketera`, emite tokens JWT firmados con `RS256` que incluyen los roles del usuario y expone el endpoint público de llaves (`JWKS /certs`) para que el monolito valide cada petición en la entrada gRPC.
  * **Clientes gRPC / Pruebas:** Herramientas como `grpcurl`, Postman, `k6` o `ghz` que invocan los RPCs expuestos en el puerto `50051` enviando el token `Bearer JWT` y el encabezado `x-correlation-id`, incluyendo las pruebas de concurrencia de 200 solicitudes simultáneas.

---

### 2.2 Diagrama de Contenedores y Componentes (C4 Nivel 2)

![C4 Nivel 2 — Diagrama de Contenedores y Componentes](./diagramas/c4-nivel2-contenedores.png)

* **Archivo fuente:** [`c4-nivel2-contenedores.drawio`](./diagramas/c4-nivel2-contenedores.drawio)

#### Explicación
El diagrama de contenedores muestra todos los servicios orquestados en la red Docker `ticketera-net` y la estructura interna del monolito modular:

* **Contenedor `Monolito modular` (Go 1.23 · gRPC `:50051`):**
  * **Capa de entrada (`API gRPC + Interceptor JWT / RBAC`):** Valida la firma JWKS, `iss`, `exp`, `azp` y roles del token antes de delegar a los casos de uso; además inyecta los claims y el `correlation-id` en el contexto de ejecución.
  * **Health gRPC (`grpc.health.v1`):** Endpoint público (sin requerimiento de JWT) utilizado por Docker (`grpc_health_probe`) para verificar el estado saludable del monolito.
  * **Cinco módulos hexagonales aislados:**
    * **Catálogo:** Expone `ListarEventos` (eventos, lugares, fechas y precios por zona).
    * **Inventario:** Expone `ObtenerDisponibilidad` y `ReservarAsiento`, controla asientos numerados, reserva temporal de 10 minutos y prevención de sobreventa.
    * **Órdenes (Orquestador Saga):** Expone `CrearOrden` y `ConsultarOrden`, coordina el ciclo completo de la compra y su compensación.
    * **Pagos:** Simulador de cobros con fallas configurables invocado como comando interno por la Saga.
    * **Notificaciones:** Genera y registra el boleto con código QR cuando el pago es aprobado.
  * **Componentes transversales (`internal/shared`):**
    * `Correlation-ID + Logs JSON`: Propagación del identificador de correlación en metadata gRPC y headers de Kafka.
    * `Outbox Relay`: Worker que consulta periódicamente las tablas `outbox` de los esquemas en PostgreSQL, serializa los eventos en Avro consultando el Schema Registry y los publica en Kafka.
    * `Consumidores Kafka idempotentes`: Escuchan los tópicos de resultados (`pago-aprobado`, `pago-rechazado`, `reserva-expirada`, etc.) y verifican en Redis (`SET NX`) si un evento ya fue procesado para descartar duplicados.
* **Contenedores de soporte:**
  * **PostgreSQL 16 (`:5432`):** Aloja cinco esquemas independientes (`catalogo`, `inventario`, `pagos`, `notificaciones`, `ordenes`) sin tablas compartidas.
  * **Redis 7 (`:6379`):** Almacena llaves de idempotencia (`procesado:{eventId}`) y soporte para locks.
  * **Apache Kafka 7.6 en modo KRaft (`:9092` interno / `:29092` host):** Broker sin Zookeeper para los tópicos de dominio (`reserva-creada`, `orden-creada`, `pago-aprobado`, `pago-rechazado`, `boleto-emitido`, `reserva-expirada`).
  * **Schema Registry 7.6 (`:8081`):** Almacena y versiona los esquemas Avro (`*-value`) en el tópico `_schemas`.
  * **Keycloak 26 (`:8080`):** Importa automáticamente el realm `ticketera` al arrancar.
  * **Jobs de inicialización (`kafka-init` y `avro-init`):** Contenedores *one-shot* que garantizan la creación automática de los 6 tópicos y el registro de los contratos `.avsc` antes de iniciar el monolito.

---

### 2.3 Diagrama de Arquitectura Hexagonal (Módulo Inventario)

![Arquitectura Hexagonal del módulo Inventario](./diagramas/hexagonal-modulo-inventario.png)

* **Archivo fuente:** [`hexagonal-modulo-inventario.drawio`](./diagramas/hexagonal-modulo-inventario.drawio)

#### Explicación
Este diagrama toma al módulo **Inventario** como plantilla de la separación en capas aplicada en los cinco módulos bajo `internal/modules/`:

* **Núcleo de Dominio (`domain`):** Contiene únicamente reglas de negocio puras en Go estándar, sin dependencias de frameworks ni bases de datos. Define las entidades (`Asiento`, `Reserva`), objetos de valor (`EstadoAsiento`: `DISPONIBLE`, `RESERVADO`, `VENDIDO`), errores de dominio (`ErrAsientoNoDisponible`, `ErrReservaExpirada`) y las invariantes (por ejemplo, solo reservar un asiento si está `DISPONIBLE` y confirmarlo únicamente si está `RESERVADO` y no ha expirado).
* **Capa de Aplicación (`application`):** Implementa los casos de uso (`ReservarAsiento`, `ObtenerDisponibilidad`, `ValidarReserva`, `ConfirmarAsiento`, `LiberarAsiento`, `ExpirarReservas`) orquestando el dominio a través de puertos de entrada (*driving ports*) y puertos de salida (*driven ports*) definidos como interfaces.
* **Capa de Infraestructura (`infrastructure`):** Implementa los adaptadores concretos:
  * **Adaptadores primarios (entrada):** Handler gRPC (`ListarEventos`/`ObtenerDisponibilidad`/`ReservarAsiento`), fachada *in-process* consumida por el módulo Órdenes para la Saga, y el *scheduler* periódico de expiración de reservas.
  * **Adaptadores secundarios (salida):** Repositorio PostgreSQL sobre el esquema `inventario` (usando control de concurrencia transaccional y registro en `inventario.outbox` dentro de la misma transacción), integración con Redis y reloj del sistema.

---

### 2.4 Diagrama de Secuencia: Compra de Boleto (Saga Orquestada y Compensación)

![Diagrama de Secuencia — Compra de Boleto con Saga Orquestada y Compensación](./diagramas/secuencia-compra-saga.png)

* **Archivo fuente:** [`secuencia-compra-saga.drawio`](./diagramas/secuencia-compra-saga.drawio)

#### Explicación
El diagrama de secuencia detalla el flujo completo de punta a punta de una compra, dividido en cinco etapas:

0. **Autenticación OIDC (Keycloak):** El cliente comprador obtiene un `access_token` JWT (`RS256`) con el rol `comprador` desde el realm `ticketera`.
1. **Reserva temporal del asiento numerado (TTL 10 min · cero sobreventa):**
   * El comprador invoca `ReservarAsiento` enviando el JWT y `x-correlation-id`.
   * El interceptor JWT valida firma (vía JWKS cacheado), emisor, expiración, cliente y rol.
   * El módulo Inventario ejecuta la transacción de reserva asegurando que, ante 200 solicitudes concurrentes sobre el mismo asiento, únicamente 1 obtenga la reserva (`expira_en = now() + 10 min`) y registre el evento `ReservaCreada` en `inventario.outbox`; las 199 restantes reciben fallo controlado (`FAILED_PRECONDITION`).
2. **Creación de Orden e inicio de la Saga Orquestada:**
   * Al invocar `CrearOrden`, el módulo **Órdenes** actúa como orquestador: valida la vigencia y titularidad de la reserva contra Inventario, persiste la orden en estado `PENDIENTE_PAGO` junto con el evento `OrdenCreada` en `ordenes.outbox`, y responde al cliente con el `orden_id`.
   * El **Outbox Relay** publica los eventos pendientes en Kafka en formato Avro.
3. **Cobro y resultado del pago:**
   * El orquestador solicita a **Pagos** procesar el cobro. El simulador evalúa fallas configurables y registra el pago junto con `PagoAprobado` o `PagoRechazado` en `pagos.outbox`, que el Relay publica en Kafka.
   * Los consumidores idempotentes de **Órdenes** procesan el evento verificando en Redis (`SET NX procesado:{eventId}`) para descartar mensajes repetidos.
4. **Desenlace de la Saga (camino feliz, compensación y expiración):**
   * **Si `PagoAprobado` (camino feliz):** Órdenes confirma el asiento en Inventario (`VENDIDO`), solicita a Notificaciones emitir el boleto con código QR (registrando `BoletoEmitido` en `notificaciones.outbox`) y actualiza la orden a `COMPLETADA`.
   * **Si `PagoRechazado` (compensación):** Órdenes ejecuta la acción compensatoria `LiberarAsiento` sobre Inventario para devolver el asiento a estado `DISPONIBLE` y marca la orden como `CANCELADA`.
   * **Si expira la reserva (10 min sin pago confirmado):** El *worker* de expiración de Inventario libera los asientos vencidos, emite `ReservaExpirada` vía Outbox y Órdenes actualiza la orden pendiente como `EXPIRADA`.
5. **Consulta del resultado:** El comprador invoca `ConsultarOrden` y obtiene el estado final (`COMPLETADA` con código QR, `CANCELADA` o `EXPIRADA`).

---

## 3. Catálogo de Eventos

Todos los eventos de dominio se serializan con **Apache Avro** bajo el namespace `com.ticketera.eventos`, se validan contra **Schema Registry** (`*-value`, compatibilidad `BACKWARD`) y se publican mediante el patrón **Outbox** transaccional en PostgreSQL hacia **Apache Kafka** (modo KRaft), propagando los encabezados `x-correlation-id` y `event-id`.

### 3.1 Resumen de Eventos, Productores y Consumidores

| Evento | Tópico Kafka | Subject Schema Registry | Productor (Esquema Outbox) | Consumidores | Contrato |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `ReservaCreada` | `reserva-creada` | `ReservaCreada-value` | **Inventario** (`inventario.outbox`) | Trazabilidad / auditoría externa (sin consumidor interno activo en Fase 1) | [`ReservaCreada.avsc`](../contratos/avro/ReservaCreada.avsc) |
| `OrdenCreada` | `orden-creada` | `OrdenCreada-value` | **Órdenes** (`ordenes.outbox`) | **Pagos** (grupo `ticketera-pagos`, idempotente con Redis) | [`OrdenCreada.avsc`](../contratos/avro/OrdenCreada.avsc) |
| `PagoAprobado` | `pago-aprobado` | `PagoAprobado-value` | **Pagos** (`pagos.outbox`) | **Órdenes** (grupo `ticketera-ordenes-aprobado`, idempotente con Redis) | [`PagoAprobado.avsc`](../contratos/avro/PagoAprobado.avsc) |
| `PagoRechazado` | `pago-rechazado` | `PagoRechazado-value` | **Pagos** (`pagos.outbox`) | **Órdenes** (grupo `ticketera-ordenes-rechazado`, dispara compensación) | [`PagoRechazado.avsc`](../contratos/avro/PagoRechazado.avsc) |
| `BoletoEmitido` | `boleto-emitido` | `BoletoEmitido-value` | **Notificaciones** (`notificaciones.outbox`) | Trazabilidad / auditoría y futuros consumidores de notificación (Fase 2) | [`BoletoEmitido.avsc`](../contratos/avro/BoletoEmitido.avsc) |
| `ReservaExpirada` | `reserva-expirada` | `ReservaExpirada-value` | **Inventario** (`inventario.outbox`, worker de expiración) | Trazabilidad / auditoría externa y conciliación de reservas vencidas | [`ReservaExpirada.avsc`](../contratos/avro/ReservaExpirada.avsc) |

### 3.2 Estructura de los Esquemas Avro

#### `ReservaCreada`
Emitido cuando un comprador reserva exitosamente un asiento numerado disponible por un período temporal de 10 minutos.

| Campo | Tipo Avro | Descripción |
| :--- | :--- | :--- |
| `reservaId` | `string` | Identificador único de la reserva creada. |
| `ordenId` | `string` | Identificador de orden asociado (vacío al momento de la reserva inicial). |
| `eventoId` | `string` | Identificador del evento en el catálogo. |
| `asientoId` | `string` | Identificador del asiento numerado reservado. |
| `fila` | `string` | Fila del asiento en el estadio. |
| `numero` | `int` | Número del asiento dentro de la fila. |
| `zonaId` | `string` | Identificador de la zona del estadio. |
| `precio` | `bytes` (`decimal`, precision `10`, scale `2`) | Precio unitario del asiento. |
| `compradorId` | `string` | Identificador del usuario comprador. |
| `expiraEn` | `long` (`timestamp-millis`) | Marca de tiempo de expiración de la reserva. |
| `creadoEn` | `long` (`timestamp-millis`) | Marca de tiempo de creación de la reserva. |

```json
{
  "type": "record",
  "name": "ReservaCreada",
  "namespace": "com.ticketera.eventos",
  "fields": [
    { "name": "reservaId",   "type": "string" },
    { "name": "ordenId",     "type": "string" },
    { "name": "eventoId",    "type": "string" },
    { "name": "asientoId",   "type": "string" },
    { "name": "fila",        "type": "string" },
    { "name": "numero",      "type": "int" },
    { "name": "zonaId",      "type": "string" },
    { "name": "precio",      "type": { "type": "bytes", "logicalType": "decimal", "precision": 10, "scale": 2 } },
    { "name": "compradorId", "type": "string" },
    { "name": "expiraEn",    "type": { "type": "long", "logicalType": "timestamp-millis" } },
    { "name": "creadoEn",    "type": { "type": "long", "logicalType": "timestamp-millis" } }
  ]
}
```

#### `OrdenCreada`
Emitido por el orquestador **Órdenes** al iniciar una compra en estado `PENDIENTE_PAGO` para disparar el procesamiento del cobro.

| Campo | Tipo Avro | Descripción |
| :--- | :--- | :--- |
| `ordenId` | `string` | Identificador único de la orden. |
| `reservaId` | `string` | Identificador de la reserva vinculada. |
| `eventoId` | `string` | Identificador del evento. |
| `compradorId` | `string` | Identificador del comprador titular. |
| `total` | `bytes` (`decimal`, precision `10`, scale `2`) | Monto total a cobrar. |
| `metodoPago` | `string` (default `"TARJETA_CREDITO"`) | Método de pago seleccionado. |
| `creadoEn` | `long` (`timestamp-millis`) | Marca de tiempo de creación de la orden. |

```json
{
  "type": "record",
  "name": "OrdenCreada",
  "namespace": "com.ticketera.eventos",
  "fields": [
    { "name": "ordenId",     "type": "string" },
    { "name": "reservaId",   "type": "string" },
    { "name": "eventoId",    "type": "string" },
    { "name": "compradorId", "type": "string" },
    { "name": "total",       "type": { "type": "bytes", "logicalType": "decimal", "precision": 10, "scale": 2 } },
    { "name": "metodoPago",  "type": "string", "default": "TARJETA_CREDITO" },
    { "name": "creadoEn",    "type": { "type": "long", "logicalType": "timestamp-millis" } }
  ]
}
```

#### `PagoAprobado`
Emitido por **Pagos** cuando el simulador aprueba la transacción de cobro.

| Campo | Tipo Avro | Descripción |
| :--- | :--- | :--- |
| `pagoId` | `string` | Identificador único del pago registrado. |
| `ordenId` | `string` | Identificador de la orden pagada. |
| `monto` | `bytes` (`decimal`, precision `10`, scale `2`) | Monto aprobado. |
| `referencia` | `string` | Referencia de autorización generada por el simulador. |
| `aprobadoEn` | `long` (`timestamp-millis`) | Marca de tiempo de aprobación. |

```json
{
  "type": "record",
  "name": "PagoAprobado",
  "namespace": "com.ticketera.eventos",
  "fields": [
    { "name": "pagoId",      "type": "string" },
    { "name": "ordenId",     "type": "string" },
    { "name": "monto",       "type": { "type": "bytes", "logicalType": "decimal", "precision": 10, "scale": 2 } },
    { "name": "referencia",  "type": "string" },
    { "name": "aprobadoEn",  "type": { "type": "long", "logicalType": "timestamp-millis" } }
  ]
}
```

#### `PagoRechazado`
Emitido por **Pagos** cuando el cobro falla o se activa una falla configurable; provoca la compensación de la Saga.

| Campo | Tipo Avro | Descripción |
| :--- | :--- | :--- |
| `pagoId` | `string` | Identificador único del intento de pago. |
| `ordenId` | `string` | Identificador de la orden rechazada. |
| `motivo` | `enum MotivoRechazo` | Valores permitidos: `FONDOS_INSUFICIENTES`, `TARJETA_RECHAZADA`, `ERROR_PROVEEDOR`, `TIMEOUT`. |
| `rechazadoEn` | `long` (`timestamp-millis`) | Marca de tiempo del rechazo. |

```json
{
  "type": "record",
  "name": "PagoRechazado",
  "namespace": "com.ticketera.eventos",
  "fields": [
    { "name": "pagoId",      "type": "string" },
    { "name": "ordenId",     "type": "string" },
    { "name": "motivo",      "type": { "type": "enum", "name": "MotivoRechazo", "symbols": ["FONDOS_INSUFICIENTES", "TARJETA_RECHAZADA", "ERROR_PROVEEDOR", "TIMEOUT"] } },
    { "name": "rechazadoEn", "type": { "type": "long", "logicalType": "timestamp-millis" } }
  ]
}
```

#### `BoletoEmitido`
Emitido por **Notificaciones** tras confirmar el pago y generar el boleto con su carga útil QR.

| Campo | Tipo Avro | Descripción |
| :--- | :--- | :--- |
| `boletoId` | `string` | Identificador único del boleto emitido. |
| `ordenId` | `string` | Identificador de la orden completada. |
| `eventoId` | `string` | Identificador del evento. |
| `asientoId` | `string` | Identificador del asiento confirmado. |
| `fila` | `string` | Fila del asiento. |
| `numero` | `int` | Número de asiento. |
| `zonaId` | `string` | Zona del estadio. |
| `qrPayload` | `string` | Contenido codificado del código QR del boleto. |
| `emitidoEn` | `long` (`timestamp-millis`) | Marca de tiempo de emisión del boleto. |

```json
{
  "type": "record",
  "name": "BoletoEmitido",
  "namespace": "com.ticketera.eventos",
  "fields": [
    { "name": "boletoId",    "type": "string" },
    { "name": "ordenId",     "type": "string" },
    { "name": "eventoId",    "type": "string" },
    { "name": "asientoId",   "type": "string" },
    { "name": "fila",        "type": "string" },
    { "name": "numero",      "type": "int" },
    { "name": "zonaId",      "type": "string" },
    { "name": "qrPayload",   "type": "string" },
    { "name": "emitidoEn",   "type": { "type": "long", "logicalType": "timestamp-millis" } }
  ]
}
```

#### `ReservaExpirada`
Emitido por el *worker* de expiración de **Inventario** cuando una reserva supera su ventana de 10 minutos sin haberse confirmado.

| Campo | Tipo Avro | Descripción |
| :--- | :--- | :--- |
| `reservaId` | `string` | Identificador de la reserva vencida. |
| `asientoId` | `string` | Identificador del asiento liberado a `DISPONIBLE`. |
| `eventoId` | `string` | Identificador del evento. |
| `expiradoEn` | `long` (`timestamp-millis`) | Marca de tiempo en que expiró la reserva. |

```json
{
  "type": "record",
  "name": "ReservaExpirada",
  "namespace": "com.ticketera.eventos",
  "fields": [
    { "name": "reservaId",   "type": "string" },
    { "name": "asientoId",   "type": "string" },
    { "name": "eventoId",    "type": "string" },
    { "name": "expiradoEn",  "type": { "type": "long", "logicalType": "timestamp-millis" } }
  ]
}
```

---

## 4. Registros de Decisión de Arquitectura (ADRs)

### 4.1 ADR-001: Estilo de arquitectura (Monolito modular hexagonal)

* **Estado:** Aceptada  
* **Fecha:** Diciembre 2026  

#### Contexto
En la Fase 1 el sistema debe desplegarse como una única unidad ejecutable (no se permiten microservicios), pero debe sentar bases limpias para extraer módulos hacia servicios independientes en la Fase 2 sin reescribir la lógica de negocio. Además, cada módulo debe mantener sus datos aislados y probarse de forma independiente.

#### Decisión
Adoptar un **Monolito Modular con Arquitectura Hexagonal (Puertos y Adaptadores)** implementado en **Go 1.23**, organizando el código bajo `internal/modules/` en cinco módulos autónomos (`catalogo`, `inventario`, `ordenes`, `pagos`, `notificaciones`), cada uno dividido en tres capas:
1. **`domain`:** Entidades, objetos de valor, errores de negocio e interfaces de puertos, utilizando únicamente la biblioteca estándar de Go.
2. **`application`:** Casos de uso y orquestación de reglas de negocio a través de los puertos.
3. **`infrastructure`:** Adaptadores concretos hacia PostgreSQL (con esquemas independientes y sin llaves foráneas entre módulos), Kafka, Redis y gRPC.

La comunicación entre módulos ocurre únicamente mediante interfaces/adaptadores *in-process* o eventos de dominio en Kafka, nunca accediendo directamente a las tablas de otro módulo.

#### Alternativas consideradas
* **Monolito tradicional en capas (MVC / N-capas acopladas):** Descartado porque acopla el dominio a PostgreSQL y gRPC y mezcla tablas entre módulos, dificultando la extracción en Fase 2.
* **Microservicios desde Fase 1:** Descartado por restricción explícita del proyecto y por la sobrecarga operativa innecesaria en esta etapa.

#### Consecuencias
* **Positivas:** Despliegue simple en un solo contenedor Docker, pruebas unitarias rápidas sin infraestructura externa al *mockear* puertos, y fronteras claras listas para migrar cada módulo a un microservicio en Fase 2.
* **Negativas:** Mayor cantidad de interfaces, DTOs y adaptadores *in-process* (por ejemplo, `module_adapters.go` en `ordenes`) frente a llamadas directas entre paquetes.

### 4.2 ADR-002: Estrategia contra la sobreventa (Bloqueo optimista con `version` en PostgreSQL)

* **Estado:** Aceptada  
* **Fecha:** Diciembre 2026  

#### Contexto
En eventos de alta demanda, cientos de compradores intentan reservar el mismo asiento numerado al mismo tiempo (validado con 200 solicitudes concurrentes). El sistema debe garantizar **cero sobreventa** incluso si Redis sufre un reinicio o vaciado en caliente (`FLUSHALL`).

#### Decisión
Implementar **bloqueo optimista basado en columna `version`** directamente en PostgreSQL (`inventario.asientos`). Al ejecutar `ReservarAsientoOptimista`, dentro de una transacción ACID se realiza una actualización condicional atómica:
* Se verifica `id`, `evento_id`, `estado = 'DISPONIBLE'` y `version = versionActual`, incrementando `version = version + 1` y asignando `estado = 'RESERVADO'` con `reservado_hasta` (+10 minutos).
* Si la actualización afecta `0` filas, la transacción se revierte y retorna `ErrAsientoNoDisponible` (mapeado a `FAILED_PRECONDITION` en gRPC).
* Si afecta `1` fila, en la misma transacción se inserta la reserva en `inventario.reservas` y el evento `ReservaCreada` en `inventario.outbox`.

#### Alternativas consideradas
* **Lock distribuido exclusivo en Redis (`SET NX`):** Descartado como mecanismo único de verdad porque un vaciado de Redis (`FLUSHALL`) o expiración prematura del lock podría permitir doble reserva en PostgreSQL.
* **Bloqueo pesimista (`SELECT ... FOR UPDATE`):** Descartado frente al bloqueo optimista para evitar retener bloqueos de fila durante lecturas previas y mantener mayor rendimiento bajo contención.

#### Consecuencias
* **Positivas:** Garantía estricta de cero sobreventa respaldada por la atomicidad de PostgreSQL (resiliente ante caídas o vaciados de Redis) y consistencia directa con el registro en `inventario.outbox`.
* **Negativas:** Las 199 peticiones concurrentes perdedoras reciben rechazo inmediato y requieren que el cliente consulte nuevamente disponibilidad si desea otro asiento.

### 4.3 ADR-003: Tipo de Saga implementada (Saga orquestada)

* **Estado:** Aceptada  
* **Fecha:** Diciembre 2026  

#### Contexto
El proceso de compra involucra múltiples módulos con esquemas independientes (`inventario`, `ordenes`, `pagos`, `notificaciones`) sin transacciones distribuidas 2PC. Además, al ser el **Grupo 3 (grupo impar)**, la especificación del proyecto exige implementar una **Saga orquestada** con flujo de compensación ante fallos de pago o expiración de reserva.

#### Decisión
Centralizar la coordinación del flujo de compra en el componente `SagaOrchestrator` dentro del módulo **Órdenes** (`internal/modules/ordenes/application/saga_orchestrator.go`):
1. `CrearOrden` valida la reserva vigente contra Inventario, persiste la orden en `PENDIENTE_PAGO` y registra `OrdenCreada` en `ordenes.outbox`.
2. **Pagos** consume `orden-creada` (de forma idempotente con Redis) y publica `PagoAprobado` o `PagoRechazado` vía `pagos.outbox`.
3. **Órdenes** consume el resultado del pago (con idempotencia en Redis):
   * Si es `PagoAprobado`, ordena a **Inventario** confirmar el asiento (`VENDIDO`), ordena a **Notificaciones** emitir el boleto QR (`BoletoEmitido`) y marca la orden como `COMPLETADA`.
   * Si es `PagoRechazado`, ejecuta la acción compensatoria `LiberarAsiento` en **Inventario** (devolviendo el asiento a `DISPONIBLE`) y marca la orden como `CANCELADA`.

#### Alternativas consideradas
* **Saga coreografiada:** Descartada por asignación de variante de grupo (corresponde a grupos pares) y porque dispersa el estado global de la transacción entre múltiples consumidores.

#### Consecuencias
* **Positivas:** Flujo de negocio y compensación explícitos en un único orquestador fácil de auditar y depurar mediante `x-correlation-id`.
* **Negativas:** El módulo `ordenes` concentra la lógica de coordinación y conoce los puertos de salida hacia `inventario` y `notificaciones`.

### 4.4 ADR-004: Estrategia de extracción de módulos hacia microservicios para la Fase 2

* **Estado:** Aceptada  
* **Fecha:** Diciembre 2026  

#### Contexto
En la Fase 2 el sistema evolucionará de un monolito modular a una arquitectura distribuida de microservicios, por lo que se requiere definir qué módulos se extraerán primero, en qué orden y cómo se minimizará el impacto en el código existente.

#### Decisión
Ejecutar una **extracción gradual basada en criticidad de carga, aislamiento de fallos y desacoplamiento por puertos**:
1. **Primera prioridad — `Inventario` y `Pagos`:**
   * *Inventario* concentra la mayor contención de escritura (ráfagas de reservas sobre asientos numerados) y ejecuta el *worker* de expiración; extraerlo permite escalarlo horizontalmente de forma independiente.
   * *Pagos* interactúa con pasarelas externas/simuladores propensos a latencia y reintentos; aislarlo evita que fallos o lentitud en cobros afecten al resto del sistema.
2. **Segunda prioridad — `Notificaciones`:**
   * Su trabajo (emisión de QR y futuro envío de correos/notificaciones) es naturalmente asíncrono y puede reaccionar directamente a eventos en Kafka sin bloquear la respuesta al usuario.
3. **Tercera prioridad — `Catálogo` y `Órdenes`:**
   * *Catálogo* es predominantemente de lectura y puede escalarse con réplicas o caché independiente.
   * *Órdenes* permanece como orquestador central de la Saga, reemplazando sus adaptadores *in-process* (`module_adapters.go`) por clientes gRPC hacia los microservicios ya extraídos.

#### Alternativas consideradas
* **Extracción simultánea (*Big Bang*) de los 5 módulos:** Descartada por el alto riesgo operativo de migrar toda la red, despliegues y observabilidad en un solo paso.

#### Consecuencias
* **Positivas:** La separación actual por esquemas independientes en PostgreSQL (sin llaves foráneas entre módulos), los contratos `.proto`/Avro ya definidos y el patrón hexagonal permiten extraer cada módulo moviendo únicamente sus adaptadores de infraestructura, sin reescribir `domain` ni `application`.
* **Negativas:** Durante la transición coexistirán llamadas gRPC remotas con adaptadores locales y será necesario desplegar bases de datos o conexiones independientes por servicio.

---

## 5. Conclusiones

1. **Aislamiento modular sin sobrecarga distribuida:** La implementación del monolito modular con arquitectura hexagonal en Go permitió separar claramente los cinco dominios (`catalogo`, `inventario`, `ordenes`, `pagos`, `notificaciones`) tanto en código (`domain`, `application`, `infrastructure`) como en persistencia (esquemas independientes en PostgreSQL), manteniendo un único artefacto desplegable en la Fase 1 y dejando fronteras listas para extraer microservicios en la Fase 2.
2. **Consistencia transaccional y tolerancia a fallas en mensajería:** La combinación del patrón **Outbox** en PostgreSQL con el *relay* hacia Kafka y los consumidores idempotentes respaldados por Redis (`SET NX`) garantiza que ningún evento de dominio se pierda ante caídas temporales del bróker ni se procese por duplicado ante reintentos.
3. **Cero sobreventa y compensación automática:** El control de concurrencia en la reserva de asientos numerados, junto con la **Saga orquestada** en el módulo de órdenes y el *worker* de expiración de 10 minutos, asegura que un asiento nunca sea asignado a dos compradores y regrese a estado `DISPONIBLE` cuando un pago es rechazado o una reserva expira.
4. **Seguridad y observabilidad integradas desde el entorno local:** La validación de tokens JWT (OIDC con Keycloak) y roles en la capa gRPC, sumada a los logs estructurados en JSON y la propagación de `x-correlation-id` entre gRPC y Kafka, facilita el diagnóstico rápido en tiempo real dentro de un entorno reproducible con un solo comando mediante Docker Compose.
