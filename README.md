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
3. Customer membuat pesanan melalui `order-service`; service ini mengecek ketersediaan & stok barang ke `item-service` lalu membuat payment link ke `payment-service` (Midtrans).
4. Setelah pembayaran diproses, Midtrans mengirim notifikasi ke webhook `payment-service`. Jika status `settlement`, `payment-service` menghasilkan invoice PDF (`wkhtmltopdf`), mengunggahnya ke Cloudflare R2, dan mempublikasikan event ke Kafka (`payment-service-callback`).
5. `order-service` mengonsumsi event Kafka tersebut, memperbarui status pesanan & riwayat pesanan, serta mengubah status barang di `item-service` menjadi `Rented` (`PATCH /api/v1/item/status`).

## Struktur Direktori

```text
.
├── .env.example      # Contoh environment variable global (Consul, Cloudflare R2, Timezone)
├── docker/           # Docker Compose infrastruktur (Kafka, Kafka UI, PostgreSQL, pgAdmin)
├── user-service/     # Manajemen pengguna, role, autentikasi JWT, dan database seeder
├── item-service/     # Manajemen kategori, barang sewa, status barang, dan upload gambar ke R2
├── payment-service/  # Manajemen pembayaran, integrasi Midtrans, webhook, invoice PDF, Kafka producer
└── order-service/    # Manajemen pesanan sewa, riwayat pesanan, dan Kafka consumer
```

## Daftar Layanan (Services)

Setiap layanan memiliki database terpisah, `config.json.example`, `Dockerfile`, `docker-compose`, `Makefile`, `Jenkinsfile`, dan dokumentasi masing-masing:

| Service | Port Default | Tabel Database | Integrasi | Tanggung Jawab Utama | Dokumentasi |
| :--- | :---: | :--- | :--- | :--- | :--- |
| **User Service** | `8001` | `roles`, `users` | PostgreSQL | Registrasi, login (JWT), profil user, manajemen role (`ADMIN`, `CUSTOMER`), auto-seeder | [README](./user-service/README.md) |
| **Item Service** | `8002` | `categories`, `items` | PostgreSQL, `user-service`, Cloudflare R2 | CRUD kategori & barang, update status (`Available`, `Rented`, `Maintenance`), upload gambar | [README](./item-service/README.md) |
| **Payment Service** | `8003` | `payments`, `payment_histories` | PostgreSQL, `user-service`, Midtrans, Cloudflare R2, Kafka (Producer) | Pembuatan payment link, webhook Midtrans, generate invoice PDF ke R2, publish event Kafka | [README](./payment-service/README.md) |
| **Order Service** | `8004` | `orders`, `order_items`, `order_histories` | PostgreSQL, `user-service`, `item-service`, `payment-service`, Kafka (Consumer) | Pembuatan & daftar pesanan sewa, consume callback pembayaran, sinkronisasi status barang | [README](./order-service/README.md) |

## Ringkasan Endpoint API (`/api/v1`)

### User Service (`http://localhost:8001`)
- `POST /api/v1/auth/register` — Registrasi pengguna baru
- `POST /api/v1/auth/login` — Login pengguna dan mendapatkan JWT token
- `GET /api/v1/auth/user` — Profil pengguna yang sedang login *(Auth)*
- `GET /api/v1/auth/:uuid` — Detail pengguna berdasarkan UUID *(Auth)*
- `PUT /api/v1/auth/:uuid` — Perbarui data pengguna *(Auth)*

### Item Service (`http://localhost:8002`)
- **Category (`/api/v1/category`)**: `GET /`, `GET /:uuid`, `GET /pagination` *(Admin, Customer)*, `POST /` *(Admin)*, `PUT /:uuid` *(Admin)*, `DELETE /:uuid` *(Admin)*
- **Item (`/api/v1/item`)**: `GET /`, `GET /:uuid`, `PATCH /status`, `GET /pagination` *(Admin, Customer)*, `POST /` *(Admin, multipart/form-data)*, `PUT /:uuid` *(Admin, multipart/form-data)*, `DELETE /:uuid` *(Admin)*

### Payment Service (`http://localhost:8003`)
- `POST /api/v1/payment/webhook` — Menerima notifikasi webhook dari Midtrans
- `GET /api/v1/payment` — Daftar pembayaran dengan pagination *(Admin, Customer)*
- `GET /api/v1/payment/:uuid` — Detail pembayaran berdasarkan UUID *(Admin, Customer)*
- `POST /api/v1/payment` — Buat transaksi & payment link Midtrans *(Customer)*

