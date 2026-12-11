<#
.SYNOPSIS
  Prueba de idempotencia ante eventos duplicados en Kafka.
.DESCRIPTION
  Inyecta 3 eventos OrdenCreada idénticos (mismo x-event-id) en Kafka usando
  Schema Registry + Avro y verifica que Redis descarte los duplicados dejando
  exactamente 1 registro en pagos.pagos.
#>
param(
    [int]$Veces = 3
)

$ErrorActionPreference = "Stop"
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$monolitoDir = Resolve-Path (Join-Path $scriptDir "..\monolito")

Push-Location $monolitoDir
try {
    go run ./cmd/test-duplicados -veces $Veces
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
