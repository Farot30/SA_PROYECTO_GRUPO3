-- =============================================================================
-- Base de datos propia del microservicio Pagos: pagos_db
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS pagos;

CREATE TABLE IF NOT EXISTS pagos.pagos (
    id              VARCHAR(64) PRIMARY KEY,
    orden_id        VARCHAR(64) NOT NULL UNIQUE,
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
