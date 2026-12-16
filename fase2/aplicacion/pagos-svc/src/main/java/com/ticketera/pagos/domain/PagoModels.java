package com.ticketera.pagos.domain;

import java.time.Instant;
import java.util.UUID;

public final class PagoModels {

    private PagoModels() {}

    public enum EstadoPago {
        APROBADO,
        RECHAZADO
    }

    public enum MotivoRechazo {
        NINGUNO(""),
        FONDOS_INSUFICIENTES("FONDOS_INSUFICIENTES"),
        TARJETA_RECHAZADA("TARJETA_RECHAZADA"),
        ERROR_PROVEEDOR("ERROR_PROVEEDOR"),
        TIMEOUT("TIMEOUT");

        private final String code;

        MotivoRechazo(String code) {
            this.code = code;
        }

        public String code() {
            return code;
        }

        public static MotivoRechazo fromString(String raw) {
            if (raw == null || raw.isBlank()) {
                return NINGUNO;
            }
            return switch (raw.trim()) {
                case "FONDOS_INSUFICIENTES" -> FONDOS_INSUFICIENTES;
                case "TARJETA_RECHAZADA" -> TARJETA_RECHAZADA;
                case "ERROR_PROVEEDOR" -> ERROR_PROVEEDOR;
                case "TIMEOUT" -> TIMEOUT;
                default -> NINGUNO;
            };
        }
    }

    public record Pago(
        String id,
        String ordenId,
        double monto,
        String metodoPago,
        EstadoPago estado,
        String motivoRechazo,
        String referencia,
        Instant creadoEn
    ) {
        public static Pago simular(String ordenId, double monto, String metodoPago, String forzarFalla, Instant now) {
            String id = UUID.randomUUID().toString();
            MotivoRechazo forzado = MotivoRechazo.fromString(forzarFalla);
            if (forzado != MotivoRechazo.NINGUNO) {
                return new Pago(id, ordenId, monto, metodoPago, EstadoPago.RECHAZADO, forzado.code(), "", now);
            }

            return switch (metodoPago == null ? "" : metodoPago) {
                case "TARJETA_SIN_FONDOS" ->
                    new Pago(id, ordenId, monto, metodoPago, EstadoPago.RECHAZADO, MotivoRechazo.FONDOS_INSUFICIENTES.code(), "", now);
                case "TARJETA_RECHAZADA" ->
                    new Pago(id, ordenId, monto, metodoPago, EstadoPago.RECHAZADO, MotivoRechazo.TARJETA_RECHAZADA.code(), "", now);
                case "ERROR_PROVEEDOR" ->
                    new Pago(id, ordenId, monto, metodoPago, EstadoPago.RECHAZADO, MotivoRechazo.ERROR_PROVEEDOR.code(), "", now);
                case "TIMEOUT" ->
                    new Pago(id, ordenId, monto, metodoPago, EstadoPago.RECHAZADO, MotivoRechazo.TIMEOUT.code(), "", now);
                default -> {
                    String ref = "AUTH-" + UUID.randomUUID().toString().substring(0, 8);
                    yield new Pago(id, ordenId, monto, metodoPago, EstadoPago.APROBADO, "", ref, now);
                }
            };
        }
    }
}
