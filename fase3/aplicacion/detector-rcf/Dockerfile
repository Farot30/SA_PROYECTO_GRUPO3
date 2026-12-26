FROM rust:1.88-alpine AS constructor

RUN apk add --no-cache musl-dev
WORKDIR /app
COPY Cargo.toml Cargo.lock ./
RUN mkdir -p src && echo "fn main() {}" > src/main.rs && cargo build --release && rm -rf src
COPY src ./src
RUN touch src/main.rs && cargo build --release

FROM alpine:3.20

RUN addgroup -S ticketera && adduser -S -G ticketera ticketera
USER ticketera
WORKDIR /app
COPY --from=constructor /app/target/release/detector-rcf /app/detector-rcf

EXPOSE 9095
ENTRYPOINT ["/app/detector-rcf"]
