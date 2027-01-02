# Checklist Peninjauan Keamanan (Rilis / Perubahan Arsitektur)

Lampirkan checklist ini pada pull request yang mengubah autentikasi, otorisasi,
skema basis data, penanganan error, atau konfigurasi deployment.

## Autentikasi & sesi

- [ ] Access token berumur pendek (≤ 15 menit) dan membawa `jti` + `ver`.
- [ ] Refresh token disimpan sebagai hash, berotasi, dan dikirim lewat cookie HttpOnly.
- [ ] Logout, ganti password, dan perubahan role mencabut sesi lama.
- [ ] Endpoint baru yang sensitif berada di balik `middleware.Auth` (dan `RequireDBAdmin` untuk admin).

## Otorisasi & isolasi data

- [ ] Setiap akses resource memeriksa keanggotaan workspace dan role yang sesuai.
- [ ] Relasi antar-entitas (`project_id`, `workspace_id`, `document_id`) divalidasi
      agar tidak melintasi workspace.
- [ ] WebSocket memakai tiket sekali pakai dan memeriksa keanggotaan.

## Input & output

- [ ] Validasi DTO berjalan (`pkg.Validate`) dan input tidak dipercaya.
- [ ] Respons error tidak membocorkan pesan internal; detail hanya untuk validasi/konflik terstruktur.
- [ ] Header keamanan (CSP, X-Content-Type-Options, X-Frame-Options, Referrer-Policy) aktif.
- [ ] CORS hanya mengizinkan origin yang dikonfigurasi dan mendukung `credentials` dengan benar.

## Data & rahasia

- [ ] Tidak ada `.env`, token, password, atau kunci privat di commit baru.
- [ ] Migrasi SQL/idempoten disertakan untuk perubahan skema; tidak menghapus data tanpa rencana rollback.
- [ ] Password di-hash bcrypt dan tidak pernah diserialisasi/log.

## Logging & audit

- [ ] Event keamanan penting dicatat di `audit_logs` (login, penolakan akses, 429, mutasi data) dengan aktor dan `request_id`.
- [ ] Log tidak memuat password, token, cookie, atau body permintaan.
- [ ] Retensi 90 hari dan ambang alarm (lihat `README.md`) masih sesuai.

## Pengujian

- [ ] `go test ./...` lulus (atau kegagalan yang ada sudah terdokumentasi dan bukan regresi).
- [ ] Retest API dengan curl/Postman untuk jalur bahagia dan jalur serangan utama.
- [ ] Uji UI untuk alur login, refresh, logout, dan WebSocket.
- [ ] Perbarui `RISK-REGISTER.md` bila ada temuan/risiko baru.
