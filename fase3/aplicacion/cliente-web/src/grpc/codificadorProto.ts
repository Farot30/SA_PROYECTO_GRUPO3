// Codificador y decodificador binario protobuf + marco gRPC-Web para TicketeraService.
// Evita dependencias de generacion en tiempo de build y mantiene compatibilidad exacta con ticketera.proto.

export interface ZonaDto {
  zonaId: string;
  nombre: string;
  precio: number;
}

export interface EventoDto {
  eventoId: string;
  nombre: string;
  lugar: string;
  fechaIso: string;
  zonas: ZonaDto[];
}

export interface AsientoDto {
  asientoId: string;
  zonaId: string;
  fila: string;
  numero: number;
  precio: number;
  estado: string;
}

export interface ReservaDto {
  reservaId: string;
  asientoId: string;
  estado: string;
  expiraEnIso: string;
}

export interface OrdenCreadaDto {
  ordenId: string;
  estado: string;
  total: number;
}

export interface OrdenDetalleDto {
  ordenId: string;
  reservaId: string;
  eventoId: string;
  asientoId: string;
  usuarioId: string;
  estado: string;
  total: number;
  motivoRechazo: string;
  boletoQr: string;
}

export interface ValidacionBoletoDto {
  valido: boolean;
  estado: string;
  boletoId: string;
  eventoId: string;
  asientoId: string;
  fila: string;
  numero: number;
  usadoEnIso: string;
  mensaje: string;
}

const codificadorTexto = new TextEncoder();
const decodificadorTexto = new TextDecoder();

function escribirVarint(destino: number[], valorInicial: number): void {
  let valor = valorInicial >>> 0;
  while (valor >= 0x80) {
    destino.push((valor & 0x7f) | 0x80);
    valor >>>= 7;
  }
  destino.push(valor);
}

function escribirCampoCadena(destino: number[], numeroCampo: number, valor: string): void {
  if (!valor) {
    return;
  }
  const bytes = codificadorTexto.encode(valor);
  escribirVarint(destino, (numeroCampo << 3) | 2);
  escribirVarint(destino, bytes.length);
  for (let i = 0; i < bytes.length; i++) {
    destino.push(bytes[i]);
  }
}

class LectorProto {
  private posicion = 0;

  constructor(private readonly datos: Uint8Array) {}

  quedanBytes(): boolean {
    return this.posicion < this.datos.length;
  }

  leerVarint(): number {
    let resultado = 0;
    let desplazamiento = 0;
    while (this.posicion < this.datos.length) {
      const byteActual = this.datos[this.posicion++];
      resultado |= (byteActual & 0x7f) << desplazamiento;
      if ((byteActual & 0x80) === 0) {
        return resultado >>> 0;
      }
      desplazamiento += 7;
    }
    throw new Error("Varint truncado en respuesta protobuf");
  }

  leerVarintConSigno(): number {
    return this.leerVarint() | 0;
  }

  leerDouble(): number {
    if (this.posicion + 8 > this.datos.length) {
      throw new Error("Double truncado en respuesta protobuf");
    }
    const vista = new DataView(
      this.datos.buffer,
      this.datos.byteOffset + this.posicion,
      8
    );
    this.posicion += 8;
    return vista.getFloat64(0, true);
  }

  leerBytes(): Uint8Array {
    const longitud = this.leerVarint();
    if (this.posicion + longitud > this.datos.length) {
      throw new Error("Bloque delimitado truncado en respuesta protobuf");
    }
    const segmento = this.datos.subarray(this.posicion, this.posicion + longitud);
    this.posicion += longitud;
    return segmento;
  }

  leerCadena(): string {
    return decodificadorTexto.decode(this.leerBytes());
  }

  saltarCampo(tipoCable: number): void {
    if (tipoCable === 0) {
      this.leerVarint();
      return;
    }
    if (tipoCable === 1) {
      this.posicion += 8;
      return;
    }
    if (tipoCable === 2) {
      const len = this.leerVarint();
      this.posicion += len;
      return;
    }
    if (tipoCable === 5) {
      this.posicion += 4;
      return;
    }
    throw new Error(`Tipo de cable protobuf no soportado: ${tipoCable}`);
  }
}

export function empaquetarMarcoGrpcWeb(mensaje: Uint8Array): Uint8Array {
  const marco = new Uint8Array(5 + mensaje.length);
  marco[0] = 0x00;
  const vista = new DataView(marco.buffer);
  vista.setUint32(1, mensaje.length, false);
  marco.set(mensaje, 5);
  return marco;
}

