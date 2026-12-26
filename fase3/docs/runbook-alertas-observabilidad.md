# Runbook de alertas y troubleshooting en vivo de Fase 3

## 1. Respuesta a alertas de Alertmanager

### DisponibilidadCompraSloEnRiesgo
- **Significado:** la tasa de error en `CrearOrden` supera el 1 por ciento durante 5 minutos y consume el presupuesto de error del SLO 1.
- **Diagnostico:** abrir Grafana en el tablero `Ticketera - SLOs, Presupuesto de Error y Detector RCF`, saltar al Explore de Loki filtrando `{namespace="aplicacion"}` y abrir la traza en Jaeger mediante `trace_id`.
- **Accion:** verificar conectividad con PostgreSQL, Redis, `inventario-svc` y `pagos-svc`; revisar si faltan esquemas o si las credenciales rotaron.

### LatenciaReservaSloExcedida
- **Significado:** el percentil 95 de `ReservarAsiento` supera 500 ms durante 5 minutos.
- **Diagnostico:** revisar en Jaeger que tramo de la llamada gRPC o consulta SQL concentra la latencia y validar uso de CPU en el tablero tecnico.
- **Accion:** verificar bloqueos en `inventario.asientos`, escalar réplicas de `inventario-svc` o revisar saturacion de conexiones.

### ServicioCriticoCaido
- **Significado:** un pod de `monolito`, `inventario-svc` o `pagos-svc` reporta `up == 0` por mas de 2 minutos.
- **Diagnostico:** ejecutar `kubectl get pods -n aplicacion -o wide` y `kubectl describe pod -n aplicacion <pod>`.
- **Accion:** inspeccionar eventos y logs previos del contenedor con `kubectl logs -n aplicacion <pod> --previous` y corregir la causa raiz antes de reiniciar.

### KafkaConsumerLagAlto
- **Significado:** algun grupo consumidor de la Saga supera 100 mensajes pendientes durante 3 minutos.
- **Diagnostico:** revisar pods de `ticketera-kafka` en `plataforma`, estado de `schema-registry` y logs de `OrdenCreadaKafkaConsumer` en `pagos-svc` o consumidores del `monolito`.
- **Accion:** verificar que `pagos-svc` este `Ready` y que no existan errores de deserializacion Avro.

### AnomaliaDetectadaRCF
- **Significado:** el detector Random Cut Forest detecto un puntaje de anomalia igual o superior al umbral configurado durante 30 segundos.
- **Diagnostico:** comparar `ticketera_rcf_puntaje_anomalia` contra `ticketera_rcf_umbral_anomalia` en Grafana y revisar logs de `detector-rcf` y trazas recientes en Jaeger.
- **Accion:** identificar si existe inyeccion de latencia, pico de errores o caida de trafico antes de que se rompan los SLOs.

## 2. Escenarios de troubleshooting en vivo

### Escenario 1: Maquina virtual apagada en GCP
- **Sintoma:** nodo en estado `NotReady` al ejecutar `kubectl get nodes` y pods en `Terminating` o `Unknown`.
- **Diagnostico:** verificar instancias con `gcloud compute instances list --project=project-f5fd43b0-c7aa-47ec-89f`.
- **Correccion:** encender la instancia con `fase3/plataforma/scripts/vm-start.sh` o `gcloud compute instances start <vm> --zone=us-central1-a` y confirmar `Ready`.

### Escenario 2: Secret del certificado TLS borrado
- **Sintoma:** navegador movil reporta certificado invalido o usa el certificado por defecto de NGINX.
- **Diagnostico:** revisar `kubectl get certificate -A` y `kubectl describe certificate tls-app-ticketera -n aplicacion`.
- **Correccion:** eliminar el recurso `Certificate` afectado y volver a aplicar el manifiesto en `fase3/borde/ingress/` para que `cert-manager` reemita el certificado con Let's Encrypt.

### Escenario 3: URL de redireccion de Keycloak mal configurada
- **Sintoma:** al iniciar sesion desde el celular Keycloak muestra `Invalid parameter: redirect_uri`.
- **Diagnostico:** inspeccionar el parametro `redirect_uri` en la URL y el ConfigMap `keycloak-realm-config` en `plataforma`.
- **Correccion:** restaurar `https://app.34.173.247.9.sslip.io/*` en `Valid redirect URIs` del cliente `ticketera-web` en Keycloak o reaplicar `fase3/borde/keycloak/realm-ticketera-fase3.json`.

### Escenario 4: Latencia o errores inyectados
- **Sintoma:** disparo de `AnomaliaDetectadaRCF` en Alertmanager y aumento en `ticketera_rcf_puntaje_anomalia`.
- **Diagnostico:** revisar en Jaeger las trazas lentas de la Saga y en Loki los logs con `correlation_id` y `trace_id`.
- **Correccion:** retirar la regla de falla o latencia inyectada y validar que el puntaje RCF regrese por debajo del umbral `8.0`.

### Escenario 5: Drift de firewall en Terraform
- **Sintoma:** perdida de acceso a puertos `80`, `443`, `22` o `6443`, o reglas ajenas creadas manualmente en GCP.
- **Diagnostico:** ejecutar `cd fase3/plataforma/terraform && terraform plan` para detectar diferencias respecto al estado remoto en Cloud Storage.
- **Correccion:** ejecutar `terraform apply` para restaurar las reglas declaradas en `firewall.tf`.
