param(
    [string]$ProjectId = "project-f5fd43b0-c7aa-47ec-89f",
    [string]$Zone = "us-central1-a",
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

    $vms = @(gcloud compute instances list `
        --project="$ProjectId" `
        --filter="labels.project=$ClusterLabel AND zone:($Zone)" `
        --format="value(name)" | Where-Object { $_.Trim() -ne "" })

    if ($vms.Count -eq 0) {
        Write-Warning "No se encontraron VMs con label project=$ClusterLabel en $Zone."
        exit 0
    }

    Write-Host "Encendiendo VMs: $($vms -join ', ')..." -ForegroundColor Cyan
    gcloud compute instances start @vms --project="$ProjectId" --zone="$Zone"

    Write-Host "`nEstado actual:" -ForegroundColor Green
    gcloud compute instances list `
        --project="$ProjectId" `
        --filter="labels.project=$ClusterLabel" `
        --format="table(name,status,networkInterfaces[0].networkIP:label=INTERNAL_IP,networkInterfaces[0].accessConfigs[0].natIP:label=EXTERNAL_IP)"
}
finally {
    if ($tmpConfig) { Remove-Item -Path $tmpConfig -Recurse -Force -ErrorAction SilentlyContinue }
}
