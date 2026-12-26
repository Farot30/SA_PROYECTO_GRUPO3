import React, { useMemo, useState } from "react";
import { AsientoDto, EventoDto } from "../grpc/codificadorProto";

interface PropiedadesVistaAsientos {
  evento: EventoDto;
  asientos: AsientoDto[];
  cargando: boolean;
  alReservar: (asiento: AsientoDto) => void;
  alVolver: () => void;
}

export const VistaAsientos: React.FC<PropiedadesVistaAsientos> = ({
  evento,
  asientos,
  cargando,
  alReservar,
  alVolver,
}) => {
  const [zonaFiltro, setZonaFiltro] = useState<string>("TODAS");
  const [asientoElegido, setAsientoElegido] = useState<AsientoDto | null>(null);

  const zonasDisponibles = useMemo(() => {
    const mapa = new Map<string, string>();
    for (const zona of evento.zonas) {
      mapa.set(zona.zonaId, zona.nombre);
    }
    return mapa;
  }, [evento.zonas]);

  const asientosFiltrados = useMemo(() => {
    if (zonaFiltro === "TODAS") {
      return asientos;
    }
    return asientos.filter((a) => a.zonaId === zonaFiltro);
  }, [asientos, zonaFiltro]);

  const conteoDisponibles = useMemo(
    () => asientosFiltrados.filter((a) => a.estado === "DISPONIBLE").length,
    [asientosFiltrados]
  );

  return (
    <section className="tarjeta">
      <div className="encabezado-seccion">
        <button className="boton-secundario" onClick={alVolver}>
          Volver
        </button>
        <h2>{evento.nombre}</h2>
      </div>

      <div className="filtros-zona">
        <label htmlFor="selector-zona">Filtrar por zona:</label>
        <select
          id="selector-zona"
          value={zonaFiltro}
          onChange={(e) => {
            setZonaFiltro(e.target.value);
            setAsientoElegido(null);
          }}
        >
          <option value="TODAS">Todas las zonas</option>
          {evento.zonas.map((z) => (
            <option key={z.zonaId} value={z.zonaId}>
              {z.nombre} - Q{z.precio.toFixed(2)}
            </option>
          ))}
        </select>
        <p className="texto-apagado">Disponibles: {conteoDisponibles}</p>
      </div>

      <div className="leyenda-asientos">
        <span className="leyenda-item disponible">Disponible</span>
        <span className="leyenda-item reservado">Reservado</span>
        <span className="leyenda-item vendido">Vendido</span>
      </div>

      <div className="cuadricula-asientos">
        {asientosFiltrados.slice(0, 120).map((asiento) => {
          const esDisponible = asiento.estado === "DISPONIBLE";
          const estaSeleccionado = asientoElegido?.asientoId === asiento.asientoId;
          const claseEstado =
            asiento.estado === "DISPONIBLE"
              ? "asiento-disponible"
              : asiento.estado === "RESERVADO"
              ? "asiento-reservado"
              : "asiento-vendido";

          return (
            <button
              key={asiento.asientoId}
              type="button"
              disabled={!esDisponible || cargando}
              onClick={() => setAsientoElegido(asiento)}
              className={`boton-asiento ${claseEstado} ${estaSeleccionado ? "asiento-seleccionado" : ""}`}
              title={`${zonasDisponibles.get(asiento.zonaId) || asiento.zonaId} Fila ${asiento.fila}-${asiento.numero}`}
            >
              {asiento.fila}-{asiento.numero}
            </button>
          );
        })}
      </div>

      {asientoElegido && (
        <div className="panel-confirmacion">
          <p>
            Asiento elegido: <strong>Fila {asientoElegido.fila} - {asientoElegido.numero}</strong> por{" "}
            <strong>Q{asientoElegido.precio.toFixed(2)}</strong>
          </p>
          <button
            className="boton-primario ancho-completo"
            disabled={cargando}
            onClick={() => alReservar(asientoElegido)}
          >
            {cargando ? "Reservando..." : "Reservar asiento"}
          </button>
        </div>
      )}
    </section>
  );
};
