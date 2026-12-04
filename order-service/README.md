# Order Service (`order-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pesanan (order)** sewa barang yang terintegrasi langsung dengan `user-service`, `item-service`, dan `payment-service`.

## Struktur Direktori

```text
order-service
├── clients          -> Client untuk memanggil layanan internal (user-service, item-service, payment-service)
├── cmd              -> Entry point server, konfigurasi awal, auto-migrate GORM, dan Kafka consumer
├── common           -> Utilitas umum (helper, error handling, response formatter)
├── config           -> Konfigurasi aplikasi, database, dan internal service
├── constants        -> Konstanta global (status order, status item, header, dan error mapping)
├── controllers      -> HTTP handler Gin dan Kafka consumer handler
├── domain
│   ├── dto          -> Request & response DTO untuk order dan integrasi internal
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Middleware request/response (autentikasi JWT, API key, role check, rate limiter)
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
└── services         -> Business logic untuk manajemen order & callback pembayaran
```

## Skema Database

- **`orders`**: `id`, `uuid`, `code`, `user_id`, `payment_id`, `amount`, `status`, `date`, `is_paid`, `paid_at`, `created_at`, `updated_at`
- **`order_items`**: `id`, `order_id` (FK -> `orders.id`), `item_id`, `quantity`, `price`, `created_at`, `updated_at`
- **`order_histories`**: `id`, `order_id` (FK -> `orders.id`), `status`, `created_at`, `updated_at`

## Integrasi Layanan Internal (`config.json`)

- `internalService.user` (`http://localhost:8001`) — Validasi token & data user
- `internalService.item` (`http://localhost:8002`) — Mengambil detail barang (`GET /api/v1/item/:uuid`) dan memperbarui status barang menjadi `Rented` saat pembayaran `settlement` (`PATCH /api/v1/item/status`)
- `internalService.payment` (`http://localhost:8003`) — Membuat payment link & mengambil detail pembayaran

## Endpoint API (`/api/v1`)

### Order (`/api/v1/order`)
- `GET /api/v1/order` — Daftar pesanan dengan pagination & sorting (Admin, Customer)
- `GET /api/v1/order/:uuid` — Detail pesanan berdasarkan UUID (Admin, Customer)
- `GET /api/v1/order/user` — Daftar pesanan milik user yang sedang login (Customer)
- `POST /api/v1/order` — Buat pesanan sewa baru (Customer)

Contoh payload `POST /api/v1/order`:

```json
{
  "itemIDs": ["550e8400-e29b-41d4-a716-446655440000"],
  "rentalDays": 2
}
```

## Cara Setup

1. Salin `config.json.example` menjadi `config.json` dan `.env.example` menjadi `.env`, lalu sesuaikan konfigurasi PostgreSQL, Kafka (`brokers`, `topics`, `groupID`), `signatureKey`, `allowedOrigins`, serta `internalService` (`user`, `item`, `payment`).
2. Jalankan server:
   ```bash
   go mod tidy
   go run main.go serve
   ```
