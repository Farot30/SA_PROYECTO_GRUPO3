#!/usr/bin/env bash
# Prerrequisitos comunes para todos los nodos del cluster kubeadm (Control Plane + Workers)
# Ejecutar como root o con sudo en Ubuntu 22.04/24.04 LTS.
set -euo pipefail

K8S_VERSION="${K8S_VERSION:-v1.30}"

echo "===> [1/5] Deshabilitando swap..."
swapoff -a
sed -i '/ swap / s/^\(.*\)$/#\1/g' /etc/fstab

echo "===> [2/5] Configurando modulos del kernel y sysctl para red Kubernetes..."
cat <<EOF | tee /etc/modules-load.d/k8s.conf
overlay
br_netfilter
EOF
modprobe overlay
modprobe br_netfilter

cat <<EOF | tee /etc/sysctl.d/k8s.conf
net.bridge.bridge-nf-call-iptables  = 1
net.bridge.bridge-nf-call-ip6tables = 1
net.ipv4.ip_forward                 = 1
EOF
sysctl --system

echo "===> [3/5] Instalando containerd..."
apt-get update -y
apt-get install -y ca-certificates curl gnupg apt-transport-https containerd
mkdir -p /etc/containerd
containerd config default | tee /etc/containerd/config.toml > /dev/null
sed -i 's/SystemdCgroup = false/SystemdCgroup = true/' /etc/containerd/config.toml
systemctl restart containerd
systemctl enable containerd

echo "===> [4/5] Agregando repositorio oficial de Kubernetes (${K8S_VERSION})..."
mkdir -p -m 755 /etc/apt/keyrings
curl -fsSL "https://pkgs.k8s.io/core:/stable:/${K8S_VERSION}/deb/Release.key" \
  | gpg --dearmor -o /etc/apt/keyrings/kubernetes-apt-keyring.gpg
echo "deb [signed-by=/etc/apt/keyrings/kubernetes-apt-keyring.gpg] https://pkgs.k8s.io/core:/stable:/${K8S_VERSION}/deb/ /" \
  | tee /etc/apt/sources.list.d/kubernetes.list

echo "===> [5/5] Instalando kubelet, kubeadm y kubectl..."
apt-get update -y
apt-get install -y kubelet kubeadm kubectl
apt-mark hold kubelet kubeadm kubectl
systemctl enable kubelet

echo "Prerrequisitos instalados correctamente."
