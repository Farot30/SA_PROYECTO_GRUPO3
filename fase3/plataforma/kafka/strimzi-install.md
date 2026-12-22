# Kafka con Strimzi en modo KRaft — Producción GCP (Fase 3)

Despliegue del operador **Strimzi**, el clúster `ticketera-kafka` (KRaft sin ZooKeeper), los 6 `KafkaTopic` de dominio, el `Service` de **Kafka Exporter** (métricas para Prometheus/Alertmanager) y **Schema Registry** con registro de los esquemas Avro.

## Requisitos previos
- Namespace `plataforma` creado:
  ```bash
  kubectl create namespace plataforma --dry-run=client -o yaml | kubectl apply -f -
  ```
- Un `StorageClass` por defecto en el clúster `kubeadm` (ej. `local-path-provisioner` o GCE PD CSI). Si no es el default, descomenta `class:` en `kafka-nodepools.yaml`.

## 1. Instalar el operador Strimzi

```bash
kubectl create -f "https://strimzi.io/install/latest?namespace=plataforma" -n plataforma
kubectl wait --for=condition=Available deployment/strimzi-cluster-operator -n plataforma --timeout=300s
```

## 2. Desplegar KafkaNodePools, Kafka (KRaft) y Kafka Exporter

```bash
cd fase3/plataforma/kafka
kubectl apply -f kafka-nodepools.yaml
kubectl apply -f kafka-cluster.yaml
kubectl apply -f kafka-exporter-service.yaml
kubectl wait kafka/ticketera-kafka --for=condition=Ready -n plataforma --timeout=300s
```

Bootstrap interno para los microservicios:
`ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092`

Métricas de lag de Kafka para Prometheus:
`http://ticketera-kafka-kafka-exporter.plataforma.svc.cluster.local:9404/metrics`

## 3. Declarar los KafkaTopic

```bash
kubectl apply -f kafka-topics.yaml
kubectl get kafkatopic -n plataforma
```

## 4. Desplegar Schema Registry y registrar esquemas Avro

```bash
kubectl apply -f schema-registry.yaml
kubectl rollout status deployment/schema-registry -n plataforma --timeout=180s

kubectl create configmap ticketera-avro-schemas \
  --from-file=../../../fase1/contratos/avro \
  -n plataforma --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f avro-init-job.yaml
kubectl wait --for=condition=complete job/avro-schema-init -n plataforma --timeout=120s
```

## 5. Verificación rápida

```bash
kubectl get kafka,kafkanodepool,kafkatopic,pods -n plataforma
kubectl run curl-sr --rm -it --restart=Never --image=curlimages/curl:8.10.1 -n plataforma -- \
  curl -sf http://schema-registry.plataforma.svc.cluster.local:8081/subjects
```
