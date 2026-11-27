# BACKEND-CHANGES — audit dan rencana perubahan (B0)

Status: **B0 selesai**. Belum ada migrasi yang diterapkan oleh sesi ini dan belum ada endpoint lama yang diubah. Perubahan kode sejauh ini hanya penambahan perintah seed uji dan satu nama variabel lingkungan di `.env.example`.

Catatan lingkungan (setelah Docker tersedia): container `db` lokal memakai `POSTGRES_DB=gradiol`, `POSTGRES_USER=gradiol`, dan volume `postgres_data`; skema `documents`, `document_versions`, `projects`, `user_profiles`, `workspace_members`, `workspaces` sudah ada di situ. Ini yang dipakai sebagai **database development**. Container `backend` yang sudah berjalan mewarisi `SUPABASE_DATABASE_URL` dari `.env` dan **tidak digunakan** untuk seed atau uji tulis. Untuk e2e nyata, proses backend terpisah dijalankan dengan `SUPABASE_DATABASE_URL` yang secara eksplisit mengarah ke DB development lokal, `REDIS_URL` lokal, dan `GRADIOL_SKIP_AUTOMIGRATE=1`. Flag baru ini **hanya** melewati `AutoMigrate(DocumentVersion)` karena skema sudah ada; default tetap memanggil AutoMigrate seperti sebelumnya. Ini bukan perubahan skema, bukan migrasi, dan tidak mengubah endpoint. Gerbang backup di Bagian 4 tetap wajib sebelum perintah migrasi lain. Kata sandi akun uji hanya disuntikkan lewat `E2E_SEED_PASSWORD` di lingkungan lokal dan tidak disimpan di repo.

## 1. Kontrak yang ada (dipetakan, tidak diubah)

| Area | Fakta | Referensi |
|---|---|---|
| Dokumen | `documents` memiliki `content` dan `view` bertipe JSONB passthrough; field tak dikenal dibuang oleh DTO, tetapi `content`/`view` disimpan apa adanya | `model/document.go:12-66`, `dto/document.go:8-39`, `service/document_service.go:172-250` |
| Riwayat | `GET /documents/:id/versions` mengembalikan `content` + `view`; restore menyimpan keadaan sebelumnya sebagai versi baru | `service/document_service.go:254-338` |
| Autosave | Frontend mengirim `{content, view, title?}` dengan debounce 3 detik; draft lokal `diagram-<id>` | `Frontend/lib/stores/document.js:164-172`, `Frontend/app/(app)/editor/[id]/page.js:125-218` |
| WebSocket | `/ws/:documentId?token=...`; `join_room_room state` mengirim `users` dan `locks` tetapi bukan `user_id` sendiri; `moveNodeOrder` belum ada; pesan saat socket putus dibuang | `router/router.go:94-98`, `ws/protocol.go:4-48`, `ws/handlers.go:407-446`, `Frontend/lib/ws/client.js:52-107` |
| Auth/RBAC | JWT HS256, identitas dari `sub`; `protected` group; `RequireMembership` pada semua endpoint dokumen; viewer dilarang menulis; delete owner-only; WS memakai JWT + `AuthorizeDocumentAccess` | `middleware/auth.go:18-117`, `router/router.go:53-92`, `service/workspace_service.go:295-306`, `ws/handlers.go:84-121` |
| Migrasi | File SQL `migrations/*.sql` dan `supabase/migrations/*.sql` ada, tetapi jalur yang benar-benar dijalankan Docker adalah `cmd/migrate` dengan `schemaSQL` inline; API hanya `AutoMigrate(DocumentVersion)` | `cmd/migrate/main.go:101-212`, `docker-compose.yml:28-41`, `app/app.go:48-51` |

## 2. Perubahan yang sudah dibuat (aditif)

- `cmd/e2eseed/main.go` + `cmd/e2eseed/main_test.go`: akun uji tetap `gradiol_e2e`, workspace, membership, project, dan dokumen contoh `Flowmap user (e2e)`. Semua INSERT memakai UUID tetap dan `ON CONFLICT DO NOTHING`; baris lama tidak pernah diubah atau dihapus. Kata sandi uji **tidak disimpan di repo**: dibaca dari `E2E_SEED_PASSWORD`.
- `.env.example`: hanya menambahkan nama `E2E_SEED_PASSWORD=` tanpa nilai.
- Tidak ada tabel/kolom/endpoint baru selain perintah seed lokal ini. Tidak ada secret yang di-commit. `.env` tetap diabaikan git.

