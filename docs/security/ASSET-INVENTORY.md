# Inventaris Aset, Klasifikasi Sensitivitas, dan Analisis CIA

Pemilik aset: tim GraDiOl (Backend/Frontend). Ruang lingkup: backend Go/Fiber,
PostgreSQL, Redis, serta berkas konfigurasi deployment.

## 1. Inventaris aset

| ID | Aset | Lokasi | Klasifikasi | CIA | Retensi |
| --- | --- | --- | --- | --- | --- |
| A-01 | Profil pengguna (username, email, nama, avatar, role, status) | Tabel `user_profiles` | Internal (email: terbatas) | C: tinggi, I: tinggi, A: tinggi | Selama akun aktif |
| A-02 | Hash kata sandi (bcrypt) | Kolom `user_profiles.password` | Rahasia | C: tinggi, I: tinggi, A: tinggi | Selama akun aktif |
| A-03 | Token akses JWT (15 menit) | Memori klien (frontend) | Rahasia | C: tinggi, I: tinggi, A: sedang | 15 menit |
| A-04 | Refresh token (hash SHA-256) | Tabel `refresh_tokens`; cookie HttpOnly di klien | Rahasia | C: tinggi, I: tinggi, A: tinggi | 7 hari / sampai logout |
| A-05 | Versi token sesi (`token_version`) | `user_profiles.token_version` | Internal | I: tinggi | Selama akun aktif |
| A-06 | Workspace, proyek, dokumen diagram | `workspaces`, `projects`, `documents` | Internal | C: sedang, I: tinggi, A: tinggi | Selama data aktif |
| A-07 | Riwayat versi dokumen | `document_versions` | Internal | C: sedang, I: tinggi, A: sedang | 50 versi terbaru ditampilkan |
| A-08 | Komentar/chat dokumen | `document_comments` | Internal | C: sedang, I: tinggi, A: sedang | Selama dokumen aktif |
| A-09 | Log audit keamanan | `audit_logs` | Internal (terbatas) | C: tinggi, I: tinggi, A: sedang | 90 hari (kebijakan) |
| A-10 | Tiket WebSocket sekali pakai | Redis `ws:ticket:*` (fallback memori) | Rahasia | C: tinggi, I: tinggi, A: sedang | 30 detik |
| A-11 | Penghitung rate limit | Redis `ratelimit:*` (kunci di-hash) | Internal | I: tinggi, A: sedang | 1 menit |
| A-12 | Presence/lock kolaborasi | Redis | Internal | I: sedang, A: sedang | Selama sesi editor |
| A-13 | Kredensial konfigurasi (`JWT_SECRET`, URL DB, secret OAuth, Redis) | Environment / secret manager; `.env` tidak di-commit | Rahasia | C: tinggi, I: tinggi, A: tinggi | Sampai rotasi |
| A-14 | Kode sumber, schema, migrasi | Repositori Git | Internal/publik terbatas | C: sedang, I: tinggi, A: tinggi | Riwayat Git |

## 2. Klasifikasi sensitivitas

| Kelas | Definisi | Contoh |
| --- | --- | --- |
| Publik | Boleh diketahui umum | Dokumentasi API, README |
| Internal | Hanya untuk pengguna/operasional aplikasi | Workspace, proyek, diagram, audit log |
| Rahasia | Kebocoran berdampak langsung pada akun/sistem | Hash password, refresh token, tiket WS, secret konfigurasi |

## 3. Analisis CIA per kelompok aset

| Kelompok | Confidentiality | Integrity | Availability |
| --- | --- | --- | --- |
| Kredensial & sesi (A-02, A-03, A-04, A-05, A-13) | bcrypt + `json:"-"`, access token di memori, refresh token HttpOnly + hash di DB, token version | Tanda tangan HS256 diverifikasi; rotasi refresh token; pencabutan sesi | Token pendek + refresh; fallback Redis ke memori untuk rate limit/tiket |
| Data diagram (A-06, A-07, A-08) | Otorisasi per workspace (owner/editor/viewer), validasi relasi `project_id` | Optimistic locking (`If-Match`), validasi input, transaksi DB | Backup PostgreSQL, pengembalian versi dokumen |
| Log audit (A-09) | Akses DB terbatas, tanpa password/token/body | Insert-only dari aplikasi; berisi aktor, aksi, objek, hasil | Retensi 90 hari; dapat diekspor ke SIEM |
| Layanan pendukung (A-10, A-11, A-12) | Tiket sekali pakai dan kunci ber-hash | Single-use ticket (GETDEL), rate limit per IP/identifier | Degradasi graceful bila Redis tidak tersedia |

## 4. Pemilik dan tanggung jawab

- Pemilik data: tim GraDiOl (produk).
- Operasional database/secret: pengelola deployment (Render/Docker).
- Peninjauan daftar aset: setiap penambahan tabel, endpoint, atau integrasi baru.
