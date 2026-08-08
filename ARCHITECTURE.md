## 1.1 Idempotency

**Mekanisme**:
Setiap permintaan `POST /disbursements` dapat menyertakan header `Idempotency-Key`.
Server menyimpan record idempotensi di tabel `idempotency_records` (PostgreSQL) dengan
struktur:
- `idempotency_key` (unique)
- `response_body` (JSONB)
- `response_code`
- `created_at`

**Alur:**
1. Saat permintaan masuk, server mencari record dengan kunci yang sama dan usia <= 24 jam.
2. Jika ditemukan, server mengembalikan `response_body` yang tersimpan, menetapkan
   header `X-Idempotent-Replayed: true`, tanpa menjalankan logika bisnis.
3. Jika tidak ditemukan, proses pembuatan disbursement dijalankan dalam transaksi.
   Setelah berhasil, response JSON asli (format `{"success":true,"data":{...}}`)
   disimpan ke `idempotency_records`.
4. Jika terjadi race condition (dua permintaan konkuren masuk bersamaan), salah satu
   transaksi akan gagal dengan pelanggaran unique constraint. Error tersebut ditangkap,
   lalu server mengambil record yang baru dibuat oleh permintaan pertama dan
   mereplay-nya. Dengan demikian tidak ada error 500 yang terlihat oleh klien.

**Penyimpanan state:**
Database PostgreSQL, memanfaatkan unique constraint untuk menjamin atomisitas.
Pendekatan ini tahan terhadap restart layanan dan bekerja tanpa koordinasi tambahan
antar instance.

**Trade-off:**
- Menambah beban tulis kecil dan penggunaan storage untuk response body.
- Alternatif in-memory (Redis) lebih cepat tetapi menambah kompleksitas infrastruktur
  dan tidak persisten secara default. Untuk cakupan proyek ini, solusi berbasis
  database sudah memadai.

## 1.2 Concurrency & Locking

**Pendekatan: Optimistic Locking**

Setiap baris di tabel `disbursements` memiliki kolom `version` (integer).
Ketika status disbursement diubah (approve/reject), service:
1. Membaca disbursement beserta `version` saat ini.
2. Menjalankan `UPDATE disbursements SET status = ?, version = version+1 WHERE id = ? AND version = ?`.
3. Jika `RowsAffected == 0`, berarti telah terjadi modifikasi bersamaan, dan server
   mengembalikan error konflik (HTTP 409) dengan pesan jelas.

**Alasan pemilihan:**
- Sebagian besar operasi approval tidak bersaing pada baris yang sama; optimistic
  locking memberikan throughput tinggi tanpa mengunci baris untuk pembacaan.
- Menghindari deadlock dan latensi tambahan dari `SELECT FOR UPDATE`.

**Trade-off:**
- Jika konflik sering terjadi, klien akan sering menerima error dan harus mengulang
  permintaan. Untuk skenario dengan tingkat konflik rendah, pendekatan ini sudah cukup.
- Tidak memerlukan koordinasi eksternal; semua logika berada di database.

**Alternatif:**
- Pessimistic locking (`SELECT ... FOR UPDATE`) bisa digunakan bila tingkat konflik
  tinggi, tetapi akan memblokir permintaan lain dan menambah latensi.

## Catatan Tambahan
- Audit log ditulis setelah transaksi utama berhasil, menggunakan goroutine agar
  tidak memblokir. Jika terjadi kegagalan, hanya dicatat di log server; operasi
  utama tetap berhasil.
- Refresh token disimpan di database (tabel `refresh_tokens`) dengan hash dan masa
  berlaku, sehingga logout dapat langsung mencabut token. Access token tetap
  stateless (JWT).
- Structured logging dengan request ID (UUID) diterapkan di setiap lapisan untuk
  kemudahan penelusuran.