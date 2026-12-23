import { configuracion } from "../configuracion";
import {
  AsientoDto,
  codificarConsultarOrden,
  codificarCrearOrden,
  codificarObtenerDisponibilidad,
  codificarReservarAsiento,
  codificarSolicitudVacia,
  codificarValidarBoleto,
  decodificarConsultarOrden,
  decodificarCrearOrden,
  decodificarListarEventos,
  decodificarObtenerDisponibilidad,
  decodificarReservarAsiento,
  decodificarValidarBoleto,
  desempaquetarMarcosGrpcWeb,
  empaquetarMarcoGrpcWeb,
  EventoDto,
  OrdenCreadaDto,
  OrdenDetalleDto,
  ReservaDto,
  ValidacionBoletoDto,
} from "./codificadorProto";

async function invocarGrpcWeb(
  rutaMetodo: string,
  cargaProto: Uint8Array,
  tokenAcceso: string
): Promise<Uint8Array> {
  const cuerpo = empaquetarMarcoGrpcWeb(cargaProto);
  const idCorrelacion = crypto.randomUUID ? crypto.randomUUID() : `web-${Date.now()}`;

  const respuesta = await fetch(`${configuracion.urlApi}${rutaMetodo}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/grpc-web+proto",
      Accept: "application/grpc-web+proto",
      "X-Grpc-Web": "1",
      "X-Correlation-Id": idCorrelacion,
      Authorization: `Bearer ${tokenAcceso}`,
    },
    body: cuerpo.buffer as ArrayBuffer,
  });

  if (!respuesta.ok) {
    throw new Error(`Error HTTP ${respuesta.status} al invocar ${rutaMetodo}`);
  }

  const buffer = new Uint8Array(await respuesta.arrayBuffer());
  const { datosMensaje, trailers } = desempaquetarMarcosGrpcWeb(buffer);

  const estadoGrpc = trailers["grpc-status"] || respuesta.headers.get("grpc-status") || "0";
  if (estadoGrpc !== "0") {
    const mensajeGrpc = trailers["grpc-message"] || respuesta.headers.get("grpc-message") || "Error gRPC";
    throw new Error(decodeURIComponent(mensajeGrpc));
  }

  return datosMensaje;
}

export async function listarEventos(tokenAcceso: string): Promise<EventoDto[]> {
  const bytes = await invocarGrpcWeb(
    "/ticketera.v1.TicketeraService/ListarEventos",
    codificarSolicitudVacia(),
    tokenAcceso
  );
  return decodificarListarEventos(bytes);
}

export async function obtenerDisponibilidad(
  tokenAcceso: string,
  eventoId: string
): Promise<AsientoDto[]> {
  const bytes = await invocarGrpcWeb(
    "/ticketera.v1.TicketeraService/ObtenerDisponibilidad",
    codificarObtenerDisponibilidad(eventoId),
    tokenAcceso
  );
  return decodificarObtenerDisponibilidad(bytes).asientos;
}

export async function reservarAsiento(
  tokenAcceso: string,
  eventoId: string,
  asientoId: string,
  usuarioId: string
): Promise<ReservaDto> {
  const bytes = await invocarGrpcWeb(
    "/ticketera.v1.TicketeraService/ReservarAsiento",
    codificarReservarAsiento(eventoId, asientoId, usuarioId),
    tokenAcceso
  );
  return decodificarReservarAsiento(bytes);
}

export async function crearOrden(
  tokenAcceso: string,
  reservaId: string,
  usuarioId: string,
  metodoPago: string
): Promise<OrdenCreadaDto> {
  const bytes = await invocarGrpcWeb(
    "/ticketera.v1.TicketeraService/CrearOrden",
    codificarCrearOrden(reservaId, usuarioId, metodoPago),
    tokenAcceso
  );
  return decodificarCrearOrden(bytes);
}

export async function consultarOrden(
  tokenAcceso: string,
  ordenId: string
): Promise<OrdenDetalleDto> {
  const bytes = await invocarGrpcWeb(
    "/ticketera.v1.TicketeraService/ConsultarOrden",
    codificarConsultarOrden(ordenId),
    tokenAcceso
  );
  return decodificarConsultarOrden(bytes);
}

export async function validarBoleto(
  tokenAcceso: string,
  qrPayload: string,
  validadorId: string
): Promise<ValidacionBoletoDto> {
  const bytes = await invocarGrpcWeb(
    "/ticketera.v1.TicketeraService/ValidarBoleto",
    codificarValidarBoleto(qrPayload, validadorId),
    tokenAcceso
  );
  return decodificarValidarBoleto(bytes);
}
