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

## 3. Verificación

```bash
kubectl get kafka,kafkanodepool,pods -n plataforma
```

Bootstrap interno para los microservicios:
`ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local:9092`
