#!/usr/bin/env bash
# Prueba controlada de drenado de un nodo de trabajo durante operaciones de venta.
# Uso: ./test-drain.sh <NOMBRE_NODO_WORKER>
set -euo pipefail

NODE_NAME="${1:-}"
if [[ -z "${NODE_NAME}" ]]; then
  echo "Uso: $0 <NOMBRE_NODO_WORKER>"
  kubectl get nodes -o wide
  exit 1
fi

echo "===> [1/4] Estado inicial de PDBs y pods..."
kubectl get pdb -A
kubectl get pods -n plataforma -o wide
kubectl get pods -n aplicacion -o wide

echo "===> [2/4] Drenando nodo ${NODE_NAME} (respetando PodDisruptionBudgets)..."
kubectl drain "${NODE_NAME}" --ignore-daemonsets --delete-emptydir-data --timeout=120s

echo "===> [3/4] Verificando disponibilidad tras drenar ${NODE_NAME}..."
kubectl get nodes -o wide
kubectl get pdb -A
kubectl get pods -n plataforma -o wide
kubectl get pods -n aplicacion -o wide

echo "===> [4/4] Restaurando nodo ${NODE_NAME} (uncordon)..."
kubectl uncordon "${NODE_NAME}"
kubectl get nodes -o wide
echo "Prueba de drenado completada."
