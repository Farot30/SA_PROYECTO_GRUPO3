# Ansible — Estado Actual del Clúster y Cómo Funciona (Fase 3)

Documentación del aprovisionamiento automatizado del clúster Kubernetes en Google Cloud Platform mediante **Ansible** (`fase3/plataforma/ansible/site.yml`), sin pasos manuales.

---

## 1. Estado Actual del Clúster (Verificado en Vivo)

Ejecución de `ansible-playbook site.yml` completada con **0 errores (`failed=0`, `unreachable=0`)**:

| Nodo | Rol | Estado | Versión K8s | IP Interna | Runtime | SO / Kernel |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`ticketera-f3-cp-0`** | `control-plane` | **`Ready`** | `v1.31.14` | `10.20.0.2` | `containerd://2.4.3` | Ubuntu 22.04.5 LTS (`6.8.0-1081-gcp`) |
| **`ticketera-f3-worker-0`** | `worker` | **`Ready`** | `v1.31.14` | `10.20.0.4` | `containerd://2.4.3` | Ubuntu 22.04.5 LTS (`6.8.0-1081-gcp`) |
| **`ticketera-f3-worker-1`** | `worker` | **`Ready`** | `v1.31.14` | `10.20.0.3` | `containerd://2.4.3` | Ubuntu 22.04.5 LTS (`6.8.0-1081-gcp`) |

### Componentes verificados en `kube-system`
- **Plano de control:** `kube-apiserver`, `etcd`, `kube-controller-manager`, `kube-scheduler` (`1/1 Running`).
- **Red CNI:** **Calico `v3.28.2`** (`calico-kube-controllers` + `calico-node` en los 3 nodos, soporta `NetworkPolicies`).
- **DNS y Proxy:** `coredns` (2 réplicas `1/1 Running`) y `kube-proxy` (DaemonSet en los 3 nodos).
- **Herramientas post-instalación:** **Helm 3** instalado en `cp-0`, etiqueta `ticketera.io/ingress=true` aplicada en `ticketera-f3-cp-0` y `kubeconfig.yaml` descargado apuntando a `https://34.173.247.9:6443` (ignorado por Git).

### Resumen del `PLAY RECAP`
```text
ticketera-f3-cp-0     : ok=45  changed=11  unreachable=0  failed=0
ticketera-f3-worker-0 : ok=31  changed=4   unreachable=0  failed=0
ticketera-f3-worker-1 : ok=31  changed=4   unreachable=0  failed=0
```

---

## 2. Cómo Funciona el Aprovisionamiento (`site.yml`)

Terraform genera automáticamente el inventario (`fase3/plataforma/ansible/inventory.ini`) con las IPs internas/externas de cada VM y la IP estática del Ingress. Luego `site.yml` orquesta **6 playbooks secuenciales e idempotentes**:

