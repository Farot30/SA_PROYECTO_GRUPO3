import React, { useEffect, useRef, useState } from "react";
import { Html5Qrcode } from "html5-qrcode";
import { ValidacionBoletoDto } from "../grpc/codificadorProto";

interface PropiedadesVistaValidador {
  cargando: boolean;
  resultado: ValidacionBoletoDto | null;
  alValidarCodigo: (codigoQr: string) => Promise<void>;
}

export const VistaValidador: React.FC<PropiedadesVistaValidador> = ({
  cargando,
  resultado,
  alValidarCodigo,
}) => {
  const [codigoManual, setCodigoManual] = useState("");
  const [camaraActiva, setCamaraActiva] = useState(false);
  const [errorCamara, setErrorCamara] = useState("");
  const escanerRef = useRef<Html5Qrcode | null>(null);

  const detenerCamara = async () => {
    if (escanerRef.current) {
      try {
        await escanerRef.current.stop();
        escanerRef.current.clear();
      } catch {
        // Ignorar errores al liberar camara ya cerrada
      }
      escanerRef.current = null;
    }
    setCamaraActiva(false);
  };

  useEffect(() => {
    return () => {
      void detenerCamara();
    };
  }, []);

  const iniciarCamara = async () => {
    setErrorCamara("");
    try {
      const escaner = new Html5Qrcode("lector-qr-camara");
      escanerRef.current = escaner;
      setCamaraActiva(true);
      await escaner.start(
        { facingMode: "environment" },
        { fps: 10, qrbox: { width: 240, height: 240 } },
        async (textoDecodificado) => {
          await detenerCamara();
          setCodigoManual(textoDecodificado);
          await alValidarCodigo(textoDecodificado);
        },
        () => {}
      );
    } catch (err) {
      setCamaraActiva(false);
      setErrorCamara(err instanceof Error ? err.message : "No se pudo abrir la camara");
    }
  };

  const manejarEnvioManual = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!codigoManual.trim()) {
      return;
    }
    await alValidarCodigo(codigoManual.trim());
  };

  return (
    <section className="tarjeta">
      <h2>Validacion en entrada</h2>
      <p className="texto-apagado">
        Escanee el codigo QR del comprador o ingrese el contenido manualmente. Un segundo escaneo se rechaza automaticamente.
      </p>

      <div className="controles-camara">
        {!camaraActiva ? (
          <button
            type="button"
            className="boton-primario ancho-completo"
            onClick={() => void iniciarCamara()}
            disabled={cargando}
          >
            Escanear QR con camara
          </button>
        ) : (
          <button
            type="button"
            className="boton-peligro ancho-completo"
            onClick={() => void detenerCamara()}
          >
            Detener camara
          </button>
        )}
      </div>

      <div id="lector-qr-camara" className={camaraActiva ? "visor-camara" : "oculto"} />
      {errorCamara && <p className="mensaje-error">{errorCamara}</p>}

      <form onSubmit={(e) => void manejarEnvioManual(e)} className="formulario-validador">
        <label htmlFor="campo-qr">Codigo o ID de boleto:</label>
        <input
          id="campo-qr"
          type="text"
          value={codigoManual}
          onChange={(e) => setCodigoManual(e.target.value)}
          placeholder="TICKET|..."
          disabled={cargando}
        />
        <button
          type="submit"
          className="boton-secundario ancho-completo"
          disabled={cargando || !codigoManual.trim()}
        >
          {cargando ? "Validando..." : "Validar codigo"}
        </button>
      </form>

      {resultado && (
        <div
          className={`resultado-validacion ${
            resultado.estado === "VALIDADO"
              ? "resultado-valido"
              : resultado.estado === "YA_USADO"
              ? "resultado-usado"
              : "resultado-no-encontrado"
          }`}
        >
          <h3>Estado: {resultado.estado}</h3>
          <p>{resultado.mensaje}</p>
          {resultado.boletoId && (
            <div className="detalle-validacion">
              <p>Boleto: {resultado.boletoId}</p>
              <p>Evento: {resultado.eventoId}</p>
              <p>Asiento: Fila {resultado.fila} - {resultado.numero}</p>
              {resultado.usadoEnIso && (
                <p>Usado en: {new Date(resultado.usadoEnIso).toLocaleString("es-GT")}</p>
              )}
            </div>
          )}
        </div>
      )}
    </section>
  );
};
