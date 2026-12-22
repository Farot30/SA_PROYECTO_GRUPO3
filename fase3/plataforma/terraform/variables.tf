variable "project_id" {
  description = "ID del proyecto de Google Cloud (prueba gratuita)."
  type        = string
}

variable "region" {
  description = "Región de Google Cloud para red, IP estática y Artifact Registry."
  type        = string
  default     = "us-central1"
}

variable "zone" {
  description = "Zona de Compute Engine para las VMs del clúster."
  type        = string
  default     = "us-central1-a"
}

variable "cluster_name" {
  description = "Prefijo usado para nombrar recursos del clúster."
  type        = string
  default     = "ticketera-f3"
}

variable "environment" {
  description = "Etiqueta de ambiente para recursos y control de costos."
  type        = string
  default     = "prod"
}

# --- Red y Firewall ---

variable "subnet_cidr" {
  description = "Rango CIDR privado de la subred del clúster."
  type        = string
  default     = "10.20.0.0/24"
}

variable "allowed_ssh_cidrs" {
  description = "CIDRs autorizados para conectarse por SSH (puerto 22). Usar /32 de sus IPs públicas."
  type        = list(string)
}

variable "allowed_k8s_api_cidrs" {
  description = "CIDRs autorizados para acceder al API de Kubernetes (puerto 6443)."
  type        = list(string)
}

# --- Compute Engine (Dimensionamiento Free Trial) ---

variable "control_plane_count" {
  description = "Cantidad de nodos control-plane (1 por defecto; 3 si se habilita HA del control plane)."
  type        = number
  default     = 1

  validation {
    condition     = var.control_plane_count == 1 || var.control_plane_count == 3
    error_message = "control_plane_count debe ser 1 (estándar) o 3 (alta disponibilidad etcd)."
  }
}

variable "worker_count" {
  description = "Cantidad de nodos worker para las cargas de trabajo (mínimo 2 recomendado)."
  type        = number
  default     = 2

  validation {
    condition     = var.worker_count >= 1
    error_message = "worker_count debe ser al menos 1."
  }
}

variable "control_plane_machine_type" {
  description = "Tipo de máquina para control-plane (e2-standard-2 = 2 vCPU, 8 GB RAM)."
  type        = string
  default     = "e2-standard-2"
}

variable "worker_machine_type" {
  description = "Tipo de máquina para workers (e2-standard-2 = 2 vCPU, 8 GB RAM; subir a e2-standard-4 si falta RAM para Kafka/Observabilidad)."
  type        = string
  default     = "e2-standard-2"
}

variable "boot_disk_size_gb" {
  description = "Tamaño del disco raíz de cada VM en GB (pd-standard)."
  type        = number
  default     = 40
}

variable "vm_image" {
  description = "Imagen base de sistema operativo para los nodos del clúster."
  type        = string
  default     = "ubuntu-os-cloud/ubuntu-2204-lts"
}

variable "ssh_user" {
  description = "Usuario SSH para aprovisionamiento con Ansible."
  type        = string
  default     = "ubuntu"
}

variable "ssh_public_key" {
  description = "Llave pública SSH (contenido en texto) para acceder a las VMs. NO colocar llaves privadas."
  type        = string
}

# --- Artifact Registry ---

variable "artifact_registry_repo_id" {
  description = "Nombre del repositorio Docker en Artifact Registry."
  type        = string
  default     = "ticketera"
}

# --- Inventario Ansible ---

variable "generate_ansible_inventory" {
  description = "Si es true, genera ../ansible/inventory.ini con las IPs creadas por Terraform."
  type        = bool
  default     = true
}

# --- Presupuesto y Alertas de Facturación (Opcional) ---

variable "enable_budget_alert" {
  description = "Habilita la creación del presupuesto en Cloud Billing (requiere billing_account_id y API habilitada)."
  type        = bool
  default     = false
}

variable "billing_account_id" {
  description = "ID de la cuenta de facturación de GCP (formato XXXXXX-XXXXXX-XXXXXX)."
  type        = string
  default     = ""
}

variable "budget_amount_usd" {
  description = "Límite mensual de presupuesto en USD para las alertas."
  type        = number
  default     = 100
}
