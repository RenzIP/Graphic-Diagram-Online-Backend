# Access Control Matrix

Matriks ini direkonstruksi dari pemeriksaan kode service, handler, router, dan
middleware (`router/router.go`, `middleware/auth.go`, `middleware/admin_db.go`,
`service/workspace_service.go`, `service/project_service.go`,
`service/document_service.go`, `service/comment_service.go`).

Keterangan: ✓ = diizinkan, ✗ = ditolak, — = tidak berlaku, * = hanya pemilik
objek/anggota terkait.

## 1. Role aplikasi dan workspace

| Role | Cakupan |
| --- | --- |
| Tamu (tanpa token) | Hanya halaman/endpoint publik dan mode lokal di peramban |
| User terautentikasi | Akses ke workspace tempat ia menjadi anggota; panel admin memeriksa role global dari DB |
| Admin global | Endpoint `/api/admin/*` (lihat, ubah role/hapus pengguna, hapus workspace/dokumen). Tidak ada endpoint admin untuk membuat atau mengubah workspace/proyek. Admin tidak otomatis menjadi anggota workspace mana pun. |
| Owner | Anggota workspace dengan hak penuh atas workspace, proyek, dokumen, dan anggota |
| Editor | Anggota workspace yang dapat membuat/mengubah proyek dan dokumen, me-restore versi, serta berkomentar |
| Viewer | Anggota workspace hanya baca untuk proyek/dokumen, tetapi tetap boleh menulis komentar |

## 2. Matriks akses resource

| Resource / aksi | Admin global | Owner | Editor | Viewer | Non-anggota / tamu | Enforcement |
| --- | --- | --- | --- | --- | --- | --- |
| Lihat workspace/proyek/dokumen | ✓ daftar workspace/dokumen via `/api/admin/*` (proyek hanya hitungan di overview); detail tetap butuh keanggotaan | ✓ | ✓ | ✓ | ✗ 401/403 | `middleware.Auth`, `RequireMembership` |
| Buat workspace baru (milik sendiri) | ✓ (tanpa endpoint admin; dibuat atas nama sendiri) | ✓ | ✓ | ✓ | ✓ jika terautentikasi / ✗ 401 tamu | `WorkspaceService.Create` |
| Ubah workspace | ✗ tidak ada endpoint admin (hanya jika owner) | ✓ | ✗ 403 | ✗ 403 | ✗ 403 | `WorkspaceService.Update` (owner) |
| Hapus workspace | ✓ via `DELETE /api/admin/workspaces/:id` | ✓ | ✗ 403 | ✗ 403 | ✗ | `RequireDBAdmin`; `WorkspaceService.Delete` (owner) |
| Kelola anggota workspace | ✗ tidak ada endpoint admin | ✓ | ✗ 403 | ✗ 403 | ✗ 403 | `WorkspaceService.AddMember/UpdateMemberRole/RemoveMember` (owner; anggota boleh keluar sendiri) |
| Buat/ubah proyek | ✗ tidak ada endpoint admin (hanya jika anggota owner/editor) | ✓ | ✓ | ✗ 403 | ✗ 403 | `ProjectService.Create/Update` (role ≠ viewer) |
| Hapus proyek | ✗ tidak ada endpoint admin | ✓ | ✗ 403 | ✗ 403 | ✗ 403 | `ProjectService.Delete` (owner) |
| Buat/ubah dokumen | ✗ tidak ada endpoint admin (hanya jika anggota owner/editor) | ✓ | ✓ | ✗ 403 | ✗ 403 | `DocumentService.Create/Update` (role ≠ viewer) |
| Restore versi dokumen | ✗ tidak ada endpoint admin | ✓ | ✓ | ✗ 403 | ✗ 403 | `DocumentService.RestoreVersion` (role ≠ viewer) |
| Hapus dokumen | ✓ via `DELETE /api/admin/documents/:id` | ✓ | ✗ 403 | ✗ 403 | ✗ 403 | `RequireDBAdmin`; `DocumentService.Delete` (owner) |
| Komentar/chat dokumen | ✓ jika anggota (semua role workspace) | ✓ | ✓ | ✓ (boleh menulis komentar) | ✗ 403 | `CommentService` (semua anggota; edit body hanya penulis; hapus penulis atau owner) |
| WebSocket dokumen | ✓ jika anggota | ✓ | ✓ | ✓ (tanpa mutasi) | ✗ | Tiket sekali pakai + `AuthorizeDocumentAccess` |
| Panel admin (pengguna, role, workspace, dokumen) | ✓ | ✗ 403 | ✗ 403 | ✗ 403 | ✗ 401 | `RequireDBAdmin` (role & status dari DB) |
| Logout / refresh | ✓ | ✓ | ✓ | ✓ | — | `POST /api/auth/logout`, `/api/auth/refresh` |

## 3. Aturan tambahan

- **Admin global**: tidak memiliki endpoint untuk membuat atau mengubah
  workspace maupun proyek, dan tidak otomatis melewati pemeriksaan keanggotaan
  atau role workspace pada endpoint biasa (`/api/workspaces`, `/api/projects`, `/api/documents`).
  Satu-satunya aksi admin global atas workspace/dokumen adalah daftar dan hapus
  melalui `/api/admin/*`.
- **Editor**: boleh me-restore versi dokumen (`RestoreVersion`) selama ia bukan
  viewer, tetapi tetap tidak boleh menghapus dokumen atau proyek (owner saja).
- **Viewer**: boleh membuat komentar dan mengubah status resolved thread; edit
  isi komentar hanya oleh penulisnya dan hapus komentar oleh penulis atau owner.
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
