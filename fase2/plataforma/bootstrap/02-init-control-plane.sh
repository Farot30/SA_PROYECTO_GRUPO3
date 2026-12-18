#!/usr/bin/env bash
# Inicializacion del nodo Control Plane con kubeadm y CNI Calico.
# Uso: sudo CONTROL_PLANE_ENDPOINT="<IP_PRIVADA_CONTROL_PLANE>" ./02-init-control-plane.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONTROL_PLANE_ENDPOINT="${CONTROL_PLANE_ENDPOINT:-$(hostname -I | awk '{print $1}')}"
POD_CIDR="${POD_CIDR:-192.168.0.0/16}"
CALICO_VERSION="${CALICO_VERSION:-v3.28.0}"

echo "===> Inicializando control-plane en ${CONTROL_PLANE_ENDPOINT}..."
sed "s|__CONTROL_PLANE_ENDPOINT__|${CONTROL_PLANE_ENDPOINT}|g; s|__POD_CIDR__|${POD_CIDR}|g" \
  "${SCRIPT_DIR}/kubeadm-config.yaml" > /tmp/kubeadm-config-resolved.yaml

kubeadm init --config /tmp/kubeadm-config-resolved.yaml --upload-certs

echo "===> Configurando kubeconfig para el usuario actual..."
TARGET_USER="${SUDO_USER:-root}"
TARGET_HOME="$(eval echo "~${TARGET_USER}")"
mkdir -p "${TARGET_HOME}/.kube"
cp -i /etc/kubernetes/admin.conf "${TARGET_HOME}/.kube/config"
chown -R "${TARGET_USER}:${TARGET_USER}" "${TARGET_HOME}/.kube"
export KUBECONFIG=/etc/kubernetes/admin.conf

echo "===> Instalando CNI Calico (${CALICO_VERSION})..."
kubectl apply -f "https://raw.githubusercontent.com/projectcalico/calico/${CALICO_VERSION}/manifests/calico.yaml"

echo "===> Instalando StorageClass local-path para PVCs..."
kubectl apply -f "${SCRIPT_DIR}/storage-local-path.yaml"

echo "===> Token de union para nodos worker:"
kubeadm token create --print-join-command
