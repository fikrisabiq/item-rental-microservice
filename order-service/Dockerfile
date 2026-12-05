# --- Tahap 1: Builder ---
FROM golang:1.27-alpine AS builder

RUN apk update && apk add --no-cache git tzdata

WORKDIR /app

# Salin go.mod dan go.sum terlebih dahulu untuk memanfaatkan Docker Layer Caching
COPY go.mod go.sum ./
RUN go mod download

# Salin source code
COPY . .

# Build binary statis tanpa CGO dengan optimasi ukuran
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/order-service .

# --- Tahap 2: Final Image ---
FROM alpine:3.22

# Instal paket esensial dan buat non-root user demi keamanan
RUN apk update && apk upgrade && \
    apk add --no-cache tzdata ca-certificates curl && \
    adduser -D -g '' appuser && \
    mkdir -p /app && \
    chown -R appuser:appuser /app

WORKDIR /app

# Hanya salin binary; konfigurasi (.env / config.json) disediakan saat runtime via env/mount/Consul
COPY --from=builder --chown=appuser:appuser /app/order-service /app/order-service

ENV TZ=Asia/Jakarta

# Jalankan container sebagai non-root user
USER appuser

EXPOSE 8004

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8004/ >/dev/null || exit 1

ENTRYPOINT ["/app/order-service"]
