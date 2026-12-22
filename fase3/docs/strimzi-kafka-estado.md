# Strimzi (Kafka KRaft) y Schema Registry — Estado y Despliegue (Fase 3)

Registro de todo lo desplegado y verificado en el namespace `plataforma` del clúster Kubernetes en Google Cloud (`ticketera-f3`).

---

## 1. Prerrequisitos Instalados en el Clúster

1. **Namespaces de la arquitectura:**
   - `plataforma`, `aplicacion`, `datos`, `observabilidad`
2. **Almacenamiento persistente dinámico (`StorageClass` por defecto):**
   - Se instaló **Rancher `local-path-provisioner` (`v0.0.30`)** en `local-path-storage`.
   - Se marcó `local-path` como `StorageClass` por defecto (`storageclass.kubernetes.io/is-default-class=true`), permitiendo aprovisionar automáticamente los 6 PVCs de Kafka sin costo adicional de discos persistentes en GCP.
3. **Regla de firewall IPIP para Calico CNI (hallazgo real en GCP):**
   - Al levantar pods distribuidos entre `worker-0` y `worker-1`, se detectó que **Calico** usa encapsulación **IPIP (protocolo IP 4)** entre nodos y la regla `ticketera-f3-allow-internal` solo permitía `tcp`, `udp` e `icmp`.
   - Se agregó `allow { protocol = "ipip" }` en [`firewall.tf`](../plataforma/terraform/firewall.tf) y se aplicó con Terraform. Con ello el tráfico inter-nodo de pods quedó 100 % operativo.

---

## 2. Componentes Desplegados en `plataforma`

### Operador Strimzi y Clúster Kafka KRaft (`ticketera-kafka`)
- **Operador:** `strimzi-cluster-operator` (`1/1 Running`, Strimzi `1.4.0` / Apache Kafka `4.4.0` en modo **KRaft sin ZooKeeper**).
- **KafkaNodePools:**
  - `controller`: **3 réplicas** (`controller-3`, `controller-4`, `controller-5`), `2Gi` PVC cada uno (`local-path`), `1/1 Running`.
  - `broker`: **3 réplicas** (`broker-0`, `broker-1`, `broker-2`), `5Gi` PVC cada uno (`local-path`), `1/1 Running`.
- **Entity Operator & Kafka Exporter:**
  - `ticketera-kafka-entity-operator` (Topic Operator + User Operator).
  - `ticketera-kafka-kafka-exporter` exponiendo métricas de lag para Prometheus en el puerto **`9404`** (`/metrics`).
- **Configuración de durabilidad:**
  - `default.replication.factor: 3`
  - `offsets.topic.replication.factor: 3`
  - `transaction.state.log.replication.factor: 3`
  - `min.insync.replicas: 2`
  - `auto.create.topics.enable: false`

### Los 6 `KafkaTopic` de Dominio

| Tópico | Particiones | Réplicas | `min.insync.replicas` | Retención |
| :--- | :---: | :---: | :---: | :---: |
| `reserva-creada` | 6 | 3 | 2 | 7 días (`604800000 ms`) |
| `orden-creada` | 6 | 3 | 2 | 7 días (`604800000 ms`) |
| `pago-aprobado` | 6 | 3 | 2 | 7 días (`604800000 ms`) |
| `pago-rechazado` | 6 | 3 | 2 | 7 días (`604800000 ms`) |
| `boleto-emitido` | 6 | 3 | 2 | 7 días (`604800000 ms`) |
| `reserva-expirada` | 6 | 3 | 2 | 7 días (`604800000 ms`) |

### Schema Registry y Esquemas Avro
- **Deployment:** `schema-registry` (`confluentinc/cp-schema-registry:7.6.0`), **2 réplicas** (`1/1 Running`) distribuidas entre `worker-0` y `worker-1` (`podAntiAffinity`), usuario no root (`1000:1000`), `seccompProfile: RuntimeDefault`, compatibilidad `BACKWARD`, tópico interno `_schemas` (RF `3`).
- **ConfigMap:** `ticketera-avro-schemas` creado desde `fase1/contratos/avro/`.
- **Job `avro-schema-init` (`Completed`):** registró los 6 contratos Avro:
  1. `BoletoEmitido-value` → `{"id":1}`
  2. `OrdenCreada-value` → `{"id":2}`
  3. `PagoAprobado-value` → `{"id":3}`
  4. `PagoRechazado-value` → `{"id":4}`
  5. `ReservaCreada-value` → `{"id":5}`
  6. `ReservaExpirada-value` → `{"id":6}`

---

## 3. Endpoints Internos para el Equipo (Integrantes 2 y 3)

| Servicio | Endpoint interno en Kubernetes | Uso |
| :--- | :--- | :--- |
| **Kafka Bootstrap (PLAINTEXT)** | `ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092` | Productores/consumidores de microservicios y Schema Registry |
| **Kafka Bootstrap (TLS)** | `ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9093` | Conexión cifrada interna opcional |
| **Schema Registry** | `http://schema-registry.plataforma.svc.cluster.local:8081` | Validación y serialización Avro (`/subjects`) |
| **Kafka Exporter (Prometheus)** | `http://ticketera-kafka-kafka-exporter.plataforma.svc.cluster.local:9404/metrics` | Métricas de consumer lag y particiones para Grafana/Alertmanager |

---

## 4. Comandos de Verificación

```bash
export KUBECONFIG="$(pwd)/fase3/plataforma/ansible/kubeconfig.yaml"

# Estado de Kafka, pools, tópicos y pods
kubectl get kafka,kafkanodepool,kafkatopic,pods,pvc -n plataforma

# Verificar esquemas registrados en Schema Registry
kubectl run curl-sr --rm -it --restart=Never --image=curlimages/curl:8.10.1 -n plataforma -- \
  curl -sf http://schema-registry.plataforma.svc.cluster.local:8081/subjects
```
