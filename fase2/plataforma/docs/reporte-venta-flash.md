# Reporte de Venta Flash - Ticketera Fase 2

**Estado:** PLANTILLA - llenar tras ejecucion real.

## 1. Configuracion de la prueba

| Parametro | Valor |
|---|---|
| Herramienta | k6 (version: ?) |
| Script | `plataforma/pruebas-carga/venta-flash.js` |
| Fecha y hora | YYYY-MM-DD HH:MM |
| Ambiente | kind / kubeadm (llenar) |
| Endpoint | `POST <BASE_URL><ENDPOINT>` |
| EVENT_ID | 1 |
| Asientos | 1000 |
| VUs | 500 |
| Duracion | 2 minutos |

## 2. Comando ejecutado

```bash
k6 run -e BASE_URL=<URL> -e EVENT_ID=1 -e SEAT_RANGE=1000 -e ENDPOINT=/api/v1/reservas plataforma/pruebas-carga/venta-flash.js
```

## 3. Resultados de k6

Pegar output completo y extraer:

| Metrica | Valor | Objetivo |
|---|---|---|
| ventas_ok | ? | — |
| ventas_conflict | ? | — |
| ventas_error | ? | < 10 |
| http_req_duration p95 | ? | <= 500 ms (ADR-004) |
| http_req_duration p99 | ? | <= 1500 ms |

## 4. Verificacion de cero sobreventa

```sql
SELECT asiento_id, COUNT(*) AS duenios
FROM reservas
WHERE evento_id = 1 AND estado = 'CONFIRMADA'
GROUP BY asiento_id HAVING COUNT(*) > 1;

SELECT COUNT(*) AS vendidos, 1000 AS capacidad
FROM reservas
WHERE evento_id = 1 AND estado = 'CONFIRMADA';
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
