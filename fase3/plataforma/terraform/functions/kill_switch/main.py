import base64
import json
import logging
import os

import functions_framework
from googleapiclient import discovery

PROJECT_ID = os.environ["PROJECT_ID"]
NET_COST_BUDGET_NAME = os.environ.get("NET_COST_BUDGET_NAME", "")
CREDITS_BUDGET_NAME = os.environ.get("CREDITS_BUDGET_NAME", "")
DISABLE_BILLING_ON_EXCEED = (
    os.environ.get("DISABLE_BILLING_ON_EXCEED", "false").lower() == "true"
)


def _stop_all_vms() -> None:
    """Detiene todas las VMs de Compute Engine en estado RUNNING en el proyecto."""
    compute = discovery.build("compute", "v1", cache_discovery=False)
    request = compute.instances().aggregatedList(project=PROJECT_ID)
    stopped = []

    while request is not None:
        response = request.execute()
        for zone_key, scoped_list in response.get("items", {}).items():
            zone = zone_key.replace("zones/", "")
            for instance in scoped_list.get("instances", []):
                name = instance["name"]
                status = instance.get("status")
                if status == "RUNNING":
                    logging.warning("Deteniendo VM %s en zona %s", name, zone)
                    compute.instances().stop(
                        project=PROJECT_ID, zone=zone, instance=name
                    ).execute()
                    stopped.append(f"{name} ({zone})")
        request = compute.instances().aggregatedList_next(
            previous_request=request, previous_response=response
        )

    logging.info("VMs detenidas: %s", stopped if stopped else "ninguna")


def _disable_billing() -> None:
    """Desvincula la cuenta de facturación del proyecto (kill-switch definitivo)."""
    billing = discovery.build("cloudbilling", "v1", cache_discovery=False)
    project_name = f"projects/{PROJECT_ID}"
    info = billing.projects().getBillingInfo(name=project_name).execute()

    if not info.get("billingEnabled"):
        logging.info("La facturación ya está deshabilitada en %s.", PROJECT_ID)
        return

    logging.warning("Desvinculando facturación en %s", project_name)
    billing.projects().updateBillingInfo(
        name=project_name, body={"billingAccountName": ""}
    ).execute()
    logging.warning("Facturación deshabilitada en %s.", PROJECT_ID)


@functions_framework.cloud_event
def stop_on_budget_exceeded(cloud_event) -> None:
    """Recibe notificaciones de Cloud Billing Budgets vía Pub/Sub."""
    raw_data = cloud_event.data["message"].get("data", "")
    payload = json.loads(base64.b64decode(raw_data).decode("utf-8"))

    display_name = payload.get("budgetDisplayName", "")
    cost_amount = float(payload.get("costAmount", 0))
    budget_amount = float(payload.get("budgetAmount", 0))
    threshold = float(payload.get("alertThresholdExceeded", 0))

    logging.info(
        "Alerta recibida: budget=%s cost=%s budget_amount=%s threshold=%s",
        display_name,
        cost_amount,
        budget_amount,
        threshold,
    )

    if budget_amount <= 0:
        return

    ratio = cost_amount / budget_amount

    # 1. Si el presupuesto bruto de créditos ($70) llega al 95% o más,
    #    o el presupuesto neto ($2) llega al 50% o más ($1 real), apagar todas las VMs.
    if (display_name == CREDITS_BUDGET_NAME and ratio >= 0.95) or (
        display_name == NET_COST_BUDGET_NAME and ratio >= 0.5
    ):
        _stop_all_vms()

    # 2. Kill-switch opcional: si el gasto neto alcanza el 100% ($2), desvincular facturación.
    if (
        DISABLE_BILLING_ON_EXCEED
        and display_name == NET_COST_BUDGET_NAME
        and ratio >= 1.0
    ):
        _disable_billing()
