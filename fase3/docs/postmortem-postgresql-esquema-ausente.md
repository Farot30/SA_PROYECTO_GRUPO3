# Postmortem: RPC de disponibilidad falla por esquema PostgreSQL ausente

- **Estado:** Incidente observado; diagnóstico operativo documentado. La recuperación de base permanece pendiente.
- **Fecha del informe:** 2026-12-23
- **Impacto:** una llamada de solo lectura `ObtenerDisponibilidad` no respondió correctamente. No se ejecutaron compras ni reservas durante la prueba.
- **Severidad propuesta:** degradación de entorno de prueba/desarrollo; confirmar severidad de negocio con el equipo.

## Resumen

Durante la validación de métricas gRPC se llamó a `ticketera.v1.TicketeraService/ObtenerDisponibilidad` con `evento_id=evt-estadio-2026`. El servicio devolvió un error interno porque no existe `inventario.asientos` en la base configurada. Prometheus posteriormente registró el intento con `code="Internal"` y buckets del histograma. La instrumentación y el scrape reciben al menos esa llamada fallida; no se validó un camino exitoso.

## Secuencia de eventos (sin horas consolidadas)

1. Prometheus scrapeaba los dos pods de inventario con `up=1`; las consultas gRPC inicialmente devolvían vectores vacíos.
2. Se transfirió el `.proto` a la VM y se ejecutó una llamada de disponibilidad de solo lectura.
3. La aplicación respondió `relation "inventario.asientos" does not exist`; el pod diagnóstico se autoeliminó y se borró el ConfigMap temporal.
4. Una consulta posterior confirmó en Prometheus `ticketera_grpc_requests_total` con método `ObtenerDisponibilidad` y código `Internal`, y buckets del histograma en una réplica.
5. El cálculo p95 fue aceptado por Prometheus, pero devolvió `NaN` por insuficiencia de muestras en `rate(...[5m])`.
6. El responsable confirmó que las bases existen, pero ninguna tiene tablas de usuario; `inventario_db` carece del esquema `inventario`, `pagos_db` carece del esquema `pagos`, y `ticketera` tiene solo esquemas vacíos.
7. Se confirmó que el init ConfigMap crea bases/esquemas iniciales pero no monta los tres DDL de aplicación. El PVC está `Bound`.

## Impacto y alcance

- No se pudo validar disponibilidad real, ni el p95 de una RPC exitosa.
- La llamada de prueba incrementó métricas de error; no modificó reservas ni ventas.
- No se aplicaron DDL, semillas, reinicios ni cambios al PVC.
- No se puede inferir disponibilidad del sistema de compra completa con esta evidencia.

## Causa y factores contribuyentes

**Hecho confirmado:** las tablas/esquemas esperados no existen y el StatefulSet monta solo el script `01-databases-and-schemas.sql`, que no crea tablas de aplicación.

**Causa inmediata:** `inventario-svc` consulta `inventario.asientos`, ausente en `inventario_db`.

**Causa raíz probable:** los scripts `fase2/aplicacion/sql/01-monolito-ticketera.sql`, `02-inventario-db.sql` y `03-pagos-db.sql` no se ejecutaron en las bases destino. Esto coincide con el diseño documentado; no se atribuye a corrupción del PVC.

## Qué salió bien

- La llamada llegó a la aplicación y produjo un código gRPC visible.
- El scrape de pods funcionó y Prometheus registró error y buckets.
- El fallo se probó con una RPC de lectura; no se dispararon operaciones de compra/reserva.
- Se mantuvo el PVC y no se hicieron cambios destructivos.

## Qué se debe mejorar

- La inicialización de esquemas no está integrada al despliegue como migración controlada.
- Los dashboards y reglas necesitan distinguir telemetría ausente de valores cero.
- No se confirmó un respaldo verificable. Antes de cualquier escritura, el responsable de PostgreSQL debe decidir y coordinar el respaldo y su destino.
- Asegurar que el runbook solicite respaldo, inventario y aprobación antes de DDL/semillas.

## Acciones de seguimiento

| Acción | Responsable | Estado |
|---|---|---|
| Decidir si se harán escrituras; si se aprueban, coordinar respaldo verificable y fuera del pod/PVC | Responsable PostgreSQL | Pendiente si habrá DDL/semillas |
| Aprobar migración no destructiva y decidir por separado si se ejecutan seeds de los scripts 01/02 | Responsable PostgreSQL + Integrante 2 | Pendiente |
| Aplicar scripts autorizados a bases destino; no borrar PVC ni confiar en initdb scripts | Responsable PostgreSQL | Pendiente |
| Verificar esquemas/tablas/restricciones y conteos aprobados | Responsable PostgreSQL | Pendiente |
| Repetir `ObtenerDisponibilidad` como lectura y confirmar estado `Ok` | Integrante 3 + Integrante 2 | Bloqueado por esquema |
| Validar series recientes, tasa de errores y p95 de buckets | Integrante 3 | Bloqueado por muestras |
| Revisar visualmente los dashboards Negocio y Técnico | Integrante 3 | Pendiente tras telemetría válida |
| Definir dos SLOs medibles, canal de alerta y habilitar Alertmanager según recursos | Integrante 3 + equipo | Propuesto |

## Evidencia y límites

Una verificación SSH posterior (2026-12-24 UTC, hora exacta no consolidada) encontró `pagos-svc` en `0/2 Ready`, con fallos de probes y reinicios. Los logs reportaron `password authentication failed` para `ticketera_admin` y errores de relaciones ausentes. El usuario indicó que rotó la contraseña; esto sugiere una posible desincronización entre la credencial vigente y la configuración consumida por la aplicación, pero no se inspeccionaron Secrets ni se confirma la causa exacta. La rotación no debe revertirse; DB/Aplicación debe sincronizar el secreto de manera segura. Esto es un hallazgo operativo adicional, no se afirma que la contraseña sea la única causa de los problemas.

- Evidencia de consola compartida: error `relation "inventario.asientos" does not exist`.
- Prometheus: targets de inventario `up=1`; gRPC `Internal`; p95 `NaN` por muestras insuficientes.
- PostgreSQL: bases existentes; cero tablas de usuario según inventario aportado por el responsable; PVC `Bound`.
- Configuración: init ConfigMap solo contiene creación de bases y esquemas legacy.
- No se incluyen capturas de Grafana para este incidente porque no hubo resultado de negocio exitoso y las señales muestran datos insuficientes. El panel Kafka ya se había revisado visualmente en una sesión anterior.
- No se conoce una hora exacta consolidada para todos los eventos; no inventar timestamps adicionales.
