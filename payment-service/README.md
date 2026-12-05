# Payment Service (`payment-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pembayaran (payment)** yang terintegrasi dengan **Midtrans**, **Cloudflare R2** (invoice PDF), dan **Apache Kafka** (producer callback pembayaran).

## Struktur Direktori

```text
payment-service
├── clients          -> Client untuk memanggil user-service dan Midtrans
├── cmd              -> Entry point server, konfigurasi awal, dan auto-migrate GORM
├── common           -> Utilitas umum (Cloudflare R2 client, error handling, response formatter)
│   └── r2           -> Integrasi Cloudflare R2 menggunakan AWS SDK for Go v2
├── config           -> Konfigurasi aplikasi, PostgreSQL, Midtrans, Kafka, dan Cloudflare R2
├── constants        -> Konstanta global (status pembayaran, role, header, dan error mapping)
├── controllers      -> HTTP handler Gin (pembayaran & webhook) dan Kafka producer (`payment-service-callback`)
├── domain
│   ├── dto          -> Request & response DTO untuk pembayaran, invoice, dan Kafka
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Panic recovery, rate limiter, API key & JWT role middleware
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
├── services         -> Business logic untuk transaksi, verifikasi webhook, invoice PDF, dan publish Kafka
└── template         -> Template HTML invoice PDF (`invoice.html`)
```

## Skema Database

- **`payments`**: `id`, `uuid`, `order_id`, `user_id`, `amount`, `status`, `kafka_published_status`, `payment_link`, `invoice_link`, `va_number`, `bank`, `acquirer`, `transaction_id`, `description`, `paid_at`, `expired_at`, `created_at`, `updated_at`
- **`payment_histories`**: `id`, `payment_id` (FK -> `payments.id`), `status`, `created_at`, `updated_at`

## Integrasi Layanan

- **PostgreSQL** — Penyimpanan data `payments` dan `payment_histories` (database default: `payment_service`)
- **`internalService.user`** (`http://localhost:8001`) — Validasi token JWT & role pengguna
- **Midtrans** — Pembuatan payment link & penerimaan notifikasi webhook
- **Cloudflare R2 & `wkhtmltopdf`** — Pembuatan dan penyimpanan file invoice PDF
- **Apache Kafka (Producer)** — Mempublikasikan event status pembayaran ke topik `payment-service-callback`

## Endpoint API (`/api/v1`)

### Payment (`/api/v1/payment`)
- `GET /api/v1/payment` — Daftar pembayaran dengan pagination & sorting *(Admin)*
- `GET /api/v1/payment/:uuid` — Detail pembayaran berdasarkan UUID *(Admin, Customer)*
- `POST /api/v1/payment` — Buat transaksi & payment link Midtrans *(Internal HMAC + Customer JWT)*
- `POST /api/v1/payment/webhook` — Webhook notifikasi status pembayaran dari Midtrans *(terverifikasi SHA-512 signature & validasi nominal)*

## Cara Setup

Pastikan infrastruktur PostgreSQL, Kafka, `user-service`, serta binary `wkhtmltopdf` sudah tersedia, lalu jalankan perintah berikut:

```bash
# Masuk ke direktori payment-service
cd payment-service

# Unduh seluruh dependensi Go
go mod tidy

# Salin file konfigurasi lalu sesuaikan database, signatureKey, allowedOrigins, internalService.user, midtrans, kafka, dan Cloudflare R2
cp config.json.example config.json

# Opsional: salin .env.example dari root jika menggunakan Consul atau override environment variable Cloudflare R2
cp ../.env.example .env
```

## Cara Menjalankan

### Development (Hot Reload)
```bash
# Jalankan sekali saat setup awal untuk menginstal air
make watch-prepare

# Jalankan server dengan hot reload
make watch
```

### Menggunakan Docker
```bash
# Menjalankan docker compose up -d --build --force-recreate
make docker-compose
```

### Build Binary
```bash
make build
```
