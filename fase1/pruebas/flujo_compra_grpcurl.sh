#!/usr/bin/env bash
set -Eeuo pipefail

# Flujo integral de compra para Linux/macOS usando grpcurl, curl y jq.
# Ejecutar desde fase1:
#   bash pruebas/flujo_compra_grpcurl.sh
# Sobrescribir asientos si los valores predeterminados ya se usaron:
#   ASIENTO_EXITO=asiento-vip-a4 ASIENTO_COMPENSACION=asiento-vip-a5 \
#     bash pruebas/flujo_compra_grpcurl.sh

GRPC_ADDR="${GRPC_ADDR:-localhost:50051}"
KEYCLOAK_URL="${KEYCLOAK_URL:-http://localhost:8080/realms/ticketera/protocol/openid-connect/token}"
EVENTO_ID="${EVENTO_ID:-evt-estadio-2026}"
ASIENTO_EXITO="${ASIENTO_EXITO:-asiento-vip-a2}"
ASIENTO_COMPENSACION="${ASIENTO_COMPENSACION:-asiento-vip-a3}"
USUARIO_ID="${USUARIO_ID:-comprador1}"
USUARIO="${KEYCLOAK_USER:-comprador1}"
PASSWORD="${KEYCLOAK_PASS:-1234}"
REINTENTOS_SAGA="${REINTENTOS_SAGA:-40}"
ESPERA_REINTENTO="${ESPERA_REINTENTO:-0.5}"

for cmd in grpcurl curl jq; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Error: falta '$cmd'. Instálalo y vuelve a ejecutar este script." >&2
    exit 1
  fi
done

if ! [[ "$REINTENTOS_SAGA" =~ ^[1-9][0-9]*$ ]]; then
  echo "Error: REINTENTOS_SAGA debe ser un entero positivo." >&2
  exit 1
fi

invoke_grpc() {
  local method="$1"
  local body="$2"
  local correlation_id="$3"
  local response

  if ! response=$(grpcurl -plaintext \
    -H "authorization: Bearer $TOKEN" \
    -H "x-correlation-id: $correlation_id" \
    -d "$body" \
    "$GRPC_ADDR" "$method"); then
    echo "Error invocando $method. Revisa los logs del monolito y que el token sea válido." >&2
    return 1
  fi

  if ! jq -e . >/dev/null 2>&1 <<<"$response"; then
    echo "Error: $method no devolvió JSON válido: $response" >&2
    return 1
  fi
  printf '%s' "$response"
}

fail_if_not_available() {
  local seat_id="$1"
  local status
  status=$(jq -r --arg id "$seat_id" '[.asientos[] | select(.asientoId == $id) | .estado][0] // "NO_ENCONTRADO"' <<<"$availability")
  if [[ "$status" != "DISPONIBLE" ]]; then
    echo "Error: asiento '$seat_id' no está disponible (estado: $status)." >&2
    echo "Elige dos asientos disponibles con ASIENTO_EXITO y ASIENTO_COMPENSACION." >&2
    exit 1
  fi
}

wait_for_order_state() {
  local order_id="$1"
  local expected_state="$2"
  local correlation_id="$3"
  local result=""
  local attempt

  for ((attempt = 1; attempt <= REINTENTOS_SAGA; attempt++)); do
    sleep "$ESPERA_REINTENTO"
    result=$(invoke_grpc \
      "ticketera.v1.TicketeraService/ConsultarOrden" \
      "$(jq -nc --arg orden_id "$order_id" '{orden_id:$orden_id}')" \
      "$correlation_id")
    if [[ "$(jq -r '.estado // ""' <<<"$result")" == "$expected_state" ]]; then
      printf '%s' "$result"
      return 0
    fi
  done

  printf '%s' "$result"
  return 1
}

CORR_BASE="grpcurl-$(date +%s)-$$"

