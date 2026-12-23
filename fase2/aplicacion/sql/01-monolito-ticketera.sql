-- =============================================================================
-- Base de datos del Monolito vivo: ticketera
-- Esquemas retenidos: catalogo, ordenes, notificaciones
-- (inventario y pagos fueron extraídos a inventario_db y pagos_db)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS catalogo;
CREATE SCHEMA IF NOT EXISTS ordenes;
CREATE SCHEMA IF NOT EXISTS notificaciones;

-- -----------------------------------------------------------------------------
-- Esquema: catalogo
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS catalogo.eventos (
    id          VARCHAR(64) PRIMARY KEY,
    nombre      VARCHAR(255) NOT NULL,
    lugar       VARCHAR(255) NOT NULL,
    fecha       TIMESTAMPTZ NOT NULL,
    creado_en   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS catalogo.zonas (
    id          VARCHAR(64) PRIMARY KEY,
    evento_id   VARCHAR(64) NOT NULL REFERENCES catalogo.eventos(id) ON DELETE CASCADE,
    nombre      VARCHAR(100) NOT NULL,
    precio      NUMERIC(10, 2) NOT NULL CHECK (precio >= 0)
);

CREATE INDEX IF NOT EXISTS idx_catalogo_zonas_evento ON catalogo.zonas(evento_id);

-- -----------------------------------------------------------------------------
-- Esquema: ordenes
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS ordenes.ordenes (
    id              VARCHAR(64) PRIMARY KEY,
    reserva_id      VARCHAR(64) NOT NULL,
    evento_id       VARCHAR(64) NOT NULL,
    asiento_id      VARCHAR(64) NOT NULL,
    usuario_id      VARCHAR(128) NOT NULL,
    metodo_pago     VARCHAR(64) NOT NULL,
    total           NUMERIC(10, 2) NOT NULL CHECK (total >= 0),
    estado          VARCHAR(32) NOT NULL DEFAULT 'PENDIENTE_PAGO'
                        CHECK (estado IN ('PENDIENTE_PAGO', 'COMPLETADA', 'CANCELADA')),
    motivo_rechazo  VARCHAR(128) NOT NULL DEFAULT '',
    boleto_qr       TEXT NOT NULL DEFAULT '',
    creado_en       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    actualizado_en  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ordenes_usuario ON ordenes.ordenes(usuario_id);
CREATE INDEX IF NOT EXISTS idx_ordenes_pendientes ON ordenes.ordenes(estado, creado_en);

CREATE TABLE IF NOT EXISTS ordenes.outbox (
    id              VARCHAR(64) PRIMARY KEY,
    aggregate_type  VARCHAR(64) NOT NULL,
    aggregate_id    VARCHAR(64) NOT NULL,
    event_type      VARCHAR(64) NOT NULL,
    topic           VARCHAR(128) NOT NULL,
    payload         JSONB NOT NULL,
    correlation_id  VARCHAR(128) NOT NULL DEFAULT '',
    published       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_ordenes_outbox_unpublished ON ordenes.outbox(published, created_at);

-- -----------------------------------------------------------------------------
-- Esquema: notificaciones
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notificaciones.boletos (
    id           VARCHAR(64) PRIMARY KEY,
    orden_id     VARCHAR(64) NOT NULL UNIQUE,
    evento_id    VARCHAR(64) NOT NULL,
    asiento_id   VARCHAR(64) NOT NULL,
    fila         VARCHAR(16) NOT NULL,
    numero       INT NOT NULL,
    zona_id      VARCHAR(64) NOT NULL,
    qr_payload   TEXT NOT NULL,
    emitido_en   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    usado        BOOLEAN NOT NULL DEFAULT FALSE,
    usado_en     TIMESTAMPTZ NULL,
    validado_por VARCHAR(128) NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_boletos_qr_payload ON notificaciones.boletos(qr_payload);

CREATE TABLE IF NOT EXISTS notificaciones.outbox (
    id              VARCHAR(64) PRIMARY KEY,
    aggregate_type  VARCHAR(64) NOT NULL,
    aggregate_id    VARCHAR(64) NOT NULL,
    event_type      VARCHAR(64) NOT NULL,
    topic           VARCHAR(128) NOT NULL,
    payload         JSONB NOT NULL,
    correlation_id  VARCHAR(128) NOT NULL DEFAULT '',
    published       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_notificaciones_outbox_unpublished ON notificaciones.outbox(published, created_at);

-- -----------------------------------------------------------------------------
-- Datos semilla: Fase 1 + Evento Venta Flash (1,000 asientos en inventario_db)
-- -----------------------------------------------------------------------------
INSERT INTO catalogo.eventos (id, nombre, lugar, fecha) VALUES
    ('evt-estadio-2026', 'Concierto Sinfónico Estadio 2026', 'Estadio Nacional Doroteo Guamuch Flores', '2026-12-20T20:00:00Z'),
    ('evt-flash-2026', 'Venta Flash Estadio 2026', 'Estadio Nacional Doroteo Guamuch Flores', '2026-12-28T20:00:00Z')
ON CONFLICT (id) DO NOTHING;

INSERT INTO catalogo.zonas (id, evento_id, nombre, precio) VALUES
    ('zona-vip', 'evt-estadio-2026', 'VIP Gramilla', 1200.00),
    ('zona-tribuna', 'evt-estadio-2026', 'Tribuna Numerada', 650.00),
    ('zona-flash-general', 'evt-flash-2026', 'General Venta Flash', 500.00)
ON CONFLICT (id) DO NOTHING;
