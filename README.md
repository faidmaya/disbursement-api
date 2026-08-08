# Disbursement Platform

API disbursement berbasis Go (Gin + GORM + PostgreSQL) yang mengimplementasikan
idempotensi, concurrency-safety, audit log, soft delete, JWT + refresh token,
structured logging, arsitektur berlapis, migrasi database, dan unit test.

## Daftar Isi
- [Prasyarat & Konfigurasi](#prasyarat--konfigurasi)
- [Menjalankan Aplikasi](#menjalankan-aplikasi)
- [Migrasi Database](#migrasi-database)
- [Menjalankan dengan Docker](#menjalankan-dengan-docker)
- [Menjalankan Test](#menjalankan-test)
- [Dokumentasi Endpoint](#dokumentasi-endpoint)
- [Arsitektur & Keputusan Desain](#arsitektur--keputusan-desain)
- [Verifikasi Spesifikasi](#verifikasi-spesifikasi)

---

## Prasyarat & Konfigurasi

Seluruh konfigurasi diambil dari environment variable. Daftar lengkapnya:

| Variabel      | Deskripsi                | Default        |
|---------------|--------------------------|----------------|
| `DB_HOST`     | Host PostgreSQL          | `localhost`    |
| `DB_PORT`     | Port PostgreSQL          | `5432`         |
| `DB_USER`     | User database            | `postgres`     |
| `DB_PASSWORD` | Password database        | `postgres`     |
| `DB_NAME`     | Nama database            | `disbursement` |
| `DB_SSLMODE`  | Mode SSL                 | `disable`      |
| `JWT_SECRET`  | Kunci penandatangan JWT  | *(wajib diisi)*|
| `APP_PORT`    | Port HTTP aplikasi       | `8080`         |

Contoh file `.env`:

DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=disbursement
DB_SSLMODE=disable
JWT_SECRET=rahasia-super-aman
APP_PORT=8080

---

## Menjalankan Aplikasi

### 1. Mode lokal (tanpa Docker)
- Pastikan PostgreSQL berjalan.
- Buat database `disbursement`.
- Jalankan migrasi:
  psql -U postgres -d disbursement -f 001_init.sql
- Build dan jalankan:
  go run ./cmd/api

### 2. Mode Docker (disarankan)
docker-compose up -d --build

Docker akan menjalankan PostgreSQL dan aplikasi. Migrasi (`001_init.sql`) otomatis
dieksekusi saat container database pertama kali dibuat. Aplikasi akan tersedia di
`http://localhost:8080`.

Cek kesehatan:
curl http://localhost:8080/health

Respon yang diharapkan: `{"status":"ok"}`.

---

## Migrasi Database

File migrasi: `001_init.sql`. Tabel yang dibuat:
- `users`
- `disbursements` (dengan kolom `version`, `deleted_at`, `bank_code`)
- `idempotency_records` (dengan `response_body` JSONB, `response_created`, `deleted_at`)
- `audit_logs` (dengan `before_data` / `after_data` JSONB, `deleted_at`)
- `refresh_tokens` (dengan `revoked`, `expires_at`, `deleted_at`)

Semua constraint dan indeks yang relevan sudah disertakan.

---

## Menjalankan Test

- Unit test:
  go test ./...
- Integration test (memerlukan service berjalan):
  go test ./integration -tags=integration -v

---

## Dokumentasi Endpoint

### Autentikasi

#### Login
curl -X POST http://localhost:8080/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"superadmin","password":"superadmin123"}'

Response: `{"token":"<access>","refresh_token":"<refresh>"}`

#### Refresh Token
curl -X POST http://localhost:8080/auth/refresh \
  -H 'Content-Type: application/json' \
  -d '{"refresh_token":"<refresh>"}'

Response: `{"token":"<access_baru>"}`

#### Logout
curl -X POST http://localhost:8080/auth/logout \
  -H 'Content-Type: application/json' \
  -d '{"refresh_token":"<refresh>"}'

Response: `{"message":"logged out"}`

### Disbursement

#### Buat disbursement
Mendukung idempotensi melalui header `Idempotency-Key`. Jika kunci sama
digunakan dalam 24 jam, respon di-replay dengan header `X-Idempotent-Replayed: true`.

curl -X POST http://localhost:8080/disbursements \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -H 'Idempotency-Key: <uuid-v4>' \
  -d '{"recipient_name":"Budi","account_number":"123","bank_code":"BCA","amount":1250000,"note":"Pembayaran"}'

Response: `{"success":true,"data":{...}}`

#### Daftar disbursement
curl "http://localhost:8080/disbursements?page=1&limit=20&status=PENDING" \
  -H 'Authorization: Bearer <token>'

Response: `{"success":true,"data":[...],"meta":{...}}`

#### Detail disbursement
curl http://localhost:8080/disbursements/<id> \
  -H 'Authorization: Bearer <token>'

#### Ubah status (admin/superadmin)
Optimistic locking diterapkan; tidak perlu mengirim versi – ditangani internal.

curl -X PATCH http://localhost:8080/disbursements/<id>/status \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"status":"APPROVED","note":"Sudah ok"}'

#### Hapus (superadmin, hanya status PENDING)
Soft delete: `deleted_at` diisi, data tidak hilang.

curl -X DELETE http://localhost:8080/disbursements/<id> \
  -H 'Authorization: Bearer <token>'

### Audit Log (superadmin)
curl "http://localhost:8080/audit-logs?limit=10" \
  -H 'Authorization: Bearer <token>'

---

## Arsitektur & Keputusan Desain

Arsitektur berlapis: `handler → service → repository → model`.
- **Idempotensi**: Menggunakan tabel `idempotency_records` di PostgreSQL. Saat terjadi
  request konkuren yang sama, error `duplicate key` ditangkap, lalu record yang sudah
  ada di-replay. Response disimpan dalam format JSON agar replay identik.
- **Concurrency**: Optimistic locking via kolom `version`. Update status menggunakan
  `WHERE version = expected_version`. Jika tidak ada baris yang terpengaruh, error
  konflik dikembalikan.
- **Audit log**: Dicatat di tabel `audit_logs` secara asynchronous (goroutine).
  Kegagalan penulisan audit tidak menggagalkan operasi utama.
- **Refresh token**: Disimpan di database (`refresh_tokens`) dengan hash, masa berlaku,
  dan flag `revoked`. Access token JWT berlaku 15 menit, refresh token 7 hari.
- **Soft delete**: Kolom `deleted_at` pada tabel `disbursements` (dan beberapa tabel
  pendukung) digunakan agar data tidak hilang secara fisik.

Keputusan lebih rinci tersedia di `ARCHITECTURE.md`.

---

## Verifikasi Spesifikasi

| Persyaratan                         | Status |
|-------------------------------------|--------|
| Idempotensi dengan replay           | Ok     |
| Concurrency-safe approval           | Ok     |
| Refresh token lifecycle             | Ok     |
| Audit log non-blocking              | Ok     |
| Soft delete                         | Ok     |
| Structured logging + X-Request-ID   | Ok     |
| Unit test (admin_fee, idempotensi, concurrency) | Ok     |