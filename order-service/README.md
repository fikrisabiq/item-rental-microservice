# Order Service (`order-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pesanan (order)** sewa barang yang terintegrasi dengan `user-service`, `item-service`, `payment-service`, dan **Apache Kafka** (consumer callback pembayaran).

## Struktur Direktori

```text
order-service
├── clients          -> Client untuk memanggil layanan internal (user-service, item-service, payment-service)
├── cmd              -> Entry point server, konfigurasi awal, auto-migrate GORM, dan Kafka consumer
├── common           -> Utilitas umum (helper, error handling, response formatter)
├── config           -> Konfigurasi aplikasi, PostgreSQL, Kafka, dan internal service
├── constants        -> Konstanta global (status order, status item, status pembayaran, header, error mapping)
├── controllers      -> HTTP handler Gin dan Kafka consumer handler
├── domain
│   ├── dto          -> Request & response DTO untuk order dan integrasi internal
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Panic recovery, rate limiter, API key & JWT role middleware
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
└── services         -> Business logic untuk manajemen order, sinkronisasi stok, dan callback pembayaran
```

## Skema Database

- **`orders`**: `id`, `uuid`, `code`, `user_id`, `payment_id`, `amount`, `status`, `date`, `is_paid`, `stock_restored`, `paid_at`, `created_at`, `updated_at`
- **`order_items`**: `id`, `order_id` (FK -> `orders.id`), `item_id`, `quantity`, `price`, `created_at`, `updated_at`
- **`order_histories`**: `id`, `order_id` (FK -> `orders.id`), `status`, `created_at`, `updated_at`

## Integrasi Layanan

- **PostgreSQL** — Penyimpanan data `orders`, `order_items`, dan `order_histories` (database default: `order_service`)
- **`internalService.user`** (`http://localhost:8001`) — Validasi token JWT & pengambilan data user
- **`internalService.item`** (`http://localhost:8002`) — Mengambil detail barang (`GET /api/v1/item/:uuid`) dan menyesuaikan stok secara atomik (`PATCH /api/v1/item/stock` — `deduct` saat order dibuat, `restore` saat pembuatan order gagal atau pembayaran `expire`)
- **`internalService.payment`** (`http://localhost:8003`) — Membuat payment link & mengambil detail pembayaran
- **Apache Kafka (Consumer)** — Mengonsumsi event status pembayaran dari topik `payment-service-callback`

## Endpoint API (`/api/v1`)

### Order (`/api/v1/order`)
- `GET /api/v1/order` — Daftar pesanan dengan pagination & sorting *(Admin: semua pesanan; Customer: pesanan sendiri)*
- `GET /api/v1/order/:uuid` — Detail pesanan berdasarkan UUID *(Admin / pemilik pesanan)*
- `GET /api/v1/order/user` — Daftar pesanan milik user yang sedang login *(Customer)*
- `POST /api/v1/order` — Buat pesanan sewa baru *(Customer — maks. 100 item, `rentalDays` 1–365)*

Contoh payload `POST /api/v1/order`:

```json
{
  "itemIDs": ["550e8400-e29b-41d4-a716-446655440000"],
  "rentalDays": 2
}
```

## Cara Setup

Pastikan infrastruktur PostgreSQL, Kafka, `user-service`, `item-service`, dan `payment-service` sudah berjalan, lalu jalankan perintah berikut:

```bash
# Masuk ke direktori order-service
cd order-service

# Unduh seluruh dependensi Go
go mod tidy

# Salin file konfigurasi lalu sesuaikan database, kafka (brokers, topics, groupID), signatureKey, allowedOrigins, dan internalService
cp config.json.example config.json

# Opsional: salin .env.example dari root jika menggunakan Consul
cp ../.env.example .env
```

## Cara Menjalankan

### Development (Hot Reload)
```bash
# Jalankan hanya saat pertama kali setup atau setelah menambah dependensi baru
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
