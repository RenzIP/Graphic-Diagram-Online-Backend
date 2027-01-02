# GraDiOl Backend

Backend service untuk **GraDiOl (Graphic Diagram Online)**, platform editor diagram kolaboratif berbasis web. Menyediakan REST API (workspace, proyek, dokumen diagram, riwayat versi, komentar/chat), autentikasi lokal dan OAuth, panel admin, serta WebSocket untuk kolaborasi realtime.

## Anggota Kelompok

| NPM | Nama | GitHub |
| --- | --- | --- |
| 714240032 | Mochamad Fauzi Nur Fadilah | [@Fauzinrfdlh10](https://github.com/Fauzinrfdlh10) |
| 714240060 | Muhammad Bagus Tri Atmaja | [@BAGUS0630](https://github.com/BAGUS0630) |

## Tech Stack

| Teknologi | Fungsi |
| --- | --- |
| Go 1.25 | Bahasa utama |
| Fiber v2 | HTTP framework + WebSocket |
| GORM | ORM PostgreSQL |
| PostgreSQL / Supabase | Database utama (hanya database; autentikasi bukan Supabase Auth) |
| Redis | Presence tracking, node locks, pub/sub |
| JWT HS256 (self-signed) + bcrypt | Autentikasi sesi (access token 15 menit + refresh token 7 hari berotasi) dan hash password |
| OAuth 2.0 Google & GitHub | Login pihak ketiga |

## Fitur Utama

- Autentikasi lokal (`username`/`email` + password) dan OAuth Google/GitHub.
- Workspace, anggota workspace (owner/editor/viewer), proyek, dokumen diagram, riwayat versi dan restore.
- Komentar/chat diskusi pada dokumen dengan notifikasi realtime lewat WebSocket.
- Panel admin global (`/api/admin/*`): ringkasan, pengguna, role, workspace, dokumen.
- WebSocket kolaborasi realtime di `/ws/:documentId`.

## Instalasi

```bash
cp .env.example .env
go mod download
```

Isi variabel lingkungan utama di `.env` (lihat `.env.example` untuk daftar lengkap; jangan commit `.env`):

```env
PORT=8080
ENV=development
SUPABASE_DATABASE_URL=postgresql://<user>:<password>@<host>:5432/<db>
JWT_SECRET=<rahasia-acak>
FRONTEND_URL=http://localhost:3000,http://localhost:3001
BACKEND_URL=http://localhost:8080
REDIS_URL=redis://localhost:6379
GOOGLE_CLIENT_ID=...        # opsional
GOOGLE_CLIENT_SECRET=...    # opsional
GITHUB_CLIENT_ID=...        # opsional
GITHUB_CLIENT_SECRET=...    # opsional
```

Catatan:

- `JWT_SECRET` wajib diisi dan tidak boleh memakai nilai default ketika `ENV=production`.
- Untuk development lokal, izinkan kedua port frontend (`FRONTEND_URL=http://localhost:3000,http://localhost:3001`); jika hanya satu yang diizinkan, login/register dari port lain gagal dengan `Failed to fetch` akibat CORS.
- `BACKEND_URL` harus menunjuk ke port yang sama dengan callback OAuth yang didaftarkan di penyedia.

## Database dan Migrasi

Schema PostgreSQL tersedia di `supabase/schema.sql` (dan SQL per tabel di `migrations/`, serta `supabase/migrations/`).

```bash
go run ./cmd/migrate setup   # membuat tabel dan indeks
go run ./cmd/migrate seed    # mengisi data demo
go run ./cmd/migrate reset   # hapus lalu buat ulang schema (destruktif)
```

## Akun Dummy untuk Pengujian

Jangan pernah menulis nilai password ke repository; atur lewat variabel lingkungan atau file `.env`/`.env.e2e.backend` yang di-ignore git.

| Command | Akun | Variabel lingkungan | Keterangan |
| --- | --- | --- | --- |
| `go run ./cmd/e2eseed` | `gradiol_e2e` | `E2E_SEED_PASSWORD` | Membuat akun uji, workspace `E2E Workspace`, proyek, dan dokumen contoh secara idempoten. |
| `go run ./cmd/e2eadminseed` | `gradiol_e2e_admin` | `E2E_ADMIN_PASSWORD` | Membuat akun admin global untuk uji `/admin`; hanya menerima database lokal (`localhost`/`127.0.0.1`). |

Contoh (nilai password diisi sendiri di `.env` lokal):

```bash
set -a && . ./.env && set +a
go run ./cmd/e2eseed
go run ./cmd/e2eadminseed
```

## Menjalankan

```bash
go run ./cmd/api
```

Server berjalan di `http://localhost:8080`. Health check: `http://localhost:8080/api/health`. Dokumentasi Swagger UI tersedia di `http://localhost:8080/docs/`.

### Docker Compose

```bash
docker compose up --build
```

Compose menjalankan PostgreSQL dan Redis lokal, menyiapkan tabel backend, lalu menjalankan API di `http://localhost:8080`. Hentikan dengan `Ctrl+C` lalu `docker compose down`; `docker compose down -v` akan menghapus data database.

### Deploy ke Render

Blueprint deploy ada di `render.yaml` (auto-deploy saat push ke `main`). Binary yang dijalankan adalah `./bin/gradiol-api`; migrasi dijalankan manual dari Render Shell dengan `./bin/gradiol-migrate setup`. Variabel produksi (secrets) diisi di dashboard Render: `ENV`, `JWT_SECRET`, `SUPABASE_DATABASE_URL`, `FRONTEND_URL`, `BACKEND_URL`, `REDIS_URL`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`.

## Daftar Endpoint

### Publik dan autentikasi

| Method | Endpoint | Deskripsi |
| --- | --- | --- |
| GET | `/api/health` | Health check |
| POST | `/api/auth/register`, `/api/register`, `/register` | Registrasi akun (alias) |
| POST | `/api/auth/login`, `/api/login`, `/login` | Login akun (alias) |
| POST | `/api/auth/refresh` | Rotasi refresh token dan terbitkan access token baru |
| POST | `/api/auth/logout`, `/api/logout`, `/logout` | Cabut sesi akun (access token lama ditolak, refresh token dicabut) |
| GET | `/api/auth/google` | Mulai OAuth Google |
| GET | `/api/auth/google/callback` | Callback OAuth Google |
| GET | `/api/auth/github` | Mulai OAuth GitHub |
| GET | `/api/auth/github/callback` | Callback OAuth GitHub |

### Terautentikasi (`Authorization: Bearer <token>`)

| Method | Endpoint | Deskripsi |
| --- | --- | --- |
| GET | `/api/auth/me` | Profil pengguna saat ini |
| PUT | `/api/auth/profile` | Ubah profil |
| PUT/POST | `/api/change-password` | Ubah password |
| GET/POST | `/api/workspaces` | Daftar / buat workspace |
| PUT/DELETE | `/api/workspaces/:id` | Ubah / hapus workspace |
| GET/POST | `/api/workspaces/:id/members` | Daftar / tambah anggota |
| PUT/DELETE | `/api/workspaces/:id/members/:userId` | Ubah role / hapus anggota |
| GET | `/api/workspaces/:id/projects` | Daftar proyek dalam workspace |
| POST | `/api/projects` | Buat proyek |
| PUT/DELETE | `/api/projects/:id` | Ubah / hapus proyek |
| GET | `/api/documents/recent` | Dokumen terbaru |
| GET | `/api/projects/:id/documents` | Daftar dokumen dalam proyek |
| GET | `/api/documents/:id` | Detail dokumen |
| POST | `/api/documents` | Buat dokumen |
| PUT/DELETE | `/api/documents/:id` | Ubah / hapus dokumen |
| GET | `/api/documents/:id/versions` | Daftar versi dokumen |
| POST | `/api/documents/:id/versions/:version/restore` | Pulihkan versi |
| GET | `/api/documents/:id/comments` | Daftar komentar/chat dokumen |
| GET | `/api/documents/:id/comments/members` | Anggota yang dapat disebut |
| POST | `/api/documents/:id/comments` | Kirim komentar |
| PUT/DELETE | `/api/comments/:id` | Ubah / hapus komentar |
| POST | `/api/ws-ticket` | Terbitkan tiket WebSocket sekali pakai (30 detik) untuk satu dokumen |

### Admin global (role admin dari database)

| Method | Endpoint | Deskripsi |
| --- | --- | --- |
| GET | `/api/admin/overview` | Ringkasan dashboard admin |
| GET | `/api/admin/users` | Daftar pengguna |
| PUT | `/api/admin/users/:id/role` | Ubah role pengguna |
| DELETE | `/api/admin/users/:id` | Hapus pengguna |
| GET | `/api/admin/workspaces` | Daftar workspace |
| DELETE | `/api/admin/workspaces/:id` | Hapus workspace |
| GET | `/api/admin/documents` | Daftar dokumen |
| DELETE | `/api/admin/documents/:id` | Hapus dokumen |

## WebSocket

WebSocket tidak lagi menerima JWT di URL. Klien meminta tiket sekali pakai lewat
`POST /api/ws-ticket` (header `Authorization: Bearer <access token>`, body
`{"document_id":"<uuid>"}`), lalu tersambung dengan tiket tersebut:

```text
ws://localhost:8080/ws/:documentId?ticket=<tiket>
```

Tiket berumur 30 detik, disimpan di Redis (fallback in-memory), dan dihapus saat
dipakai pertama kali. Otorisasi keanggotaan workspace tetap diperiksa saat koneksi.

Refresh token sesi dikirim backend sebagai cookie `refresh_token` (`HttpOnly`,
`SameSite=Lax` di development / `None; Secure` di production, `Path=/`), bukan di
badan respons JSON; access token berumur 15 menit disimpan klien di memori.

## Catatan Rate Limit

Endpoint login dan register (semua alias: `/login`, `/register`, `/api/login`, `/api/register`, `/api/auth/login`, `/api/auth/register`) dibatasi per IP dan per identifier (username/email) dalam jendela 1 menit. Default: login 10 percobaan/menit dan register 5 percobaan/menit; dapat diatur lewat `RATE_LIMIT_LOGIN` dan `RATE_LIMIT_REGISTER`. Penghitung disimpan di Redis (fallback in-memory bila Redis tidak tersedia) dan respons yang dibatasi mengembalikan HTTP 429 `RATE_LIMITED` dengan header `Retry-After`.

## Catatan Keamanan Rilis

- `JWT_SECRET` wajib diisi dan tidak boleh bernilai default `dev-secret-change-me` pada semua `ENV` (development, staging, production).
- Swagger UI `/docs/` hanya didaftarkan ketika `ENV` bukan `production`.
- Endpoint yang memakai cookie sesi (`POST /api/auth/refresh`, `/api/auth/logout`, `/logout`) dilindungi pemeriksaan `Origin`/`Referer` terhadap `FRONTEND_URL`/`BACKEND_URL`; klien non-browser dapat memakai header `Authorization: Bearer` atau `refresh_token` di body JSON.

## Dokumentasi

- `docs/BACKEND-CHANGES.md` — catatan perubahan backend per fase.
- `docs/swagger.yaml` / `docs/swagger.json` — spesifikasi API (Swagger).
- `docs/security/README.md` — tata kelola keamanan: inventaris aset, klasifikasi, CIA, risk register, access control matrix, checklist peninjauan, retensi & alarm audit log.
- `migrations/` dan `supabase/schema.sql` — schema database (termasuk `refresh_tokens` dan `audit_logs`).
