// Smoke test previo a la venta flash real (10 VUs / 30s, gRPC sobre Envoy).
import grpc from 'k6/net/grpc';
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const GRPC_ADDR = __ENV.GRPC_ADDR || 'localhost:15051';
const TOKEN_URL = __ENV.KEYCLOAK_TOKEN_URL || 'http://localhost:18080/realms/ticketera/protocol/openid-connect/token';
const CLIENT_ID = __ENV.KEYCLOAK_CLIENT_ID || 'ticketera-grpc';
const USERNAME = __ENV.KEYCLOAK_USER || 'comprador1';
const PASSWORD = __ENV.KEYCLOAK_PASS || '1234';
const EVENT_ID = __ENV.EVENT_ID || 'evt-flash-2026';
const SEAT_PREFIX = __ENV.SEAT_PREFIX || 'asiento-flash-';
const SEAT_RANGE = parseInt(__ENV.SEAT_RANGE || '1000', 10);

const ventasOk = new Counter('ventas_ok');
const ventasConflict = new Counter('ventas_conflict');
const ventasRateLimited = new Counter('ventas_ratelimited');
const ventasError = new Counter('ventas_error');
const successRate = new Rate('ventas_ok_rate');

const client = new grpc.Client();
client.load(['../../contratos/proto/ticketera/v1'], 'ticketera.proto');
let connected = false;

export const options = {
  vus: 10,
  duration: '30s',
  thresholds: {
    grpc_req_duration: ['p(95)<500'],
    ventas_error: ['count<5'],
  },
};

export function setup() {
  if (__ENV.TOKEN && __ENV.TOKEN.trim() !== '') {
    return { token: __ENV.TOKEN.trim() };
  }

  const res = http.post(TOKEN_URL, {
    grant_type: 'password',
    client_id: CLIENT_ID,
    username: USERNAME,
    password: PASSWORD,
  });

  if (res.status !== 200) {
    throw new Error(
      `No se pudo obtener token JWT de Keycloak (${res.status}): ${res.body}. ` +
      `Puedes pasar TOKEN=<jwt> o ajustar KEYCLOAK_TOKEN_URL/KEYCLOAK_USER/KEYCLOAK_PASS.`
    );
  }

  const body = JSON.parse(res.body);
  if (!body.access_token) {
    throw new Error('La respuesta de Keycloak no incluye access_token');
  }

  return { token: body.access_token };
}

export default function (data) {
  if (!connected) {
    client.connect(GRPC_ADDR, { plaintext: true });
    connected = true;
  }

  const asientoNum = Math.floor(Math.random() * SEAT_RANGE) + 1;
  const asientoId = `${SEAT_PREFIX}${asientoNum}`;
  const usuarioId = `smoke-vu-${__VU}-iter-${__ITER}`;

  const params = {
    metadata: {
      authorization: `Bearer ${data.token}`,
      'x-correlation-id': `k6-smoke-${__VU}-${__ITER}`,
    },
    tags: { name: 'ReservarAsiento' },
    timeout: '5s',
  };

  const payload = {
    evento_id: EVENT_ID,
    asiento_id: asientoId,
    usuario_id: usuarioId,
  };

  const res = client.invoke('ticketera.v1.TicketeraService/ReservarAsiento', payload, params);

  if (res.status === grpc.StatusOK) {
    ventasOk.add(1);
    successRate.add(1);
  } else if (
    res.status === grpc.StatusAborted ||
    res.status === grpc.StatusFailedPrecondition ||
    res.status === grpc.StatusAlreadyExists
  ) {
    ventasConflict.add(1);
    successRate.add(0);
  } else if (res.status === grpc.StatusResourceExhausted) {
    ventasRateLimited.add(1);
    successRate.add(0);
  } else {
    ventasError.add(1);
    successRate.add(0);
  }

  check(res, {
    'status gRPC esperado (OK, ABORTED, FAILED_PRECONDITION, ALREADY_EXISTS, RESOURCE_EXHAUSTED)': (r) =>
      [
        grpc.StatusOK,
        grpc.StatusAborted,
        grpc.StatusFailedPrecondition,
        grpc.StatusAlreadyExists,
        grpc.StatusResourceExhausted,
      ].includes(r.status),
  });

  sleep(0.2);
}

export function teardown() {
  if (connected) {
    client.close();
  }
}
