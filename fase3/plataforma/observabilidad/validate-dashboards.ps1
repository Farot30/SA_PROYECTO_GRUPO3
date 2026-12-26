$ErrorActionPreference = 'Stop'

$dashboardConfigMap = Join-Path $PSScriptRoot '..\..\..\fase2\plataforma\observabilidad\grafana\configmap-dashboards.yaml'
$lines = Get-Content -Path $dashboardConfigMap
$dashboardCount = 0

for ($index = 0; $index -lt $lines.Count; $index++) {
    if ($lines[$index] -notmatch '^  ([A-Za-z0-9_-]+\.json): \|-$') {
        continue
    }

    $dashboardName = $Matches[1]
    $jsonLines = [System.Collections.Generic.List[string]]::new()
    $index++

    while ($index -lt $lines.Count -and ($lines[$index] -match '^    ' -or $lines[$index] -eq '')) {
        if ($lines[$index] -match '^    (.*)$') {
            $jsonLines.Add($Matches[1])
        }
        $index++
    }

    $json = $jsonLines -join "`n"
    $null = ConvertFrom-Json -InputObject $json -ErrorAction Stop
    Write-Output "$dashboardName JSON OK"
    $dashboardCount++
    $index--
}

if ($dashboardCount -eq 0) {
    throw "No embedded dashboard JSON found in $dashboardConfigMap"
}
