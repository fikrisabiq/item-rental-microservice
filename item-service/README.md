# Item Service (`item-service`)

Layanan backend Go + Gin + GORM untuk manajemen **kategori** dan **barang sewa** (termasuk penyesuaian stok atomik & status barang) dengan penyimpanan gambar menggunakan **Cloudflare R2** (S3-compatible API).

## Struktur Direktori

```text
item-service
├── clients          -> Client untuk memanggil layanan internal (user-service)
├── cmd              -> Entry point server, konfigurasi awal, dan auto-migrate GORM
├── common           -> Utilitas umum (Cloudflare R2 client, error, response, pagination)
│   └── r2           -> Integrasi Cloudflare R2 menggunakan AWS SDK for Go v2
├── config           -> Konfigurasi aplikasi, PostgreSQL, dan Cloudflare R2
├── constants        -> Konstanta status barang, role, header, dan error mapping
├── controllers      -> HTTP handler Gin untuk category dan item
├── domain
│   ├── dto          -> Request & response DTO untuk category dan item
│   └── models       -> Model GORM untuk tabel categories dan items
├── middlewares      -> Panic recovery, rate limiter, API key & JWT role middleware
├── repositories     -> Query database untuk category dan item
├── routes           -> Definisi endpoint REST API Gin
└── services         -> Business logic untuk category, item, dan stok barang
```

## Skema Database

- **`categories`**: `id`, `uuid`, `code`, `name`, `description`, `created_at`, `updated_at`, `deleted_at`
- **`items`**: `id`, `uuid`, `category_id` (FK -> `categories.id`), `code`, `name`, `description`, `price_per_day`, `stock`, `status`, `images`, `created_at`, `updated_at`, `deleted_at`
- **`stock_adjustment_logs`**: `id`, `idempotency_key`, `action`, `payload_hash`, `created_at`

## Integrasi Layanan

- **PostgreSQL** — Penyimpanan data `categories` dan `items` (database default: `item_service`)
- **`internalService.user`** (`http://localhost:8001`) — Validasi token JWT & role pengguna
- **Cloudflare R2** — Penyimpanan gambar barang sewa

## Endpoint API (`/api/v1`)

### Category (`/api/v1/category`)
- `GET /api/v1/category` — Daftar semua kategori *(API Key)*
- `GET /api/v1/category/:uuid` — Detail kategori berdasarkan UUID *(API Key)*
- `GET /api/v1/category/pagination` — Daftar kategori dengan pagination & search *(Admin, Customer)*
- `POST /api/v1/category` — Tambah kategori baru *(Admin)*
- `PUT /api/v1/category/:uuid` — Perbarui kategori *(Admin)*
- `DELETE /api/v1/category/:uuid` — Hapus kategori *(Admin)*

### Item (`/api/v1/item`)
- `GET /api/v1/item` — Daftar semua barang, mendukung filter `?categoryUUID=` *(API Key)*
- `GET /api/v1/item/:uuid` — Detail barang berdasarkan UUID *(API Key)*
- `PATCH /api/v1/item/status` — Perbarui status barang (`Available`, `Rented`, `Maintenance`) *(Internal HMAC: `internalSignatureKey` + `internalAllowedServices`)*
- `PATCH /api/v1/item/stock` — Penyesuaian stok barang secara atomik (`action`: `deduct` / `restore`) dengan sinkronisasi status otomatis *(Internal HMAC: `internalSignatureKey` + `internalAllowedServices`)*
- `GET /api/v1/item/pagination` — Daftar barang dengan pagination, filter kategori, & search *(Admin, Customer)*
- `POST /api/v1/item` — Tambah barang baru beserta upload gambar ke Cloudflare R2 *(Admin, multipart/form-data)*
- `PUT /api/v1/item/:uuid` — Perbarui barang & gambar opsional *(Admin, multipart/form-data)*
- `DELETE /api/v1/item/:uuid` — Hapus barang *(Admin)*

## Cara Setup

Pastikan infrastruktur PostgreSQL dan `user-service` sudah berjalan, lalu jalankan perintah berikut:

```bash
# Masuk ke direktori item-service
cd item-service

# Unduh seluruh dependensi Go
go mod tidy

# Salin file konfigurasi lalu sesuaikan database, signatureKey, internalSignatureKey, internalAllowedServices, allowedOrigins, internalService.user, dan Cloudflare R2
cp config.json.example config.json

# Opsional: salin .env.example dari root jika menggunakan Consul atau override environment variable Cloudflare R2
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
