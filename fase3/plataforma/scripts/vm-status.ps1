param(
    [string]$ProjectId = "project-f5fd43b0-c7aa-47ec-89f",
    [string]$ClusterLabel = "ticketera-f3",
    [string]$KeyFile = $env:GCP_VM_OPS_KEY
)

$ErrorActionPreference = "Stop"
$tmpConfig = $null

try {
    if ($KeyFile -and (Test-Path $KeyFile)) {
        $tmpConfig = Join-Path ([System.IO.Path]::GetTempPath()) ("gcloud-vm-ops-" + [System.Guid]::NewGuid().ToString("N"))
        New-Item -ItemType Directory -Path $tmpConfig | Out-Null
        $env:CLOUDSDK_CONFIG = $tmpConfig
        gcloud auth activate-service-account --key-file="$KeyFile" --quiet | Out-Null
    }

    gcloud compute instances list `
        --project="$ProjectId" `
        --filter="labels.project=$ClusterLabel" `
        --format="table(name,zone.basename(),machineType.basename(),status,networkInterfaces[0].networkIP:label=INTERNAL_IP,networkInterfaces[0].accessConfigs[0].natIP:label=EXTERNAL_IP)"
}
finally {
    if ($tmpConfig) { Remove-Item -Path $tmpConfig -Recurse -Force -ErrorAction SilentlyContinue }
}
