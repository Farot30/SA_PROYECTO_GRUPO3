#!/usr/bin/env bash
# Inyecta eventos Kafka repetidos y verifica idempotencia en Redis/PostgreSQL.
# Uso: bash eventos_duplicados.sh
# VECES también puede configurarse mediante variable de entorno.
set -Eeuo pipefail

# Ejecutar desde cualquier directorio con Bash y Go 1.24+ instalado.
# El stack de Docker Compose debe estar levantado desde fase1/.

DEBUG="${DEBUG:-0}"
PASO="inicialización"

log() {
  if [[ "$DEBUG" == "1" ]]; then
    printf '[DEBUG] %s\n' "$*" >&2
  fi
}

load_env_file() {
  local env_file="$1"
  local line key value

  if [[ ! -f "$env_file" ]]; then
    return 0
  fi

  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line%$'\r'}"
    if [[ -z "${line//[[:space:]]/}" ]] || [[ "$line" =~ ^[[:space:]]*# ]] || [[ "$line" != *=* ]]; then
      continue
    fi

    key="${line%%=*}"
    value="${line#*=}"

    # Recortar espacios en clave y valor
    key="${key#"${key%%[![:space:]]*}"}"
    key="${key%"${key##*[![:space:]]}"}"
    value="${value#"${value%%[![:space:]]*}"}"
    value="${value%"${value##*[![:space:]]}"}"

    if [[ "$value" == \"*\" && "$value" == *\" && ${#value} -ge 2 ]]; then
      value="${value:1:-1}"
    elif [[ "$value" == \'*\' && "$value" == *\' && ${#value} -ge 2 ]]; then
      value="${value:1:-1}"
    fi

    if [[ ! "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
      continue
    fi

    if [[ -z "${!key+x}" ]]; then
      export "$key=$value"
    fi
  done < "$env_file"

  log "Variables cargadas desde: $env_file"
}

on_error() {
  local exit_code=$?
  printf '\n[ERROR] Falló el paso: %s\n' "$PASO" >&2
  printf '[ERROR] Línea: %s | Código de salida: %s\n' "${BASH_LINENO[0]:-desconocida}" "$exit_code" >&2
  printf '[ERROR] Comando: %s\n' "${BASH_COMMAND:-desconocido}" >&2
  printf '[DEBUG] Directorio actual: %s\n' "$PWD" >&2
  printf '[DEBUG] Bash: %s\n' "${BASH_VERSION:-no disponible}" >&2
  exit "$exit_code"
}
trap on_error ERR

if [[ "$DEBUG" == "1" ]]; then
  set -x
fi

PASO="localizar el directorio del script"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
log "Script: $SCRIPT_DIR/eventos_duplicados.sh"

PASO="cargar variables de entorno (.env)"
ENV_FILE="$SCRIPT_DIR/../.env"
load_env_file "$ENV_FILE"

PASO="localizar el módulo Go"
MONOLITO_DIR="$(cd -- "$SCRIPT_DIR/../monolito" && pwd)"
log "Módulo: $MONOLITO_DIR"
VECES="${1:-${VECES:-3}}"

PASO="comprobar requisitos"
log "Comprobando Go y el valor VECES=$VECES"
if ! command -v go >/dev/null 2>&1; then
  echo "Error: no se encuentra Go en PATH; se requiere Go 1.24 o superior." >&2
  exit 127
fi
if [[ ! "$VECES" =~ ^[0-9]+$ ]] || (( VECES < 2 )); then
  echo "Error: VECES debe ser un entero de al menos 2." >&2
  exit 2
fi
log "Go encontrado en: $(command -v go)"
go version

PASO="cambiar al directorio del módulo"
cd "$MONOLITO_DIR"
log "Directorio actual: $PWD"

PASO="ejecutar la prueba de eventos duplicados"
log "Comando: go run ./cmd/test-duplicados -veces $VECES"
go run ./cmd/test-duplicados -veces "$VECES"
log "Prueba terminada correctamente"
