# Register Risiko Keamanan (Living Risk Register)

Skala: L (kemungkinan) dan I (dampak) 1–3; skor = L × I; Low (1–2), Medium (3–4),
High (6–9). Status merujuk pada branch mitigasi `mitigasi-ksi`.

| ID | Referensi AUD | Risiko | L | I | Skor | Status | Mitigasi yang diterapkan | Sisa risiko / tindak lanjut |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| F-01 | AUD-03.4 | Tidak ada pembatasan percobaan login/register (brute force) | 3 | 2 | 6 High | Mitigated | Rate limit per IP dan per identifier (Redis, fallback memori) pada semua alias login/register; respons 429 + `Retry-After`; audit `security.rate_limited` | Pertimbangkan CAPTCHA/lockout setelah ambang; pantau alert 429 |
| F-02 | AUD-07.2, 07.3 | Token sesi tidak dapat dicabut dan berlaku 7 hari | 2 | 3 | 6 High | Mitigated | Access token 15 menit + `jti` + `ver`; refresh token 7 hari berotasi (hash SHA-256 di `refresh_tokens`); `POST /api/auth/logout` mencabut semua sesi; bump `token_version` + revoke refresh saat ganti password/role | Rotasi secret berkala; pemantauan reuse refresh token |
| F-03 | AUD-06.4, 09.3 | Pesan error database bocor ke klien | 2 | 2 | 4 Medium | Mitigated | `WithCause` hanya untuk log server; `WriteError` hanya mengirim `details` untuk 400/409/422; log error server dengan `request_id`; pesan error database generik | Audit log akses operator DB; uji ulang endpoint error baru |
| F-04 | AUD-07.4, 09.2 | Token di localStorage/cookie JS dan query string WebSocket | 2 | 3 | 6 High | Mitigated | Access token hanya di memori; refresh token cookie HttpOnly/SameSite/Secure (produksi); WS memakai tiket sekali pakai 30 detik (`POST /api/ws-ticket`, Redis GETDEL); header CSP, X-Content-Type-Options, X-Frame-Options, Referrer-Policy | Evaluasi CSP lebih ketat untuk Swagger; monitor penyalahgunaan tiket |
| F-05 | AUD-04.2, 04.4 | `project_id` lintas workspace tidak divalidasi | 2 | 2 | 4 Medium | Mitigated | Validasi project harus ada dan `project.WorkspaceID == workspaceID` pada create/update dokumen (403/404) sebelum menulis | Tambah uji otorisasi lintas workspace pada CI |
| F-06 | AUD-01.1–01.3, 02.1, 04.1 | Dokumen tata kelola keamanan belum tersedia | 3 | 1 | 3 Medium | Mitigated | Folder `docs/security/`: inventaris aset, klasifikasi, CIA, risk register, access control matrix, checklist peninjauan | Tinjau ulang setiap rilis/perubahan arsitektur |
| F-07 | AUD-10.1–10.3 | Audit trail tidak memadai | 2 | 2 | 4 Medium | Mitigated | Tabel `audit_logs`; event login sukses/gagal (tanpa password), logout, refresh, ganti password, 401/403, 429, dan mutasi data dengan aktor, IP, `request_id`; kebijakan retensi 90 hari dan ambang alarm | Integrasikan ekspor ke SIEM/alarm otomatis |

## Catatan status

- Status "Mitigated" berarti perubahan sudah diuji pada branch `mitigasi-ksi`
  (unit test + retest API/UI); belum di-push/merge sampai persetujuan.
- Temuan baru wajib ditambahkan ke tabel ini beserta pemilik dan target tanggal.
