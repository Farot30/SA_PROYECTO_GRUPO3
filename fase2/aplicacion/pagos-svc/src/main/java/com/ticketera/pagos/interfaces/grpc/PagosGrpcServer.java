package com.ticketera.pagos.interfaces.grpc;

import com.ticketera.pagos.application.PagosApplicationService;
import com.ticketera.pagos.config.PagosProperties;
import com.ticketera.pagos.config.TrazasConfiguracion;
import com.ticketera.pagos.domain.PagoModels.Pago;
import com.ticketera.v1.ConsultarPagoRequest;
import com.ticketera.v1.ConsultarPagoResponse;
import com.ticketera.v1.PagosServiceGrpc;
import com.ticketera.v1.ProcesarPagoRequest;
import com.ticketera.v1.ProcesarPagoResponse;
import io.grpc.ForwardingServerCall;
import io.grpc.Metadata;
import io.grpc.Server;
import io.grpc.ServerCall;
import io.grpc.ServerCallHandler;
import io.grpc.ServerInterceptor;
import io.grpc.ServerInterceptors;
import io.grpc.Status;
import io.grpc.netty.shaded.io.grpc.netty.NettyServerBuilder;
import io.grpc.protobuf.services.HealthStatusManager;
import io.grpc.protobuf.services.ProtoReflectionServiceV1;
import io.grpc.stub.StreamObserver;
import io.micrometer.core.instrument.MeterRegistry;
import io.micrometer.core.instrument.Timer;
import io.opentelemetry.api.trace.Span;
import io.opentelemetry.api.trace.SpanKind;
import io.opentelemetry.api.trace.StatusCode;
import io.opentelemetry.context.Context;
import io.opentelemetry.context.Scope;
import jakarta.annotation.PostConstruct;
import jakarta.annotation.PreDestroy;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

import java.io.IOException;
import java.util.UUID;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;

@Component
public class PagosGrpcServer {

    private static final Logger log = LoggerFactory.getLogger(PagosGrpcServer.class);

    private final PagosProperties props;
    private final PagosApplicationService pagosService;
    private final MeterRegistry meters;
    private final TrazasConfiguracion trazas;
    private final HealthStatusManager healthManager = new HealthStatusManager();
    private Server server;

    public PagosGrpcServer(
        PagosProperties props,
        PagosApplicationService pagosService,
        MeterRegistry meters,
        TrazasConfiguracion trazas
    ) {
        this.props = props;
        this.pagosService = pagosService;
        this.meters = meters;
        this.trazas = trazas;
    }

    @PostConstruct
    public void start() throws IOException {
        Semaphore backpressure = new Semaphore(Math.max(1, props.getMaxConcurrentRequests()));
        var impl = new PagosGrpcServiceImpl(pagosService);

        server = NettyServerBuilder.forPort(props.getGrpcPort())
            .addService(ServerInterceptors.intercept(impl, new MetricsAndBackpressureInterceptor(meters, backpressure, trazas)))
            .addService(healthManager.getHealthService())
            .addService(ProtoReflectionServiceV1.newInstance())
            .build()
            .start();

        healthManager.setStatus("", io.grpc.health.v1.HealthCheckResponse.ServingStatus.SERVING);
        log.info("pagos-svc (Spring Boot) gRPC server listening on port {}", props.getGrpcPort());
    }

    @PreDestroy
    public void stop() throws InterruptedException {
        if (server != null) {
            healthManager.enterTerminalState();
            server.shutdown().awaitTermination(5, TimeUnit.SECONDS);
        }
    }

    static class PagosGrpcServiceImpl extends PagosServiceGrpc.PagosServiceImplBase {

        private final PagosApplicationService pagosService;

        PagosGrpcServiceImpl(PagosApplicationService pagosService) {
            this.pagosService = pagosService;
        }