export function desempaquetarMarcosGrpcWeb(buffer: Uint8Array): {
  datosMensaje: Uint8Array;
  trailers: Record<string, string>;
} {
  let offset = 0;
  let datosMensaje: Uint8Array = new Uint8Array(0);
  const trailers: Record<string, string> = {};

  while (offset + 5 <= buffer.length) {
    const bandera = buffer[offset];
    const vista = new DataView(buffer.buffer, buffer.byteOffset + offset + 1, 4);
    const longitud = vista.getUint32(0, false);
    offset += 5;

    if (offset + longitud > buffer.length) {
      break;
    }
    const carga = buffer.subarray(offset, offset + longitud);
    offset += longitud;

    if ((bandera & 0x80) === 0) {
      datosMensaje = carga;
    } else {
      const textoTrailers = decodificadorTexto.decode(carga);
      for (const linea of textoTrailers.split(/\r?\n/)) {
        const indice = linea.indexOf(":");
        if (indice > 0) {
          const clave = linea.slice(0, indice).trim().toLowerCase();
          const valor = linea.slice(indice + 1).trim();
          trailers[clave] = valor;
        }
      }
    }
  }

  return { datosMensaje, trailers };
}

export function codificarSolicitudVacia(): Uint8Array {
  return new Uint8Array(0);
}

export function codificarObtenerDisponibilidad(eventoId: string): Uint8Array {
  const bytes: number[] = [];
  escribirCampoCadena(bytes, 1, eventoId);
  return new Uint8Array(bytes);
}

export function codificarReservarAsiento(
  eventoId: string,
  asientoId: string,
  usuarioId: string
): Uint8Array {
  const bytes: number[] = [];
  escribirCampoCadena(bytes, 1, eventoId);
  escribirCampoCadena(bytes, 2, asientoId);
  escribirCampoCadena(bytes, 3, usuarioId);
  return new Uint8Array(bytes);
}

export function codificarCrearOrden(
  reservaId: string,
  usuarioId: string,
  metodoPago: string
): Uint8Array {
  const bytes: number[] = [];
  escribirCampoCadena(bytes, 1, reservaId);
  escribirCampoCadena(bytes, 2, usuarioId);
  escribirCampoCadena(bytes, 3, metodoPago);
  return new Uint8Array(bytes);
}

export function codificarConsultarOrden(ordenId: string): Uint8Array {
  const bytes: number[] = [];
  escribirCampoCadena(bytes, 1, ordenId);
  return new Uint8Array(bytes);
}

export function codificarValidarBoleto(
  qrPayload: string,
  validadorId: string
): Uint8Array {
  const bytes: number[] = [];
  escribirCampoCadena(bytes, 1, qrPayload);
  escribirCampoCadena(bytes, 2, validadorId);
  return new Uint8Array(bytes);
}

function decodificarZona(bytes: Uint8Array): ZonaDto {
  const lector = new LectorProto(bytes);
  const zona: ZonaDto = { zonaId: "", nombre: "", precio: 0 };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      zona.zonaId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      zona.nombre = lector.leerCadena();
    } else if (campo === 3 && tipo === 1) {
      zona.precio = lector.leerDouble();
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return zona;
}

function decodificarEvento(bytes: Uint8Array): EventoDto {
  const lector = new LectorProto(bytes);
  const evento: EventoDto = {
    eventoId: "",
    nombre: "",
    lugar: "",
    fechaIso: "",
    zonas: [],
  };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      evento.eventoId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      evento.nombre = lector.leerCadena();
    } else if (campo === 3 && tipo === 2) {
      evento.lugar = lector.leerCadena();
    } else if (campo === 4 && tipo === 2) {
      evento.fechaIso = lector.leerCadena();
    } else if (campo === 5 && tipo === 2) {
      evento.zonas.push(decodificarZona(lector.leerBytes()));
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return evento;
}

export function decodificarListarEventos(bytes: Uint8Array): EventoDto[] {
  const lector = new LectorProto(bytes);
  const eventos: EventoDto[] = [];
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      eventos.push(decodificarEvento(lector.leerBytes()));
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return eventos;
}

function decodificarAsiento(bytes: Uint8Array): AsientoDto {
  const lector = new LectorProto(bytes);
  const asiento: AsientoDto = {
    asientoId: "",
    zonaId: "",
    fila: "",
    numero: 0,
    precio: 0,
    estado: "",
  };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      asiento.asientoId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      asiento.zonaId = lector.leerCadena();
    } else if (campo === 3 && tipo === 2) {
      asiento.fila = lector.leerCadena();
    } else if (campo === 4 && tipo === 0) {
      asiento.numero = lector.leerVarintConSigno();
    } else if (campo === 5 && tipo === 1) {
      asiento.precio = lector.leerDouble();
    } else if (campo === 6 && tipo === 2) {
      asiento.estado = lector.leerCadena();
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return asiento;
}

