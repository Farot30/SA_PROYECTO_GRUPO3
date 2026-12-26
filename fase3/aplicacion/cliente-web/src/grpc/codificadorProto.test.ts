import { describe, expect, it } from "vitest";
import {
  codificarCrearOrden,
  codificarReservarAsiento,
  codificarValidarBoleto,
  decodificarValidarBoleto,
  desempaquetarMarcosGrpcWeb,
  empaquetarMarcoGrpcWeb,
} from "./codificadorProto";

describe("codificadorProto", () => {
  it("empaqueta y desempaqueta un marco gRPC-Web con trailers", () => {
    const carga = codificarValidarBoleto("TICKET|123|ORD:1", "staff1");
    const marco = empaquetarMarcoGrpcWeb(carga);
    expect(marco[0]).toBe(0);
    expect(marco.length).toBe(5 + carga.length);

    const textoTrailers = new TextEncoder().encode("grpc-status: 0\r\ngrpc-message: ok\r\n");
    const marcoTrailers = new Uint8Array(5 + textoTrailers.length);
    marcoTrailers[0] = 0x80;
    new DataView(marcoTrailers.buffer).setUint32(1, textoTrailers.length, false);
    marcoTrailers.set(textoTrailers, 5);

    const combinado = new Uint8Array(marco.length + marcoTrailers.length);
    combinado.set(marco, 0);
    combinado.set(marcoTrailers, marco.length);

    const { datosMensaje, trailers } = desempaquetarMarcosGrpcWeb(combinado);
    expect(datosMensaje).toEqual(carga);
    expect(trailers["grpc-status"]).toBe("0");
    expect(trailers["grpc-message"]).toBe("ok");
  });

  it("codifica ReservarAsiento y CrearOrden con campos esperados", () => {
    const reserva = codificarReservarAsiento("evt-1", "ast-1", "comprador1");
    expect(reserva.length).toBeGreaterThan(10);

    const orden = codificarCrearOrden("res-1", "comprador1", "TARJETA_CREDITO");
    expect(orden.length).toBeGreaterThan(15);
  });

  it("decodifica respuesta ValidarBoleto", () => {
    const texto = new TextEncoder();
    const estadoBytes = texto.encode("VALIDADO");
    const mensajeBytes = texto.encode("Boleto validado");
    const bytes = new Uint8Array([
      0x08, 0x01,
      0x12, estadoBytes.length, ...estadoBytes,
      0x38, 12,
      0x4a, mensajeBytes.length, ...mensajeBytes,
    ]);

    const resultado = decodificarValidarBoleto(bytes);
    expect(resultado.valido).toBe(true);
    expect(resultado.estado).toBe("VALIDADO");
    expect(resultado.numero).toBe(12);
    expect(resultado.mensaje).toBe("Boleto validado");
  });
});
