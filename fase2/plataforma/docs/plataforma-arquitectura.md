# Documentación Técnica — Capa de Plataforma e Infraestructura

## 1. Diagrama de Despliegue en Kubernetes

Archivo fuente crudo (Draw.io): [despliegue-kubernetes.drawio](despliegue-kubernetes.drawio)

```mermaid
flowchart TB
    Client["Cliente gRPC / k6 / ghz"] --> Ingress["Ingress NGINX (GRPC)<br/>ticketera.local"]
    Ingress --> GatewaySvc["Service ticketera-gateway<br/>NodePort 30051 -> 50051"]

    subgraph K8s["Cluster Kubernetes (kubeadm: 1 Control Plane + >=2 Workers)"]
        subgraph NS_Plat["Namespace: plataforma"]
            Envoy["Deployment envoy-gateway<br/>2 replicas | UID 101 | PDB minAvailable:1<br/>podAntiAffinity"]
            Keycloak["Deployment keycloak<br/>1 replica | UID 1000 | PVC 1Gi"]
            SR["Deployment schema-registry<br/>2 replicas | UID 1000 | PDB minAvailable:1<br/>podAntiAffinity"]
            StrimziOp["Deployment strimzi-cluster-operator"]
            subgraph KafkaKRaft["Strimzi Kafka (KRaft - sin ZooKeeper)"]
                KCtrl["KafkaNodePool controller<br/>3 replicas | PVC 2Gi"]
                KBrok["KafkaNodePool broker<br/>3 replicas | PVC 5Gi | PDB minAvailable:2"]
            end
        end

        subgraph NS_App["Namespace: aplicacion (PSS: restricted)"]
            Monolito["Deployment monolito<br/>2+ replicas | PDB minAvailable:1"]
            Inventario["Deployment inventario-svc<br/>2+ replicas | HPA | PDB minAvailable:1"]
            Pagos["Deployment pagos-svc<br/>2+ replicas | HPA | PDB minAvailable:1"]
        end

        subgraph NS_Datos["Namespace: datos (NetworkPolicy aislada)"]
            Postgres["StatefulSet postgres<br/>1 replica | UID 70 | PVC 5Gi<br/>BDs: ticketera, inventario_db, pagos_db"]
            Redis["StatefulSet redis<br/>1 replica | UID 999 | PVC 2Gi<br/>AOF habilitado"]
        end

        subgraph NS_Obs["Namespace: observabilidad"]
            Prom["Prometheus"]
            Graf["Grafana"]
        end
    end

    GatewaySvc --> Envoy
    Envoy -->|"ListarEventos / CrearOrden / ConsultarOrden"| Monolito
    Envoy -->|"ObtenerDisponibilidad / ReservarAsiento"| Inventario
    Envoy -->|"PagosService/*"| Pagos

    Monolito --> Postgres
    Monolito --> Redis
    Monolito --> KBrok
    Monolito --> Keycloak
    Inventario --> Postgres
    Inventario --> Redis
    Inventario --> KBrok
    Pagos --> Postgres
    Pagos --> KBrok
    KBrok --> SR
    Prom -.->|"Scrape metricas"| NS_App
    Prom -.->|"Lag Kafka"| NS_Plat
    Graf --> Prom
```

### Resumen de Nodos, Namespaces y Alta Disponibilidad

- **Clúster `kubeadm`:** 1 nodo `control-plane` y al menos 2 nodos `worker`, con CNI Calico y `StorageClass` `local-path`.
- **Namespaces por capa:** `aplicacion`, `datos`, `plataforma`, `observabilidad`.
- **Alta Disponibilidad:**
  - `envoy-gateway` (2 réplicas), `schema-registry` (2 réplicas) y servicios de `aplicacion` con `podAntiAffinity` por `kubernetes.io/hostname`.
  - `PodDisruptionBudget` (`minAvailable: 1` en gateway/servicios/schema-registry y `minAvailable: 2` en brokers Kafka) para soportar `kubectl drain` sin interrumpir ventas.
  - **Strimzi KRaft:** 3 controllers y 3 brokers; tópicos con `replicas: 3` y `min.insync.replicas: 2`.
- **Runtime y Seguridad:** ejecución sin `root` (`UID 70` en PostgreSQL, `UID 999` en Redis, `UID 101` en Envoy, `UID 1000` en Keycloak/Schema Registry), `Pod Security Admission` (`restricted` en `aplicacion`) y `NetworkPolicy` inter-namespace.

---

## 2. Diagrama del Patrón Strangler Fig (Antes y Después)

Archivo fuente crudo (Draw.io): [strangler-fig.drawio](strangler-fig.drawio)

```mermaid
flowchart LR
    subgraph Antes["ANTES — Fase 1 (Monolito Modular)"]
        C1["Cliente gRPC<br/>ticketera.v1"] -->|":50051"| M1["Monolito Go<br/>Catalogo + Inventario +<br/>Ordenes + Pagos + Notif"]
        M1 --> DB1[("PostgreSQL<br/>BD: ticketera<br/>(5 esquemas)")]
        M1 --> R1[("Redis")]
    end

    subgraph Despues["DESPUES — Fase 2 (Strangler Fig en Kubernetes)"]
        C2["Cliente gRPC<br/>(sin cambios de contrato)<br/>ticketera.v1"] -->|":30051 / :50051"| GW["Fachada Envoy<br/>ticketera-gateway<br/>(2 replicas)"]

        GW -->|"ObtenerDisponibilidad<br/>ReservarAsiento"| INV["Microservicio Inventario<br/>(:50052)"]
        GW -->|"ListarEventos<br/>CrearOrden / ConsultarOrden"| M2["Monolito Vivo<br/>(:50051)<br/>Catalogo + Ordenes + Notif"]
        GW -->|"PagosService/*"| PAG["Microservicio Pagos<br/>(:50053)"]

        INV --> DB_INV[("PostgreSQL<br/>BD: inventario_db")]
        INV --> R2[("Redis<br/>Locks / TTL")]
        M2 --> DB_MONO[("PostgreSQL<br/>BD: ticketera")]
        PAG --> DB_PAG[("PostgreSQL<br/>BD: pagos_db")]

        INV <-->|"Kafka KRaft + Avro<br/>(reserva-creada, reserva-expirada)"| K["Strimzi Kafka<br/>+ Schema Registry"]
        M2 <-->|"Kafka KRaft + Avro<br/>(orden-creada, boleto-emitido)"| K
        PAG <-->|"Kafka KRaft + Avro<br/>(pago-aprobado, pago-rechazado)"| K
    end
```

### Rutas gRPC en la Fachada Envoy

| Método gRPC (`ticketera.v1`) | Destino en Fase 1 | Destino en Fase 2 (Strangler Fig) |
| :--- | :--- | :--- |
| `ListarEventos` | Monolito | `monolito.aplicacion.svc.cluster.local:50051` |
| `ObtenerDisponibilidad` | Monolito | `inventario-svc.aplicacion.svc.cluster.local:50052` |
| `ReservarAsiento` | Monolito | `inventario-svc.aplicacion.svc.cluster.local:50052` |
| `CrearOrden` | Monolito | `monolito.aplicacion.svc.cluster.local:50051` |
| `ConsultarOrden` | Monolito | `monolito.aplicacion.svc.cluster.local:50051` |
| `PagosService/*` | Monolito (interno) | `pagos-svc.aplicacion.svc.cluster.local:50053` |
