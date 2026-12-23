import React, { useEffect, useState } from "react";
import QRCode from "qrcode";
import { AsientoDto, EventoDto, OrdenDetalleDto, ReservaDto } from "../grpc/codificadorProto";

interface PropiedadesVistaPago {
  evento: EventoDto;
  asiento: AsientoDto;
  reserva: ReservaDto;
  ordenDetalle: OrdenDetalleDto | null;
  cargando: boolean;
  alPagar: (metodoPago: string) => void;
  alConsultarEstado: (ordenId: string) => void;
  alNuevaCompra: () => void;
}

export const VistaPago: React.FC<PropiedadesVistaPago> = ({
  evento,
  asiento,
  reserva,
  ordenDetalle,
  cargando,
  alPagar,
  alConsultarEstado,
  alNuevaCompra,
}) => {
  const [metodoPago, setMetodoPago] = useState<string>("TARJETA_CREDITO");
  const [imagenQr, setImagenQr] = useState<string>("");

  useEffect(() => {
    if (!ordenDetalle?.boletoQr) {
      setImagenQr("");
      return;
    }
    QRCode.toDataURL(ordenDetalle.boletoQr, { width: 260, margin: 2 })
      .then((url) => setImagenQr(url))
      .catch(() => setImagenQr(""));
  }, [ordenDetalle?.boletoQr]);

  useEffect(() => {
    if (!ordenDetalle || ordenDetalle.estado !== "PENDIENTE_PAGO") {
      return;
    }
    const temporizador = window.setInterval(() => {
      alConsultarEstado(ordenDetalle.ordenId);
    }, 1500);
    return () => window.clearInterval(temporizador);
  }, [ordenDetalle, alConsultarEstado]);

  return (
    <section className="tarjeta">
      <h2>Pago y Boleto QR</h2>
      <div className="resumen-compra">
        <p><strong>Evento:</strong> {evento.nombre}</p>
        <p><strong>Asiento:</strong> Fila {asiento.fila} numero {asiento.numero}</p>
        <p><strong>Total:</strong> Q{asiento.precio.toFixed(2)}</p>
        <p><strong>Reserva:</strong> {reserva.reservaId}</p>
      </div>

      {!ordenDetalle && (
        <div className="formulario-pago">
          <label htmlFor="metodo-pago">Metodo de pago:</label>
          <select
            id="metodo-pago"
            value={metodoPago}
            onChange={(e) => setMetodoPago(e.target.value)}
            disabled={cargando}
          >
            <option value="TARJETA_CREDITO">Tarjeta de credito</option>
            <option value="TARJETA_SIN_FONDOS">Tarjeta sin fondos - prueba rechazo</option>
          </select>
          <button
            className="boton-primario ancho-completo"
            onClick={() => alPagar(metodoPago)}
            disabled={cargando}
          >
            {cargando ? "Procesando orden..." : "Confirmar y pagar"}
          </button>
        </div>
      )}

      {ordenDetalle && ordenDetalle.estado === "PENDIENTE_PAGO" && (
        <div className="estado-pendiente">
          <p>Procesando pago de orden {ordenDetalle.ordenId}...</p>
          <button
            className="boton-secundario ancho-completo"
            onClick={() => alConsultarEstado(ordenDetalle.ordenId)}
          >
            Consultar estado ahora
          </button>
        </div>
      )}

      {ordenDetalle && ordenDetalle.estado === "COMPLETADA" && (
        <div className="boleto-listo">
          <h3>Boleto emitido</h3>
          {imagenQr && (
            <div className="contenedor-qr">
              <img src={imagenQr} alt="Codigo QR del boleto" className="imagen-qr" />
            </div>
          )}
          <p className="codigo-qr-texto">{ordenDetalle.boletoQr}</p>
          <button className="boton-primario ancho-completo" onClick={alNuevaCompra}>
            Comprar otro boleto
          </button>
        </div>
      )}

      {ordenDetalle && ordenDetalle.estado === "CANCELADA" && (
        <div className="estado-rechazado">
          <h3>Pago rechazado</h3>
          <p>Motivo: {ordenDetalle.motivoRechazo || "Pago no autorizado"}</p>
          <button className="boton-primario ancho-completo" onClick={alNuevaCompra}>
            Volver a eventos
          </button>
        </div>
      )}
    </section>
  );
};
