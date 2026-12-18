# Kafka con Strimzi en modo KRaft

Instalación del operador **Strimzi** y despliegue del clúster `ticketera-kafka` en el namespace `plataforma` sin ZooKeeper.

## 1. Instalar el operador Strimzi

```bash
kubectl create -f "https://strimzi.io/install/latest?namespace=plataforma" -n plataforma
kubectl wait --for=condition=Available deployment/strimzi-cluster-operator -n plataforma --timeout=300s
```

## 2. Desplegar KafkaNodePools y Kafka (KRaft)

```bash
kubectl apply -f kafka-nodepools.yaml
kubectl apply -f kafka-cluster.yaml
kubectl wait kafka/ticketera-kafka --for=condition=Ready -n plataforma --timeout=300s
```

## 3. Verificación del clúster

```bash
kubectl get kafka,kafkanodepool,pods -n plataforma
```

Bootstrap interno para los microservicios:
`ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092`

## 4. Declarar los KafkaTopic

```bash
kubectl apply -f kafka-topics.yaml
kubectl get kafkatopic -n plataforma
```

## 5. Desplegar Schema Registry y registrar esquemas Avro (Fase 1)

```bash
kubectl apply -f schema-registry.yaml
kubectl rollout status deployment/schema-registry -n plataforma --timeout=180s

kubectl create configmap ticketera-avro-schemas \
  --from-file=../../fase1/contratos/avro \
  -n plataforma --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -f avro-init-job.yaml
kubectl wait --for=condition=complete job/avro-schema-init -n plataforma --timeout=120s
```

Verificar sujetos registrados en Schema Registry:

```bash
kubectl run curl-sr --rm -it --restart=Never --image=curlimages/curl:8.10.1 -n plataforma -- \
  curl -sf http://schema-registry.plataforma.svc.cluster.local:8081/subjects
```
