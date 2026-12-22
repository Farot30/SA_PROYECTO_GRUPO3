output "vpc_name" {
  description = "Nombre de la VPC creada."
  value       = google_compute_network.vpc.name
}

output "subnet_name" {
  description = "Nombre de la subred del clúster."
  value       = google_compute_subnetwork.k8s.name
}

output "public_ingress_ip" {
  description = "IP pública estática para el Ingress y DNS gratuito."
  value       = google_compute_address.ingress_ip.address
}

output "sslip_domain_hint" {
  description = "Subdominio gratuito sugerido sobre la IP pública estática."
  value       = "${google_compute_address.ingress_ip.address}.sslip.io"
}

output "control_plane_nodes" {
  description = "Mapa de nodos control-plane con IP interna y externa."
  value = {
    for vm in google_compute_instance.control_plane : vm.name => {
      internal_ip = vm.network_interface[0].network_ip
      external_ip = vm.network_interface[0].access_config[0].nat_ip
    }
  }
}

output "worker_nodes" {
  description = "Mapa de nodos worker con IP interna y externa."
  value = {
    for vm in google_compute_instance.workers : vm.name => {
      internal_ip = vm.network_interface[0].network_ip
      external_ip = vm.network_interface[0].access_config[0].nat_ip
    }
  }
}

output "artifact_registry_url" {
  description = "URL base del repositorio Docker en Artifact Registry."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.docker.repository_id}"
}

output "nodes_service_account_email" {
  description = "Correo de la Service Account asignada a las VMs del clúster."
  value       = google_service_account.k8s_nodes.email
}

output "jenkins_service_account_email" {
  description = "Correo de la Service Account para CI/CD (Jenkins -> Artifact Registry)."
  value       = google_service_account.jenkins_ci.email
}
