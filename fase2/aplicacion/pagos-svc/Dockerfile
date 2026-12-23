# Builder: compila el fat JAR de Spring Boot 3.4 con Maven y Java 21 (Debian/glibc para protoc)
FROM maven:3.9-eclipse-temurin-21 AS builder

WORKDIR /workspace
COPY contratos ./contratos
COPY aplicacion/pagos-svc ./aplicacion/pagos-svc

WORKDIR /workspace/aplicacion/pagos-svc
RUN mvn -B -DskipTests package

# Runtime mínimo sin usuario root
FROM eclipse-temurin:21-jre-alpine

RUN apk add --no-cache ca-certificates wget && \
    wget -qO /usr/local/bin/grpc_health_probe \
      https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.25/grpc_health_probe-linux-amd64 && \
    chmod +x /usr/local/bin/grpc_health_probe

WORKDIR /app
RUN addgroup -g 1000 -S app && adduser -u 1000 -S app -G app
USER 1000:1000

COPY --from=builder /workspace/aplicacion/pagos-svc/target/pagos-svc-2.0.0.jar ./pagos-svc.jar

EXPOSE 50053 9092

ENTRYPOINT ["java", "-XX:+UseContainerSupport", "-XX:MaxRAMPercentage=75.0", "-jar", "pagos-svc.jar"]
