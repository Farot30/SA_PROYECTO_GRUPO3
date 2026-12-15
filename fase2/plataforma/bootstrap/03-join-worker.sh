#!/usr/bin/env bash
# Union de un nodo worker al cluster kubeadm.
# Uso: sudo JOIN_CMD="kubeadm join <IP>:6443 --token <TOKEN> --discovery-token-ca-cert-hash sha256:<HASH>" ./03-join-worker.sh
set -euo pipefail

if [[ -z "${JOIN_CMD:-}" ]]; then
  echo "Error: debes exportar JOIN_CMD con la salida de 'kubeadm token create --print-join-command'."
  exit 1
fi

echo "===> Uniendo nodo worker al cluster..."
eval "${JOIN_CMD}"

echo "Nodo unido. Verifica desde el control-plane con: kubectl get nodes -o wide"
