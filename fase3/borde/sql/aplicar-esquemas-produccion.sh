#!/usr/bin/env bash
set -euo pipefail

# Aplica los DDL de aplicacion y la migracion de boletos QR sin borrar el PVC de PostgreSQL.
NAMESPACE_DATOS="datos"
POD_POSTGRES="postgres-0"

echo "Verificando estado del pod PostgreSQL en namespace ${NAMESPACE_DATOS}..."
kubectl get pod "${POD_POSTGRES}" -n "${NAMESPACE_DATOS}"

echo "Aplicando esquema del monolito en base ticketera..."
kubectl exec -i -n "${NAMESPACE_DATOS}" "${POD_POSTGRES}" -- \
  psql -U ticketera_admin -d ticketera < fase2/aplicacion/sql/01-monolito-ticketera.sql

echo "Aplicando esquema de inventario en base inventario_db..."
kubectl exec -i -n "${NAMESPACE_DATOS}" "${POD_POSTGRES}" -- \
  psql -U ticketera_admin -d inventario_db < fase2/aplicacion/sql/02-inventario-db.sql

echo "Aplicando esquema de pagos en base pagos_db..."
kubectl exec -i -n "${NAMESPACE_DATOS}" "${POD_POSTGRES}" -- \
  psql -U ticketera_admin -d pagos_db < fase2/aplicacion/sql/03-pagos-db.sql

echo "Aplicando migracion de boletos QR en base ticketera..."
kubectl exec -i -n "${NAMESPACE_DATOS}" "${POD_POSTGRES}" -- \
  psql -U ticketera_admin -d ticketera < fase3/borde/sql/01-migracion-boletos-qr.sql

echo "Esquemas y migracion aplicados correctamente."
