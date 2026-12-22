resource "google_compute_network" "vpc" {
  name                    = "${var.cluster_name}-vpc"
  auto_create_subnetworks = false
  routing_mode            = "REGIONAL"

  depends_on = [google_project_service.enabled]
}

resource "google_compute_subnetwork" "k8s" {
  name                     = "${var.cluster_name}-subnet"
  ip_cidr_range            = var.subnet_cidr
  region                   = var.region
  network                  = google_compute_network.vpc.id
  private_ip_google_access = true
}

# IP estática pública para el Ingress (ej. <ip>.sslip.io + cert-manager)
resource "google_compute_address" "ingress_ip" {
  name   = "${var.cluster_name}-ingress-ip"
  region = var.region

  depends_on = [google_project_service.enabled]
}
