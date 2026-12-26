# Ansible — Aprovisionamiento del Clúster Kubernetes (Fase 3)

Prepara las VMs creadas por Terraform e instala el clúster de Kubernetes (`containerd`, `kubeadm`, `kubelet`, `kubectl`, CNI **Calico** y **Helm**) **sin pasos manuales**.

## Estructura

| Archivo | Función |
| :--- | :--- |
| `ansible.cfg` | Configuración base (inventario `inventory.ini`, usuario `ubuntu`, pipelining SSH). |
| `group_vars/all.yml` | Versiones fijadas (`k8s v1.31`, `Calico v3.28.2`), CIDRs y ruta de `kubeconfig.yaml`. |
| `site.yml` | Playbook maestro que ejecuta los 6 playbooks en orden. |
| `01-prereqs.yml` | Instala utilidades base, desactiva swap y configura módulos de kernel (`overlay`, `br_netfilter`) y `sysctl`. |
| `02-containerd.yml` | Instala `containerd.io`, genera `/etc/containerd/config.toml` y activa `SystemdCgroup = true`. |
| `03-kubernetes.yml` | Agrega el repo oficial `pkgs.k8s.io`, instala `kubeadm`, `kubelet` y `kubectl` y fija sus versiones (`hold`). |
| `04-control-plane.yml` | Ejecuta `kubeadm init` (idempotente) en `cp-0`, instala **Calico** y genera el token/comando `join`. |
| `05-workers.yml` | Une todos los nodos `workers` al clúster con `kubeadm join` (idempotente). |
| `06-post-install.yml` | Instala **Helm 3**, etiqueta `cp-0` para Ingress (`ticketera.io/ingress=true`) y descarga `kubeconfig.yaml` apuntando a la IP pública. |

## Flujo de uso (después de `terraform apply`)

Terraform genera automáticamente `fase3/plataforma/ansible/inventory.ini`.

```bash
cd fase3/plataforma/ansible

# 1. Probar conectividad SSH a todos los nodos
ansible all -m ping

# 2. (Opcional) Validar sintaxis sin tocar las VMs
ansible-playbook --syntax-check site.yml

# 3. Levantar el clúster completo
ansible-playbook site.yml

# 4. Usar kubectl desde tu máquina local
export KUBECONFIG="$(pwd)/kubeconfig.yaml"
kubectl get nodes -o wide
```

> **Seguridad:** `inventory.ini` y `kubeconfig.yaml` están ignorados por Git en `fase3/.gitignore`.

## Alta Disponibilidad (HA) en el Plano de Control (opcional)
Los playbooks soportan tanto **1 control-plane** como **3 control-planes (etcd apilado)** sin cambios manuales:
- Si `control_plane_count = 1` en Terraform, `04-control-plane.yml` inicializa únicamente `cp-0`.
- Si `control_plane_count = 3`, `04-control-plane.yml` inicializa `cp-0` con `--control-plane-endpoint` y `--upload-certs`, sube certificados de forma idempotente y une `cp-1` y `cp-2` de uno en uno (`serial: 1`). Luego `05-workers.yml` une los nodos `workers`.
- Si usas un Load Balancer interno TCP:6443, define `control_plane_endpoint` en `group_vars/all.yml`.

## Por qué son idempotentes
- `04-control-plane.yml` comprueba si existe `/etc/kubernetes/admin.conf` antes de correr `kubeadm init`.
- `05-workers.yml` comprueba si existe `/etc/kubernetes/kubelet.conf` antes de correr `kubeadm join`.
- `02-containerd.yml` y `03-kubernetes.yml` solo reinician o modifican si hay cambios reales.
- Puedes re-ejecutar `ansible-playbook site.yml` en cualquier momento (por ejemplo, tras agregar un worker nuevo).
