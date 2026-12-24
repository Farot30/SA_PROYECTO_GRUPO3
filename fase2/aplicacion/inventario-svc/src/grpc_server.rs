use crate::domain::{InventarioError, Reserva};
use crate::metrics::AppMetrics;
use crate::repository::PostgresInventarioRepo;
use crate::trazas::{adjuntar_contexto_a_span, extraer_contexto_grpc, obtener_trace_id_span};
use chrono::Utc;
use std::sync::Arc;
use std::time::{Duration, Instant};
use tokio::sync::Semaphore;
use tonic::{Request, Response, Status};
use tracing::Instrument;

pub mod pb {
    tonic::include_proto!("ticketera.v1");
}

use pb::inventario_internal_service_server::InventarioInternalService;
use pb::ticketera_service_server::TicketeraService;

#[derive(Clone)]
pub struct InventarioGrpcService {
    repo: PostgresInventarioRepo,
    metrics: AppMetrics,
    backpressure: Arc<Semaphore>,
    db_timeout: Duration,
}

impl InventarioGrpcService {
    pub fn new(
        repo: PostgresInventarioRepo,
        metrics: AppMetrics,
        max_concurrent: usize,
        db_timeout_ms: u64,
    ) -> Self {
        Self {
            repo,
            metrics,
            backpressure: Arc::new(Semaphore::new(max_concurrent.max(1))),
            db_timeout: Duration::from_millis(db_timeout_ms.max(200)),
        }
    }

    fn try_acquire_permit(&self) -> Result<tokio::sync::OwnedSemaphorePermit, Status> {
        self.backpressure.clone().try_acquire_owned().map_err(|_| {
            self.metrics
                .backpressure_rejected_total
                .with_label_values(&["inventario"])
                .inc();
            Status::resource_exhausted("inventario-svc saturado: backpressure activo")
        })
    }

    fn record_red(&self, method: &str, started: Instant, code: tonic::Code) {
        let code_str = format!("{code:?}");
        self.metrics
            .grpc_requests_total
            .with_label_values(&["inventario", method, &code_str])
            .inc();
        self.metrics
            .grpc_request_duration_seconds
            .with_label_values(&["inventario", method])
            .observe(started.elapsed().as_secs_f64());
    }

    fn map_err(&self, err: InventarioError) -> Status {
        match err {
            InventarioError::ConflictoVersion => {
                self.metrics.reservas_conflicto_total.inc();
                Status::aborted(err.to_string())
            }
            InventarioError::AsientoNoDisponible | InventarioError::ReservaExpirada => {
                Status::failed_precondition(err.to_string())
            }
            InventarioError::AsientoNoEncontrado | InventarioError::ReservaNoEncontrada => {
                Status::not_found(err.to_string())
            }
            InventarioError::Storage(msg) => Status::internal(msg),
        }
    }
}

fn extract_correlation<T>(req: &Request<T>) -> String {
    req.metadata()
        .get("x-correlation-id")
        .and_then(|v| v.to_str().ok())
        .map(|s| s.to_string())
        .unwrap_or_else(|| uuid::Uuid::new_v4().to_string())
}

#[tonic::async_trait]
impl TicketeraService for InventarioGrpcService {
    async fn listar_eventos(
        &self,
        _request: Request<pb::ListarEventosRequest>,
    ) -> Result<Response<pb::ListarEventosResponse>, Status> {
        Err(Status::unimplemented(
            "ListarEventos pertenece al Monolito (Catálogo)",
        ))
    }

    async fn obtener_disponibilidad(
        &self,
        request: Request<pb::ObtenerDisponibilidadRequest>,
    ) -> Result<Response<pb::ObtenerDisponibilidadResponse>, Status> {
        let started = Instant::now();
        let _permit = self.try_acquire_permit()?;
        let corr_id = extract_correlation(&request);
        let ctx_remoto = extraer_contexto_grpc(request.metadata());
        let span = tracing::info_span!(
            "grpc.obtener_disponibilidad",
            correlation_id = %corr_id
        );
        adjuntar_contexto_a_span(&span, ctx_remoto);
        let trace_id = obtener_trace_id_span(&span);

        async move {
            let evento_id = request.into_inner().evento_id;
            if evento_id.trim().is_empty() {
                self.record_red("ObtenerDisponibilidad", started, tonic::Code::InvalidArgument);
                return Err(Status::invalid_argument("evento_id es requerido"));
            }

            let res = tokio::time::timeout(self.db_timeout, self.repo.listar_asientos_por_evento(&evento_id))
                .await
                .map_err(|_| Status::deadline_exceeded("timeout consultando disponibilidad"))?;

            match res {
                Ok(asientos) => {
                    tracing::info!(correlation_id = %corr_id, trace_id = %trace_id, evento_id = %evento_id, "disponibilidad consultada");
                    self.record_red("ObtenerDisponibilidad", started, tonic::Code::Ok);
                    Ok(Response::new(pb::ObtenerDisponibilidadResponse {
                        evento_id,
                        asientos: asientos
                            .into_iter()
                            .map(|a| pb::Asiento {
                                asiento_id: a.id,
                                zona_id: a.zona_id,
                                fila: a.fila,
                                numero: a.numero,
                                precio: a.precio,
                                estado: a.estado.as_str().to_string(),
                            })
                            .collect(),
                    }))
                }
                Err(e) => {
                    tracing::error!(correlation_id = %corr_id, trace_id = %trace_id, error = %e, "error consultando disponibilidad");
                    let st = self.map_err(e);
                    self.record_red("ObtenerDisponibilidad", started, st.code());
                    Err(st)
                }
            }
        }
        .instrument(span)
        .await
    }

