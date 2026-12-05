# Item Rental Microservices

Sistem backend manajemen **sewa barang** berbasis arsitektur **Microservices** menggunakan **Go (Gin + GORM)**, **PostgreSQL**, **Apache Kafka**, **Midtrans**, dan **Cloudflare R2**.

## Tech Stack

- **Bahasa & Framework:** Go (`1.27`), Gin, GORM, Cobra, Viper
- **Database:** PostgreSQL 17 (auto-migrate GORM pada tiap service)
- **Message Broker:** Apache Kafka (IBM Sarama)
- **Payment Gateway:** Midtrans (`midtrans-go`)
- **Object Storage:** Cloudflare R2 (AWS SDK for Go v2, S3-compatible)
- **PDF Generator:** `wkhtmltopdf` (`go-wkhtmltopdf`) untuk pembuatan invoice PDF
- **Autentikasi & Keamanan:** JWT (`golang-jwt/v5`), Internal API Key / Signature Key, Rate Limiter (`tollbooth`)
- **Konfigurasi Remote (Opsional):** HashiCorp Consul
- **Containerization & CI/CD:** Docker, Docker Compose, Makefile, Jenkins

## Arsitektur & Alur Layanan

```text
                       ┌──────────────────────┐
                       │     user-service     │ :8001
                       │ (Auth JWT, User/Role)│
                       └──────────▲───────────┘
                                  │ Validasi Token & Data User (HTTP)
          ┌───────────────────────┼───────────────────────┐
          │                       │                       │
┌─────────┴──────────┐  ┌─────────┴──────────┐  ┌─────────┴──────────┐
│    item-service    │  │   order-service    │  │  payment-service   │
│       :8002        │◄─┤       :8004        ├─►│       :8003        │
│ (Kategori, Barang) │  │ (Pesanan & Riwayat)│  │ (Midtrans, Invoice)│
└─────────┬──────────┘  └─────────▲──────────┘  └─────────┬──────────┘
          │                       │                       │
          ▼                       │ Kafka Consumer        │ Kafka Producer
   [Cloudflare R2]                │ (`payment-service-    │ & Midtrans Webhook
   (Gambar Barang)                │   callback`)          ▼
                                  └──────────────── [Apache Kafka]
                                                          │
                                                          ▼
                                                   [Cloudflare R2]
                                                   (Invoice PDF)
```

Alur utama penyewaan barang:
1. Pengguna mendaftar/login melalui `user-service` untuk memperoleh JWT token.
2. Admin mengelola kategori dan barang (termasuk upload gambar ke Cloudflare R2) melalui `item-service`.
3. Customer membuat pesanan melalui `order-service`; service ini mengecek ketersediaan & harga barang ke `item-service`, memotong stok secara atomik (`PATCH /api/v1/item/stock`, `action: "deduct"`), lalu membuat payment link ke `payment-service` (Midtrans). Jika transaksi atau pembuatan payment link gagal, stok otomatis dikembalikan (`action: "restore"`).
4. Setelah pembayaran diproses, Midtrans mengirim notifikasi ke webhook `payment-service` (terverifikasi signature SHA-512 & validasi nominal). Status pembayaran dinormalisasi (`pending`, `settlement`, `expire`), invoice PDF dibuat (`wkhtmltopdf`) dan diunggah ke Cloudflare R2 saat `settlement`, lalu event dipublikasikan ke Kafka (`payment-service-callback`).
5. `order-service` mengonsumsi event Kafka tersebut dengan penguncian baris (`SELECT FOR UPDATE`), memperbarui status & riwayat pesanan, serta mengembalikan stok barang secara otomatis ke `item-service` (`PATCH /api/v1/item/stock`, `action: "restore"`) jika pembayaran kedaluwarsa (`expire`).

## Struktur Direktori

```text
.
├── .env.example      # Contoh environment variable global (Consul, Cloudflare R2, Seeder, Timezone)
├── docker/           # Docker Compose infrastruktur (Kafka, Kafka UI, PostgreSQL + auto init-db, pgAdmin)
├── user-service/     # Manajemen pengguna, role, autentikasi JWT, dan database seeder
├── item-service/     # Manajemen kategori, barang sewa, stok & status barang, dan upload gambar ke R2
├── payment-service/  # Manajemen pembayaran, integrasi Midtrans, webhook, invoice PDF, Kafka producer
└── order-service/    # Manajemen pesanan sewa, riwayat pesanan, sinkronisasi stok, dan Kafka consumer
```

