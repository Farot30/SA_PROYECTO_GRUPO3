# Capa de Plataforma e Infraestructura — Fase 2

Infraestructura base en Kubernetes (`kubeadm`) para la Ticketera de Conciertos y Eventos (Grupo 3).

## Estructura

- `bootstrap/`: Scripts y configuración de `kubeadm` (1 control-plane + >=2 workers), CNI (Calico) y `StorageClass` (`local-path`).
- `namespaces/`: Namespaces por capa (`aplicacion`, `datos`, `plataforma`, `observabilidad`).
- `config/`: `ConfigMaps` y plantillas de `Secrets` (`secrets.example.yaml`).
- `datos/`: `StatefulSets` con almacenamiento persistente (`PostgreSQL`, `Redis`) e inicialización de bases de datos por servicio.
- `identidad/`: Despliegue de `Keycloak` (OIDC/JWKS) con importación del realm de Fase 1.
- `kafka/`: Operador **Strimzi** en modo **KRaft** (`KafkaNodePool` y `Kafka`).
- `ha/`: Políticas de alta disponibilidad (`PodDisruptionBudget`, antiafinidad, drenado de nodos).
- `gateway/`: Fachada **Strangler Fig** (Envoy / Ingress gRPC).
- `docs/`: Diagramas crudos y exportados de despliegue en Kubernetes y Strangler Fig.
