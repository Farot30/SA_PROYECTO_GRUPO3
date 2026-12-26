locals {
  net_cost_budget_display_name = "${var.cluster_name}-net-cost-2usd-${var.environment}"
  credits_budget_display_name  = "${var.cluster_name}-credits-${var.credits_budget_usd}usd-${var.environment}"
  auto_shutdown_enabled        = var.enable_budget_alert && var.enable_auto_shutdown
}

# --- Notificaciones por correo (opcional) ---

resource "google_monitoring_notification_channel" "budget_email" {
  count = var.enable_budget_alert && var.budget_notification_email != "" ? 1 : 0

  project      = var.project_id
  display_name = "${var.cluster_name}-budget-email"
  type         = "email"

  labels = {
    email_address = var.budget_notification_email
  }

  depends_on = [google_project_service.budget]
}

# --- Pub/Sub + Cloud Function (apagado automático al agotar créditos) ---

resource "google_pubsub_topic" "budget_alerts" {
  count = local.auto_shutdown_enabled ? 1 : 0

  project = var.project_id
  name    = "${var.cluster_name}-budget-alerts"

  depends_on = [google_project_service.budget]
}

resource "google_service_account" "kill_switch" {
  count = local.auto_shutdown_enabled ? 1 : 0

  account_id   = "${var.cluster_name}-killswitch-sa"
  display_name = "Ticketera Fase 3 - Apagado automático por presupuesto"

  depends_on = [google_project_service.budget]
}

data "google_project" "current" {
  project_id = var.project_id
}

# En proyectos nuevos de GCP, Cloud Functions Gen2 construye con la SA por defecto de Compute Engine
resource "google_project_iam_member" "compute_sa_cloudbuild_builder" {
  count = local.auto_shutdown_enabled ? 1 : 0

  project = var.project_id
  role    = "roles/cloudbuild.builds.builder"
  member  = "serviceAccount:${data.google_project.current.number}-compute@developer.gserviceaccount.com"

  depends_on = [google_project_service.enabled, google_project_service.budget]
}

# Permiso para detener VMs de Compute Engine
resource "google_project_iam_member" "kill_switch_compute_admin" {
  count = local.auto_shutdown_enabled ? 1 : 0

  project = var.project_id
  role    = "roles/compute.instanceAdmin.v1"
  member  = "serviceAccount:${google_service_account.kill_switch[0].email}"
}

# Permiso opcional para desvincular facturación si auto_disable_billing = true
resource "google_project_iam_member" "kill_switch_billing_manager" {
  count = local.auto_shutdown_enabled && var.auto_disable_billing ? 1 : 0

  project = var.project_id
  role    = "roles/billing.projectManager"
  member  = "serviceAccount:${google_service_account.kill_switch[0].email}"
}

data "archive_file" "kill_switch_zip" {
  count = local.auto_shutdown_enabled ? 1 : 0

  type        = "zip"
  source_dir  = "${path.module}/functions/kill_switch"
  output_path = "${path.module}/.build/kill_switch.zip"
}

resource "google_storage_bucket" "kill_switch_source" {
  count = local.auto_shutdown_enabled ? 1 : 0

  name                        = "${var.project_id}-${var.cluster_name}-fn-src"
  location                    = var.region
  uniform_bucket_level_access = true
  force_destroy               = true

  depends_on = [google_project_service.enabled]
}

resource "google_storage_bucket_object" "kill_switch_object" {
  count = local.auto_shutdown_enabled ? 1 : 0

  name   = "kill_switch-${data.archive_file.kill_switch_zip[0].output_md5}.zip"
  bucket = google_storage_bucket.kill_switch_source[0].name
  source = data.archive_file.kill_switch_zip[0].output_path
}

