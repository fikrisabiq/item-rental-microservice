# Order Service (`order-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pesanan (order)** yang terintegrasi dengan layanan internal lainnya (seperti `user-service` dan `item-service`).

## Struktur Direktori

```
order-service
├── clients          -> Client untuk memanggil layanan internal (user-service, item-service, dll.)
├── cmd              -> Entry point server, konfigurasi awal, dan auto-migrate GORM
├── common           -> Utilitas umum (helper, error handling, response formatter)
├── config           -> Konfigurasi aplikasi, database, dan environment variable
├── constants        -> Konstanta global (status order, header, dan error mapping)
├── controllers      -> HTTP handler Gin untuk manajemen order
├── domain
│   ├── dto          -> Request & response DTO untuk order
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Middleware request/response (autentikasi JWT, validasi, recovery)
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
└── services         -> Business logic untuk manajemen order
```

## Skema Database

> *Sesuaikan kolom di bawah ini dengan model GORM aktual di `domain/models`.*

- **`orders`**: `id`, `uuid`, `code`, `user_id`, `amount`, `status`, `paid_at`, `created_at`, `updated_at`, `deleted_at`
- **`order_items`**: `id`, `order_id` (FK -> `orders.id`), `item_id`, `quantity`, `price`, `created_at`, `updated_at`

## Endpoint API (`/api/v1`)

> *Sesuaikan daftar endpoint di bawah ini dengan definisi aktual di folder `routes`.*

### Order (`/api/v
