-- Migracion idempotente para habilitar validacion de boletos QR en bases ya existentes
ALTER TABLE notificaciones.boletos
    ADD COLUMN IF NOT EXISTS usado BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS usado_en TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS validado_por VARCHAR(128) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_boletos_qr_payload ON notificaciones.boletos(qr_payload);
