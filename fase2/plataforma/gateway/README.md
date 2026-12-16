# Fachada Strangler Fig — Envoy gRPC Gateway

Punto único de entrada para clientes gRPC (`ticketera.v1.TicketeraService`) que enruta **método por método** hacia el monolito vivo o los microservicios extraídos sin romper los contratos de Fase 1.

## Tabla de enrutamiento

| Ruta gRPC (`path` / `prefix`) | Servicio destino | Puerto |
| :--- | :--- | :---: |
| `/ticketera.v1.TicketeraService/ObtenerDisponibilidad` | `inventario-svc.aplicacion.svc.cluster.local` | `50052` |
| `/ticketera.v1.TicketeraService/ReservarAsiento` | `inventario-svc.aplicacion.svc.cluster.local` | `50052` |
| `/ticketera.v1.TicketeraService/ListarEventos` | `monolito.aplicacion.svc.cluster.local` | `50051` |
| `/ticketera.v1.TicketeraService/CrearOrden` | `monolito.aplicacion.svc.cluster.local` | `50051` |
| `/ticketera.v1.TicketeraService/ConsultarOrden` | `monolito.aplicacion.svc.cluster.local` | `50051` |
| `/ticketera.v1.PagosService/` | `pagos-svc.aplicacion.svc.cluster.local` | `50053` |
| `/` (fallback) | `monolito.aplicacion.svc.cluster.local` | `50051` |

## Despliegue

```bash
kubectl apply -f envoy-configmap.yaml
kubectl apply -f envoy-deployment.yaml
kubectl apply -f ingress-grpc.yaml
kubectl rollout status deployment/envoy-gateway -n plataforma --timeout=120s
```

## Verificación con `grpcurl`

```bash
# Mediante NodePort del Service ticketera-gateway (30051)
grpcurl -plaintext -proto ../../fase1/monolito/proto/ticketera/v1/ticketera.proto \
  <IP_NODO>:30051 ticketera.v1.TicketeraService/ListarEventos

# Verificar disponibilidad enrutada al microservicio de Inventario
grpcurl -plaintext -proto ../../fase1/monolito/proto/ticketera/v1/ticketera.proto \
  -d '{"evento_id":"evt-1"}' \
  <IP_NODO>:30051 ticketera.v1.TicketeraService/ObtenerDisponibilidad
```
