# User Service (`user-service`)

Layanan backend Go + Gin + GORM untuk manajemen **pengguna (user)**, **role**, dan **autentikasi/otorisasi (JWT)** yang digunakan bersama oleh seluruh microservice lainnya.

## Struktur Direktori

```text
user-service
├── cmd              -> Entry point server, konfigurasi awal, auto-migrate GORM, dan seeder
├── common           -> Utilitas umum (helper, error handling, response formatter)
├── config           -> Konfigurasi aplikasi, PostgreSQL, dan environment variable
├── constants        -> Konstanta global (role, header, dan error mapping)
├── controllers      -> HTTP handler Gin untuk manajemen user dan auth
├── database
│   └── seeder       -> Script pengisian data awal (role & akun admin) ke database
├── domain
│   ├── dto          -> Request & response DTO untuk user dan auth
│   └── models       -> Model GORM untuk struktur tabel database
├── middlewares      -> Panic recovery, rate limiter, API key & JWT middleware
├── repositories     -> Query dan akses data ke database
├── routes           -> Definisi endpoint REST API Gin
└── services         -> Business logic untuk manajemen user dan autentikasi
```

## Skema Database

- **`roles`**: `id`, `code`, `name`, `created_at`, `updated_at`
- **`users`**: `id`, `uuid`, `role_id` (FK -> `roles.id`), `name`, `username`, `email`, `password`, `phone_number`, `created_at`, `updated_at`

## Integrasi Layanan

- **PostgreSQL** — Penyimpanan data `roles` dan `users` (database default: `user_service`)
- **Konsumen Internal** — Dipanggil oleh `item-service`, `payment-service`, dan `order-service` untuk validasi token JWT dan pengambilan data pengguna

## Endpoint API (`/api/v1`)

### Auth & User (`/api/v1/auth`)
- `POST /api/v1/auth/register` — Registrasi pengguna baru
- `POST /api/v1/auth/login` — Login pengguna dan menghasilkan token JWT
- `GET /api/v1/auth/user` — Detail profil pengguna yang sedang login *(Auth)*
- `GET /api/v1/auth/:uuid` — Detail pengguna berdasarkan UUID *(Pemilik akun / Admin)*
- `PUT /api/v1/auth/:uuid` — Perbarui data pengguna *(Pemilik akun / Admin)*

## Cara Setup

Pastikan infrastruktur PostgreSQL sudah berjalan, lalu jalankan perintah berikut:

```bash
# Masuk ke direktori user-service
cd user-service

# Unduh seluruh dependensi Go
go mod tidy

# Salin file konfigurasi lalu sesuaikan database, signatureKey, allowedOrigins, dan jwtSecretKey
cp config.json.example config.json

# Opsional: salin .env.example dari root jika menggunakan Consul atau SEED_ADMIN_PASSWORD
# (fallback password admin123 hanya aktif saat appEnv = "local")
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