## Daftar Layanan (Services)

Setiap layanan memiliki database terpisah, `config.json.example`, `docker-compose.yaml`, `Makefile`, `Jenkinsfile`, dan dokumentasi masing-masing:

| Service | Port Default | Database Default | Tabel Database | Integrasi | Tanggung Jawab Utama | Dokumentasi |
| :--- | :---: | :--- | :--- | :--- | :--- | :--- |
| **User Service** | `8001` | `user_service` | `roles`, `users` | PostgreSQL | Registrasi, login (JWT), profil user, manajemen role (`ADMIN`, `CUSTOMER`), auto-seeder | [README](./user-service/README.md) |
| **Item Service** | `8002` | `item_service` | `categories`, `items`, `stock_adjustment_logs` | PostgreSQL, `user-service`, Cloudflare R2 | CRUD kategori & barang, penyesuaian stok atomik & status (`Available`, `Rented`, `Maintenance`), upload gambar | [README](./item-service/README.md) |
| **Payment Service** | `8003` | `payment_service` | `payments`, `payment_histories` | PostgreSQL, `user-service`, Midtrans, Cloudflare R2, Kafka (Producer) | Pembuatan payment link, webhook Midtrans (SHA-512), generate invoice PDF ke R2, publish event Kafka | [README](./payment-service/README.md) |
| **Order Service** | `8004` | `order_service` | `orders`, `order_items`, `order_histories` | PostgreSQL, `user-service`, `item-service`, `payment-service`, Kafka (Consumer) | Pembuatan & daftar pesanan sewa, potongan/pengembalian stok atomik, consume callback pembayaran | [README](./order-service/README.md) |

## Ringkasan Endpoint API (`/api/v1`)

### User Service (`http://localhost:8001`)
- `POST /api/v1/auth/register` — Registrasi pengguna baru
- `POST /api/v1/auth/login` — Login pengguna dan mendapatkan JWT token
- `GET /api/v1/auth/user` — Profil pengguna yang sedang login *(Auth)*
- `GET /api/v1/auth/:uuid` — Detail pengguna berdasarkan UUID *(Pemilik akun / Admin)*
- `PUT /api/v1/auth/:uuid` — Perbarui data pengguna *(Pemilik akun / Admin)*

### Item Service (`http://localhost:8002`)
- **Category (`/api/v1/category`)**: `GET /` *(API Key)*, `GET /:uuid` *(API Key)*, `GET /pagination` *(Admin, Customer)*, `POST /` *(Admin)*, `PUT /:uuid` *(Admin)*, `DELETE /:uuid` *(Admin)*
- **Item (`/api/v1/item`)**: `GET /` *(API Key)*, `GET /:uuid` *(API Key)*, `PATCH /status` *(Internal HMAC)*, `PATCH /stock` *(Internal HMAC — `deduct`/`restore` stok atomik)*, `GET /pagination` *(Admin, Customer)*, `POST /` *(Admin, multipart/form-data)*, `PUT /:uuid` *(Admin, multipart/form-data)*, `DELETE /:uuid` *(Admin)*

### Payment Service (`http://localhost:8003`)
- `POST /api/v1/payment/webhook` — Menerima notifikasi webhook dari Midtrans *(Terverifikasi SHA-512)*
- `GET /api/v1/payment` — Daftar pembayaran dengan pagination *(Admin)*
- `GET /api/v1/payment/:uuid` — Detail pembayaran berdasarkan UUID *(Admin, Customer)*
- `POST /api/v1/payment` — Buat transaksi & payment link Midtrans *(Internal HMAC + Customer JWT)*

### Order Service (`http://localhost:8004`)
- `GET /api/v1/order` — Daftar pesanan dengan pagination *(Admin: semua pesanan; Customer: pesanan sendiri)*
- `GET /api/v1/order/:uuid` — Detail pesanan berdasarkan UUID *(Admin / pemilik pesanan)*
- `GET /api/v1/order/user` — Daftar pesanan milik pengguna yang sedang login *(Customer)*
- `POST /api/v1/order` — Buat pesanan sewa baru *(Customer — maks. 100 item, `rentalDays` 1–365)*

## Prasyarat

