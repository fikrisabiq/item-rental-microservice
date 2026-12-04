# Payment Service (`payment-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pembayaran (payment)** yang terintegrasi dengan layanan internal lainnya (seperti `user-service` dan `order-service`) serta penyimpanan file invoice menggunakan **Cloudflare R2** (S3-compatible API).

## Struktur Direktori

```
payment-service
├── clients          -> Client untuk memanggil layanan internal (user-service, order-service, payment gateway)
├── cmd              -> Entry point server, konfigurasi awal, dan auto-migrate GORM
├── common           -> Utilitas umum (Cloudflare R2 client, helper, error handling, response formatter)
│   └── r2           -> Integrasi Cloudflare R2 menggunakan AWS SDK for Go v2
├── config           -> Konfigurasi aplikasi, database, payment gateway, Cloudflare R2, dan environment variable
├── constants        -> Konstanta global (status pembayaran, metode pembayaran, header, dan error mapping)
├── controllers      -> HTTP handler Gin untuk manajemen pembayaran dan webhook
├── domain
│   ├── dto          -> Request & response DTO untuk pembayaran
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Middleware request/response (autentikasi JWT, validasi, recovery)
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
├── services         -> Business logic untuk proses pembayaran dan verifikasi
└── template         -> File template aplikasi (mis. template invoice atau notifikasi pembayaran)
```

## Skema Database

> *Sesuaikan kolom di bawah ini dengan model GORM aktual di `domain/models`.*

- **`payments`**: `id`, `uuid`, `order_id`, `amount`, `status`, `payment_link`, `invoice_link`, `transaction_id`, `paid_at`, `expired_at`, `created_at`, `updated_at`, `deleted_at`
- **`payment_histories`**: `id`, `payment_id` (FK -> `payments.id`), `status`, `created_at`, `updated_at`

## Endpoint API (`/api/v1`)

> *Sesuaikan daftar endpoint di bawah ini dengan definisi aktual di folder `routes`.*

### Payment (`/api/v1/payment`)
- `GET /api/v1/payment` — Daftar pembayaran dengan pagination & filter
- `GET /api/v1/payment/:uuid` — Detail pembayaran berdasarkan UUID
- `POST /api/v1/payment` — Buat transaksi pembayaran baru
- `POST /api/v1/payment/webhook` — Webhook notifikasi status pembayaran dari Midtrans (terverifikasi SHA-512 signature)

## Menjalankan Layanan

1. Salin `config.json.example` menjadi `config.json` dan `.env.example` menjadi `.env`, lalu sesuaikan nilainya (termasuk `midtrans.serverKey`, database, Kafka, dan Cloudflare R2).
2. Pastikan `wkhtmltopdf` terpasang di mesin lokal (atau jalankan lewat Docker).
3. Jalankan server:
   ```bash
   go run main.go serve
   ```
