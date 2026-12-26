# Service Account dedicada para los nodos de Kubernetes (principio de mínimo privilegio)
resource "google_service_account" "k8s_nodes" {
  account_id   = "${var.cluster_name}-nodes-sa"
  display_name = "Ticketera Fase 3 - Nodos Kubernetes"

  depends_on = [google_project_service.enabled]
}

# Permite a los nodos hacer pull y a los agentes Kaniko publicar imágenes en Artifact Registry sin llaves JSON
# (cumple con constraints/iam.disableServiceAccountKeyCreation)
resource "google_project_iam_member" "nodes_ar_reader" {
  project = var.project_id
  role    = "roles/artifactregistry.writer"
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

# Rol personalizado mínimo: encender, apagar y consultar VMs (CLI y consola web de Compute Engine; sin borrar ni tocar billing/IAM)
resource "google_project_iam_custom_role" "vm_operator" {
  project     = var.project_id
  role_id     = "ticketeraVmOperator"
  title       = "Ticketera VM Start/Stop Operator"
  description = "Permite únicamente encender, apagar y consultar el estado de las VMs del clúster (CLI y consola de GCP)."
  permissions = [
    "resourcemanager.projects.get",
    "serviceusage.services.get",
    "serviceusage.services.list",
    "compute.projects.get",
    "compute.regions.get",
    "compute.regions.list",
    "compute.zones.get",
    "compute.zones.list",
    "compute.instances.get",
    "compute.instances.list",
    "compute.instances.start",
    "compute.instances.stop",
    "compute.zoneOperations.get",
    "compute.zoneOperations.list",
    "compute.globalOperations.get",
    "compute.globalOperations.list",
    "compute.machineTypes.get",
    "compute.machineTypes.list",
    "compute.disks.get",
    "compute.disks.list",
  ]

  depends_on = [google_project_service.enabled]
}

# Service Account compartida con Integrante 2 y 3 para encender/apagar VMs de prueba
resource "google_service_account" "vm_ops" {
  account_id   = "${var.cluster_name}-vm-ops-sa"
  display_name = "Ticketera Fase 3 - Encendido/Apagado VMs"

  depends_on = [google_project_service.enabled]
}

resource "google_project_iam_member" "vm_ops_role" {
  project = var.project_id
  role    = google_project_iam_custom_role.vm_operator.id
  member  = "serviceAccount:${google_service_account.vm_ops.email}"
}

# Autoriza a los demás integrantes por correo de Google (sin crear llaves JSON)
resource "google_project_iam_member" "vm_ops_teammates" {
  for_each = toset(var.vm_operator_emails)

  project = var.project_id
  role    = google_project_iam_custom_role.vm_operator.id
  member  = "user:${each.value}"
}

# Permite a los integrantes ver repositorios, imágenes y tags en Artifact Registry (solo lectura)
resource "google_project_iam_member" "teammates_ar_reader" {
  for_each = toset(var.vm_operator_emails)

  project = var.project_id
  role    = "roles/artifactregistry.reader"
  member  = "user:${each.value}"
}
