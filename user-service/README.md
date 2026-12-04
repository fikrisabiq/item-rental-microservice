# User Service (`user-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pengguna (user)** dan **autentikasi/otorisasi (auth)** yang terintegrasi dengan layanan internal lainnya (seperti `item-service`).

## Struktur Direktori

```
user-service
├── cmd              -> Entry point server, konfigurasi awal, dan auto-migrate GORM
├── common           -> Utilitas umum (helper, error handling, response formatter)
├── config           -> Konfigurasi aplikasi, database, dan environment variable
├── constants        -> Konstanta global (role, header, dan error mapping)
├── controllers      -> HTTP handler Gin untuk manajemen user dan auth
├── database
│   └── seeders      -> Script untuk mengisi data awal (seeding) ke database
├── domain
│   ├── dto          -> Request & response DTO untuk user dan auth
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Middleware request/response (autentikasi JWT, validasi, recovery)
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
└── services         -> Business logic untuk manajemen user dan autentikasi
```

## Skema Database

> *Sesuaikan kolom di bawah ini dengan model GORM aktual di `domain/models`.*

- **`roles`**: `id`, `code`, `name`, `created_at`, `updated_at`
- **`users`**: `id`, `uuid`, `role_id` (FK -> `roles.id`), `name`, `username`, `email`, `password`, `phone_number`, `created_at`, `updated_at`, `deleted_at`

## Endpoint API (`/api/v1`)

> *Sesuaikan daftar endpoint di bawah ini dengan definisi aktual di folder `routes`.*

### Auth & User (`/api/v1/auth`)
- `POST /api/v1/auth/register` — Registrasi pengguna baru
- `POST /api/v1/auth/login` — Login pengguna dan menghasilkan token JWT
- `GET /api/v1/auth/user` — Detail profil pengguna yang sedang login *(Auth)*
- `GET /api/v1/auth/:uuid` — Detail pengguna berdasarkan UUID *(Pemilik akun / Admin)*
- `PUT /api/v1/auth/:uuid` — Perbarui data pengguna *(Pemilik akun / Admin)*

## Cara Setup

1. Clone repositori ini.
2. Jalankan `go mod tidy` untuk mengunduh seluruh dependensi.
3. Salin `config.json.example` menjadi `config.json` dan sesuaikan konfigurasi database serta secret key.
4. Opsional: salin `.env.example` menjadi `.env` jika ingin menjalankan layanan menggunakan Consul.

## Cara Menjalankan

### Development (Hot Reload)
```bash
# Jalankan hanya saat pertama kali setup atau setelah menambah dependensi baru
make watch-prepare

# Jalankan server
make watch
```

### Menggunakan Docker
```bash
docker-compose up -d --build --force-recreate
```

### Build Binary
```bash
make build
```
