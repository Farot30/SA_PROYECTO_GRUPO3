/**
 * Prueba de concurrencia (k6) — Cero Sobreventa (200 solicitudes simultáneas)
 *
 * Objetivo:
 *   Lanzar 200 peticiones gRPC simultáneas a TicketeraService/ReservarAsiento
 *   sobre el mismo asiento y verificar que:
 *     - Exactamente 1 solicitud tenga éxito (status OK).
 *     - Exactamente 199 solicitudes fallen controladamente (ABORTED por conflicto
 *       de versión optimista o FAILED_PRECONDITION por asiento no disponible).
 *
 * Requisitos:
 *   - Stack levantado con `docker compose up` en `fase1/`
 *   - k6 >= 0.49 (con soporte nativo de `k6/net/grpc`)
 *
 * Ejecución desde `fase1/pruebas/`:
 *   k6 run concurrencia_200.js
 *
 * Variables de entorno opcionales:
 *   GRPC_ADDR=localhost:50051
 *   KEYCLOAK_TOKEN_URL=http://localhost:8080/realms/ticketera/protocol/openid-connect/token
 *   KEYCLOAK_CLIENT_ID=ticketera-grpc
 *   KEYCLOAK_USER=comprador1
 *   KEYCLOAK_PASS=1234
 *   TOKEN=<jwt_manual>   (si se omite, se obtiene automáticamente de Keycloak)
 *   EVENTO_ID=evt-estadio-2026
 *   ASIENTO_ID=asiento-vip-a1
 */

import grpc from 'k6/net/grpc';
import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const GRPC_ADDR = __ENV.GRPC_ADDR || 'localhost:50051';
const TOKEN_URL = __ENV.KEYCLOAK_TOKEN_URL || 'http://localhost:8080/realms/ticketera/protocol/openid-connect/token';
const CLIENT_ID = __ENV.KEYCLOAK_CLIENT_ID || 'ticketera-grpc';
const USERNAME = __ENV.KEYCLOAK_USER || 'comprador1';
const PASSWORD = __ENV.KEYCLOAK_PASS || '1234';
const EVENTO_ID = __ENV.EVENTO_ID || 'evt-estadio-2026';
const ASIENTO_ID = __ENV.ASIENTO_ID || 'asiento-vip-a1';

const reservasExitosas = new Counter('reservas_exitosas');
const reservasRechazadas = new Counter('reservas_rechazadas');
const erroresInesperados = new Counter('errores_inesperados');

const client = new grpc.Client();
client.load(['../monolito/proto/ticketera/v1'], 'ticketera.proto');

export const options = {
  scenarios: {
    rafaga_mismo_asiento: {
      executor: 'per-vu-iterations',
      vus: 200,
      iterations: 1,
      maxDuration: '30s',
    },
  },
  thresholds: {
    reservas_exitosas: ['count==1'],
    reservas_rechazadas: ['count==199'],
    errores_inesperados: ['count==0'],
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
      `Puedes pasar TOKEN=<jwt> o ajustar KEYCLOAK_USER/KEYCLOAK_PASS.`
    );
  }

  const body = JSON.parse(res.body);
  if (!body.access_token) {
    throw new Error('La respuesta de Keycloak no incluye access_token');
  }

  return { token: body.access_token };
}

export default function (data) {
  client.connect(GRPC_ADDR, { plaintext: true });

  const correlationId = `k6-conc-${__VU}-${Date.now()}`;
  const params = {
    metadata: {
      authorization: `Bearer ${data.token}`,
      'x-correlation-id': correlationId,
    },
  };

  const payload = {
    evento_id: EVENTO_ID,
    asiento_id: ASIENTO_ID,
    usuario_id: `comprador-vu-${__VU}`,
  };

  const response = client.invoke(
    'ticketera.v1.TicketeraService/ReservarAsiento',
    payload,
    params
  );

  client.close();

  if (response.status === grpc.StatusOK) {
    reservasExitosas.add(1);
    check(response, {
      'reserva exitosa retorna reserva_id': (r) => r.message && Boolean(r.message.reservaId || r.message.reserva_id),
    });
  } else if (
    response.status === grpc.StatusAborted ||
    response.status === grpc.StatusFailedPrecondition ||
    response.status === grpc.StatusAlreadyExists
  ) {
    reservasRechazadas.add(1);
  } else {
    erroresInesperados.add(1);
    console.error(`VU ${__VU} error inesperado: status=${response.status} error=${JSON.stringify(response.error)}`);
  }
}