        @Override
        public void procesarPago(ProcesarPagoRequest req, StreamObserver<ProcesarPagoResponse> obs) {
            if (req.getOrdenId().isBlank() || req.getMetodoPago().isBlank()) {
                obs.onError(Status.INVALID_ARGUMENT.withDescription("orden_id y metodo_pago son requeridos").asRuntimeException());
                return;
            }
            String eventId = req.getIdempotencyKey().isBlank() ? "grpc:" + req.getOrdenId() : req.getIdempotencyKey();
            var res = pagosService.procesarPago(
                eventId,
                req.getOrdenId(),
                req.getMonto(),
                req.getMetodoPago(),
                UUID.randomUUID().toString()
            );
            Pago p = res.pago();
            obs.onNext(ProcesarPagoResponse.newBuilder()
                .setPagoId(p.id())
                .setOrdenId(p.ordenId())
                .setEstado(p.estado().name())
                .setMotivoRechazo(p.motivoRechazo())
                .setReferencia(p.referencia())
                .build());
            obs.onCompleted();
        }

        @Override
        public void consultarPago(ConsultarPagoRequest req, StreamObserver<ConsultarPagoResponse> obs) {
            if (req.getOrdenId().isBlank()) {
                obs.onError(Status.INVALID_ARGUMENT.withDescription("orden_id es requerido").asRuntimeException());
                return;
            }
            var opt = pagosService.consultarPorOrdenId(req.getOrdenId());
            if (opt.isEmpty()) {
                obs.onError(Status.NOT_FOUND.withDescription("pago no encontrado para orden " + req.getOrdenId()).asRuntimeException());
                return;
            }
            Pago p = opt.get();
            obs.onNext(ConsultarPagoResponse.newBuilder()
                .setPagoId(p.id())
                .setOrdenId(p.ordenId())
                .setMonto(p.monto())
                .setMetodoPago(p.metodoPago())
                .setEstado(p.estado().name())
                .setMotivoRechazo(p.motivoRechazo())
                .setReferencia(p.referencia())
                .build());
            obs.onCompleted();
        }
    }

    static class MetricsAndBackpressureInterceptor implements ServerInterceptor {

        private final MeterRegistry meters;
        private final Semaphore backpressure;
        private final TrazasConfiguracion trazas;

        MetricsAndBackpressureInterceptor(MeterRegistry meters, Semaphore backpressure, TrazasConfiguracion trazas) {
            this.meters = meters;
            this.backpressure = backpressure;
            this.trazas = trazas;
        }

        @Override
        public <ReqT, RespT> ServerCall.Listener<ReqT> interceptCall(
            ServerCall<ReqT, RespT> call,
            Metadata headers,
            ServerCallHandler<ReqT, RespT> next
        ) {
            if (!backpressure.tryAcquire()) {
                meters.counter("ticketera_backpressure_rejected_total", "service", "pagos").increment();
                call.close(Status.RESOURCE_EXHAUSTED.withDescription("pagos-svc saturado: backpressure activo"), new Metadata());
                return new ServerCall.Listener<>() {};
            }

            String method = call.getMethodDescriptor().getFullMethodName();
            Context ctxRemoto = trazas.extraerDeMetadataGrpc(headers);
            Span span = trazas.obtenerTrazador()
                .spanBuilder(method)
                .setParent(ctxRemoto)
                .setSpanKind(SpanKind.SERVER)
                .setAttribute("rpc.system", "grpc")
                .setAttribute("rpc.method", method)
                .startSpan();
            Timer.Sample sample = Timer.start(meters);

            ServerCall<ReqT, RespT> wrapped = new ForwardingServerCall.SimpleForwardingServerCall<>(call) {
                @Override
                public void close(Status status, Metadata trailers) {
                    try {
                        if (!status.isOk()) {
                            span.setStatus(StatusCode.ERROR, status.getCode().name());
                        }
                        meters.counter("ticketera_grpc_requests_total",
                            "service", "pagos",
                            "method", "/" + method,
                            "code", status.getCode().name()
                        ).increment();
                        sample.stop(meters.timer("ticketera_grpc_request_duration_seconds",
                            "service", "pagos",
                            "method", "/" + method
                        ));
                    } finally {
                        span.end();
                        backpressure.release();
                    }
                    super.close(status, trailers);
                }
            };
            try (Scope scope = span.makeCurrent()) {
                return next.startCall(wrapped, headers);
            }
        }
    }
}
