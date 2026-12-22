# Service Account dedicada para los nodos de Kubernetes (principio de mínimo privilegio)
resource "google_service_account" "k8s_nodes" {
  account_id   = "${var.cluster_name}-nodes-sa"
  display_name = "Ticketera Fase 3 - Nodos Kubernetes"

  depends_on = [google_project_service.enabled]
}

# Permite a los nodos hacer pull de imágenes desde Artifact Registry
resource "google_project_iam_member" "nodes_ar_reader" {
  project = var.project_id
  role    = "roles/artifactregistry.reader"
  member  = "serviceAccount:${google_service_account.k8s_nodes.email}"
}

# Service Account dedicada para el pipeline de Jenkins (sin crear llaves JSON en Terraform state)
resource "google_service_account" "jenkins_ci" {
  account_id   = "${var.cluster_name}-jenkins-sa"
  display_name = "Ticketera Fase 3 - Jenkins CI/CD"

  depends_on = [google_project_service.enabled]
}

# Permite a Jenkins publicar imágenes en Artifact Registry
resource "google_project_iam_member" "jenkins_ar_writer" {
  project = var.project_id
  role    = "roles/artifactregistry.writer"
  member  = "serviceAccount:${google_service_account.jenkins_ci.email}"
}
