# Access Control Matrix

Matriks ini direkonstruksi dari pemeriksaan kode service dan middleware
(`middleware/auth.go`, `middleware/admin_db.go`, `service/workspace_service.go`,
`service/document_service.go`, `service/comment_service.go`).

Keterangan: ✓ = diizinkan, ✗ = ditolak, — = tidak berlaku, * = hanya pemilik
objek/anggota terkait.

## 1. Role aplikasi dan workspace

| Role | Cakupan |
| --- | --- |
| Tamu (tanpa token) | Hanya halaman/endpoint publik dan mode lokal di peramban |
| User terautentikasi | Akses ke workspace tempat ia menjadi anggota; panel admin memeriksa role global dari DB |
| Admin global | Endpoint `/api/admin/*` |
| Owner | Anggota workspace dengan hak penuh atas workspace dan dokumen |
| Editor | Anggota workspace yang dapat mengubah dokumen/komentar |
| Viewer | Anggota workspace hanya baca |

## 2. Matriks akses resource

| Resource / aksi | Admin global | Owner | Editor | Viewer | Non-anggota / tamu | Enforcement |
| --- | --- | --- | --- | --- | --- | --- |
| Lihat workspace/proyek/dokumen | ✓ (admin panel) | ✓ | ✓ | ✓ | ✗ 401/403 | `middleware.Auth`, `RequireMembership` |
| Buat/ubah/hapus workspace | ✓ (admin) / owner | ✓ | ✗ 403 | ✗ 403 | ✗ 401 | `WorkspaceService.Update/Delete` |
| Kelola anggota workspace | ✓ (admin) / owner | ✓ | ✗ | ✗ | ✗ | `WorkspaceService` |
| Buat/ubah proyek | ✓ | ✓ | ✗ | ✗ | ✗ 403 | `ProjectService` |
| Buat/ubah dokumen | ✓ | ✓ | ✓ | ✗ 403 | ✗ 403 | `DocumentService` |
| Hapus dokumen / restore versi | ✓ (admin) | ✓ | ✗ (hapus/restore) | ✗ | ✗ | `DocumentService.Delete/RestoreVersion` |
| Komentar/chat dokumen | ✓ | ✓ | ✓ | ✓ baca; tulis ✗ | ✗ | `CommentService` |
| WebSocket dokumen | ✓ | ✓ | ✓ | ✓ (tanpa mutasi) | ✗ | Tiket sekali pakai + `AuthorizeDocumentAccess` |
| Panel admin (pengguna, role, workspace, dokumen) | ✓ | ✗ 403 | ✗ 403 | ✗ 403 | ✗ 401 | `RequireDBAdmin` (role & status dari DB) |
| Logout / refresh | ✓ | ✓ | ✓ | ✓ | — | `POST /api/auth/logout`, `/api/auth/refresh` |

## 3. Aturan tambahan

- **Validasi relasi**: `project_id` pada dokumen harus milik workspace dokumen
  (`service/document_service.go`, F-05).
- **Token sesi**: access token wajib memiliki `jti` dan `ver` yang cocok dengan
  `user_profiles.token_version`; token dicabut setelah logout/ganti password/
  perubahan role (F-02).
- **WebSocket**: koneksi memerlukan tiket sekali pakai dari `POST /api/ws-ticket`
  yang diperiksa keanggotaan workspace-nya; token JWT tidak diterima di query URL
  (F-04).
- **Percobaan login**: dibatasi per IP dan per identifier; respons 429 setelah
  batas tercapai (F-01).
- **Semua keputusan otorisasi** dilakukan di server; UI hanya menyembunyikan
  kontrol, bukan pengganti pemeriksaan server.
