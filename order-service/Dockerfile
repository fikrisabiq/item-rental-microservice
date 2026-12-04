# --- Tahap 1: Builder ---
FROM golang:1.27-alpine AS builder

# Gabungkan update dan instalasi paket dalam satu layer, serta hapus paket yang tidak perlu (python3, net-tools)
RUN apk update && apk add --no-cache git openssh tzdata build-base

WORKDIR /app

# Salin go.mod dan go.sum terlebih dahulu untuk memanfaatkan Docker Layer Caching
COPY go.mod go.sum ./
RUN go mod download

# Salin sisa source code dan konfigurasi
COPY .env.example .env
COPY . .

# Build binary
RUN make build

# --- Tahap 2: Final Image ---
FROM alpine:3.22

# Instal paket esensial dan buat non-root user demi keamanan
RUN apk update && apk upgrade && \
    apk add --no-cache tzdata curl && \
    adduser -D -g '' appuser && \
    mkdir -p /app && \
    chown -R appuser:appuser /app

WORKDIR /app

# Hanya salin file binary dan .env (tidak menyalin seluruh source code seperti sebelumnya)
COPY --from=builder --chown=appuser:appuser /app/order-service /app/order-service
COPY --from=builder --chown=appuser:appuser /app/.env /app/.env
# Uncomment baris di bawah jika order-service juga membutuhkan config.json
# COPY --from=builder --chown=appuser:appuser /app/config.json /app/config.json

# Jalankan container sebagai non-root user
USER appuser

EXPOSE 8004

ENTRYPOINT ["/app/order-service"]
