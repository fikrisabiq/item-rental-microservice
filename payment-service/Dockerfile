# --- Tahap 1: Wkhtmltopdf ---
FROM surnet/alpine-wkhtmltopdf:3.20.2-0.12.6-full AS wkhtmltopdf

# --- Tahap 2: Builder ---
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

# --- Tahap 3: Final Image ---
FROM alpine:3.22

# Instal paket esensial, dependensi wkhtmltopdf, font, dan buat non-root user demi keamanan
RUN apk update && apk upgrade && \
    apk add --no-cache \
      tzdata \
      curl \
      libstdc++ \
      libx11 \
      libxrender \
      libxext \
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

ENV TZ=Asia/Jakarta
RUN ln -snf /usr/share/zoneinfo/$TZ /etc/localtime && echo $TZ > /etc/timezone

# Salin binary wkhtmltopdf & wkhtmltoimage
COPY --from=wkhtmltopdf /bin/wkhtmltopdf /bin/wkhtmltopdf
COPY --from=wkhtmltopdf /bin/wkhtmltoimage /bin/wkhtmltoimage

WORKDIR /app

# Hanya salin file binary dan .env (tidak menyalin seluruh source code)
COPY --from=builder --chown=appuser:appuser /app/payment-service /app/payment-service
COPY --from=builder --chown=appuser:appuser /app/.env /app/.env
COPY --from=builder --chown=appuser:appuser /app/config.json /app/config.json

# Jalankan container sebagai non-root user
USER appuser

EXPOSE 8003

ENTRYPOINT ["/app/payment-service"]
