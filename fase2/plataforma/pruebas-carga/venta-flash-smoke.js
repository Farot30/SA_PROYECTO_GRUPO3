// Smoke test previo a la venta flash real (10 VUs / 30s).
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';
const EVENT_ID = __ENV.EVENT_ID || '1';
const SEAT_RANGE = parseInt(__ENV.SEAT_RANGE || '1000');
const ENDPOINT = __ENV.ENDPOINT || '/api/v1/reservas';

const ventasOk = new Counter('ventas_ok');
const ventasConflict = new Counter('ventas_conflict');
const ventasError = new Counter('ventas_error');
const successRate = new Rate('ventas_ok_rate');

export const options = {
  vus: 10,
  duration: '30s',
  thresholds: {
    'http_req_duration{expected_response:true}': ['p(95)<500'],
    'ventas_error': ['count<5'],
  },
};

export default function () {
  const asiento = Math.floor(Math.random() * SEAT_RANGE) + 1;
  const usuarioId = `smoke-vu-${__VU}-iter-${__ITER}`;
  const payload = JSON.stringify({ eventoId: EVENT_ID, asientoId: asiento, usuarioId });
  const params = { headers: { 'Content-Type': 'application/json' }, tags: { name: 'ReservarAsiento' }, timeout: '5s' };
  const res = http.post(`${BASE_URL}${ENDPOINT}`, payload, params);
  if (res.status === 200 || res.status === 201) { ventasOk.add(1); successRate.add(1); }
  else if (res.status === 409) { ventasConflict.add(1); successRate.add(0); }
  else { ventasError.add(1); successRate.add(0); }
  check(res, { 'status esperado (2xx, 409)': (r) => [200, 201, 409].includes(r.status) });
  sleep(0.2);
}