export function decodificarObtenerDisponibilidad(bytes: Uint8Array): {
  eventoId: string;
  asientos: AsientoDto[];
} {
  const lector = new LectorProto(bytes);
  let eventoId = "";
  const asientos: AsientoDto[] = [];
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      eventoId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      asientos.push(decodificarAsiento(lector.leerBytes()));
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return { eventoId, asientos };
}

export function decodificarReservarAsiento(bytes: Uint8Array): ReservaDto {
  const lector = new LectorProto(bytes);
  const reserva: ReservaDto = {
    reservaId: "",
    asientoId: "",
    estado: "",
    expiraEnIso: "",
  };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      reserva.reservaId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      reserva.asientoId = lector.leerCadena();
    } else if (campo === 3 && tipo === 2) {
      reserva.estado = lector.leerCadena();
    } else if (campo === 4 && tipo === 2) {
      reserva.expiraEnIso = lector.leerCadena();
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return reserva;
}

export function decodificarCrearOrden(bytes: Uint8Array): OrdenCreadaDto {
  const lector = new LectorProto(bytes);
  const orden: OrdenCreadaDto = { ordenId: "", estado: "", total: 0 };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      orden.ordenId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      orden.estado = lector.leerCadena();
    } else if (campo === 3 && tipo === 1) {
      orden.total = lector.leerDouble();
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return orden;
}

export function decodificarConsultarOrden(bytes: Uint8Array): OrdenDetalleDto {
  const lector = new LectorProto(bytes);
  const orden: OrdenDetalleDto = {
    ordenId: "",
    reservaId: "",
    eventoId: "",
    asientoId: "",
    usuarioId: "",
    estado: "",
    total: 0,
    motivoRechazo: "",
    boletoQr: "",
  };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 2) {
      orden.ordenId = lector.leerCadena();
    } else if (campo === 2 && tipo === 2) {
      orden.reservaId = lector.leerCadena();
    } else if (campo === 3 && tipo === 2) {
      orden.eventoId = lector.leerCadena();
    } else if (campo === 4 && tipo === 2) {
      orden.asientoId = lector.leerCadena();
    } else if (campo === 5 && tipo === 2) {
      orden.usuarioId = lector.leerCadena();
    } else if (campo === 6 && tipo === 2) {
      orden.estado = lector.leerCadena();
    } else if (campo === 7 && tipo === 1) {
      orden.total = lector.leerDouble();
    } else if (campo === 8 && tipo === 2) {
      orden.motivoRechazo = lector.leerCadena();
    } else if (campo === 9 && tipo === 2) {
      orden.boletoQr = lector.leerCadena();
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return orden;
}

export function decodificarValidarBoleto(bytes: Uint8Array): ValidacionBoletoDto {
  const lector = new LectorProto(bytes);
  const res: ValidacionBoletoDto = {
    valido: false,
    estado: "",
    boletoId: "",
    eventoId: "",
    asientoId: "",
    fila: "",
    numero: 0,
    usadoEnIso: "",
    mensaje: "",
  };
  while (lector.quedanBytes()) {
    const tag = lector.leerVarint();
    const campo = tag >>> 3;
    const tipo = tag & 0x07;
    if (campo === 1 && tipo === 0) {
      res.valido = lector.leerVarint() !== 0;
    } else if (campo === 2 && tipo === 2) {
      res.estado = lector.leerCadena();
    } else if (campo === 3 && tipo === 2) {
      res.boletoId = lector.leerCadena();
    } else if (campo === 4 && tipo === 2) {
      res.eventoId = lector.leerCadena();
    } else if (campo === 5 && tipo === 2) {
      res.asientoId = lector.leerCadena();
    } else if (campo === 6 && tipo === 2) {
      res.fila = lector.leerCadena();
    } else if (campo === 7 && tipo === 0) {
      res.numero = lector.leerVarintConSigno();
    } else if (campo === 8 && tipo === 2) {
      res.usadoEnIso = lector.leerCadena();
    } else if (campo === 9 && tipo === 2) {
      res.mensaje = lector.leerCadena();
    } else {
      lector.saltarCampo(tipo);
    }
  }
  return res;
}
