CREATE SCHEMA IF NOT EXISTS catalogo;
CREATE SCHEMA IF NOT EXISTS inventario;
CREATE SCHEMA IF NOT EXISTS ordenes;
CREATE SCHEMA IF NOT EXISTS pagos;
CREATE SCHEMA IF NOT EXISTS notificaciones;

DO $$
BEGIN
    RAISE NOTICE 'Esquemas creados: catalogo, inventario, ordenes, pagos, notificaciones';
END
$$;