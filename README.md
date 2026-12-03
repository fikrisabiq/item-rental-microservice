# Item Rental Microservices

Sistem backend manajemen **sewa barang** berbasis arsitektur **Microservices** menggunakan **Go (Gin + GORM)**, **PostgreSQL**, **Apache Kafka**, dan **Cloudflare R2**.

## Tech Stack

- **Bahasa & Framework:** Go, Gin, GORM
- **Database:** PostgreSQL 17
- **Message Broker:** Apache Kafka
- **Object Storage:** Cloudflare R2 (S3-compatible)
- **Containerization:** Docker & Docker Compose
- **Autentikasi:** JWT & API Key

## Struktur Direktori

```text
.
├── docker/           # Konfigurasi Docker Compose (Kafka, Kafka UI, PostgreSQL, pgAdmin)
├── user-service/     # Manajemen pengguna, role, dan autentikasi (JWT)
├── item-service/     # Manajemen kategori, barang sewa, dan upload gambar (Cloudflare R2)
├── order-service/    # Manajemen pesanan sewa barang
└── payment-service/  # Manajemen transaksi pembayaran, webhook, dan invoice
```

## Daftar Layanan (Services)

Setiap layanan memiliki database/skema, `Dockerfile`, dan dokumentasi API masing-masing:

| Service | Tanggung Jawab Utama | Dokumentasi |
| :--- | :--- | :--- |
| **User Service** | Registrasi, login (JWT), manajemen user & role, database seeder | [README](./user-service/README.md) |
| **Item Service** | CRUD kategori & barang, status barang, upload gambar ke Cloudflare R2 | [README](./item-service/README.md) |
| **Order Service** | Pembuatan & manajemen pesanan sewa (terintegrasi dengan User & Item) | [README](./order-service/README.md) |
| **Payment Service** | Proses pembayaran, payment gateway, webhook, riwayat & invoice | [README](./payment-service/README.md) |

## Prasyarat

- [Go](https://go.dev/) (versi terbaru yang didukung `go.mod`)
- [Docker](https://www.docker.com/) & Docker Compose
- Akun [Cloudflare R2](https://developers.cloudflare.com/r2/) (untuk `item-service`)

## Cara Menjalankan

### 1. Jalankan Infrastruktur (Kafka & PostgreSQL)
Jalankan container infrastruktur terlebih dahulu agar `local-network`, database, dan message broker aktif:

```bash
cd docker
docker compose up -d
```

Setelah berjalan, Anda dapat mengakses tools lokal berikut:

| Layanan | URL / Host | Kredensial Default |
| :--- | :--- | :--- |
| **PostgreSQL** | `localhost:5432` | User: `developer` / Pass: `supersecretpassword` |
| **pgAdmin** | `http://localhost:5050` | Email: `admin@pgadmin.com` / Pass: `admin` |
| **Apache Kafka** | `localhost:9092` | *(Internal Docker: `kafka:19092`)* |
| **Kafka UI** | `http://localhost:8070` | - |

### 2. Konfigurasi & Jalankan Masing-Masing Service
Masuk ke setiap folder service (`user-service`, `item-service`, `order-service`, `payment-service`), lalu:

1. Salin file contoh konfigurasi (`config.json.example` / `.config.json.example` dan `.env.example` jika diperlukan) dan sesuaikan kredensial PostgreSQL, Kafka, JWT secret, serta Cloudflare R2.
2. Unduh dependensi dan jalankan service:
   ```bash
   go mod tidy
   go run main.go serve
   ```
   *(Atau jalankan menggunakan Docker di masing-masing folder service sesuai instruksi pada `README.md` tiap layanan).*

> **Catatan:** Pastikan database untuk masing-masing service sudah dibuat di PostgreSQL (bisa melalui pgAdmin di `http://localhost:5050`) sebelum menjalankan server.
