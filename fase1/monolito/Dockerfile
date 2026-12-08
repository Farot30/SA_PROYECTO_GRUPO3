# builder — compila el binario estático
FROM golang:1.23-alpine AS builder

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

RUN addgroup -S app && adduser -S app -G app
USER app

COPY --from=builder /app/bin/monolito .

EXPOSE 50051

ENTRYPOINT ["./monolito"]