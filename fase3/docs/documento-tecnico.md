# Documento Tecnico - Fase 3: Ticketera de Conciertos y Eventos

**Curso:** Software Avanzado  
**Proyecto:** Fase 3 - Sistema en Produccion en Google Cloud, Acceso Movil, Observabilidad y Deteccion de Anomalias  
**Grupo:** 3  
**Variante del grupo:** Estadio con asientos numerados y Saga orquestada  
**URL publica del sistema:** https://app.34.173.247.9.sslip.io  
**URL de API gRPC-Web:** https://api.34.173.247.9.sslip.io  
**URL de Identidad Keycloak:** https://auth.34.173.247.9.sslip.io  
**URL de MLflow:** https://mlflow.34.173.247.9.sslip.io  

---

## Indice

1. [Introduccion](#1-introduccion)
2. [Infraestructura en Google Cloud](#2-infraestructura-en-google-cloud)
3. [Diagrama de Contenedores C4 Nivel 2](#3-diagrama-de-contenedores-c4-nivel-2)
4. [Borde, Acceso Movil y Validacion QR](#4-borde-acceso-movil-y-validacion-qr)
5. [Observabilidad Completa, SLOs y Alertas](#5-observabilidad-completa-slos-y-alertas)
6. [Deteccion de Anomalias con Random Cut Forest y MLflow](#6-deteccion-de-anomalias-con-random-cut-forest-y-mlflow)
7. [Registros de Decision de Arquitectura ADRs](#7-registros-de-decision-de-arquitectura-adrs)
8. [Runbook de Alertas y Troubleshooting](#8-runbook-de-alertas-y-troubleshooting)
9. [Postmortem](#9-postmortem)
10. [Control de Costos en Google Cloud](#10-control-de-costos-en-google-cloud)
11. [Conclusiones](#11-conclusiones)

---

## 1. Introduccion

En la Fase 3 la ticketera sale a produccion sobre Google Cloud Platform usando exclusivamente recursos de la prueba gratuita. La infraestructura se aprovisiona mediante Terraform con estado remoto en Cloud Storage y se configura sin pasos manuales con Ansible y kubeadm. La entrega continua se ejecuta con Jenkins construyendo imagenes con Kaniko hacia Artifact Registry y desplegando con Helm.

Para el usuario final se habilita un cliente web movil responsivo bajo dominio publico con TLS emitido por Let's Encrypt, autenticacion OIDC con Authorization Code y PKCE en Keycloak, puente gRPC-Web con Envoy y validacion idempotente de boletos QR en la entrada. La plataforma incorpora observabilidad completa con Prometheus, Loki, OpenTelemetry, Jaeger, Grafana y Alertmanager, ademas de un microservicio detector de anomalias con Random Cut Forest en Rust conectado a MLflow.

---

## 2. Infraestructura en Google Cloud

El detalle de red, subred `10.20.0.0/24`, reglas de firewall de minimo privilegio, IP estatica `34.173.247.9`, nodos `ticketera-f3-cp-0`, `ticketera-f3-worker-0` y `ticketera-f3-worker-1` y presupuestos automaticos se encuentra documentado en [infraestructura-gcp-recursos.md](./infraestructura-gcp-recursos.md).

![Diagrama de Infraestructura en Google Cloud](./diagramas/infraestructura-gcp.png)

- Archivo fuente editable: [infraestructura-gcp.drawio](./diagramas/infraestructura-gcp.drawio)
- Aprovisionamiento Terraform: [fase3/plataforma/terraform](../plataforma/terraform)
- Instalacion automatica del cluster Ansible: [fase3/plataforma/ansible](../plataforma/ansible)

---

## 3. Diagrama de Contenedores C4 Nivel 2

El diagrama C4 de nivel 2 refleja la integracion entre el cliente web movil, Ingress NGINX con cert-manager, Envoy gRPC-Web, Keycloak PKCE, los tres servicios de la Saga orquestada, Kafka con Strimzi, el stack de observabilidad y el detector RCF con MLflow.

- Fuente Mermaid: [c4-nivel2-contenedores-fase3.mmd](./diagramas/c4-nivel2-contenedores-fase3.mmd)

---

## 4. Borde, Acceso Movil y Validacion QR

- **Ingress y TLS:** Ingress NGINX fijado al nodo con IP estatica `34.173.247.9` y certificados automaticos de Let's Encrypt mediante `cert-manager` en [fase3/borde/cert-manager](../borde/cert-manager) y [fase3/borde/ingress](../borde/ingress).
- **Puente gRPC-Web:** Envoy traduce peticiones del navegador hacia `monolito`, `inventario-svc` y `pagos-svc` con politica CORS explicita en [envoy-configmap.yaml](../borde/envoy/envoy-configmap.yaml).
- **Identidad PKCE:** flujo Authorization Code con PKCE S256 en [pkce.ts](../aplicacion/cliente-web/src/autenticacion/pkce.ts) y realm [realm-ticketera-fase3.json](../borde/keycloak/realm-ticketera-fase3.json).
- **Cliente web y validador QR:** aplicacion React responsiva en [fase3/aplicacion/cliente-web](../aplicacion/cliente-web) con compra completa y escaneo de QR respaldado por el RPC idempotente `ValidarBoleto`.

---

## 5. Observabilidad Completa, SLOs y Alertas

### Flujo de observabilidad

- **Metricas:** Prometheus recolecta metricas RED de los servicios, `kafka-exporter` y `node-exporter`.
- **Logs:** Promtail recolecta logs JSON del namespace `aplicacion` hacia Loki indexando `nivel` y `correlation_id`, y extrayendo `trace_id`.
- **Trazas:** `monolito` en Go, `inventario-svc` en Rust y `pagos-svc` en Java propagan contexto W3C TraceContext por gRPC y headers de Kafka hacia OpenTelemetry Collector y Jaeger, permitiendo seguir de punta a punta la Saga orquestada.
- **Correlacion en Grafana:** configurada en [configmap-datasource.yaml](../plataforma/observabilidad/grafana/configmap-datasource.yaml) para saltar de metricas a logs en Loki y de logs a trazas en Jaeger.
- **Fuente Mermaid:** [flujo-observabilidad-fase3.mmd](./diagramas/flujo-observabilidad-fase3.mmd)

### Definicion de SLOs y presupuesto de error

| SLO | Indicador | Objetivo | Presupuesto de error | Regla de alerta |
| :--- | :--- | :--- | :--- | :--- |
| Disponibilidad de compra | Porcentaje de `CrearOrden` con estado `OK` | 99 por ciento en 30 dias | 1 por ciento de solicitudes fallidas | `DisponibilidadCompraSloEnRiesgo` |
| Latencia de reserva | Percentil 95 de `ReservarAsiento` | Menor o igual a 500 ms en 30 dias | 5 por ciento sobre 500 ms | `LatenciaReservaSloExcedida` |

Las reglas de alerta completas y la configuracion de Alertmanager hacia webhook gratuito se encuentran en [alerting_rules.yml](../plataforma/observabilidad/alerting_rules.yml) y [values.yaml](../plataforma/observabilidad/values.yaml). Los tableros exportados viven en [dashboards](../plataforma/observabilidad/grafana/dashboards).

---

## 6. Deteccion de Anomalias con Random Cut Forest y MLflow

El microservicio `detector-rcf` en Rust implementado en [fase3/aplicacion/detector-rcf](../aplicacion/detector-rcf) consulta cada 5 segundos la latencia p95, la tasa de errores gRPC y el trafico RPS en Prometheus, calcula el puntaje de anomalia con Random Cut Forest y expone `ticketera_rcf_puntaje_anomalia` y `ticketera_rcf_anomalia_detectada` en `:9095/metrics`.

- **Calibracion y parametros:** `40` arboles, tamano de muestra `256`, umbral `8.0`, version `v1.0.0`. Ver detalle en [calibracion-rcf.md](./calibracion-rcf.md).
- **Experimento MLflow:** registrado automaticamente en `ticketera-detector-rcf` en `https://mlflow.34.173.247.9.sslip.io`.

---

## 7. Registros de Decision de Arquitectura ADRs

1. [ADR-005: Dominio publico con sslip.io y TLS automatico con cert-manager](./adrs/adr-005-dominio-y-tls.md)
2. [ADR-006: Puente gRPC-Web mediante Envoy en el borde](./adrs/adr-006-puente-grpc-envoy.md)
3. [ADR-007: Umbral y calibracion del detector Random Cut Forest](./adrs/adr-007-umbral-detector-rcf.md)
4. [ADR-008: SLOs y estrategia de alertas](./adrs/adr-008-slos-y-estrategia-alertas.md)

---

## 8. Runbook de Alertas y Troubleshooting

El procedimiento detallado para las 5 alertas de Alertmanager y los 5 escenarios de troubleshooting en vivo se documenta en [runbook-alertas-observabilidad.md](./runbook-alertas-observabilidad.md).

---

## 9. Postmortem

El analisis sin culpables del incidente de esquema ausente en PostgreSQL y su secuencia de diagnostico y acciones preventivas se documenta en [postmortem-postgresql-esquema-ausente.md](./postmortem-postgresql-esquema-ausente.md).

---

## 10. Control de Costos en Google Cloud

Se configuraron dos presupuestos en [billing.tf](../plataforma/terraform/billing.tf): un presupuesto bruto de 15 USD sobre creditos y un presupuesto neto de 2 USD que activa Pub/Sub y la Cloud Function `ticketera-f3-budget-kill-switch` para detener automaticamente las VMs ante consumo inesperado. Fuera de las sesiones de trabajo se utilizan los scripts en [fase3/plataforma/scripts](../plataforma/scripts).

*Nota de cierre:* adjuntar en esta seccion la captura del consumo de creditos desde la consola de Google Cloud Billing al momento de la entrega final.

---

## 11. Conclusiones

1. La separacion estricta entre infraestructura declarativa con Terraform y Ansible, despliegue continuo con Jenkins y Helm, y observabilidad correlacionada permite operar el sistema en Google Cloud dentro de los creditos gratuitos.
2. La instrumentacion OpenTelemetry propagada por gRPC y headers de Kafka hace visible la Saga orquestada de principio a fin en Jaeger, facilitando el diagnostico conjunto con Loki y Grafana.
3. El detector Random Cut Forest en Rust junto con MLflow y Alertmanager anticipa anomalias de latencia y errores antes de comprometer los presupuestos de error definidos en los SLOs.
