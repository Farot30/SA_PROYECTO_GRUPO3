# Opcional: crea el presupuesto de facturación por Terraform.
# Requiere enable_budget_alert = true, billing_account_id válido
# y tener habilitada la API cloudbilling / billingbudgets en el proyecto.
resource "google_billing_budget" "free_trial_budget" {
  count = var.enable_budget_alert ? 1 : 0

  billing_account = var.billing_account_id
  display_name    = "${var.cluster_name}-budget-${var.environment}"

  budget_filter {
    projects = ["projects/${var.project_id}"]
  }

  amount {
    specified_amount {
      currency_code = "USD"
      units         = tostring(var.budget_amount_usd)
    }
  }

  threshold_rules {
    threshold_percent = 0.5
  }

  threshold_rules {
    threshold_percent = 0.8
  }

  threshold_rules {
    threshold_percent = 1.0
  }
}
