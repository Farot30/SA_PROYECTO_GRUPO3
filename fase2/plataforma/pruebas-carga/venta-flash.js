// Venta flash Fase 2 - k6
// Uso:
//   k6 run -e BASE_URL=http://localhost:8080 -e EVENT_ID=1 venta-flash.js
// Requisitos:
//   - Los servicios de Ticketera desplegados en el cluster y accesibles por Envoy/Ingress
//   - Evento con exactamente 1000 asientos cargados
//   - Ejecutar smoke test antes: k6 run --vus 10 --duration 30s ...
//
// Verificacion post-test (correr aparte, no en k6):
//   SELECT asiento_id, COUNT(*) FROM reservas WHERE evento_id = :evento
//   GROUP BY asiento_id HAVING COUNT(*) > 1;
//   Debe devolver 0 filas. Ademas:
//   SELECT COUNT(*) FROM reservas WHERE evento_id = :evento AND estado = 'CONFIRMADA';
//   Debe ser <= 1000.

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const EVENT_ID = __ENV.EVENT_ID || '1';
const SEAT_RANGE = parseInt(__ENV.SEAT_RANGE || '1000');
const ENDPOINT = __ENV.ENDPOINT || '/api/v1/reservas';

const ventasOk = new Counter('ventas_ok');
const ventasConflict = new Counter('ventas_conflict');
const ventasRateLimited = new Counter('ventas_ratelimited');
const ventasError = new Counter('ventas_error');
const successRate = new Rate('ventas_ok_rate');

export const options = {
  scenarios: {
    flash: {
      executor: 'constant-vus',
      vus: 500,
      duration: '2m',
    },
  },
  thresholds: {
    'http_req_duration{expected_response:true}': ['p(95)<500'],
    'ventas_error': ['count<10'],
  },
};

export default function () {
  // Asiento aleatorio: maximiza contencion sobre el mismo universo de 1000
  const asiento = Math.floor(Math.random() * SEAT_RANGE) + 1;
  // Usuario unico por VU+iteracion (para no colisionar en idempotencia)
  const usuarioId = `vu-${__VU}-iter-${__ITER}`;

  const payload = JSON.stringify({
    eventoId: EVENT_ID,
    asientoId: asiento,
    usuarioId: usuarioId,
  });

  const params = {
    headers: { 'Content-Type': 'application/json' },
    tags: { name: 'ReservarAsiento' },
    timeout: '5s',
  };

  const res = http.post(`${BASE_URL}${ENDPOINT}`, payload, params);

  if (res.status === 200 || res.status === 201) {
    ventasOk.add(1);
    successRate.add(1);
  } else if (res.status === 409) {
    ventasConflict.add(1);
    successRate.add(0);
  } else if (res.status === 429) {
    ventasRateLimited.add(1);
    successRate.add(0);
  } else {
    ventasError.add(1);
    successRate.add(0);
  }

  check(res, {
    'status esperado (2xx, 409, 429)': (r) =>
      [200, 201, 409, 429].includes(r.status),
  });

  // Pequena pausa para no saturar el cliente
  sleep(0.1);
}