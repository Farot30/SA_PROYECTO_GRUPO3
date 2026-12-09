-- =============================================================================
-- Tablas por esquema independiente (sin llaves foráneas entre esquemas)
-- Variante de dominio: Estadio con Asientos Numerados
-- =============================================================================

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
-- Esquema: inventario
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS inventario.asientos (
    id              VARCHAR(64) PRIMARY KEY,
    evento_id       VARCHAR(64) NOT NULL,
    zona_id         VARCHAR(64) NOT NULL,
    fila            VARCHAR(16) NOT NULL,
    numero          INT NOT NULL,
    precio          NUMERIC(10, 2) NOT NULL CHECK (precio >= 0),
    estado          VARCHAR(20) NOT NULL DEFAULT 'DISPONIBLE'
                        CHECK (estado IN ('DISPONIBLE', 'RESERVADO', 'VENDIDO')),
    version         BIGINT NOT NULL DEFAULT 1,
    reservado_hasta TIMESTAMPTZ NULL,
    UNIQUE (evento_id, zona_id, fila, numero)
);

CREATE INDEX IF NOT EXISTS idx_inventario_asientos_evento ON inventario.asientos(evento_id);

CREATE TABLE IF NOT EXISTS inventario.reservas (
    id          VARCHAR(64) PRIMARY KEY,
    evento_id   VARCHAR(64) NOT NULL,
    asiento_id  VARCHAR(64) NOT NULL REFERENCES inventario.asientos(id),
    zona_id     VARCHAR(64) NOT NULL,
    fila        VARCHAR(16) NOT NULL,
    numero      INT NOT NULL,
    precio      NUMERIC(10, 2) NOT NULL,
    usuario_id  VARCHAR(128) NOT NULL,
    estado      VARCHAR(20) NOT NULL DEFAULT 'ACTIVA'
                    CHECK (estado IN ('ACTIVA', 'CONFIRMADA', 'EXPIRADA', 'CANCELADA')),
    expira_en   TIMESTAMPTZ NOT NULL,
    creado_en   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_inventario_reservas_asiento ON inventario.reservas(asiento_id);

CREATE TABLE IF NOT EXISTS inventario.outbox (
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

CREATE INDEX IF NOT EXISTS idx_inventario_outbox_unpublished ON inventario.outbox(published, created_at);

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
-- Esquema: pagos
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS pagos.pagos (
    id              VARCHAR(64) PRIMARY KEY,
    orden_id        VARCHAR(64) NOT NULL,
    monto           NUMERIC(10, 2) NOT NULL CHECK (monto >= 0),
    metodo_pago     VARCHAR(64) NOT NULL,
    estado          VARCHAR(20) NOT NULL CHECK (estado IN ('APROBADO', 'RECHAZADO')),
    motivo_rechazo  VARCHAR(64) NOT NULL DEFAULT '',
    referencia      VARCHAR(128) NOT NULL DEFAULT '',
    creado_en       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pagos_orden ON pagos.pagos(orden_id);

CREATE TABLE IF NOT EXISTS pagos.outbox (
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

CREATE INDEX IF NOT EXISTS idx_pagos_outbox_unpublished ON pagos.outbox(published, created_at);

-- -----------------------------------------------------------------------------
-- Esquema: notificaciones
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS notificaciones.boletos (
    id          VARCHAR(64) PRIMARY KEY,
    orden_id    VARCHAR(64) NOT NULL UNIQUE,
    evento_id   VARCHAR(64) NOT NULL,
    asiento_id  VARCHAR(64) NOT NULL,
    fila        VARCHAR(16) NOT NULL,
    numero      INT NOT NULL,
    zona_id     VARCHAR(64) NOT NULL,
    qr_payload  TEXT NOT NULL,
    emitido_en  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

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

-- =============================================================================
-- Datos semilla: Estadio Nacional con Asientos Numerados
-- =============================================================================
INSERT INTO catalogo.eventos (id, nombre, lugar, fecha)
VALUES ('evt-estadio-2026', 'Concierto Sinfónico Estadio 2026', 'Estadio Nacional Doroteo Guamuch Flores', '2026-12-20T20:00:00Z')
ON CONFLICT (id) DO NOTHING;

INSERT INTO catalogo.zonas (id, evento_id, nombre, precio) VALUES
    ('zona-vip', 'evt-estadio-2026', 'VIP Gramilla', 1200.00),
    ('zona-tribuna', 'evt-estadio-2026', 'Tribuna Numerada', 650.00)
ON CONFLICT (id) DO NOTHING;

INSERT INTO inventario.asientos (id, evento_id, zona_id, fila, numero, precio, estado, version) VALUES
    ('asiento-vip-a1', 'evt-estadio-2026', 'zona-vip', 'A', 1, 1200.00, 'DISPONIBLE', 1),
    ('asiento-vip-a2', 'evt-estadio-2026', 'zona-vip', 'A', 2, 1200.00, 'DISPONIBLE', 1),
    ('asiento-vip-a3', 'evt-estadio-2026', 'zona-vip', 'A', 3, 1200.00, 'DISPONIBLE', 1),
    ('asiento-vip-a4', 'evt-estadio-2026', 'zona-vip', 'A', 4, 1200.00, 'DISPONIBLE', 1),
    ('asiento-vip-a5', 'evt-estadio-2026', 'zona-vip', 'A', 5, 1200.00, 'DISPONIBLE', 1),
    ('asiento-tri-b1', 'evt-estadio-2026', 'zona-tribuna', 'B', 1, 650.00, 'DISPONIBLE', 1),
    ('asiento-tri-b2', 'evt-estadio-2026', 'zona-tribuna', 'B', 2, 650.00, 'DISPONIBLE', 1),
    ('asiento-tri-b3', 'evt-estadio-2026', 'zona-tribuna', 'B', 3, 650.00, 'DISPONIBLE', 1),
    ('asiento-tri-b4', 'evt-estadio-2026', 'zona-tribuna', 'B', 4, 650.00, 'DISPONIBLE', 1),
    ('asiento-tri-b5', 'evt-estadio-2026', 'zona-tribuna', 'B', 5, 650.00, 'DISPONIBLE', 1)
ON CONFLICT (id) DO NOTHING;