echo "===> 0. Obteniendo token de Keycloak para $USUARIO..."
TOKEN_RESPONSE=$(curl --fail --silent --show-error --request POST "$KEYCLOAK_URL" \
  --header 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode 'grant_type=password' \
  --data-urlencode 'client_id=ticketera-grpc' \
  --data-urlencode "username=$USUARIO" \
  --data-urlencode "password=$PASSWORD")
TOKEN=$(jq -r '.access_token // empty' <<<"$TOKEN_RESPONSE")
if [[ -z "$TOKEN" ]]; then
  echo "Error: Keycloak no devolvió access_token: $TOKEN_RESPONSE" >&2
  exit 1
fi
echo "Token obtenido correctamente."

printf '\n===> 1. ListarEventos\n'
EVENTOS=$(invoke_grpc \
  'ticketera.v1.TicketeraService/ListarEventos' \
  '{}' \
  "$CORR_BASE-catalogo")
jq -r '.eventos[] | [.eventoId, .nombre, .lugar] | @tsv' <<<"$EVENTOS" | column -t -s $'\t' 2>/dev/null || jq '.eventos' <<<"$EVENTOS"

printf '\n===> 2. ObtenerDisponibilidad (%s)\n' "$EVENTO_ID"
availability=$(invoke_grpc \
  'ticketera.v1.TicketeraService/ObtenerDisponibilidad' \
  "$(jq -nc --arg evento_id "$EVENTO_ID" '{evento_id:$evento_id}')" \
  "$CORR_BASE-disponibilidad")
jq -r '.asientos[] | [.asientoId, .fila, .numero, .precio, .estado] | @tsv' <<<"$availability" | column -t -s $'\t' 2>/dev/null || jq '.asientos' <<<"$availability"
fail_if_not_available "$ASIENTO_EXITO"
fail_if_not_available "$ASIENTO_COMPENSACION"

printf '\n===> 3A. Reservar asiento para pago aprobado: %s\n' "$ASIENTO_EXITO"
RES_OK=$(invoke_grpc \
  'ticketera.v1.TicketeraService/ReservarAsiento' \
  "$(jq -nc --arg evento_id "$EVENTO_ID" --arg asiento_id "$ASIENTO_EXITO" --arg usuario_id "$USUARIO_ID" '{evento_id:$evento_id,asiento_id:$asiento_id,usuario_id:$usuario_id}')" \
  "$CORR_BASE-compra-ok")
RESERVA_OK=$(jq -r '.reservaId // empty' <<<"$RES_OK")
if [[ -z "$RESERVA_OK" ]]; then
  echo "Error: ReservarAsiento no devolvió reservaId: $RES_OK" >&2
  exit 1
fi
echo "Reserva creada: $RESERVA_OK"

printf '\n===> 3B. Crear orden con TARJETA_CREDITO\n'
ORD_OK=$(invoke_grpc \
  'ticketera.v1.TicketeraService/CrearOrden' \
  "$(jq -nc --arg reserva_id "$RESERVA_OK" --arg usuario_id "$USUARIO_ID" '{reserva_id:$reserva_id,usuario_id:$usuario_id,metodo_pago:"TARJETA_CREDITO"}')" \
  "$CORR_BASE-compra-ok")
ORDEN_OK=$(jq -r '.ordenId // empty' <<<"$ORD_OK")
if [[ -z "$ORDEN_OK" ]]; then
  echo "Error: CrearOrden no devolvió ordenId: $ORD_OK" >&2
  exit 1
fi
echo "Orden creada: $ORDEN_OK (estado inicial: $(jq -r '.estado' <<<"$ORD_OK"))"

printf '\n===> 3C. Esperando orden COMPLETADA y boleto QR\n'
if ! ESTADO_OK=$(wait_for_order_state "$ORDEN_OK" 'COMPLETADA' "$CORR_BASE-compra-ok"); then
  echo "Error: orden $ORDEN_OK no llegó a COMPLETADA; última respuesta: $ESTADO_OK" >&2
  exit 1
