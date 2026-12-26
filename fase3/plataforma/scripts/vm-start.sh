#!/usr/bin/env bash
set -euo pipefail

PROJECT_ID="${GCP_PROJECT_ID:-project-f5fd43b0-c7aa-47ec-89f}"
ZONE="${GCP_ZONE:-us-central1-a}"
CLUSTER_LABEL="${CLUSTER_LABEL:-ticketera-f3}"
KEY_FILE="${GCP_VM_OPS_KEY:-}"

TMP_CONFIG=""
cleanup() { [[ -n "${TMP_CONFIG}" ]] && rm -rf "${TMP_CONFIG}"; }
trap cleanup EXIT

if [[ -n "${KEY_FILE}" && -f "${KEY_FILE}" ]]; then
  TMP_CONFIG="$(mktemp -d)"
  export CLOUDSDK_CONFIG="${TMP_CONFIG}"
  gcloud auth activate-service-account --key-file="${KEY_FILE}" --quiet
fi

mapfile -t VMS < <(gcloud compute instances list \
  --project="${PROJECT_ID}" \
  --filter="labels.project=${CLUSTER_LABEL} AND zone:(${ZONE})" \
  --format="value(name)")

if [[ ${#VMS[@]} -eq 0 ]]; then
  echo "No se encontraron VMs con label project=${CLUSTER_LABEL} en ${ZONE}."
  exit 0
fi

echo "Encendiendo VMs: ${VMS[*]}..."
gcloud compute instances start "${VMS[@]}" --project="${PROJECT_ID}" --zone="${ZONE}"

echo ""
gcloud compute instances list \
  --project="${PROJECT_ID}" \
  --filter="labels.project=${CLUSTER_LABEL}" \
  --format="table(name,status,networkInterfaces[0].networkIP:label=INTERNAL_IP,networkInterfaces[0].accessConfigs[0].natIP:label=EXTERNAL_IP)"
