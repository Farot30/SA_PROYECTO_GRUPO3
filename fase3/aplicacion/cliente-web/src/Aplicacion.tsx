import React, { useCallback, useEffect, useState } from "react";
import {
  cerrarSesionPkce,
  iniciarSesionPkce,
  procesarRetornoPkce,
  SesionUsuario,
  tieneRolPersonal,
} from "./autenticacion/pkce";
import {
  consultarOrden,
  crearOrden,
  listarEventos,
  obtenerDisponibilidad,
  reservarAsiento,
  validarBoleto,
} from "./grpc/clienteTicketera";
import {
  AsientoDto,
  EventoDto,
  OrdenDetalleDto,
  ReservaDto,
  ValidacionBoletoDto,
} from "./grpc/codificadorProto";
import { VistaAsientos } from "./vistas/VistaAsientos";
import { VistaEventos } from "./vistas/VistaEventos";
import { VistaPago } from "./vistas/VistaPago";
import { VistaValidador } from "./vistas/VistaValidador";

type Pestana = "COMPRAR" | "VALIDAR";

export const Aplicacion: React.FC = () => {
  const [sesion, setSesion] = useState<SesionUsuario | null>(null);
  const [inicializando, setInicializando] = useState(true);
  const [pestana, setPestana] = useState<Pestana>("COMPRAR");
  const [cargando, setCargando] = useState(false);
  const [error, setError] = useState("");

  const [eventos, setEventos] = useState<EventoDto[]>([]);
  const [eventoActual, setEventoActual] = useState<EventoDto | null>(null);
  const [asientos, setAsientos] = useState<AsientoDto[]>([]);
  const [asientoActual, setAsientoActual] = useState<AsientoDto | null>(null);
  const [reservaActual, setReservaActual] = useState<ReservaDto | null>(null);
  const [ordenDetalle, setOrdenDetalle] = useState<OrdenDetalleDto | null>(null);
  const [resultadoValidacion, setResultadoValidacion] = useState<ValidacionBoletoDto | null>(null);

  const cargarEventos = useCallback(async (token: string) => {
    setCargando(true);
    setError("");
    try {
      const lista = await listarEventos(token);
      setEventos(lista);
    } catch (err) {
      setError(err instanceof Error ? err.message : "No se pudieron cargar los eventos");
    } finally {
      setCargando(false);
    }
  }, []);

  useEffect(() => {
    procesarRetornoPkce()
      .then((s) => {
        setSesion(s);
        if (s) {
          if (tieneRolPersonal(s) && !s.roles.includes("comprador")) {
            setPestana("VALIDAR");
          }
          void cargarEventos(s.tokenAcceso);
        }
      })
      .catch((err) => {
        setError(err instanceof Error ? err.message : "Error de autenticacion");
      })
      .finally(() => setInicializando(false));
  }, [cargarEventos]);

  const manejarSeleccionEvento = async (evento: EventoDto) => {
    if (!sesion) return;
    setCargando(true);
    setError("");
    try {
      const lista = await obtenerDisponibilidad(sesion.tokenAcceso, evento.eventoId);
      setEventoActual(evento);
      setAsientos(lista);
      setAsientoActual(null);
      setReservaActual(null);
      setOrdenDetalle(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Error consultando disponibilidad");
    } finally {
      setCargando(false);
    }
  };

  const manejarReservar = async (asiento: AsientoDto) => {
    if (!sesion || !eventoActual) return;
    setCargando(true);
    setError("");
    try {
      const reserva = await reservarAsiento(
        sesion.tokenAcceso,
        eventoActual.eventoId,
        asiento.asientoId,
        sesion.usuario
      );
      setAsientoActual(asiento);
      setReservaActual(reserva);
      setOrdenDetalle(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "No se pudo reservar el asiento");
    } finally {
      setCargando(false);
    }
  };

  const manejarPagar = async (metodoPago: string) => {
    if (!sesion || !reservaActual) return;
    setCargando(true);
    setError("");
    try {
      const orden = await crearOrden(
        sesion.tokenAcceso,
        reservaActual.reservaId,
        sesion.usuario,
        metodoPago
      );
      const detalle = await consultarOrden(sesion.tokenAcceso, orden.ordenId);
      setOrdenDetalle(detalle);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Error procesando pago");
    } finally {
      setCargando(false);
    }
  };

  const manejarConsultarEstado = useCallback(
    async (ordenId: string) => {
      if (!sesion) return;
      try {
        const detalle = await consultarOrden(sesion.tokenAcceso, ordenId);
        setOrdenDetalle(detalle);
      } catch {
        // El siguiente ciclo de sondeo reintentara la consulta
      }
    },
    [sesion]
  );

  const manejarValidarQr = async (codigoQr: string) => {
    if (!sesion) return;
    setCargando(true);
    setError("");
    try {
      const res = await validarBoleto(sesion.tokenAcceso, codigoQr, sesion.usuario);
      setResultadoValidacion(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Error validando boleto");
    } finally {
      setCargando(false);
    }
  };

  const reiniciarCompra = () => {
    setEventoActual(null);
    setAsientoActual(null);
    setReservaActual(null);
    setOrdenDetalle(null);
    if (sesion) {
      void cargarEventos(sesion.tokenAcceso);
    }
  };

  if (inicializando) {
    return (
      <main className="contenedor">
        <div className="tarjeta">Iniciando aplicacion...</div>
      </main>
    );
  }

  return (
    <div className="marco-app">
      <header className="barra-superior">
        <div>
          <h1>Ticketera</h1>
          <span className="subtitulo">Produccion GCP - Fase 3</span>
        </div>
        {sesion ? (
          <div className="usuario-barra">
            <span>{sesion.usuario}</span>
            <button className="boton-secundario" onClick={cerrarSesionPkce}>
              Salir
            </button>
          </div>
        ) : (
          <button className="boton-primario" onClick={() => void iniciarSesionPkce()}>
            Iniciar sesion
          </button>
        )}
      </header>

      <main className="contenedor">
        {error && <div className="alerta-error">{error}</div>}

        {!sesion ? (
          <section className="tarjeta bienvenida">
            <h2>Compra tus boletos desde el celular</h2>
            <p className="texto-apagado">
              Inicia sesion con Keycloak usando Authorization Code y PKCE para elegir tu asiento, pagar y obtener tu boleto con codigo QR.
            </p>
            <button
              className="boton-primario ancho-completo"
              onClick={() => void iniciarSesionPkce()}
            >
              Ingresar con Keycloak
            </button>
          </section>
        ) : (
          <>
            {tieneRolPersonal(sesion) && (
              <nav className="pestanas">
                <button
                  className={`pestana ${pestana === "COMPRAR" ? "pestana-activa" : ""}`}
                  onClick={() => setPestana("COMPRAR")}
                >
                  Comprar boletos
                </button>
                <button
                  className={`pestana ${pestana === "VALIDAR" ? "pestana-activa" : ""}`}
                  onClick={() => setPestana("VALIDAR")}
                >
                  Validar entrada QR
                </button>
              </nav>
            )}

            {pestana === "VALIDAR" ? (
              <VistaValidador
                cargando={cargando}
                resultado={resultadoValidacion}
                alValidarCodigo={manejarValidarQr}
              />
            ) : reservaActual && eventoActual && asientoActual ? (
              <VistaPago
                evento={eventoActual}
                asiento={asientoActual}
                reserva={reservaActual}
                ordenDetalle={ordenDetalle}
                cargando={cargando}
                alPagar={manejarPagar}
                alConsultarEstado={manejarConsultarEstado}
                alNuevaCompra={reiniciarCompra}
              />
            ) : eventoActual ? (
              <VistaAsientos
                evento={eventoActual}
                asientos={asientos}
                cargando={cargando}
                alReservar={manejarReservar}
                alVolver={() => setEventoActual(null)}
              />
            ) : (
              <VistaEventos
                eventos={eventos}
                cargando={cargando}
                alSeleccionarEvento={manejarSeleccionEvento}
                alRecargar={() => void cargarEventos(sesion.tokenAcceso)}
              />
            )}
          </>
        )}
      </main>
    </div>
  );
};
