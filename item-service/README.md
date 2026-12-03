# Item Rental Service (`item-service`)

Layanan backend Go + Gin + GORM untuk manajemen **sewa barang** (tabel `categories` dan `items`) dengan penyimpanan gambar menggunakan **Cloudflare R2** (S3-compatible API).

## Struktur Direktori

```
item-service
├── clients          -> Client untuk memanggil layanan internal (user-service)
├── cmd              -> Entry point server dan auto-migrate GORM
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
└── services         -> Business logic untuk category dan item
```

## Skema Database

- **`categories`**: `id`, `uuid`, `code`, `name`, `description`, `created_at`, `updated_at`, `deleted_at`
- **`items`**: `id`, `uuid`, `category_id` (FK -> `categories.id`), `code`, `name`, `description`, `price_per_day`, `stock`, `status`, `images`, `created_at`, `updated_at`, `deleted_at`

## Endpoint API (`/api/v1`)

### Category (`/api/v1/category`)
- `GET /api/v1/category` — Daftar semua kategori
- `GET /api/v1/category/:uuid` — Detail kategori berdasarkan UUID
- `GET /api/v1/category/pagination` — Daftar kategori dengan pagination & search
- `POST /api/v1/category` — Tambah kategori baru (Admin)
- `PUT /api/v1/category/:uuid` — Perbarui kategori (Admin)
- `DELETE /api/v1/category/:uuid` — Hapus kategori (Admin)

### Item (`/api/v1/item`)
- `GET /api/v1/item` — Daftar semua barang (mendukung filter `?categoryUUID=`)
- `GET /api/v1/item/:uuid` — Detail barang berdasarkan UUID
- `PATCH /api/v1/item/status` — Perbarui status barang (`Available`, `Rented`, `Maintenance`)
- `GET /api/v1/item/pagination` — Daftar barang dengan pagination, filter kategori, & search
- `POST /api/v1/item` — Tambah barang baru beserta upload gambar ke Cloudflare R2 (Admin, multipart/form-data)
- `PUT /api/v1/item/:uuid` — Perbarui barang & gambar opsional (Admin, multipart/form-data)
- `DELETE /api/v1/item/:uuid` — Hapus barang (Admin)

## Cara Setup

1. Jalankan `go mod tidy` untuk mengunduh dependensi AWS SDK for Go v2 dan dependensi lainnya.
2. Salin `config.json.example` menjadi `config.json` dan isi konfigurasi PostgreSQL, `signatureKey`, serta kredensial Cloudflare R2 (`r2.accountID`, `r2.accessKeyID`, `r2.secretAccessKey`, `r2.bucketName`, `r2.publicURL`).
3. Opsional: salin `.env.example` menjadi `.env` jika menggunakan Consul atau environment variable override untuk R2.
4. Jalankan server:
   ```bash
   go run main.go serve
   ```
