locals {
  common_labels = {
    project     = var.cluster_name
    environment = var.environment
    managed_by  = "terraform"
  }

  ssh_keys_metadata = join("\n", [
    for k in concat([var.ssh_public_key], var.additional_ssh_public_keys) :
    "${var.ssh_user}:${trimspace(k)}"
  ])
}

# Nodos Control Plane (1 estándar o 3 para HA de etcd)
# El índice 0 recibe la IP estática pública y la etiqueta k8s-ingress
# para evitar el costo de un Cloud Load Balancer en la prueba gratuita.
resource "google_compute_instance" "control_plane" {
  count = var.control_plane_count

  name         = "${var.cluster_name}-cp-${count.index}"
  machine_type = var.control_plane_machine_type
  zone         = var.zone

  allow_stopping_for_update = true

  tags = count.index == 0 ? ["k8s-node", "k8s-control-plane", "k8s-ingress"] : ["k8s-node", "k8s-control-plane"]

  labels = merge(local.common_labels, {
    role = "control-plane"
  })

  boot_disk {
    initialize_params {
      image = var.vm_image
      size  = var.boot_disk_size_gb
      type  = "pd-standard"
    }
  }

  network_interface {
    subnetwork = google_compute_subnetwork.k8s.id

    access_config {
      nat_ip = count.index == 0 ? google_compute_address.ingress_ip.address : null
    }
  }

  metadata = {
    ssh-keys = local.ssh_keys_metadata
  }

  service_account {
    email  = google_service_account.k8s_nodes.email
    scopes = ["cloud-platform"]
  }
}

# Nodos Worker para microservicios, Kafka (Strimzi), observabilidad y MLflow/RCF
resource "google_compute_instance" "workers" {
  count = var.worker_count

  name         = "${var.cluster_name}-worker-${count.index}"
  machine_type = var.worker_machine_type
  zone         = var.zone

  allow_stopping_for_update = true

  tags = ["k8s-node", "k8s-worker"]

  labels = merge(local.common_labels, {
    role = "worker"
  })

  boot_disk {
    initialize_params {
      image = var.vm_image
      size  = var.boot_disk_size_gb
      type  = "pd-standard"
    }
  }

  network_interface {
    subnetwork = google_compute_subnetwork.k8s.id

    access_config {}
  }

  metadata = {
    ssh-keys = local.ssh_keys_metadata
  }

  service_account {
    email  = google_service_account.k8s_nodes.email
    scopes = ["cloud-platform"]
  }
}

# Genera automáticamente el inventario para Ansible sin pasos manuales
resource "local_file" "ansible_inventory" {
  count = var.generate_ansible_inventory ? 1 : 0

  filename        = "${path.module}/../ansible/inventory.ini"
  file_permission = "0644"

  content = templatefile("${path.module}/templates/inventory.ini.tftpl", {
    ssh_user            = var.ssh_user
    control_plane_nodes = google_compute_instance.control_plane
    worker_nodes        = google_compute_instance.workers
    ingress_ip          = google_compute_address.ingress_ip.address
  })
}
