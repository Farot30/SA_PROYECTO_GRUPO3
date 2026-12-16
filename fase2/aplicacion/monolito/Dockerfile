# builder — compila el binario estático
FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -trimpath \
    -o /app/bin/monolito ./cmd/monolito

# Runtime — imagen mínima con solo el binario y el health probe
FROM alpine:3.20

# ca-certificates: necesario para HTTPS
RUN apk add --no-cache ca-certificates wget && \
    wget -qO /usr/local/bin/grpc_health_probe \
      https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.25/grpc_health_probe-linux-amd64 && \
    chmod +x /usr/local/bin/grpc_health_probe

WORKDIR /app

RUN addgroup -g 1000 -S app && adduser -u 1000 -S app -G app
USER 1000:1000

COPY --from=builder /app/bin/monolito .

EXPOSE 50051 9090

ENTRYPOINT ["./monolito"]