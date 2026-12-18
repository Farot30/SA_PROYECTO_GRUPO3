# Alta Disponibilidad (HA) — PDB, Antiafinidad y Drenado de Nodos

Políticas para mantener la continuidad del sistema de ventas ante la salida o mantenimiento de un nodo de trabajo.

## 1. Aplicar PodDisruptionBudgets y Antiafinidad

```bash
kubectl apply -f pdb.yaml
kubectl patch deployment schema-registry -n plataforma --patch-file antiaffinity-patch.yaml
kubectl get pdb -A
```

## 2. Validar drenado de nodo (`kubectl drain`) sin interrumpir ventas

En paralelo a una prueba de carga o llamadas gRPC continuas contra `ticketera-gateway`, ejecutar:

```bash
chmod +x test-drain.sh
./test-drain.sh <NOMBRE_NODO_WORKER>
```

Criterios de éxito:
* Los PDBs mantienen `ALLOWED DISRUPTIONS` respetando `minAvailable` (`>= 1` en `envoy-gateway`, `schema-registry` y microservicios; `>= 2` en brokers de Kafka).
* El enrutamiento gRPC por `ticketera-gateway` continúa respondiendo sin errores de disponibilidad durante el drenado.
