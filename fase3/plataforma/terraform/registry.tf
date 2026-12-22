resource "google_artifact_registry_repository" "docker" {
  location      = var.region
  repository_id = var.artifact_registry_repo_id
  description   = "Imágenes Docker de la Ticketera Fase 3 (microservicios, cliente web y detector RCF)."
  format        = "DOCKER"

  labels = {
    project     = var.cluster_name
    environment = var.environment
    managed_by  = "terraform"
  }

  depends_on = [google_project_service.enabled]
}