### Order Service (`http://localhost:8004`)
- `GET /api/v1/order` — Daftar pesanan dengan pagination *(Admin, Customer)*
- `GET /api/v1/order/:uuid` — Detail pesanan berdasarkan UUID *(Admin, Customer)*
- `GET /api/v1/order/user` — Daftar pesanan milik pengguna yang sedang login *(Customer)*
- `POST /api/v1/order` — Buat pesanan sewa baru *(Customer)*

## Prasyarat

- [Go](https://go.dev/) `1.27` (sesuai `go.mod` masing-masing service)
- [Docker](https://www.docker.com/) & Docker Compose
- Akun [Cloudflare R2](https://developers.cloudflare.com/r2/) (untuk gambar barang di `item-service` & invoice PDF di `payment-service`)
- Akun [Midtrans](https://midtrans.com/) Sandbox/Production (untuk `payment-service`)
- [`wkhtmltopdf`](https://wkhtmltopdf.org/) terpasang di lokal jika menjalankan `payment-service` tanpa Docker *(sudah disertakan otomatis pada `payment-service/Dockerfile`)*

## Cara Menjalankan

### 1. Jalankan Infrastruktur (PostgreSQL & Kafka)

Jalankan container infrastruktur terlebih dahulu agar `local-network`, PostgreSQL, dan Apache Kafka aktif:

```bash
cd docker
docker compose up -d
```

Setelah berjalan, tools lokal berikut dapat diakses:

| Layanan | URL / Host | Kredensial Default |
| :--- | :--- | :--- |
| **PostgreSQL 17** | `localhost:5432` | User: `developer` / Pass: `supersecretpassword` |
| **pgAdmin** | `http://localhost:5050` | Email: `admin@pgadmin.com` / Pass: `admin` |
| **Apache Kafka** | `localhost:9092` | *(Internal Docker: `kafka:19092`)* |
| **Kafka UI** | `http://localhost:8070` | - |

### 2. Buat Database untuk Tiap Service

Buat 4 database terpisah di PostgreSQL (misalnya melalui pgAdmin di `http://localhost:5050`) untuk `user-service`, `item-service`, `payment-service`, dan `order-service`. Seluruh tabel akan dibuat otomatis melalui GORM AutoMigrate saat masing-masing service dijalankan.

### 3. Konfigurasi Masing-Masing Service

Di setiap folder service (`user-service`, `item-service`, `payment-service`, `order-service`):

1. Salin `config.json.example` menjadi `config.json` lalu lengkapi kredensial PostgreSQL, `signatureKey`, JWT secret (`user-service`), Cloudflare R2 (`item-service` & `payment-service`), Midtrans (`payment-service`), dan Kafka (`payment-service` & `order-service`).
2. Pastikan nilai `signatureKey` pada `internalService` di service pemanggil sesuai dengan `signatureKey` milik service tujuan (`user-service`, `item-service`, `payment-service`).
3. Pastikan konfigurasi topic Kafka diselaraskan:
   - `payment-service`: `"topic": "payment-service-callback"`
   - `order-service`: `"topics": ["payment-service-callback"]` serta isi `"groupID"` (mis. `"order-service-group"`).
4. *(Opsional)* Salin `.env.example` menjadi `.env` jika menggunakan HashiCorp Consul atau environment variable override untuk Cloudflare R2.

### 4. Jalankan Masing-Masing Service

Disarankan menjalankan service sesuai urutan dependensi (`user-service` → `item-service` → `payment-service` → `order-service`):

```bash
cd <nama-service>
go mod tidy
go run main.go serve
```

Untuk mode development dengan hot reload (`air`) atau build binary, tersedia perintah `Makefile` di masing-masing service:

```bash
make watch-prepare   # Install air (hanya perlu sekali)
make watch           # Jalankan dengan hot reload
make build           # Build binary service
```

### Akun Default Seeder (`user-service`)

Saat `user-service` dijalankan pertama kali, seeder otomatis mengisi role `ADMIN` dan `CUSTOMER` serta akun administrator default:

- **Username:** `admin`
- **Email:** `admin@gmail.com`
- **Password:** `admin123`
