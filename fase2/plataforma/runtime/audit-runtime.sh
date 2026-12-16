#!/usr/bin/env bash
# Auditoria de runtime: ejecucion sin root, estado de PVCs y red inter-namespace.
set -euo pipefail

echo "===> [1/3] Verificando securityContext no-root en pods de aplicacion, datos y plataforma..."
for ns in aplicacion datos plataforma; do
  echo "--- Namespace: ${ns} ---"
  kubectl get pods -n "${ns}" -o jsonpath='{range .items[*]}{.metadata.name}{"\trunAsNonRoot="}{.spec.securityContext.runAsNonRoot}{"\trunAsUser="}{.spec.securityContext.runAsUser}{"\n"}{end}'
done

echo "===> [2/3] Verificando almacenamiento persistente (PVCs en estado Bound)..."
kubectl get pvc -n datos
kubectl get pvc -n plataforma

echo "===> [3/3] Verificando resolucion DNS y conectividad interna desde namespace aplicacion..."
kubectl run runtime-net-check --rm -i --restart=Never --image=busybox:1.36 -n aplicacion \
  --overrides='{"spec":{"securityContext":{"runAsNonRoot":true,"runAsUser":1000,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"runtime-net-check","image":"busybox:1.36","command":["sh","-c","nc -zv postgres.datos.svc.cluster.local 5432 && nc -zv redis.datos.svc.cluster.local 6379 && nc -zv ticketera-kafka-kafka-bootstrap.plataforma.svc.cluster.local 9092 && nc -zv schema-registry.plataforma.svc.cluster.local 8081 && nc -zv keycloak.plataforma.svc.cluster.local 8080"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}'

echo "Auditoria de runtime completada."
