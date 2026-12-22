# Reporte de Venta Flash - Ticketera Fase 2

**Estado:** PLANTILLA - llenar tras ejecucion real.

## 1. Configuracion de la prueba

| Parametro | Valor |
|---|---|
| Herramienta | k6 (version: ?) |
| Script | `plataforma/pruebas-carga/venta-flash.js` |
| Fecha y hora | YYYY-MM-DD HH:MM |
| Ambiente | kind / kubeadm (llenar) |
| Endpoint | `gRPC ticketera.v1.TicketeraService/ReservarAsiento` (`<GRPC_ADDR>`) |
| EVENT_ID | `evt-flash-2026` |
| Asientos | 1000 (`asiento-flash-1` .. `asiento-flash-1000`) |
| VUs | 500 |
| Duracion | 2 minutos |

## 2. Comando ejecutado

```bash
cd fase2/plataforma/pruebas-carga
k6 run -e GRPC_ADDR=localhost:15051 -e KEYCLOAK_TOKEN_URL=http://localhost:18080/realms/ticketera/protocol/openid-connect/token -e EVENT_ID=evt-flash-2026 -e SEAT_RANGE=1000 venta-flash.js
```

## 3. Resultados de k6

Pegar output completo y extraer:

| Metrica | Valor | Objetivo |
|---|---|---|
| ventas_ok | ? | — |
| ventas_conflict | ? | — |
| ventas_error | ? | < 10 |
| grpc_req_duration p95 | ? | <= 500 ms (ADR-004) |
| grpc_req_duration p99 | ? | <= 1500 ms |

## 4. Verificacion de cero sobreventa

Ejecutar sobre la base `inventario_db` en PostgreSQL (`kubectl exec -n datos postgres-0 -- psql -U ticketera_admin -d inventario_db`):

```sql
SELECT asiento_id, COUNT(*) AS duenios
FROM inventario.reservas
WHERE evento_id = 'evt-flash-2026' AND estado IN ('ACTIVA', 'CONFIRMADA')
GROUP BY asiento_id HAVING COUNT(*) > 1;

SELECT COUNT(*) AS vendidos, 1000 AS capacidad
FROM inventario.reservas
WHERE evento_id = 'evt-flash-2026' AND estado IN ('ACTIVA', 'CONFIRMADA');
```

Resultado: (pegar output; primera query 0 filas, segunda <= 1000)

## 5. Capturas de Grafana

- Tecnico: `plataforma/docs/capturas/tecnico-ventaflash.png`
- Negocio: `plataforma/docs/capturas/negocio-ventaflash.png`

## 6. HPA

```bash
kubectl get hpa -n aplicacion
```

(pegar output)

## 7. Conclusion

( ) EXITOSA: cero sobreventa, p95 <= 500 ms, HPA escalo.
( ) PARCIAL: cero sobreventa pero p95/HPA no cumplieron.
( ) FALLIDA: sobreventa detectada (rubro vale 0).
