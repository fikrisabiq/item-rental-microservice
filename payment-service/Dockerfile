# --- Tahap 1: Wkhtmltopdf Source ---
FROM surnet/alpine-wkhtmltopdf:3.20.2-0.12.6-full AS wkhtmltopdf

# --- Tahap 2: Builder ---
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

# --- Tahap 3: Final Image ---
FROM alpine:3.22

ENV TZ=Asia/Jakarta

# Instal dependensi runtime wkhtmltopdf, fonts, dan buat non-root user
RUN apk update && apk upgrade && \
    apk add --no-cache \
      tzdata \
      curl \
      libstdc++ \
      libx11 \
      libxrender \
      libxext \
      libressl \
      ca-certificates \
      fontconfig \
      freetype \
      ttf-dejavu \
      ttf-droid \
      ttf-freefont \
      ttf-liberation && \
    apk add --no-cache --virtual .build-deps \
      msttcorefonts-installer && \
    update-ms-fonts && \
    fc-cache -f && \
    apk del .build-deps && \
    rm -rf /var/cache/apk/* /tmp/* && \
    adduser -D -g '' appuser && \
    mkdir -p /app && \
    chown -R appuser:appuser /app

# Salin binary wkhtmltopdf dari Tahap 1
COPY --from=wkhtmltopdf /bin/wkhtmltopdf /bin/wkhtmltopdf
COPY --from=wkhtmltopdf /bin/wkhtmltoimage /bin/wkhtmltoimage

WORKDIR /app

# Salin binary aplikasi dan konfigurasi dari Tahap 2
COPY --from=builder --chown=appuser:appuser /app/payment-service /app/payment-service
COPY --from=builder --chown=appuser:appuser /app/.env /app/.env
COPY --from=builder --chown=appuser:appuser /app/config.json /app/config.json

USER appuser

EXPOSE 8003

ENTRYPOINT ["/app/payment-service"]