resource "google_cloudfunctions2_function" "kill_switch" {
  count = local.auto_shutdown_enabled ? 1 : 0

  name        = "${var.cluster_name}-budget-kill-switch"
  location    = var.region
  description = "Detiene todas las VMs (y opcionalmente desvincula facturación) al agotarse los créditos."

  build_config {
    runtime     = "python312"
    entry_point = "stop_on_budget_exceeded"
    source {
      storage_source {
        bucket = google_storage_bucket.kill_switch_source[0].name
        object = google_storage_bucket_object.kill_switch_object[0].name
      }
    }
  }

  service_config {
    max_instance_count    = 1
    available_memory      = "256M"
    timeout_seconds       = 120
    service_account_email = google_service_account.kill_switch[0].email

    environment_variables = {
      PROJECT_ID                = var.project_id
      NET_COST_BUDGET_NAME      = local.net_cost_budget_display_name
      CREDITS_BUDGET_NAME       = local.credits_budget_display_name
      DISABLE_BILLING_ON_EXCEED = tostring(var.auto_disable_billing)
    }
  }

  event_trigger {
    trigger_region = var.region
    event_type     = "google.cloud.pubsub.topic.v1.messagePublished"
    pubsub_topic   = google_pubsub_topic.budget_alerts[0].id
    retry_policy   = "RETRY_POLICY_DO_NOT_RETRY"
  }

  depends_on = [
    google_project_service.budget,
    google_project_iam_member.kill_switch_compute_admin,
    google_project_iam_member.compute_sa_cloudbuild_builder,
  ]
}

# --- Presupuesto 1: $2 netos (INCLUDE_ALL_CREDITS) ---
# Mientras los $70 de créditos cubran el gasto, el costo neto es $0.
# Al agotarse y aparecer costo real: alerta al 50% ($1), 80% ($1.60), 100% ($2)
# y apaga automáticamente las VMs (y desvincula facturación si auto_disable_billing = true).

resource "google_billing_budget" "net_cost_alert" {
  count = var.enable_budget_alert ? 1 : 0

  billing_account = var.billing_account_id
  display_name    = local.net_cost_budget_display_name

  budget_filter {
    projects               = ["projects/${var.project_id}"]
    credit_types_treatment = "INCLUDE_ALL_CREDITS"
  }

  amount {
    specified_amount {
      currency_code = "USD"
      units         = tostring(var.budget_amount_usd)
    }
  }

  threshold_rules {
    threshold_percent = 0.5
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 0.8
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "FORECASTED_SPEND"
  }

  all_updates_rule {
    disable_default_iam_recipients = false
    pubsub_topic                   = local.auto_shutdown_enabled ? google_pubsub_topic.budget_alerts[0].id : null
    monitoring_notification_channels = (
      var.budget_notification_email != ""
      ? [google_monitoring_notification_channel.budget_email[0].id]
      : []
    )
  }

  depends_on = [google_project_service.budget]
}

# --- Presupuesto 2: $70 brutos (EXCLUDE_ALL_CREDITS) ---
# Mide el consumo acumulado de los créditos del programa Google Developer.
# Alerta al 50% ($35), 80% ($56), 95% ($66.50) y 100% ($70).
# Al llegar al 95%+, la Cloud Function apaga todas las VMs como margen de seguridad.

resource "google_billing_budget" "credits_consumption_alert" {
  count = var.enable_budget_alert ? 1 : 0

  billing_account = var.billing_account_id
  display_name    = local.credits_budget_display_name

  budget_filter {
    projects               = ["projects/${var.project_id}"]
    credit_types_treatment = "EXCLUDE_ALL_CREDITS"
  }

  amount {
    specified_amount {
      currency_code = "USD"
      units         = tostring(var.credits_budget_usd)
    }
  }

  threshold_rules {
    threshold_percent = 0.5
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 0.8
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 0.95
    spend_basis       = "CURRENT_SPEND"
  }

  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "CURRENT_SPEND"
  }

  all_updates_rule {
    disable_default_iam_recipients = false
    pubsub_topic                   = local.auto_shutdown_enabled ? google_pubsub_topic.budget_alerts[0].id : null
    monitoring_notification_channels = (
      var.budget_notification_email != ""
      ? [google_monitoring_notification_channel.budget_email[0].id]
      : []
    )
  }

  depends_on = [google_project_service.budget]
}
