# Ticketera de Conciertos y Eventos — Fase 1

**Grupo 3 · Software Avanzado · Universidad de San Carlos de Guatemala**

## Índice

1. [Introducción](#1-introducción)
2. [Alcance y requisitos](#2-alcance-y-requisitos)
3. [Arquitectura y desarrollo](#3-arquitectura-y-desarrollo)
   - [3.1 Contexto del sistema — C4 nivel 1](#31-contexto-del-sistema--c4-nivel-1)
   - [3.2 Contenedores y componentes — C4 nivel 2](#32-contenedores-y-componentes--c4-nivel-2)
   - [3.3 Arquitectura hexagonal — Inventario](#33-arquitectura-hexagonal--inventario)
   - [3.4 Secuencia de compra y Saga](#34-secuencia-de-compra-y-saga)
4. [Flujo funcional de compra](#4-flujo-funcional-de-compra)
5. [Tecnologías y componentes](#5-tecnologías-y-componentes)
6. [Eventos y contratos](#6-eventos-y-contratos)
7. [Ejecución local](#7-ejecución-local)
8. [Pruebas](#8-pruebas)
9. [Decisiones de arquitectura (ADR)](#9-decisiones-de-arquitectura-adr)
10. [Estructura del repositorio](#10-estructura-del-repositorio)
11. [Conclusiones](#11-conclusiones)
12. [Referencias](#12-referencias)

## 1. Introducción

La Ticketera de Conciertos y Eventos es un sistema para consultar eventos y
asientos numerados, reservar temporalmente un asiento, procesar una orden y
emitir un boleto QR cuando el pago es aprobado. Si el pago es rechazado, el
sistema cancela la orden y libera el asiento mediante una acción compensatoria.

La prioridad técnica de esta fase es evitar la sobreventa aunque varias
solicitudes intenten reservar simultáneamente el mismo asiento. El backend se
implementa como un monolito modular en Go con API gRPC, y los servicios de
infraestructura se ejecutan localmente mediante Docker Compose.

## 2. Alcance y requisitos

La fase incluye cinco módulos de negocio: Catálogo, Inventario, Órdenes, Pagos
y Notificaciones. Keycloak administra identidad y roles; PostgreSQL almacena
los datos en esquemas por módulo; Kafka transporta eventos de dominio; Avro y
Schema Registry definen sus contratos; Redis apoya la idempotencia de los
consumidores.

El flujo modela una reserva temporal de 10 minutos. La compra aprobada termina
con una orden `COMPLETADA` y un boleto QR. Un pago rechazado lleva la orden a
`CANCELADA` y devuelve el asiento a `DISPONIBLE`. La expiración de una reserva
es otro camino de liberación.

Los objetivos de prueba que establece la especificación son concurrencia
sobre un asiento, procesamiento de eventos duplicados y un flujo de compra
completo. La presencia de un archivo de prueba no implica que se haya
conseguido ejecutarlo; consultar [Pruebas](#8-pruebas) para dependencias y
estado de los artefactos.

## 3. Arquitectura y desarrollo

### 3.1 Contexto del sistema — C4 nivel 1

![Diagrama C4 nivel 1: contexto del sistema](docs/diagramas/c4-nivel1-contexto.png)

El sistema interactúa principalmente con el comprador, el personal de eventos
y el administrador. Los clientes se comunican con la API gRPC y obtienen
credenciales desde Keycloak mediante OpenID Connect. El diagrama fuente
editable está en [`docs/diagramas/c4-nivel1-contexto.drawio`](docs/diagramas/c4-nivel1-contexto.drawio).

### 3.2 Contenedores y componentes — C4 nivel 2

![Diagrama C4 nivel 2: contenedores y componentes](docs/diagramas/c4-nivel2-contenedores.png)

Docker Compose reúne el monolito Go y los componentes PostgreSQL, Redis, Kafka,
Schema Registry y Keycloak. Dentro del monolito, los módulos separan sus
responsabilidades y publican o consumen eventos según el flujo del negocio.
El fuente editable es [`docs/diagramas/c4-nivel2-contenedores.drawio`](docs/diagramas/c4-nivel2-contenedores.drawio).

### 3.3 Arquitectura hexagonal — Inventario

![Diagrama de arquitectura hexagonal del módulo Inventario](docs/diagramas/hexagonal-modulo-inventario.png)

El dominio contiene las reglas de asientos y reservas; la aplicación coordina
los casos de uso mediante puertos; infraestructura implementa adaptadores
como gRPC y PostgreSQL. Esta separación reduce el acoplamiento entre las
reglas del negocio y las tecnologías concretas. Fuente editable:
[`docs/diagramas/hexagonal-modulo-inventario.drawio`](docs/diagramas/hexagonal-modulo-inventario.drawio).

### 3.4 Secuencia de compra y Saga

![Diagrama de secuencia de compra con Saga orquestada y compensación](docs/diagramas/secuencia-compra-saga.png)

El módulo Órdenes coordina el proceso: una compra aprobada confirma el asiento
y emite el boleto QR; un pago rechazado libera el asiento y cancela la orden.
El diagrama incluye la interacción con Keycloak, gRPC, PostgreSQL, Outbox,
Kafka y los módulos involucrados. Fuente editable:
[`docs/diagramas/secuencia-compra-saga.drawio`](docs/diagramas/secuencia-compra-saga.drawio).

Las explicaciones técnicas detalladas de estas vistas están en
[`docs/documento-tecnico.md`](docs/documento-tecnico.md).

## 4. Flujo funcional de compra

1. El cliente comprador obtiene un token de acceso en Keycloak.
2. Consulta el catálogo y la disponibilidad del evento.
3. Solicita la reserva temporal de un asiento disponible.
4. Crea una orden asociada a la reserva.
5. El módulo Pagos simula el resultado y publica el evento correspondiente.
6. Órdenes coordina el desenlace de la Saga:
   - **Pago aprobado:** confirma el asiento como vendido y emite el boleto QR.
   - **Pago rechazado:** ejecuta la compensación para liberar el asiento.
   - **Reserva expirada:** Inventario libera el asiento vencido.
7. El comprador consulta el estado final de la orden.

El registro transaccional Outbox permite guardar cambios de negocio y eventos
pendientes en PostgreSQL antes de que el relay los publique en Kafka. Los
consumidores aplican idempotencia para manejar entregas repetidas.

## 5. Tecnologías y componentes

| Tecnología | Uso en el sistema |
| --- | --- |
| Go | Implementación del monolito modular y herramientas de prueba. |
| gRPC y Protocol Buffers | API del backend y definición de servicios/mensajes. |
| Docker Compose | Orquestación del entorno local. |
| PostgreSQL | Persistencia separada por esquemas de dominio y Outbox. |
| Apache Kafka | Transporte de eventos entre módulos. |
| Avro y Schema Registry | Contratos versionados para los eventos. |
| Redis | Soporte a la idempotencia de consumidores. |
| Keycloak / OpenID Connect | Autenticación y gestión de roles. |
| grpcurl | Invocación de servicios gRPC desde scripts. |
| k6 | Prueba de concurrencia gRPC. |

## 6. Eventos y contratos

Los contratos Avro están en [`contratos/avro/`](contratos/avro/). El catálogo
de productores, tópicos, consumidores y subjects está documentado en la
sección 3 de [`docs/documento-tecnico.md`](docs/documento-tecnico.md).

| Evento | Tópico |
| --- | --- |
| `ReservaCreada` | `reserva-creada` |
| `OrdenCreada` | `orden-creada` |
| `PagoAprobado` | `pago-aprobado` |
| `PagoRechazado` | `pago-rechazado` |
| `BoletoEmitido` | `boleto-emitido` |
| `ReservaExpirada` | `reserva-expirada` |

## 7. Ejecución local

### Requisitos

- Docker con el plugin Docker Compose.
- Acceso a Internet la primera vez para descargar imágenes y dependencias.
- Un archivo `.env` en `fase1/` con los valores requeridos por
  `docker-compose.yml`. No subir credenciales reales al repositorio.

### Pasos

Desde este directorio (`fase1/`), configura el `.env` con las variables que
requiere `docker-compose.yml`. Si la entrega incluye `.env.example`, puedes
copiarlo y ajustar sus valores:

```bash
cp .env.example .env
```

Verifica que `.env.example` exista antes de copiarlo; si falta, crea ese archivo
con nombres de variables y valores de ejemplo no sensibles. No compartas ni
versiones credenciales reales. Luego inicia y revisa los servicios:

```bash
docker compose up --build -d
docker compose ps
docker compose logs -f monolito
```

Para detener los servicios sin borrar datos persistidos:

```bash
docker compose down
```

> **Precaución:** `docker compose down -v` también elimina los volúmenes
> persistentes y los datos locales.

## 8. Pruebas

Los archivos actuales están en [`pruebas/`](pruebas/). No se afirma aquí que se
hayan ejecutado correctamente; cada resultado debe registrarse al correr la
prueba en un entorno con sus dependencias.

### 8.1 Flujo completo de compra con grpcurl

- Windows: [`pruebas/flujo_compra_grpcurl.ps1`](pruebas/flujo_compra_grpcurl.ps1)
- Linux/macOS: el script Bash `flujo_compra_grpcurl.sh` no aparece en la carpeta
  actual; para esa plataforma se puede seguir el procedimiento con `grpcurl` o
  agregar y validar una versión Bash antes de la entrega.
- Dependencias del flujo: entorno levantado, `grpcurl`, acceso a Keycloak y
  credenciales locales válidas.

La prueba comprueba el camino de pago aprobado con QR y la compensación del
pago rechazado. Consume asientos de prueba: elegir asientos `DISPONIBLE` y
revisar disponibilidad antes de repetirla.

### 8.2 Concurrencia de 200 reservas

El archivo `concurrencia_200.js` no está en la carpeta actual. La prueba está
requerida por la especificación, así que debe añadirse o recuperarse antes de
considerar completa la entrega. Su ejecución requiere k6 y un asiento disponible;
una solicitud ganadora deja una reserva.

### 8.3 Eventos duplicados

El archivo `eventos_duplicados.ps1` no está en la carpeta actual. La prueba está
requerida por la especificación, por lo que debe añadirse o recuperarse antes
de la entrega. El ejecutable de apoyo debe verificar que publicar el mismo
identificador de evento repetidamente produce un único efecto de pago.

### 8.4 Colección Postman

Existe [`pruebas/ticketera-fase1.postman_collection.json`](pruebas/ticketera-fase1.postman_collection.json), pero contiene solicitudes gRPC en formato `grpc://`; Postman debe tener soporte para solicitudes gRPC y el archivo `.proto` correspondiente para ejecutarlas. Para un recorrido automatizable, se recomienda validar el script grpcurl de cada plataforma.

## 9. Decisiones de arquitectura (ADR)

Las cuatro decisiones están registradas con contexto, decisión, alternativas
y consecuencias en [`docs/documento-tecnico.md`](docs/documento-tecnico.md),
sección 4:

1. **ADR-001 — Monolito modular hexagonal:** mantener un despliegue único en
   esta fase y separar módulos por dominio y capas.
2. **ADR-002 — Prevención de sobreventa:** usar actualización condicional y
   control de versión en PostgreSQL como autoridad de disponibilidad.
3. **ADR-003 — Saga orquestada:** centralizar en Órdenes la coordinación de la
   compra y sus acciones de compensación.
4. **ADR-004 — Extracción futura:** priorizar Inventario y Pagos en una posible
   evolución a microservicios, seguida de Notificaciones, Catálogo y Órdenes.

## 10. Conclusiones

La solución organiza las reglas de negocio en un monolito modular con límites
claros, mientras mantiene un único despliegue local para esta fase. El uso de
PostgreSQL para proteger las reservas, Outbox y Kafka para propagar eventos, y
una Saga orquestada para compensar pagos fallidos responde a los riesgos
centrales del dominio: concurrencia, consistencia y recuperación ante fallos.

Los diagramas, contratos Avro y ADR documentan el diseño y sus decisiones. Para
cerrar la entrega, deben comprobarse las pruebas de compra, concurrencia y
eventos duplicados en un entorno limpio, además de completar los scripts que
no aparezcan en `pruebas/` y adjuntar evidencia real de ejecución e historial
según el enunciado.
