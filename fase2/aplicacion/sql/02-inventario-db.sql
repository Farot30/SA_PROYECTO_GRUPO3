-- =============================================================================
-- Base de datos propia del microservicio Inventario: inventario_db
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS inventario;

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
CREATE INDEX IF NOT EXISTS idx_inventario_asientos_estado ON inventario.asientos(evento_id, estado);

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
CREATE INDEX IF NOT EXISTS idx_inventario_reservas_activas ON inventario.reservas(estado, expira_en);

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

-- Semilla Fase 1 (evt-estadio-2026)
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

-- Semilla Venta Flash: 1,000 asientos numerados (evt-flash-2026)
INSERT INTO inventario.asientos (id, evento_id, zona_id, fila, numero, precio, estado, version)
SELECT
    'asiento-flash-' || n,
    'evt-flash-2026',
    'zona-flash-general',
    CHR(65 + ((n - 1) / 50)),
    ((n - 1) % 50) + 1,
    500.00,
    'DISPONIBLE',
    1
FROM generate_series(1, 1000) AS n
ON CONFLICT (id) DO NOTHING;
