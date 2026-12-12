<#
.SYNOPSIS
  Flujo completo de compra en Ticketera (Grupo 3) usando grpcurl.
.DESCRIPTION
  Ejecuta de punta a punta:
    0. Obtención de JWT en Keycloak (realm ticketera, rol comprador).
    1. ListarEventos y ObtenerDisponibilidad.
    2. Flujo exitoso (TARJETA_CREDITO) -> Saga completa -> Boleto QR (COMPLETADA).
    3. Flujo con compensación (TARJETA_SIN_FONDOS) -> PagoRechazado -> LiberarAsiento (CANCELADA).
#>
param(
    [string]$GrpcAddr = "localhost:50051",
    [string]$KeycloakUrl = "http://localhost:8080/realms/ticketera/protocol/openid-connect/token",
    [string]$EventoId = "evt-estadio-2026",
    [string]$AsientoExito = "asiento-vip-a2",
    [string]$AsientoCompensacion = "asiento-vip-a3",
    [string]$UsuarioId = "comprador1",
    [string]$Password = "1234"
)

$ErrorActionPreference = "Stop"
$OutputEncoding = [System.Text.UTF8Encoding]::new($false)
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)

function Invoke-Grpc {
    param(
        [string]$Method,
        [string]$JsonBody,
        [string]$Token,
        [string]$CorrelationId
    )
    $escapedBody = $JsonBody -replace '"', '\"'
    $raw = & grpcurl -plaintext `
        -H "authorization: Bearer $Token" `
        -H "x-correlation-id: $CorrelationId" `
        -d $escapedBody `
        $GrpcAddr $Method
    if ($LASTEXITCODE -ne 0) {
        throw "Error ejecutando grpcurl $Method"
    }
    return ($raw | ConvertFrom-Json)
}

Write-Host "===> 0. Obteniendo token JWT de Keycloak ($UsuarioId)..." -ForegroundColor Cyan
$tokenResp = Invoke-RestMethod -Method Post -Uri $KeycloakUrl -Body @{
    grant_type = "password"
    client_id  = "ticketera-grpc"
    username   = $UsuarioId
    password   = $Password
}
$token = $tokenResp.access_token
if (-not $token) { throw "No se recibió access_token de Keycloak" }
Write-Host "     Token obtenido correctamente." -ForegroundColor Green

$corrBase = "grpcurl-" + [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()

Write-Host "`n===> 1. ListarEventos" -ForegroundColor Cyan
$eventos = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ListarEventos" -JsonBody "{}" -Token $token -CorrelationId "$corrBase-cat"
$eventos.eventos | Format-Table eventoId, nombre, lugar

Write-Host "===> 2. ObtenerDisponibilidad ($EventoId)" -ForegroundColor Cyan
$disp = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ObtenerDisponibilidad" -JsonBody (@{ evento_id = $EventoId } | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-disp"
$disp.asientos | Select-Object -First 5 | Format-Table asientoId, fila, numero, precio, estado

# -----------------------------------------------------------------------------
# CASO A: COMPRA EXITOSA (PagoAprobado -> BoletoEmitido -> COMPLETADA)
# -----------------------------------------------------------------------------
Write-Host "`n===> 3A. Flujo Exitoso: ReservarAsiento ($AsientoExito)" -ForegroundColor Cyan
$resOk = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ReservarAsiento" -JsonBody (@{
    evento_id  = $EventoId
    asiento_id = $AsientoExito
    usuario_id = $UsuarioId
} | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-ok"
Write-Host "     Reserva creada: $($resOk.reservaId) (estado=$($resOk.estado))" -ForegroundColor Green

