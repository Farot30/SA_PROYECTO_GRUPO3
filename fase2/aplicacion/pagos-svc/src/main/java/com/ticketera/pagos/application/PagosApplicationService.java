package com.ticketera.pagos.application;

import com.ticketera.pagos.config.PagosProperties;
import com.ticketera.pagos.domain.PagoModels.Pago;
import com.ticketera.pagos.infrastructure.PagoRepository;
import com.ticketera.pagos.infrastructure.RedisIdempotencyStore;
import io.github.resilience4j.bulkhead.Bulkhead;
import io.github.resilience4j.bulkhead.BulkheadConfig;
import io.github.resilience4j.circuitbreaker.CircuitBreaker;
import io.github.resilience4j.circuitbreaker.CircuitBreakerConfig;
import io.micrometer.core.instrument.MeterRegistry;
import org.springframework.stereotype.Service;

import java.time.Duration;
import java.time.Instant;
import java.util.Optional;

@Service
public class PagosApplicationService {

    private final PagoRepository repository;
    private final RedisIdempotencyStore idempotencyStore;
    private final PagosProperties props;
    private final MeterRegistry meters;
    private final Bulkhead gatewayBulkhead;
    private final CircuitBreaker gatewayBreaker;

    public PagosApplicationService(
        PagoRepository repository,
        RedisIdempotencyStore idempotencyStore,
        PagosProperties props,
        MeterRegistry meters
    ) {
        this.repository = repository;
        this.idempotencyStore = idempotencyStore;
        this.props = props;
        this.meters = meters;

        this.gatewayBulkhead = Bulkhead.of("pasarela-pago", BulkheadConfig.custom()
            .maxConcurrentCalls(Math.max(1, props.getMaxConcurrentRequests()))
            .maxWaitDuration(Duration.ofMillis(100))
            .build());

        this.gatewayBreaker = CircuitBreaker.of("pasarela-pago", CircuitBreakerConfig.custom()
            .failureRateThreshold(50)
            .minimumNumberOfCalls(5)
            .waitDurationInOpenState(Duration.ofSeconds(15))
            .permittedNumberOfCallsInHalfOpenState(2)
            .build());
    }

    public record ResultadoCobro(Pago pago, boolean procesado) {}

    public ResultadoCobro procesarPago(
        String eventId,
        String ordenId,
        double monto,
        String metodoPago,
        String correlationId
    ) {
        if (idempotencyStore.checkAndMark(eventId, Duration.ofHours(24))) {
            Pago existente = repository.obtenerPorOrdenId(ordenId)
                .orElseGet(() -> Pago.simular(ordenId, monto, metodoPago, props.getForzarFalla(), Instant.now()));
            return new ResultadoCobro(existente, false);
        }

        try {
            Pago pago = gatewayBreaker.executeSupplier(() ->
                gatewayBulkhead.executeSupplier(() -> {
                    simularLatenciaSiConfigurada();
                    Pago simulado = Pago.simular(ordenId, monto, metodoPago, props.getForzarFalla(), Instant.now());
                    return repository.guardarConOutbox(simulado, correlationId);
                })
            );

            meters.counter(
                "ticketera_pagos_total",
                "estado", pago.estado().name(),
                "motivo", pago.motivoRechazo().isEmpty() ? "OK" : pago.motivoRechazo()
            ).increment();

            return new ResultadoCobro(pago, true);
        } catch (RuntimeException ex) {
            idempotencyStore.release(eventId);
            throw ex;
        }
    }

    public Optional<Pago> consultarPorOrdenId(String ordenId) {
        return repository.obtenerPorOrdenId(ordenId);
    }

    private void simularLatenciaSiConfigurada() {
        long ms = props.getLatenciaMs();
        if (ms > 0) {
            try {
                Thread.sleep(ms);
            } catch (InterruptedException ie) {
                Thread.currentThread().interrupt();
            }
        }
    }
}