- [Go](https://go.dev/) `1.27` (sesuai `go.mod` masing-masing service)
- [Docker](https://www.docker.com/) & Docker Compose
- Akun [Cloudflare R2](https://developers.cloudflare.com/r2/) (untuk gambar barang di `item-service` & invoice PDF di `payment-service`)
- Akun [Midtrans](https://midtrans.com/) Sandbox/Production (untuk `payment-service`)
- [`wkhtmltopdf`](https://wkhtmltopdf.org/) terpasang di lokal untuk menghasilkan invoice PDF di `payment-service`

## Cara Menjalankan

### 1. Jalankan Infrastruktur (PostgreSQL & Kafka)

Salin file contoh environment di folder `docker`, isi password lokal, lalu jalankan container infrastruktur agar network `local-network`, PostgreSQL, dan Apache Kafka aktif:

```bash
cd docker
cp .env.example .env
# Edit docker/.env untuk mengisi POSTGRES_PASSWORD dan PGADMIN_DEFAULT_PASSWORD
docker compose up -d
```

Setelah berjalan, layanan lokal berikut dapat diakses (terikat ke `127.0.0.1`):

| Layanan | URL / Host | Kredensial |
| :--- | :--- | :--- |
| **PostgreSQL 17** | `127.0.0.1:5432` | Sesuai `POSTGRES_USER` & `POSTGRES_PASSWORD` di `docker/.env` |
| **pgAdmin** | `http://127.0.0.1:5050` | Sesuai `PGADMIN_DEFAULT_EMAIL` & `PGADMIN_DEFAULT_PASSWORD` di `docker/.env` |
| **Apache Kafka** | `127.0.0.1:9092` | *(Internal Docker: `kafka:19092`)* |
| **Kafka UI** | `http://127.0.0.1:8070` | - |

### 2. Inisialisasi Database Tiap Service

Pada inisialisasi pertama PostgreSQL, script `docker/init-db/01-create-databases.sql` otomatis membuat 4 database terpisah: `user_service`, `item_service`, `payment_service`, dan `order_service`. Seluruh tabel akan dibuat otomatis melalui GORM AutoMigrate saat masing-masing service dijalankan.

### 3. Konfigurasi Masing-Masing Service

Salin file konfigurasi di setiap folder service (`user-service`, `item-service`, `payment-service`, `order-service`):

```bash
# Contoh untuk salah satu service (ulangi untuk user-service, item-service, payment-service, order-service)
cd <nama-service>
cp config.json.example config.json

# Opsional: salin .env.example dari root jika menggunakan Consul, SEED_ADMIN_PASSWORD, atau override R2
cp ../.env.example .env
```

Lalu lengkapi isi `config.json` pada masing-masing service:
1. Isi kredensial PostgreSQL, `signatureKey`, `allowedOrigins`, JWT secret (`user-service`), Cloudflare R2 (`item-service` & `payment-service`), Midtrans (`payment-service`), dan Kafka (`payment-service` & `order-service`).
2. Pastikan nilai `signatureKey` dan `internalSignatureKey` (untuk endpoint HMAC internal `item-service` & `payment-service`, dengan `internalAllowedServices: ["order-service"]`) pada `internalService` di service pemanggil sesuai dengan milik service tujuan. Header `x-request-at` divalidasi dengan toleransi waktu `±5 menit`.
3. Pastikan konfigurasi topic Kafka diselaraskan:
   - `payment-service`: `"topic": "payment-service-callback"`
   - `order-service`: `"topics": ["payment-service-callback"]` serta isi `"groupID"` (mis. `"order-service-group"`).

### 4. Jalankan Masing-Masing Service

Disarankan menjalankan service sesuai urutan dependensi (`user-service` → `item-service` → `payment-service` → `order-service`) menggunakan perintah `Makefile`:

```bash
cd <nama-service>
go mod tidy

# Install air (hanya perlu sekali saat setup awal)
make watch-prepare

# Jalankan server dengan hot reload
make watch
```

Perintah `Makefile` lain yang tersedia di seluruh service:

```bash
# Jalankan service via Docker (docker compose up -d --build --force-recreate)
make docker-compose

# Build binary service
make build
```

### Akun Default Seeder (`user-service`)

Saat `user-service` dijalankan pertama kali, seeder otomatis mengisi role `ADMIN` dan `CUSTOMER` serta akun administrator default:

- **Username:** `admin`
- **Email:** `admin@gmail.com`
- **Password:** Diambil dari environment variable `SEED_ADMIN_PASSWORD` (fallback `admin123` hanya aktif saat `appEnv` bernilai `"local"`; pada environment non-local seeder admin akan dilewati jika `SEED_ADMIN_PASSWORD` kosong).