| Orden | Playbook | Destino | Qué hace exactamente |
| :---: | :--- | :--- | :--- |
| **1** | `01-prereqs.yml` | `k8s_cluster` | Instala utilidades base (`apt-transport-https`, `ca-certificates`, `curl`, `gpg`, `jq`), desactiva `swap` (en caliente y en `/etc/fstab`), carga módulos de kernel (`overlay`, `br_netfilter`) y configura `sysctl` (`ip_forward = 1`, `bridge-nf-call-iptables = 1`). |
| **2** | `02-containerd.yml` | `k8s_cluster` | Agrega el repositorio oficial de Docker, instala `containerd.io`, regenera `/etc/containerd/config.toml` habilitando el plugin **CRI** y **`SystemdCgroup = true`**, y reinicia `containerd` de inmediato (`flush_handlers`). |
| **3** | `03-kubernetes.yml` | `k8s_cluster` | Agrega el repositorio oficial `pkgs.k8s.io` (`v1.31`), instala `kubelet`, `kubeadm` y `kubectl`, fija sus versiones con `apt-mark hold` para evitar upgrades accidentales y habilita el servicio `kubelet`. |
| **4** | `04-control-plane.yml` | `control_plane` | Ejecuta `kubeadm init` en `cp-0` con `--apiserver-advertise-address`, `--apiserver-cert-extra-sans` (IP privada, IP pública `34.173.247.9` y `34.173.247.9.sslip.io`), Pod CIDR `192.168.0.0/16` y Service CIDR `10.96.0.0/12`. Instala **Calico `v3.28.2`**, genera el comando `kubeadm join` y, si `control_plane_count > 1` (HA), sube certificados y une `cp-1`/`cp-2` de uno en uno (`serial: 1`). |
| **5** | `05-workers.yml` | `workers` | Verifica si existe `/etc/kubernetes/kubelet.conf`; si el nodo aún no forma parte del clúster, ejecuta el `kubeadm join` almacenado en memoria (`K8S_TOKEN_HOLDER`). |
| **6** | `06-post-install.yml` | `control_plane[0]` | Instala **Helm 3**, etiqueta `cp-0` con `ticketera.io/ingress=true`, descarga `/etc/kubernetes/admin.conf` a `kubeconfig.yaml` y sustituye la IP privada (`10.20.0.2:6443`) por la IP pública (`34.173.247.9:6443`) para operar con `kubectl` remoto. |

---

## 3. Idempotencia y Soporte de Alta Disponibilidad (HA)

- **Idempotente:** puedes re-ejecutar `ansible-playbook site.yml` en cualquier momento (por ejemplo, tras agregar un worker nuevo con Terraform):
  - `02-containerd.yml` solo regenera `config.toml` si falta `SystemdCgroup = true` o si el plugin `cri` está deshabilitado.
  - `04-control-plane.yml` omite `kubeadm init` si ya existe `/etc/kubernetes/admin.conf`.
  - `05-workers.yml` omite `kubeadm join` si ya existe `/etc/kubernetes/kubelet.conf`.
- **Soporte HA (punto extra):** con `control_plane_count = 1` (configuración actual) el play de control-planes secundarios se omite automáticamente; si se cambia a `control_plane_count = 3`, `04-control-plane.yml` habilita `--control-plane-endpoint` + `--upload-certs` y une `cp-1` y `cp-2` en serie.

---

## 4. Ajustes Detectados y Corregidos en la Ejecución Real

Durante el primer despliegue sobre Ubuntu 22.04 LTS en GCP se detectaron y corrigieron dos problemas en el código de Ansible:
1. **Flag de SANs en `kubeadm init` (`04-control-plane.yml`):** `kubeadm` v1.31 requiere `--apiserver-cert-extra-sans` (no `--apiserver-cert-sans`).
2. **Plugin CRI en `containerd.io` (`02-containerd.yml`):** el paquete de Docker crea un `/etc/containerd/config.toml` inicial con `disabled_plugins = ["cri"]`. Se reemplazó `creates:` por una verificación explícita de `SystemdCgroup = true` y `!disabled_plugins = ["cri"]` + `flush_handlers`.

---

## 5. Cómo Conectarse al Clúster con `kubectl`

El archivo `fase3/plataforma/ansible/kubeconfig.yaml` está en tu máquina local (ignorado por Git). Para usarlo:

### Windows (PowerShell)
```powershell
$env:KUBECONFIG = "$(Get-Location)\fase3\plataforma\ansible\kubeconfig.yaml"
kubectl get nodes -o wide
kubectl get pods -A
```

### Linux / macOS / WSL2
```bash
export KUBECONFIG="$(pwd)/fase3/plataforma/ansible/kubeconfig.yaml"
kubectl get nodes -o wide
kubectl get pods -A
```

> **Requisito de red:** el puerto `6443` del API Server solo acepta conexiones desde las IPs `/32` registradas en `allowed_k8s_api_cidrs` (regla de firewall `ticketera-f3-allow-k8s-api`). Si otro integrante necesita usar `kubectl`, debe agregar su IP pública `/32` en `terraform.tfvars` y aplicar con `terraform apply`.
