import React from "react";
import { EventoDto } from "../grpc/codificadorProto";

interface PropiedadesVistaEventos {
  eventos: EventoDto[];
  cargando: boolean;
  alSeleccionarEvento: (evento: EventoDto) => void;
  alRecargar: () => void;
}

export const VistaEventos: React.FC<PropiedadesVistaEventos> = ({
  eventos,
  cargando,
  alSeleccionarEvento,
  alRecargar,
}) => {
  return (
    <section className="tarjeta">
      <div className="encabezado-seccion">
        <h2>Eventos disponibles</h2>
        <button className="boton-secundario" onClick={alRecargar} disabled={cargando}>
          {cargando ? "Cargando..." : "Actualizar"}
        </button>
      </div>

      {eventos.length === 0 && !cargando && (
        <p className="texto-apagado">No hay eventos disponibles en este momento.</p>
      )}

      <div className="lista-eventos">
        {eventos.map((evento) => (
          <article key={evento.eventoId} className="tarjeta-evento">
            <h3>{evento.nombre}</h3>
            <p className="detalle-evento">Lugar: {evento.lugar}</p>
            <p className="detalle-evento">
              Fecha: {new Date(evento.fechaIso).toLocaleString("es-GT")}
            </p>
            <div className="lista-zonas">
              {evento.zonas.map((zona) => (
                <span key={zona.zonaId} className="etiqueta-zona">
                  {zona.nombre}: Q{zona.precio.toFixed(2)}
                </span>
              ))}
            </div>
            <button
              className="boton-primario ancho-completo"
              onClick={() => alSeleccionarEvento(evento)}
            >
              Ver asientos
            </button>
          </article>
        ))}
      </div>
    </section>
  );
};
