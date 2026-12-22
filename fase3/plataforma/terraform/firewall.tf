# Tráfico interno entre todos los nodos del clúster (CNI, kubelet, etcd, NodePort, DNS)
resource "google_compute_firewall" "allow_internal" {
  name    = "${var.cluster_name}-allow-internal"
  network = google_compute_network.vpc.name

  direction = "INGRESS"
  priority  = 1000

  source_ranges = [var.subnet_cidr]
  target_tags   = ["k8s-node"]

  allow {
    protocol = "tcp"
    ports    = ["0-65535"]
  }
  allow {
    protocol = "udp"
    ports    = ["0-65535"]
  }
  allow {
    protocol = "icmp"
  }
  # Calico CNI usa encapsulación IPIP (protocolo IP 4) entre nodos en GCP
  allow {
    protocol = "ipip"
  }
}

# SSH restringido exclusivamente a los CIDRs autorizados
resource "google_compute_firewall" "allow_ssh" {
  name    = "${var.cluster_name}-allow-ssh"
  network = google_compute_network.vpc.name

  direction = "INGRESS"
  priority  = 1000

  source_ranges = var.allowed_ssh_cidrs
  target_tags   = ["k8s-node"]

  allow {
    protocol = "tcp"
    ports    = ["22"]
  }
}

# API de Kubernetes restringida a CIDRs autorizados (nunca 0.0.0.0/0)
resource "google_compute_firewall" "allow_k8s_api" {
  name    = "${var.cluster_name}-allow-k8s-api"
  network = google_compute_network.vpc.name

  direction = "INGRESS"
  priority  = 1000

  source_ranges = var.allowed_k8s_api_cidrs
  target_tags   = ["k8s-control-plane"]

  allow {
    protocol = "tcp"
    ports    = ["6443"]
  }
}

# Tráfico público HTTP/HTTPS hacia el borde/Ingress (acceso móvil + Let's Encrypt HTTP-01)
resource "google_compute_firewall" "allow_ingress_http_https" {
  name    = "${var.cluster_name}-allow-ingress-http-https"
  network = google_compute_network.vpc.name

  direction = "INGRESS"
  priority  = 1000

  source_ranges = ["0.0.0.0/0"]
  target_tags   = ["k8s-ingress"]

  allow {
    protocol = "tcp"
    ports    = ["80", "443"]
  }
}
