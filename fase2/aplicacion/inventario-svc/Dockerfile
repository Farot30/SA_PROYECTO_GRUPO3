# Builder: compila el binario Rust con tonic/prost
FROM rust:1.90-slim-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends protobuf-compiler pkg-config && rm -rf /var/lib/apt/lists/*

WORKDIR /workspace
COPY contratos ./contratos
COPY aplicacion/inventario-svc ./aplicacion/inventario-svc

WORKDIR /workspace/aplicacion/inventario-svc
RUN cargo build --locked --release

# Runtime mínimo sin usuario root
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates wget && \
    wget -qO /usr/local/bin/grpc_health_probe \
      https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.25/grpc_health_probe-linux-amd64 && \
    chmod +x /usr/local/bin/grpc_health_probe && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /app
RUN groupadd -g 1000 -r app && useradd -u 1000 -r -g app app
USER 1000:1000

COPY --from=builder /workspace/aplicacion/inventario-svc/target/release/inventario-svc ./inventario-svc

EXPOSE 50052 9091

ENTRYPOINT ["./inventario-svc"]