    async fn reservar_asiento(
        &self,
        request: Request<pb::ReservarAsientoRequest>,
    ) -> Result<Response<pb::ReservarAsientoResponse>, Status> {
        let started = Instant::now();
        let _permit = self.try_acquire_permit()?;
        let corr_id = extract_correlation(&request);
        let ctx_remoto = extraer_contexto_grpc(request.metadata());
        let span = tracing::info_span!(
            "grpc.reservar_asiento",
            correlation_id = %corr_id
        );
        adjuntar_contexto_a_span(&span, ctx_remoto);
        let trace_id = obtener_trace_id_span(&span);

        async move {
            let req = request.into_inner();

            if req.evento_id.trim().is_empty()
                || req.asiento_id.trim().is_empty()
                || req.usuario_id.trim().is_empty()
            {
                self.record_red("ReservarAsiento", started, tonic::Code::InvalidArgument);
                return Err(Status::invalid_argument(
                    "evento_id, asiento_id y usuario_id son requeridos",
                ));
            }

            let work = async {
                let asiento = self
                    .repo
                    .obtener_asiento_por_id(&req.evento_id, &req.asiento_id)
                    .await?;
                let now = Utc::now();
                if !asiento.esta_disponible(now) {
                    return Err(InventarioError::AsientoNoDisponible);
                }
                let reserva = Reserva::nueva(&asiento, req.usuario_id, now);
                self.repo
                    .reservar_asiento_optimista(&reserva, asiento.version, &corr_id)
                    .await?;
                Ok::<Reserva, InventarioError>(reserva)
            };

            let res = tokio::time::timeout(self.db_timeout, work)
                .await
                .map_err(|_| Status::deadline_exceeded("timeout reservando asiento"))?;

            match res {
                Ok(reserva) => {
                    tracing::info!(correlation_id = %corr_id, trace_id = %trace_id, reserva_id = %reserva.id, "asiento reservado");
                    self.record_red("ReservarAsiento", started, tonic::Code::Ok);
                    Ok(Response::new(pb::ReservarAsientoResponse {
                        reserva_id: reserva.id,
                        asiento_id: reserva.asiento_id,
                        estado: reserva.estado.as_str().to_string(),
                        expira_en_iso: reserva.expira_en.to_rfc3339(),
                    }))
                }
                Err(e) => {
                    tracing::error!(correlation_id = %corr_id, trace_id = %trace_id, error = %e, "error reservando asiento");
                    let st = self.map_err(e);
                    self.record_red("ReservarAsiento", started, st.code());
                    Err(st)
                }
            }
        }
        .instrument(span)
        .await
    }

    async fn crear_orden(
        &self,
        _request: Request<pb::CrearOrdenRequest>,
    ) -> Result<Response<pb::CrearOrdenResponse>, Status> {
        Err(Status::unimplemented("CrearOrden pertenece al Monolito (Órdenes)"))
    }

    async fn consultar_orden(
        &self,
        _request: Request<pb::ConsultarOrdenRequest>,
    ) -> Result<Response<pb::ConsultarOrdenResponse>, Status> {
        Err(Status::unimplemented("ConsultarOrden pertenece al Monolito (Órdenes)"))
    }

    async fn validar_boleto(
        &self,
        _request: Request<pb::ValidarBoletoRequest>,
    ) -> Result<Response<pb::ValidarBoletoResponse>, Status> {
        Err(Status::unimplemented("ValidarBoleto pertenece al Monolito"))
    }
}