Write-Host "===> 3B. CrearOrden (TARJETA_CREDITO)" -ForegroundColor Cyan
$ordOk = Invoke-Grpc -Method "ticketera.v1.TicketeraService/CrearOrden" -JsonBody (@{
    reserva_id  = $resOk.reservaId
    usuario_id  = $UsuarioId
    metodo_pago = "TARJETA_CREDITO"
} | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-ok"
Write-Host "     Orden creada: $($ordOk.ordenId) (estado inicial=$($ordOk.estado), total=$($ordOk.total))"

Write-Host "===> 3C. ConsultarOrden (esperando resolución de Saga vía Outbox + Kafka)..." -ForegroundColor Cyan
$estadoOk = $null
for ($i = 0; $i -lt 20; $i++) {
    Start-Sleep -Milliseconds 500
    $estadoOk = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ConsultarOrden" -JsonBody (@{ orden_id = $ordOk.ordenId } | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-ok"
    if ($estadoOk.estado -eq "COMPLETADA") { break }
}
$estadoOk | Format-List ordenId, estado, asientoId, total, boletoQr
if ($estadoOk.estado -ne "COMPLETADA" -or -not $estadoOk.boletoQr) {
    throw "Se esperaba orden COMPLETADA con boletoQr, obtenido: $($estadoOk.estado)"
}
Write-Host "     [OK] Flujo exitoso completado con boleto QR." -ForegroundColor Green

# -----------------------------------------------------------------------------
# CASO B: COMPENSACIÓN POR PAGO RECHAZADO (LiberarAsiento -> CANCELADA)
# -----------------------------------------------------------------------------
Write-Host "`n===> 4A. Flujo Compensación: ReservarAsiento ($AsientoCompensacion)" -ForegroundColor Cyan
$resFail = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ReservarAsiento" -JsonBody (@{
    evento_id  = $EventoId
    asiento_id = $AsientoCompensacion
    usuario_id = $UsuarioId
} | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-fail"
Write-Host "     Reserva creada: $($resFail.reservaId)" -ForegroundColor Green

Write-Host "===> 4B. CrearOrden (TARJETA_SIN_FONDOS)" -ForegroundColor Cyan
$ordFail = Invoke-Grpc -Method "ticketera.v1.TicketeraService/CrearOrden" -JsonBody (@{
    reserva_id  = $resFail.reservaId
    usuario_id  = $UsuarioId
    metodo_pago = "TARJETA_SIN_FONDOS"
} | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-fail"
Write-Host "     Orden creada: $($ordFail.ordenId) (estado inicial=$($ordFail.estado))"

Write-Host "===> 4C. ConsultarOrden (esperando compensación de Saga)..." -ForegroundColor Cyan
$estadoFail = $null
for ($i = 0; $i -lt 20; $i++) {
    Start-Sleep -Milliseconds 500
    $estadoFail = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ConsultarOrden" -JsonBody (@{ orden_id = $ordFail.ordenId } | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-fail"
    if ($estadoFail.estado -eq "CANCELADA") { break }
}
$estadoFail | Format-List ordenId, estado, asientoId, motivoRechazo
if ($estadoFail.estado -ne "CANCELADA") {
    throw "Se esperaba orden CANCELADA por compensación, obtenido: $($estadoFail.estado)"
}

Write-Host "===> 4D. Verificar que el asiento $AsientoCompensacion regresó a DISPONIBLE" -ForegroundColor Cyan
$dispAfter = Invoke-Grpc -Method "ticketera.v1.TicketeraService/ObtenerDisponibilidad" -JsonBody (@{ evento_id = $EventoId } | ConvertTo-Json -Compress) -Token $token -CorrelationId "$corrBase-fail"
$asientoComp = $dispAfter.asientos | Where-Object { $_.asientoId -eq $AsientoCompensacion }
Write-Host "     Estado actual de $($AsientoCompensacion): $($asientoComp.estado)" -ForegroundColor Green
if ($asientoComp.estado -ne "DISPONIBLE") {
    throw "Se esperaba $AsientoCompensacion en estado DISPONIBLE tras compensación, obtenido: $($asientoComp.estado)"
}
Write-Host "     [OK] Compensación verificada: orden CANCELADA y asiento liberado." -ForegroundColor Green