## 3. Rencana B1–B5 (belum diterapkan)

| Fase | Perubahan aditif | Dampak | Rollback |
|---|---|---|---|
| B1 Kontrak data | Terima dan pertahankan `content`/`view` apa adanya; batas ukuran aman; tidak menambah field ke payload lama | Respons lama tetap sama, boleh ada field baru | Kembalikan handler lama dari commit ini |
| B2 Riwayat lengkap | Frontend memulihkan `content` dan `view` dari respons versi | Tidak ada skema baru | Kembalikan `VersionHistory.js` |
| B3 Concurrency | ETag/`If-Match` opsional; konflik `409` + dialog muat ulang/timpa | PUT lama tanpa header tetap diterima | Nonaktifkan pemeriksaan ETag |
| B4 `diagram_type` | Simpan perubahan `@meta`/menu lewat field yang sudah ada | Tidak ada kolom baru | Kembalikan penulisan lama |
| B5 WebSocket | `join_room_room state` menambah `user_id`; siarkan `moveNodeOrder`; antrean saat putus + resync saat reconnect | Pesan lama tetap diterima | Kembalikan `ws/handlers.go` dan `Frontend/lib/ws/client.js` |
| Preferensi (bila diperlukan) | Tabel `user_preferences` **atau** kolom `settings JSONB DEFAULT '{}'::jsonb` pada `user_profiles`; endpoint `GET/PUT /api/me/preferences` di dalam `protected`, user hanya dari `middleware.GetUserID`, PUT = merge per kunci | Tidak ada preferensi yang ditulis ke `content`/`view`; localStorage tetap fallback | `down` migration hanya menghapus objek baru; hapus endpoint baru |

## 4. Gerbang migrasi pertama (WAJIB)

Sebelum perintah `migrate`/`setup` apa pun yang mengubah skema, tampilkan dan minta konfirmasi:

```
docker exec <container-db> pg_dump -U <user> <db> > D:\backup-gradiol-<tanggal>.sql
```

Berhenti sampai user menulis **backup selesai**. Jangan menjalankan `migrate reset`, `migrate drop`, `cmd/seed`, atau `*.down.sql` pada database yang dipakai.

## 5. Verifikasi B0

- `go test ./...` lulus (termasuk 3 test baru di `cmd/e2eseed`).
- `go build ./cmd/e2eseed` lulus.
- Docker kini tersedia (CLI ada di `C:\Users\Isep\AppData\Local\Programs\DockerDesktop\resources\bin\docker.exe`); `docker ps -a` menunjukkan container `db`, `redis`, `backend` berjalan dan container `migrate` selesai dengan kode 0. Container `backend` yang ada memakai `SUPABASE_DATABASE_URL` dari `.env`, jadi tidak dipakai untuk uji tulis.
- DB development lokal sudah berisi keenam tabel di atas. Seed akun uji **sudah dijalankan** oleh sesi ini dengan `SUPABASE_DATABASE_URL` yang di-overrides ke `postgresql://gradiol:gradiol_dev_password@127.0.0.1:5432/gradiol?sslmode=disable` (development), bukan ke URL di `.env`. Verifikasi SQL: 1 user (`...e201`), 1 dokumen (`...e204`), 1 membership. Perintah idempoten dan tidak mengubah baris lama.
- Commit perubahan flag: `286a10e` (`feat(backend): let e2e processes skip already-applied automigrate`). `app/app_test.go` membuktikan flag `GRADIOL_SKIP_AUTOMIGRATE` hanya aktif untuk nilai `1`; default tetap menjalankan AutoMigrate. `go test ./...` lulus setelah perubahan.
- Backend development di `8081` dijalankan dengan flag tersebut, DB lokal, Redis lokal, dan JWT development; tidak ada migrasi/skema baru, sehingga gerbang `"backup selesai"` belum dipicu. Container backend `8080` yang memakai Supabase produksi tidak disentuh. Frontend e2e nyata membuktikan 12/0 pemeriksaan termasuk simpan→refresh dan dua tab.
- Tidak ada endpoint, auth, RBAC, atau data lama yang diubah.