#[tonic::async_trait]
impl InventarioInternalService for InventarioGrpcService {
    async fn validar_reserva_activa(
        &self,
        request: Request<pb::ValidarReservaActivaRequest>,
    ) -> Result<Response<pb::ReservaDetalleResponse>, Status> {
        let started = Instant::now();
        let _permit = self.try_acquire_permit()?;
        let reserva_id = request.into_inner().reserva_id;

        let res = tokio::time::timeout(self.db_timeout, self.repo.obtener_reserva_por_id(&reserva_id))
            .await
            .map_err(|_| Status::deadline_exceeded("timeout validando reserva"))?;

        match res {
            Ok(r) => {
                if r.esta_expirada(Utc::now()) {
                    self.record_red("ValidarReservaActiva", started, tonic::Code::FailedPrecondition);
                    return Err(Status::failed_precondition(InventarioError::ReservaExpirada.to_string()));
                }
                self.record_red("ValidarReservaActiva", started, tonic::Code::Ok);
                Ok(Response::new(to_detalle_pb(r)))
            }
            Err(e) => {
                let st = self.map_err(e);
                self.record_red("ValidarReservaActiva", started, st.code());
                Err(st)
            }
        }
    }

    async fn obtener_reserva(
        &self,
        request: Request<pb::ObtenerReservaRequest>,
    ) -> Result<Response<pb::ReservaDetalleResponse>, Status> {
        let started = Instant::now();
        let _permit = self.try_acquire_permit()?;
        let reserva_id = request.into_inner().reserva_id;

        let res = tokio::time::timeout(self.db_timeout, self.repo.obtener_reserva_por_id(&reserva_id))
            .await
            .map_err(|_| Status::deadline_exceeded("timeout obteniendo reserva"))?;

        match res {
            Ok(r) => {
                self.record_red("ObtenerReserva", started, tonic::Code::Ok);
                Ok(Response::new(to_detalle_pb(r)))
            }
            Err(e) => {
                let st = self.map_err(e);
                self.record_red("ObtenerReserva", started, st.code());
                Err(st)
            }
        }
    }

    async fn confirmar_venta_asiento(
        &self,
        request: Request<pb::ConfirmarVentaAsientoRequest>,
    ) -> Result<Response<pb::OperacionInventarioResponse>, Status> {
        let started = Instant::now();
        let _permit = self.try_acquire_permit()?;
        let req = request.into_inner();

        let res = tokio::time::timeout(
            self.db_timeout,
            self.repo.confirmar_venta_asiento(&req.reserva_id, &req.asiento_id),
        )
        .await
        .map_err(|_| Status::deadline_exceeded("timeout confirmando venta"))?;

        match res {
            Ok(estado) => {
                self.metrics.asientos_vendidos_total.inc();
                self.record_red("ConfirmarVentaAsiento", started, tonic::Code::Ok);
                Ok(Response::new(pb::OperacionInventarioResponse {
                    ok: true,
                    estado_asiento: estado,
                }))
            }
            Err(e) => {
                let st = self.map_err(e);
                self.record_red("ConfirmarVentaAsiento", started, st.code());
                Err(st)
            }
        }
    }

    async fn liberar_asiento(
        &self,
        request: Request<pb::LiberarAsientoRequest>,
    ) -> Result<Response<pb::OperacionInventarioResponse>, Status> {
        let started = Instant::now();
        let _permit = self.try_acquire_permit()?;
        let req = request.into_inner();

        let res = tokio::time::timeout(
            self.db_timeout,
            self.repo.liberar_asiento(&req.reserva_id, &req.asiento_id),
        )
        .await
        .map_err(|_| Status::deadline_exceeded("timeout liberando asiento"))?;

        match res {
            Ok(estado) => {
                self.record_red("LiberarAsiento", started, tonic::Code::Ok);
                Ok(Response::new(pb::OperacionInventarioResponse {
                    ok: true,
                    estado_asiento: estado,
                }))
            }
            Err(e) => {
                let st = self.map_err(e);
                self.record_red("LiberarAsiento", started, st.code());
                Err(st)
            }
        }
    }
}

fn to_detalle_pb(r: Reserva) -> pb::ReservaDetalleResponse {
    pb::ReservaDetalleResponse {
        reserva_id: r.id,
        evento_id: r.evento_id,
        asiento_id: r.asiento_id,
        zona_id: r.zona_id,
        fila: r.fila,
        numero: r.numero,
        precio: r.precio,
        usuario_id: r.usuario_id,
        estado: r.estado.as_str().to_string(),
        expira_en_iso: r.expira_en.to_rfc3339(),
    }
}