fi
if [[ -z "$(jq -r '.boletoQr // empty' <<<"$ESTADO_OK")" ]]; then
  echo "Error: orden completada sin boleto QR: $ESTADO_OK" >&2
  exit 1
fi
jq '{ordenId, estado, asientoId, total, boletoQr}' <<<"$ESTADO_OK"
echo '[OK] Compra aprobada completada con boleto QR.'

printf '\n===> 4A. Reservar asiento para pago rechazado: %s\n' "$ASIENTO_COMPENSACION"
RES_FAIL=$(invoke_grpc \
  'ticketera.v1.TicketeraService/ReservarAsiento' \
  "$(jq -nc --arg evento_id "$EVENTO_ID" --arg asiento_id "$ASIENTO_COMPENSACION" --arg usuario_id "$USUARIO_ID" '{evento_id:$evento_id,asiento_id:$asiento_id,usuario_id:$usuario_id}')" \
  "$CORR_BASE-compra-rechazada")
RESERVA_FAIL=$(jq -r '.reservaId // empty' <<<"$RES_FAIL")
if [[ -z "$RESERVA_FAIL" ]]; then
  echo "Error: ReservarAsiento no devolvió reservaId: $RES_FAIL" >&2
  exit 1
fi
echo "Reserva creada: $RESERVA_FAIL"

printf '\n===> 4B. Crear orden con TARJETA_SIN_FONDOS\n'
ORD_FAIL=$(invoke_grpc \
  'ticketera.v1.TicketeraService/CrearOrden' \
  "$(jq -nc --arg reserva_id "$RESERVA_FAIL" --arg usuario_id "$USUARIO_ID" '{reserva_id:$reserva_id,usuario_id:$usuario_id,metodo_pago:"TARJETA_SIN_FONDOS"}')" \
  "$CORR_BASE-compra-rechazada")
ORDEN_FAIL=$(jq -r '.ordenId // empty' <<<"$ORD_FAIL")
if [[ -z "$ORDEN_FAIL" ]]; then
  echo "Error: CrearOrden no devolvió ordenId: $ORD_FAIL" >&2
  exit 1
fi
echo "Orden creada: $ORDEN_FAIL (estado inicial: $(jq -r '.estado' <<<"$ORD_FAIL"))"

printf '\n===> 4C. Esperando orden CANCELADA por compensación\n'
if ! ESTADO_FAIL=$(wait_for_order_state "$ORDEN_FAIL" 'CANCELADA' "$CORR_BASE-compra-rechazada"); then
  echo "Error: orden $ORDEN_FAIL no llegó a CANCELADA; última respuesta: $ESTADO_FAIL" >&2
  exit 1
fi
jq '{ordenId, estado, asientoId, motivoRechazo}' <<<"$ESTADO_FAIL"

printf '\n===> 4D. Comprobando que el asiento volvió a DISPONIBLE\n'
DISP_FINAL=$(invoke_grpc \
  'ticketera.v1.TicketeraService/ObtenerDisponibilidad' \
  "$(jq -nc --arg evento_id "$EVENTO_ID" '{evento_id:$evento_id}')" \
  "$CORR_BASE-verificacion")
ESTADO_ASIENTO=$(jq -r --arg id "$ASIENTO_COMPENSACION" '[.asientos[] | select(.asientoId == $id) | .estado][0] // "NO_ENCONTRADO"' <<<"$DISP_FINAL")
if [[ "$ESTADO_ASIENTO" != "DISPONIBLE" ]]; then
  echo "Error: se esperaba $ASIENTO_COMPENSACION DISPONIBLE, pero está $ESTADO_ASIENTO." >&2
  exit 1
fi
echo "[OK] Orden CANCELADA y asiento $ASIENTO_COMPENSACION liberado."
echo '[OK] Flujo integral de compra verificado.'
