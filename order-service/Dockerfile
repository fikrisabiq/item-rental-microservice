# --- Tahap 1: Builder ---
FROM golang:1.27-alpine AS builder

RUN apk update && apk add --no-cache git openssh tzdata build-base

WORKDIR /app

# Manfaatkan Docker Layer Caching
COPY go.mod go.sum ./
RUN go mod download

# Salin source code dan konfigurasi
COPY .env.example .env
COPY . .

# Build binary
RUN make build

# --- Tahap 2: Final Image ---
FROM alpine:3.22

RUN apk update && apk upgrade && \
    apk add --no-cache tzdata curl && \
    adduser -D -g '' appuser && \
    mkdir -p /app && \
    chown -R appuser:appuser /app

WORKDIR /app

# Hanya salin file binary dan konfigurasi yang dibutuhkan saat runtime
COPY --from=builder --chown=appuser:appuser /app/order-service /app/order-service
COPY --from=builder --chown=appuser:appuser /app/.env /app/.env
COPY --from=builder --chown=appuser:appuser /app/config.json /app/config.json

USER appuser

EXPOSE 8004

ENTRYPOINT ["/app/order-service"]
