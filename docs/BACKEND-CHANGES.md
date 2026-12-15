# BACKEND-CHANGES — audit dan rencana perubahan (B0)

Status akhir P12: **B0–B6 dan perbaikan redirect OAuth selesai; B7 tidak dikerjakan**. B1 menambah validasi payload aditif pada `PUT /api/documents/:id`; B2 memperbaiki pembacaan respons dan pemulihan `view` di frontend; B3 memakai kolom `version` yang sudah ada sebagai ETag untuk `If-Match` dan frontend sudah mengirimnya; B4 mengizinkan `diagram_type` opsional pada PUT memakai enum yang sudah ada; B5 menjadikan `join_room` no-op, menambah identitas nyata di `room_state` dan tipe `move_node_order` tanpa memutus klien lama; B6 menyimpan halaman sebagai struktur aditif di `view`/`data` JSON tanpa kolom baru. **Tidak ada skema, auth, atau RBAC yang diubah**, dan **tidak ada migrasi yang dijalankan**. Gerbang backup di Bagian 6 tetap wajib sebelum perintah yang mengubah skema dijalankan.

Riwayat B0 sebelumnya: `b36c23e` (audit awal + seed uji), `286a10e` (`GRADIOL_SKIP_AUTOMIGRATE`), `8898ad0` (catatan seed dan lingkungan). Tinjauan ulang ini memperbaiki dua kekeliruan references lama (`join_room_room state` → pesan `join_room` dan `room_state`; `app/app.go:48-51` → `app/app.go:56-62`) dan menambah celah yang baru terpetakan secara tepat. Repo backend tetap pada `main` sesuai pola commit backend sebelumnya; `bridge/` sengaja tidak disentuh.

## 1. Kontrak yang ada (dipetakan, tidak diubah)

### 1.1 Rute HTTP

Semua rute didaftarkan di `router/router.go:26-99`. Global middleware (semua rute, termasuk WS): `Recover()`, `RequestID()`, `Logger()`, `CORS(cfg.FrontendURL)` (`:27-30`). Group `/api` di `:32`; `protected := api.Group("", middleware.Auth(cfg.JWTSecret))` di `:53`; `adminOnly := protected.Group("/admin", middleware.RequireRole("admin"))` di `:60`.

| Method | Path | Handler | Middleware |
|---|---|---|---|
| GET | `/api/health` | `h.Health.Check` | global |
| GET | `/docs/*` | `swagger.New(...)` | global |
| POST | `/register`, `/api/register`, `/api/auth/register` | `h.Auth.Register` | global |
| POST | `/login`, `/api/login`, `/api/auth/login` | `h.Auth.Login` | global |
| GET | `/api/auth/google`, `/api/auth/google/callback`, `/api/auth/github`, `/api/auth/github/callback` | OAuth handlers | global |
| GET | `/api/auth/me` | `h.Auth.Me` | global + `Auth` |
| PUT | `/api/auth/profile` | `h.Auth.UpdateProfile` | global + `Auth` |
| POST/PUT | `/api/change-password` | `h.Auth.ChangePassword` | global + `Auth` |
| GET | `/api/documents/recent` | `h.Document.Recent` | global + `Auth` |
| GET | `/api/projects/:id/documents` | `h.Document.ListByProject` | global + `Auth` |
| GET | `/api/documents/:id` | `h.Document.GetByID` | global + `Auth` |
| POST | `/api/documents` | `h.Document.Create` | global + `Auth` |
| PUT | `/api/documents/:id` | `h.Document.Update` | global + `Auth` |
| DELETE | `/api/documents/:id` | `h.Document.Delete` | global + `Auth` |
| GET | `/api/documents/:id/versions` | `h.Document.ListVersions` | global + `Auth` |
| POST | `/api/documents/:id/versions/:version/restore` | `h.Document.RestoreVersion` | global + `Auth` |
| GET | `/api/admin/documents` | `h.Admin.ListDocuments` | global + `Auth` + `RequireRole("admin")` |
| DELETE | `/api/admin/documents/:id` | `h.Admin.DeleteDocument` | global + `Auth` + `RequireRole("admin")` |
| GET | `/ws/:documentId?token=...` | `ws.HandleWebSocket(h.Hub, h.Validator, h.WSAuthz)` | global + `ws.UpgradeMiddleware()` + validasi JWT/otorisasi di dalam handler |

`dto.ExportDocumentReq` (`dto/document.go:77-83`) hanya berupa definisi; **tidak ada rute export** yang terdaftar. `cmd/ws/main.go:88-89` memakai rute WS yang sama pada entrypoint terpisah.

### 1.2 Skema dan penyimpanan `content` / `view`

- `documents` (`migrations/005_create_documents.up.sql:7-19`, `supabase/schema.sql:77-89`, inline `cmd/migrate/main.go:178-190`): `id UUID PK`, `project_id UUID NULL`, `workspace_id UUID NOT NULL`, `title TEXT`, `diagram_type TEXT CHECK (flowchart|erd|usecase|sequence|mindmap|blank)`, `content JSONB NOT NULL DEFAULT '{"nodes":[],"edges":[]}'`, `view JSONB NOT NULL DEFAULT '{"positions":{},"styles":{},"routing":{}}'`, `version INT NOT NULL DEFAULT 1 CHECK (version >= 1)`, `created_by UUID NULL`, `created_at`, `updated_at`.
- `document_versions` (`supabase/schema.sql:100-110`, inline `cmd/migrate/main.go:201-211`, `db/migrations/0001_init.sql:123-133`): `id UUID PK`, `document_id UUID NOT NULL FK CASCADE`, `version INT NOT NULL`, `content JSONB NOT NULL`, `view JSONB NOT NULL`, `created_by UUID NULL`, `created_at`. **Tidak ada `UNIQUE (document_id, version)`** di skema mana pun.
- `model.JSONB` = `json.RawMessage` dengan `Value()`/`Scan()`/`MarshalJSON`/`UnmarshalJSON` passthrough (`model/document.go:12-50`). `Document.Content`/`View` dan `DocumentVersion.Content`/`View` memakai `gorm:"type:jsonb;not null"`.
- Jalur migrasi yang benar-benar dijalankan Docker adalah `cmd/migrate/main.go` dengan `schemaSQL` inline (`docker-compose.yml:28-41`), **bukan** file `migrations/*.sql`. API hanya `AutoMigrate(&model.DocumentVersion{})` di `app/app.go:56-62`, bisa dilewati dengan `GRADIOL_SKIP_AUTOMIGRATE=1` (`app/app.go:34-39`).
- `migrations/005_create_documents.up.sql:5` memuat `DROP TABLE IF EXISTS documents CASCADE;` — **jangan pernah dijalankan ulang** terhadap database yang berisi data.

### 1.3 DTO dan perilaku PUT

- `dto.UpdateDocumentReq` (`dto/document.go:19-24`): hanya `title *string`, `project_id *string`, `content *json.RawMessage`, `view *json.RawMessage`.
- `handler/document.go:146-149` memakai `c.BodyParser(&req)` ke struct bertyped, bukan `map`. Tidak ada `DisallowUnknownFields`/custom decoder: **kunci top-level yang tidak dikenal (`meta`, `diagram_type`, `version`, `workspace_id`, dll.) dibuang**, sedangkan sifat di dalam `content`/`view` dipertahankan byte-for-byte lewat `json.RawMessage`.
- Omitted/`null` → `nil` → tidak diubah; `project_id: ""` secara khusus menyetel `ProjectID = nil` (`service/document_service.go:191-201`).
- `Update` **tidak memanggil** `pkg.Validate(req)` (berbeda dengan `Create` di `:107`), jadi tag `validate:"omitempty,max=200"` pada `title` tidak ditegakkan saat PUT.
- Tidak ada DTO `meta`; juga tidak ada `diagram_type` di `UpdateDocumentReq`. Frontend hanya mengirim `diagram_type` saat create.

### 1.4 Riwayat dan restore

- `service/document_service.go:172-250`: `req.Content != nil` atau `req.View != nil` menimpa `doc.Content`/`doc.View` **sebelum** snapshot dibuat. Baris `DocumentVersion` yang dibuat memakai nilai **setelah** penimpaan, jadi bukan keadaan sebelum simpan. Snapshot hanya dibuat bila belum ada versi atau `time.Since(latestVer.CreatedAt) > 2 menit` (`:219-223`); dalam jendela 2 menit `doc.Version` juga tidak naik.
- `GET /api/documents/:id/versions` → `{"data":[...]}`; tiap item `DocumentVersionResp` memuat `id`, `version`, **`content` dan `view`**, `created_by`, `created_at` (`service/document_service.go:281-288`, `dto/document.go:86-98`). Viewer diizinkan membaca.
- `POST /api/documents/:id/versions/:version/restore` → `DocumentResp` (tanpa envelope `data`) dengan `content` dan `view` yang dipulihkan serta `version` yang naik (`service/document_service.go:295-338`). Snapshot sebelum restore memang keadaan saat ini.

### 1.5 WebSocket, auth, dan RBAC

- `ws/handlers.go:84-242`: token dari query `?token=`, divalidasi `JWTValidator.ValidateToken` (`:23-58`), lalu `Authorizer.AuthorizeDocumentAccess` menghasilkan `WsRole` `owner`/`editor`/`viewer` (`:104-121`). Viewer diblokir untuk semua `isMutation` (`:254-259`).
- Server mengirim `room_state` segera setelah connect (`:180-181`, implementasi `:407-446`) berisi `users` (tanpa klien sendiri) dan `locks`. **Tidak ada `user_id` milik sendiri** di pesan itu. `user_joined` dikirim hanya ke klien lain dengan `user.id` = connection id.
- Pesan masuk `join_room` didefinisikan di `ws/protocol.go:6` dan dikirim frontend (`lib/ws/client.js:51`), tetapi `handleMessage` (`ws/handlers.go:244-405`) **tidak punya `case TypeJoinRoom`**, sehingga jatuh ke `default` dan dibalas `error: Unknown message type: join_room`.
- Tidak ada tipe wire untuk urutan lapisan (`moveNodeOrder`). `documentStore.moveNodeOrder`/`stepNodeOrder` (`lib/stores/document.js:271-309`) hanya mengirim `replace_document` dengan `state` berisi `nodes`/`edges` tanpa `view`.
- `handleMessage` broadcast `update_node`/`add_node`/`delete_node`/*edge*/`replace_document`/`cursor_move` dengan `excludeID = client.ID` (`:311-400`); `lock_node`/`unlock_node` ke semua klien. Cursor dibatasi 1 pesan / 33 ms. Redis hanya dipakai untuk lock/presence, bukan pub/sub; multi-instance belum didukung (`cmd/ws/main.go:10-12`).
- Reconnect frontend (`lib/ws/client.js:64-79,89-101,187-193`) menjadwalkan reconnect 3 detik lalu `resyncDocument()` = `documentStore.load(docId)` (`GET /api/documents/:id`); server tidak mereplay isi dokumen saat join.
- Auth HTTP: `middleware.Auth` HS256, `sub` wajib UUID, `ctx.Locals("userId")` (`middleware/auth.go:18-98`); `RequireRole("admin")` hanya untuk `/api/admin/*`. Role workspace `owner`/`editor`/`viewer` dicek per metode service: baca untuk semua anggota, tulis dilarang viewer, delete hanya owner (`service/document_service.go:30-40,91-103,116-122,178-184,254-262,301-307,341-355`). Tidak ada middleware RBAC per dokumen.

### 1.6 Pengiriman data dari frontend

- `lib/api/client.js:20-57` mengembalikan `response.json()` **tanpa envelope**: `request()` langsung mengembalikan body JSON. `lib/api/documents.js:20` memanggil `PUT {API_BASE_URL}/documents/:id`.
- `lib/stores/document.js:164-172` mengirim `{content, view, ...(title ? {title} : {})}`; autosave debounce 3000 ms di `app/(app)/editor/[id]/page.js:125-153,214`. Dokumen `demo`/`local-` tidak pernah di-PUT.
- `components/editor/VersionHistory.js:27` membaca `res.data?.data || []` dan `:49` membaca `res.data?.data`; karena API client sudah unwrapped, **kedua jalur itu tidak pernah terisi**. Restore juga hanya memakai `restoredDoc.content.nodes/edges` (`:53`) dan mengabaikan `view`.

## 2. Perubahan yang sudah dibuat (aditif, dari B0 sebelumnya)

- `cmd/e2eseed/main.go` + `cmd/e2eseed/main_test.go`: akun uji tetap `gradiol_e2e`, workspace, membership, project, dan dokumen contoh `Flowmap user (e2e)`. Semua INSERT memakai UUID tetap (`...e201`–`...e204`) dan `ON CONFLICT DO NOTHING`; kata sandi hanya dari `E2E_SEED_PASSWORD`.
- `.env.example`: hanya menambahkan nama `E2E_SEED_PASSWORD=` tanpa nilai.
- `GRADIOL_SKIP_AUTOMIGRATE=1` di `app/app.go` hanya melewati `AutoMigrate(DocumentVersion)`; default tetap seperti lama. Bukan perubahan skema/endpoint.
- Tidak ada tabel/kolom/endpoint baru. Tidak ada secret yang di-commit; `.env` tetap diabaikan git.

## 3. Celah yang dibuka dari daftar BLOCKED F0

| Celah | Bukti dari audit | Fase |
|---|---|---|
| PUT membuang field top-level baru | `dto.UpdateDocumentReq` tidak punya `meta`/`diagram_type`; `BodyParser` ke struct | B1/B4 |
| Riwayat belum dipulihkan lengkap di frontend | backend sudah mengirim `content`+`view`; `VersionHistory.js:27,49,53` salah baca envelope dan mengabaikan `view` | B2 |
| Tidak ada revisi/ETag; autosave bisa menimpa edit rekan | tidak ada kolom ETag/`If-Match`; `service.Update` menimpa langsung | B3 |
| WS tidak mengenal `join_room`, tidak mengembalikan id sendiri, tidak menyalurkan urutan lapisan, antrean putus tidak ada | `ws/handlers.go:244-405`, `ws/protocol.go:6`, `lib/ws/client.js:51` | B5 (selesai) |
| `diagram_type` tidak bisa diubah lewat PUT | tidak ada di DTO; `@meta`/menu belum menulis ke server | B4 |

## 4. Rencana B1–B5 (B1–B5 diterapkan)

Semua perubahan wajib **aditif dan kompatibel mundur**: rute lama tetap ada dengan bentuk respons yang sama (boleh menambah field), kolom baru nullable/default aman, tidak ada `DROP`/rename destruktif, auth/RBAC tidak dilemahkan, variabel baru hanya di `.env.example`, satu file migrasi per perubahan dengan langkah `down` bila framework mendukung.

### B1 — Kontrak data (diterapkan)
- **Backend ya:** `validateDocumentSection` di `service/document_contract.go` dipanggil di awal `DocumentService.Update`. Payload `content`/`view` harus berupa objek JSON valid dengan ukuran maksimal `MaxDocumentSectionBytes = 2 << 20` (2 MiB, di bawah `BodyLimit` default Fiber). Bytes asli **tidak dinormalisasi**: properti nested yang tidak dikenal tetap terbawa utuh ke `jsonb` dan ke respons. Payload salah bentuk/terlalu besar ditolak `400 BAD_REQUEST` dengan pesan jelas. Field yang dihilangkan atau `null` tetap berarti "tidak diubah" seperti sebelumnya. Tidak ada field wajib baru, DTO lama tidak diubah.
- **Frontend ya:** autosave sudah mengirim `content` + `view` penuh (`lib/stores/document.js:164-172`); tidak diubah. E2E `b1-contract.mjs` mematikan autosave agar tidak menimpa field uji, lalu memulihkan dokumen contoh di `finally`.
- **Test baru (file baru):** `service/document_contract_test.go`, `model/document_test.go`, `dto/document_test.go` (Go), dan `e2e/b1-contract.mjs` (browser nyata, 10/0). E2E membuktikan PUT menerima properti masa depan, respons dan GET mengembalikannya persis, payload array/oversized ditolak 400, dokumen `Flowmap user (e2e)` pulih, serta tidak ada page error. `e2e/run-all.mjs` menjalankan test ini hanya saat `E2E_BACKEND=1`.
- **Rollback:** hapus `service/document_contract.go` + pemanggilannya di `service/document_service.go` dan test baru; tidak ada skema baru.

### B2 — Restore versi lengkap (diterapkan)
- **Backend:** tidak diubah. Kontrak lama tetap: list versi mengembalikan `{"data":[{content, view, ...}]}` dan restore mengembalikan `DocumentResp` dengan `content` + `view`. Test baru `dto/document_version_test.go` menegaskan kedua field ikut terserialisasi dan envelope `data` lama tetap ada.
- **Frontend ya:** `lib/utils/versionHistory.js` membaca tiga bentuk respons (array, `{data:[...]}`, `{data:{data:[...]}}`) dan restore (doc telanjang / dibungkus) tanpa menebak. `VersionHistory.js` memakai helper itu, lalu memulihkan melalui `fromApiDocument(content, view)` sehingga posisi, style, dan routing edge ikut kembali. `documentStore.replaceDocument(next, view)` kini menerima `view` opsional dan `buildReplaceDocumentMessage` menyertakannya dalam broadcast `replace_document`; pemanggil lama tanpa `view` tetap memakai bentuk pesan lama.
- **Test baru (file baru):** `dto/document_version_test.go` (Go), `test/test-p8-b2-version-history.mjs` (15/0), dan `e2e/b2-restore.mjs` (12/0, browser nyata). E2E: pilih versi tersimpan yang punya posisi → PUT view berbeda → buka riwayat → pulihkan versi itu → posisi di kanvas dan di API cocok → refresh → posisi tetap → dokumen contoh dipulihkan di `finally`.
- **Rollback:** kembalikan `VersionHistory.js`, `lib/stores/document.js`, dan hapus helper/test baru; tidak ada skema baru.

### B3 — Concurrency (backend diterapkan)
- **Backend ya:** `GET`, `PUT`, dan restore mengirim header `ETag: "<version>"` dari kolom yang sudah ada. `PUT` membaca `If-Match` **hanya dari header** ke `UpdateDocumentReq.IfMatch` (`json:"-"`), menerima bentuk `7`, `"7"`, `W/"7"`, daftar, dan `*`, lalu menolak revisi basi dengan `409 CONFLICT` berisi `current_version` dan `expected_version`. Tanpa `If-Match`, perilaku lama tetap diterima (kompatibel mundur).
- **Backend ya:** `version` kini naik pada setiap perubahan nyata (judul, project, `content`, `view`), tidak hanya saat snapshot dibuat; snapshot riwayat tetap memakai jeda 2 menit dan hanya ditulis setelah penulisan kondisional menang. `repository.UpdateIfVersion` melakukan `WHERE id = ? AND version = ?` + `UPDATE` dalam satu statement, sehingga pengecekan dan penulisan tidak memiliki celah race. Klien lama yang tidak mengirim `If-Match` tetap memakai jalur yang sama tanpa konflik.
- **Frontend ya:** commit frontend `428a39a` (`feat(editor): guard saves with optional If-Match revisions`) menyimpan revisi terakhir; `409` memunculkan dialog jujur **muat ulang / timpa** tanpa kehilangan edit lokal; autosave dihentikan saat dialog terbuka; edit remote tidak memicu autosave balik tanpa sebab. Rincian dan bukti ada di `docs/PROGRESS.md` frontend.
- **Test baru (file baru):** `service/document_concurrency_test.go` menguji `If-Match` cocok/konflik/tanpa header, weak ETag, wildcard, daftar, payload buruk, dan fakta bahwa `if_match` di body JSON tidak pernah dipakai. E2E dua tab dengan konflik dan pilihan timpa ada di `e2e/b3-conflict.mjs` frontend (**16/0** pada backend development).
- **Migrasi:** memakai kolom `version` yang sudah ada agar tidak perlu migrasi. Keputusan ini dikunci di sini: B3 tidak menambah kolom baru.
- **Rollback:** hapus `service/document_concurrency.go`, kembalikan `Update`, `UpdateIfVersion`, DTO, dan handler; tidak ada `down` migrasi karena tidak ada skema baru.

### B4 — `diagram_type` (diterapkan)
- **Backend ya:** `UpdateDocumentReq` menerima `diagram_type *string` opsional. Nilai `nil` (field dihilangkan atau `null`) mempertahankan tipe tersimpan; nilai apa pun yang bukan `flowchart|erd|usecase|sequence|mindmap|blank` ditolak `400 BAD_REQUEST` oleh helper `validateDiagramTypeUpdate` sebelum penulisan, memakai enum yang sama dengan `CreateDocumentReq` dan `CHECK` database. `DocumentService.Update` menandai perubahan tipe sebagai perubahan nyata sehingga `version`/ETag naik, tetapi tidak membuat snapshot riwayat karena `document_versions` tidak punya kolom tipe. `repository.UpdateIfVersion` ikut menulis `diagram_type` dalam statement kondisional `WHERE id = ? AND version = ?`, sehingga perubahan tipe tetap dilindungi `If-Match`. Respons lama tidak berubah: `DocumentResp`, `DocumentListItem`, dan `RecentDocumentItem` sudah mengekspos `diagram_type`.
- **Frontend ya:** menu **Ekstra → Jenis diagram: …** dan header DSL `@<tipe> "<judul>"` kini menulis metadata top-level ke PUT. `buildDocumentSavePayload` hanya menyertakan `diagram_type` bila nilainya valid, jadi klien lama dan dokumen demo/local memakai payload lama. Perubahan DSL tanpa header tidak menyetel ulang metadata; dokumen lokal menyimpan tipe di `diagram-<id>-type`. Bukti dan hash commit ada di `docs/PROGRESS.md` frontend.
- **Test baru (file baru):** `dto/document_diagram_type_test.go` dan `service/document_diagram_type.go`/`document_diagram_type_test.go` (Go), `test/test-p8-b4-diagram-type.mjs`, `e2e/b4-diagram-type.mjs` (browser nyata). E2E membuktikan menu → Simpan → GET, header `@<tipe> "<judul>"` DSL → Simpan → refresh → GET, penolakan enum invalid tanpa perubahan versi, dan pemulihan dokumen contoh di `finally`.
- **Dokumentasi:** `docs/docs.go`, `docs/swagger.json`, `docs/swagger.yaml` memperoleh properti opsional `diagram_type` dengan enum yang sama pada `dto.UpdateDocumentReq`; tidak ada endpoint baru.
- **Bukti dan commit:** backend `c116f64`, frontend `4f9fae5`. `go test ./...` dan `go build ./...` lulus; smoke PUT development: valid → `200` + versi naik, invalid → `400 BAD_REQUEST` tanpa perubahan. Frontend: 50 file unit lulus; `E2E_STRICT=1 E2E_BACKEND=1 node e2e/run-all.mjs` 0 fail dengan `b4-diagram-type` 15/0. Rincian ada di `docs/PROGRESS.md` frontend.
- **Migrasi:** tidak ada. Tidak ada kolom/skema baru; gerbang `pg_dump` di Bagian 6 tidak terpicu.
- **Rollback:** kembalikan DTO, service, repository, docs, dan penulisan frontend; tidak ada `down` migrasi karena tidak ada skema baru.

### B5 — WebSocket (diterapkan)
- **Backend ya:** `join_room` menjadi no-op yang sah, bukan sumber pesan `error`. `room_state` kini menyertakan `user_id` dari JWT `sub` (bukan connection id), `client_id` untuk kunci lock lama, dan objek `user` sendiri, semuanya aditif. `move_node_order` ditambahkan ke enum protokol (juga dianggap mutasi untuk viewer) dan `node_ids` diteruskan ke rekan ruangan. Seluruh tipe lama mempertahankan nilai dan bentuk pesannya; auth WS tidak diubah.
- **Frontend ya:** mutasi saat socket tidak OPEN diantrikan maksimal 200 pesan; `cursor_move` dan `join_room` tidak diantrikan. Setelah sambung kembali, antrean diputar ulang setelah `join_room`, lalu resync membedakan edit lokal yang baru diputar (kanvas dipertahankan) dari perubahan rekan yang hanya ada di API (dimuat lewat GET). Urutan lapisan mengirim `move_node_order` lebih dulu dan tetap `replace_document` untuk klien lama; penerima memakai `reorderNodesRemote` yang ditandai `remote` agar tidak memicu autosave balik. Identitas `room_state` dipakai `NodeItem` untuk mengenali lock sendiri.
- **Test baru (file baru):** `ws/protocol_b5_test.go`, `ws/handlers_b5_test.go`, `test/test-p8-b5-collaboration.mjs`, `e2e/b5-collaboration.mjs`. E2E dua tab nyata membuktikan identitas, ketiadaan error `join_room`, sinkronisasi urutan lapisan + frame `move_node_order`, edit offline yang baru terkirim setelah reconnect, perubahan hanya lewat API yang masuk lewat resync GET, dan tanpa autosave balik.
- **Bukti dan commit:** backend `7ed7342`, frontend `afc4cf8`. `go test ./...` dan `go build ./...` lulus; frontend 51 file unit lulus; `E2E_STRICT=1 E2E_BACKEND=1 node e2e/run-all.mjs` 0 fail dengan `b5-collaboration` 23/0. Rincian ada di `docs/PROGRESS.md` frontend.
- **Migrasi:** tidak ada. Tidak ada kolom, endpoint, auth, atau RBAC baru; gerbang `pg_dump` di Bagian 6 tidak terpicu.
- **Rollback:** kembalikan `ws/handlers.go`, `ws/protocol.go`, dan file frontend B5; hapus test baru; tidak ada `down` migrasi karena tidak ada skema baru.

### B6 - multi-halaman (frontend saja, selesai)
- **Backend tidak berubah:** `content`/`view` tetap `json.RawMessage` (JSONB) yang diteruskan apa adanya; `service/document_contract.go` tetap hanya memvalidasi objek JSON dan batas 2 MiB. Tidak ada kolom, skema, migrasi SQL, endpoint, auth, atau RBAC baru.
- **Frontend ya:** commit `137fc72` (`feat(editor): add B6 page tabs and page-scoped rendering`) menyimpan `view.pages = [{id, name}]` dan keanggotaan `data.pageId` di `content.nodes[].data`. Kunci baru hanya ditulis saat mode multi-halaman aktif; dokumen tanpa `view.pages` kembali ke objek state apa adanya sehingga `Flowmap user` tetap satu halaman dan serialisasinya tidak berubah. Aksi halaman memakai history dan broadcast `replace_document` yang sudah ada; tidak ada tipe wire baru. Rincian dan bukti ada di `docs/PROGRESS.md` frontend.
- **Test baru (file baru):** `test/test-p8-b6-pages.mjs` (34/0) dan `e2e/b6-pages.mjs` (18/0, dua tab Edge nyata). E2E membuktikan dokumen lama tanpa kunci baru, tab tersinkron, node halaman 2 tersembunyi di halaman 1, simpan → refresh → GET, ganti nama/pindah/hapus, dan tidak ada error halaman.
- **Migrasi:** tidak ada; gerbang `pg_dump` di Bagian 6 tidak terpicu.
- **Rollback:** hapus `PageTabs.js`, `lib/stores/page.js`, `lib/utils/pages.js`, dan kembalikan file frontend B6; backend tidak perlu diubah.

### OAuth - callback Google/GitHub dapat diarahkan (diterapkan)
- **Backend ya:** `config.Config` menerima `GOOGLE_REDIRECT_URI` dan `GITHUB_REDIRECT_URI` opsional. `oauthRedirectURI()` memakai override bila diisi dan akan memakai `BackendURL + /api/auth/<provider>/callback` persis seperti semula bila kosong, sehingga produksi kompatibel mundur. `GRADIOL_ENV_FILE` memuat `.env` absolut saat proses dev dijalankan dari direktori lain; `godotenv.Load` tidak menimpa variabel yang sudah disetel proses. Log kegagalan CSRF tidak lagi mencatat `state`/cookie.
- **Bukan perubahan auth/RBAC:** client id/secret, scopes, pembuatan JWT, cookie, dan alur callback tidak diubah; hanya sumber `redirect_uri` dan kemampuan memuat env eksplisit. Tidak ada nilai rahasia yang ditulis ke repo atau dokumentasi.
- **Frontend ya:** commit `ef8a1e6` (`test(e2e): prove OAuth redirect wiring from login buttons to provider`) menambah `e2e/oauth-smoke.mjs` (14/0). `.env.example` dan `README.md` menjelaskan bahwa `NEXT_PUBLIC_*` di-inline saat build, sehingga frontend harus di-build ulang dengan port `8081` sebelum `next start -p 3001`.
- **Dokumentasi deployment:** `.env.example` mendokumentasikan dua override callback, `BACKEND_URL`, dan `GRADIOL_ENV_FILE`; `render.yaml` menambah dua env opsional; `.github/workflows/deploy-gcf.yml` memperbaiki nama secret GitHub menjadi `GITHUB_CLIENT_ID`/`GITHUB_CLIENT_SECRET` dan meneruskan kedua override. Plugin/secret lain tidak diubah.
- **Test baru (file baru):** `config/config_oauth_test.go` dan `handler/auth_oauth_test.go` hanya memakai id placeholder; tidak ada kredensial asli yang dibaca atau dicetak.
- **Bukti dan commit:** backend `e3641ce`, frontend `ef8a1e6`. `go test ./...` dan `go build ./...` lulus. Backend development `8081` dijalankan ulang dari `D:\gradiol-temp\gradiol-api-b6.exe` dengan kredensial disuntikkan lewat lingkungan proses (tidak ditampilkan), DB/Redis lokal, `GRADIOL_SKIP_AUTOMIGRATE=1`, `BACKEND_URL=http://localhost:8081`, `FRONTEND_URL=http://localhost:3001`. GET `/api/auth/google` dan `/api/auth/github` → 307, `client_id` hadir, `state` hadir, callback persis di port `8081`. Frontend di-build ulang dengan `NEXT_PUBLIC_*` `8081`; `E2E_STRICT=1 node e2e/oauth-smoke.mjs` 14/0 dan tur penuh 0 fail. Konsent penuh pada akun penyedia **belum teruji**. Rincian ada di `docs/PROGRESS.md` frontend.
- **Migrasi:** tidak ada; gerbang `pg_dump` tidak terpicu.
- **Rollback:** kembalikan `config/config.go` dan `handler/auth.go`, hapus dua file test baru dan entri env dokumentasi; tidak ada `down` migrasi.

### B7 - opsional, terakhir
- B7 Bagikan: **tidak dikerjakan**. Jika nanti diputuskan, hanya boleh bila alur izin yang ada mendukung dan tetap lewat RBAC yang sama.
- Komentar tersimpan, unggah gambar ke server, dan template per-user **tidak dikerjakan** kecuali P0-P12 selesai dan diminta.

## 5. Gerbang B

- Test backend baru lulus (`go test ./...` memakai `testing` standar + `net/http/httptest`; tidak menambah framework assertion tanpa alasan).
- `docker compose up` bersih dari nol termasuk migrasi — **belum teruji** sampai gerbang backup di bawah terpenuhi.
- E2E kolaborasi dua tab lulus; diagram lama `Flowmap user` membuka identik; semua endpoint lama tetap kompatibel.
- `npm run lint`, `npm run build`, seluruh test frontend/backend lulus.

## 6. Gerbang migrasi pertama (WAJIB)

Sebelum perintah `migrate`/`setup` apa pun yang mengubah skema, tampilkan dan minta konfirmasi:

```
docker exec <container-db> pg_dump -U <user> <db> > D:\backup-gradiol-<tanggal>.sql
```

Untuk lingkungan lokal: service `db` (nama container Compose derived, mis. `<project>-db-1`), user `gradiol`, database `gradiol`. Berhenti sampai user menulis **backup selesai**. Jangan menjalankan `migrate reset`, `migrate drop`, `cmd/seed`, atau `*.down.sql` pada database yang dipakai. Rencana B1–B5 di atas sengaja dirancang agar **tidak memerlukan migrasi**; bila renormalisasi muncul, gerbang ini dipicu sebelum file migrasi dibuat diterapkan.

## 7. Verifikasi B0 (tinjauan ulang)

- `go test ./...` lulus (3 test lama: `app/app_test.go`, `middleware/auth_fix_test.go`, `cmd/e2eseed/main_test.go`); tidak ada test backend baru pada tinjauan ini.
- Docker CLI tersedia di `C:\Users\Isep\AppData\Local\Programs\DockerDesktop\resources\bin\docker.exe`. Container `db`, `redis`, `backend` berjalan; `migrate` selesai kode 0. Container `backend` `8080` mewarisi `SUPABASE_DATABASE_URL` produksi dari `.env` dan **tidak dipakai** untuk seed/uji tulis.
- Database development lokal: user database development lokal (kredensial tidak dicatat di dokumentasi; lihat variabel lingkungan), volume `postgres_data`, enam tabel sudah ada. Seed uji sudah dijalankan dengan `SUPABASE_DATABASE_URL` yang di-overrides ke `postgresql://<user>:<password>@127.0.0.1:5432/<db>`, bukan URL di `.env`.
- Backend development `8081` berjalan dengan `GRADIOL_SKIP_AUTOMIGRATE=1`, DB lokal, Redis lokal, JWT development. `e2e/backend-real.mjs` → **12/0** mencakup simpan→refresh dan kolaborasi dua tab.
- Tidak ada endpoint, auth, RBAC, data lama, atau skema yang diubah pada tinjauan B0 ini. Belum ada migrasi, sehingga gerbang `"backup selesai"` belum dipicu.

## 8. Verifikasi B1

- `go test ./...` lulus dengan test baru di tiga file (`service/document_contract_test.go`, `model/document_test.go`, `dto/document_test.go`); `go build ./...` lulus.
- Backend development `8081` dijalankan ulang dari biner hasil build dengan DB development lokal, Redis lokal, dan `GRADIOL_SKIP_AUTOMIGRATE=1`; `GET /api/health` → 200. Backend `8080` yang memakai Supabase produksi tidak disentuh.
- Gerbang frontend penuh hijau: `npm run lint` → 0 error / 1 warning lama; `npm run build` → sukses; seluruh unit test → lulus; browser test `E2E_STRICT=1 E2E_BACKEND=1 node e2e/run-all.mjs` → `backend-real` 12/0, `b1-contract` 10/0, semua test lama tetap 0 fail.
- Tidak ada migrasi, perubahan skema, atau perubahan kontrak yang merusak klien lama: PUT tanpa `content`/`view` dan PUT berisi field lama tetap diterima seperti semula.

## 9. Verifikasi B2

- `go test ./...` dan `go build ./...` lulus dengan `dto/document_version_test.go` sebagai file test baru; backend development tidak perlu dijalankan ulang karena tidak ada kode server yang diubah.
- `test/test-p8-b2-version-history.mjs` → 15/0 membuktikan envelope API, pemetaan `content`+`view`, dan pesan `replace_document` tetap kompatibel.
- `e2e/b2-restore.mjs` → 12/0 pada frontend `3001` + backend development `8081`: restore melalui UI mengembalikan posisi node, isi dokumen di API sama persis dengan versi yang dipilih, dan hasilnya bertahan setelah refresh.
- `docs/CONTROLS.md` frontend sudah menaikkan baris riwayat menjadi **berfungsi** dengan bukti B2; lapisan dan retry sengaja tetap **belum teruji**.

## 10. Verifikasi backend B3

- `go test ./...` lulus dengan `service/document_concurrency_test.go` sebagai file baru; `go build ./...` lulus.
- Backend development `8081` dijalankan ulang dari `D:\gradiol-temp\gradiol-api-b3.exe` dengan DB lokal, Redis lokal, JWT development, dan `GRADIOL_SKIP_AUTOMIGRATE=1`. `GET /api/documents/<id>` mengembalikan `ETag: "23"` dan `version: 23`.
- Smoke nyata terhadap API development: `PUT` dengan `If-Match: "23"` → `200` dan versi `24`; `PUT` basi dengan `If-Match: "23"` → `409 {"code":"CONFLICT","details":{"current_version":24,"expected_version":23},...}`; `PUT` tanpa `If-Match` → `200` dan versi `25`. Isi dokumen uji tidak berubah karena ketiga body memakai `content`/`view` asli.
- Perbaikan lanjutan B3: `middleware/cors.go` kini mengizinkan header `If-Match` pada preflight. Sebelumnya browser menolak PUT dengan `CORS: Request header field if-match is not allowed`, sehingga konflik tidak pernah sampai ke handler; ini bukan perubahan auth/RBAC/skema.
- E2E browser dua tab untuk dialog konflik dan pilihan timpa dijalankan setelah perbaikan CORS; buktinya dicatat di `docs/PROGRESS.md` frontend pada commit B3.
- Tidak ada skema atau migrasi; gerbang `backup selesai` belum dipicu.

## 11. Verifikasi backend B4 (ringkasan)

- Commit backend `c116f64`, frontend `4f9fae5`, dokumentasi penutup `537fe6f`. `PUT` menerima `diagram_type *string` opsional; `nil`/`null` mempertahankan nilai lama, enum di luar `flowchart|erd|usecase|sequence|mindmap|blank` ditolak `400 BAD_REQUEST` tanpa kenaikan versi. `go test ./...` dan `go build ./...` lulus; smoke development `8081` mencatat tipe berubah `mindmap` dan ditolak `gantt`, lalu tipe dikembalikan.
- Tidak ada kolom, snapshot riwayat baru, atau migrasi. Rincian lengkap ada di Bagian 4 dan `docs/PROGRESS.md` frontend.

## 12. Verifikasi backend B5

- Commit backend `7ed7342` (`feat(ws): add B5 identity, join no-op and order relay`), frontend `afc4cf8`. `bridge/` tidak disentuh; branch tetap `main` di backend dan `editor-upgrade` di frontend; tidak ada push/review/merge.
- `gofmt` bersih pada `ws/protocol.go`, `ws/handlers.go`, `ws/protocol_b5_test.go`, `ws/handlers_b5_test.go`. `go test ./...` lulus termasuk dua file test baru; `go build ./...` lulus. Biner development dibuat di `D:\gradiol-temp\gradiol-api-b5.exe` dan `GET /api/health` menjawab `200`.
- Kontrak wire yang dibuktikan: `join_room` tidak membalas `error`; `room_state` memuat `user_id` dari JWT `sub`, `client_id`, dan objek `user`; `move_node_order` membawa `node_ids` lengkap dan diteruskan ke rekan; viewer tetap diblokir untuk mutasi. Tipe dan nilai pesan lama tidak berubah.
- Frontend: `npm run lint` 0 error / 1 warning lama, `npm run build` sukses, 51 file unit lulus (`test-p8-b5-collaboration.mjs` 20/0); `E2E_STRICT=1 E2E_BACKEND=1 node e2e/run-all.mjs` exit 0 dengan `b5-collaboration` 23/0 pada dua tab Edge sungguhan. Bukti disimpan di `e2e/b5-collaboration-results.json`; artefak lama yang berubah karena dijalankan ulang dikembalikan.
- Uji hanya terhadap backend development `8081` dengan Postgres/Redis lokal dan `GRADIOL_SKIP_AUTOMIGRATE=1`. Backend `8080` yang memakai Supabase produksi tidak dipakai untuk uji tulis. Tidak ada kredensial, connection string, atau JWT secret yang dicatat di dokumen ini; nilai lingkungan development tetap dibaca dari variabel lingkungan.
- `docker compose up` bersih dari nol termasuk migrasi tetap **belum teruji**. Tidak ada skema atau endpoint baru dan gerbang `backup selesai` belum dipicu.

## 13. Verifikasi B6 (frontend saja)

- **Hasil:** selesai sebagai struktur aditif; tidak ada blocker yang menuntut perubahan SQL, endpoint, atau backend. Commit frontend `137fc72`.
- **Bukti kontrak yang dipakai:** `model/document.go` memakai `json.RawMessage` untuk `content`/`view`; `dto/document.go` meneruskannya apa adanya; `service/document_contract.go` hanya memvalidasi objek JSON dan batas 2 MiB. Kunci nested yang belum dikenal tidak dibuang, sehingga `view.pages` dan `data.pageId` hidup di payload lama tanpa kolom baru.
- **Yang diterapkan frontend:** `view.pages = [{id, name}]` mengurutkan tab; `pageId` hanya ditulis ke `data` node saat multi-halaman aktif; edge tidak diberi `pageId` tetapi visibilitasnya diturunkan dari kedua ujung; `getPageScopedState` dipakai renderer/panel/seleksi/ekspor/DSL; aksi halaman memakai history dan broadcast `replace_document` yang sudah ada; cursor tidak memerlukan tipe WS baru.
- **Syarat regresi terbukti:** dokumen tanpa `view.pages` tidak mendapat `pages` atau `pageId` saat load/save. `Flowmap user (e2e)` tetap satu halaman; e2e `b6-pages` 18/0 mencatat `pages=false, pageIds=0` pada seed legacy dan memulihkan diagram asli. Unit `test-p8-b6-pages.mjs` 34/0; test lama tidak diubah atau dilemahkan.
- **Gerbang:** `go test ./...` dan `go build ./...` lulus (backend tidak diubah); frontend lint 0 error/1 warning lama, build sukses, 52 file unit lulus, tur penuh `E2E_STRICT=1 E2E_BACKEND=1 node e2e/run-all.mjs` exit 0 dengan 0 fail. Tidak ada migrasi; `pg_dump` belum dipicu.

## 14. Verifikasi perbaikan redirect OAuth

- Commit backend `e3641ce`, frontend `ef8a1e6`; `bridge/` tidak disentuh; tidak ada push, review, atau merge.
- `gofmt` bersih pada `config/config.go`, `handler/auth.go`, `config/config_oauth_test.go`, `handler/auth_oauth_test.go`. `go test ./...` lulus termasuk dua file test baru; `go build ./...` lulus. Biner development dibuat di `D:\gradiol-temp\gradiol-api-b6.exe`.
- Backend `8081` dijalankan ulang dengan kredensial OAuth disuntikkan lewat lingkungan proses (nilai tidak dicetak), DB/Redis lokal, `GRADIOL_SKIP_AUTOMIGRATE=1`, `BACKEND_URL=http://localhost:8081`, `FRONTEND_URL=http://localhost:3001`. Backend `8080` yang memakai Supabase produksi tidak dipakai untuk uji tulis.
- Probe nyata: GET `/api/auth/google` dan `/api/auth/github` mengembalikan 307 ke host penyedia dengan `client_id` dan `state` hadir serta `redirect_uri=http://localhost:8081/api/auth/<provider>/callback`. Sebelum perbaikan, `client_id` kosong dan callback menunjuk `8080`, sehingga penyedia menolak dengan "akses di blokir : error otorisasi" sebelum callback backend dipanggil.
- Frontend di-build ulang dengan `NEXT_PUBLIC_API_URL=http://localhost:8081` dan `NEXT_PUBLIC_WS_URL=ws://localhost:8081/ws`; `next start -p 3001` memakai hasil build tersebut. `E2E_STRICT=1 node e2e/oauth-smoke.mjs` → 14/0 dari tombol login sungguhan; tur penuh tetap 0 fail.
- Tidak ada kredensial, connection string, JWT secret, atau token yang ditulis ke dokumen ini atau ke commit. Konsent penuh pada akun Google/GitHub dan callback produksi **menunggu pengguna** (pendaftaran callback); yang dibuktikan adalah perakitan URL, status redirect, dan port callback. B7 tetap tidak dikerjakan.

## 15. Ringkasan akhir P12

- **Backend tidak disentuh sejak `c450665`.** Tidak ada endpoint baru, SQL migration, perubahan skema/auth/RBAC, penulisan ke `SUPABASE_DATABASE_URL` produksi, atau perubahan kontrak dokumen lama. `bridge/` sengaja tidak disentuh; branch tetap `main`.
- **Gerbang:** `go test ./...` dan `go build ./...` lulus (terakhir dijalankan ulang bersama penutup P11). Backend development `8081` memakai Postgres/Redis lokal dengan `GRADIOL_SKIP_AUTOMIGRATE=1`; `GET /api/health` → 200. Semua bukti browser memakai `8081`, bukan `8080`.
- **Kompatibilitas mundur:** `Flowmap user` tetap terbuka identik; `content`/`view` tetap `json.RawMessage`; B1–B5 bersifat aditif dan klien lama tetap diterima; B6 hanya menulis kunci baru bila mode multi-halaman aktif; OAuth override redirect bersifat opsional.
- **Docker dari nol sudah teruji:** setelah konfirmasi **`backup selesai`**, stack verifikasi terpisah `gradiol-verify` dijalankan dengan volume baru `gradiol-verify_postgres_data`, port `15432`/`16379`/`18081`, dan override DB/Redis lokal. `migrate setup` keluar dengan kode **0**, `public_tables=6`, dan `GET http://localhost:18081/api/health` → **200**. Pemeriksaan environment hanya menghasilkan boolean: URL DB mengarah ke `db:5432/gradiol_verify`, `REDIS_URL=redis://redis:6379`, `GRADIOL_SKIP_AUTOMIGRATE=1`; tidak ada koneksi ke `SUPABASE_DATABASE_URL` produksi. `pg_dump` sebelum `migrate` tersimpan di `D:\backup-gradiol-verify-2026-11-28.sql`.
- **Sengaja tidak dikerjakan:** B7 (Bagikan), komentar tersimpan, unggah gambar ke server, dan template per-user. Tidak ada dependency backend baru.
- **Risiko tersisa:** konsent penuh OAuth bergantung pada pendaftaran callback oleh pengguna; lingkungan produksi tidak diuji; konfigurasi Compose lama masih memuat `env_file: .env` sehingga siapa pun yang menjalankan `docker compose up` tanpa override berisiko memakai URL produksi — selalu pakai proyek/override `gradiol-verify` untuk verifikasi.

## 16. ADM-0 — akun admin development (diterapkan)

- **Perubahan Go baru:** `cmd/e2eadminseed/main.go` dan `main_test.go`. Command terpisah ini tidak mengubah `cmd/e2eseed`. ID tetap `00000000-0000-0000-0000-00000000e210`, email `gradiol-e2e-admin@example.invalid`, username `gradiol_e2e_admin`, peran `admin`, status `active`, penyisipan `ON CONFLICT (id) DO NOTHING`, dan pembaruan peran hanya untuk ID+email uji tersebut.
- **Pengaman lingkungan:** `localDatabaseURLGuard` menolak URL kosong/rusak, skema selain `postgres`/`postgresql`, host selain `localhost`/`127.0.0.1`, dan database `postgres` pada port `5432` yang dipakai production/8080. Pemeriksaan terjadi sebelum `db.Connect`, sehingga tidak ada koneksi ke lingkungan lain. Pesan galat tidak menyertakan URL atau kredensial.
- **Kata sandi:** hanya dari `E2E_ADMIN_PASSWORD` atau kunci yang sama di `.env.e2e.backend` git-ignored. Tidak dicetak, tidak dimasukkan ke galat, tidak ditulis ke berkas, dan tidak di-commit. `.env.example` hanya mendapat nama variabel kosong.
- **Kompatibilitas mundur:** tidak ada endpoint, skema, migrasi, dependency, atau perubahan auth/RBAC. `cmd/e2eseed` tetap memakai `E2E_SEED_PASSWORD` dan UUID `e201`–`e204` seperti sebelumnya. `go vet ./cmd/e2eadminseed/...` dan `go test ./cmd/e2eadminseed/...` lulus.
- **Rollback:** hapus direktori `cmd/e2eadminseed`, kembalikan `.env.example`, `docs/RUNBOOK.md`, `.env.e2e.backend.example`, dan `docs/PROGRESS.md`; tidak ada perubahan DB permanen selain baris akun uji bila seed dijalankan.
- **Status:** perubahan baru ini hanya ada di `main` lokal dan **belum** diterapkan ke produksi/staging. Seed admin terhadap DB lokal `gradiol-verify` sudah dijalankan pada ADM-3 dengan kata sandi hanya di lingkungan proses/`.env.e2e.backend` git-ignored; produksi, staging, dan alur OAuth penyedia tetap belum teruji.

## 17. ADM-1 — keamanan dan logika backend (diterapkan)

- **Pengaman transaksional:** `handler/admin_store.go` membaca dan mengunci semua baris admin dengan `select id from user_profiles where role = 'admin' for update` di dalam satu transaksi sebelum perubahan peran/penghapusan. `guardRoleChange` dan `guardUserDeletion` menolak demosi/hapus diri sendiri dengan `422 UNPROCESSABLE` dan demosi/hapus admin terakhir dengan `409 CONFLICT`. Pesan memakai bahasa Indonesia dan menyertakan `details.target_id`.
- **Peran dari database:** middleware baru `middleware/admin_db.go` (`RequireDBAdmin` + `NewDBAdminRoleSource`) membaca `role` dan `status` dari `user_profiles` pada setiap permintaan, tanpa cache. Token tetap diverifikasi seperti sebelumnya dan klaim `role` tetap wajib ada; akun yang diturunkan/dinonaktifkan langsung menerima `403`, akun yang dihapus menerima `401`. `router/router.go` memakai middleware ini untuk seluruh grup `/api/admin`. Format dan masa berlaku token tidak diubah.
- **Daftar server:** `handler/admin_query.go` menambahkan `limit` (maksimal 100), `offset`, `q`, `role`, `type`, `sort`, dan `order` dengan validasi. Tanpa parameter, respons tetap berupa larik seperti API lama; dengan parameter, respons `{data,total,limit,offset,sort,order}`. Pencarian memakai `ILIKE ... ESCAPE '\'` dan urutan dibatasi pada kolom yang diizinkan. Berlaku untuk pengguna, workspace, dan diagram.
- **Mass assignment:** DTO `RegisterReq`, `UpdateProfileReq`, dan `ChangePasswordReq` tidak memiliki field `role`; halaman pengaturan memakai endpoint profil yang sama. Test reflektif di `dto/auth_test.go` membuktikan payload yang menyisipkan `role` tidak menambah field tersebut dan field lama tetap terbaca.
- **Pesan galat:** `service/auth_service.go` memakai pesan Indonesia yang konsisten. Login mengembalikan `"identitas atau kata sandi salah"` untuk akun tidak ada, kata sandi kosong, maupun kata sandi salah, sehingga tidak membocorkan keberadaan akun lain. Pendaftaran memakai pesan umum bila nama pengguna/email bentrok. Rincian database tidak pernah dikirim ke klien; `storeError` menggantikannya dengan pesan umum.
- **Efek samping penghapusan:** dalam transaksi yang sama, `created_by` pada `document_versions`, `documents`, dan `projects` dinolkan; versi dokumen, dokumen, proyek, keanggotaan, dan ruang kerja milik akun uji dihapus berurutan. Penghapusan pengguna menolak (`409`) bila ruang kerja yang dimilikinya masih memiliki anggota lain, sehingga data pengguna lain tidak ikut terhapus. Penghapusan workspace/diagram juga menghapus versi dan keanggotaan terkait. Ini memakai kolom/FK yang sudah ada; tidak ada skema atau migrasi baru.
- **Test Go baru:** `handler/admin_guard_test.go` mencakup 422/409, envelope dan validasi paginasi, kompatibilitas larik tanpa parameter, rantai pernyataan penghapusan, dan balapan dua goroutine yang menyisakan tepat satu admin. `middleware/admin_db_test.go` mencakup 401 (tanpa token, token rusak, klaim peran hilang, akun dihapus), 403 (DB user, nonaktif, owner/editor/viewer workspace non-admin), 200 (admin DB aktif), fail-closed saat DB gagal, dan pembacaan peran setiap permintaan. `dto/auth_test.go` mencakup mass assignment. `go vet ./...`, `go test ./...`, dan `go build ./...` lulus.
- **Kompatibilitas mundur:** tidak ada endpoint, dependency, skema, atau migrasi baru. Klien lama yang memanggil daftar tanpa query parameter menerima bentuk lama. Klaim JWT, status, dan peran workspace tidak diubah. Audit log aksi admin (temuan butir 8) sengaja ditunda karena membutuhkan tabel/migrasi baru.
- **Status:** perubahan ini baru ada di cabang `main` lokal dan **belum** diterapkan ke produksi/staging. Backend development `8081` sudah dijalankan ulang dari biner baru (`vcs.revision=21440132d392…`) pada gerbang akhir ADM-3. Produksi, staging, dan alur login OAuth penyedia belum teruji.

---

## 18. ADM-3 — gerbang akhir (dokumentasi)

- **Tidak ada kode Go baru pada ADM-3.** Perubahan backend hanya dokumentasi ini; commit kode backend tetap `10b4826` (ADM-0) dan `2144013` (ADM-1).
- **Seed lokal:** `cmd/e2eadminseed` dijalankan terhadap DB verifikasi `127.0.0.1:15432` dengan kata sandi hanya dari lingkungan proses/`.env.e2e.backend` git-ignored. Akun `gradiol-e2e-admin@example.invalid` (`...e210`) siap dipakai E2E; produksi/staging tidak disentuh.
- **Biner berjalan:** backend development `8081` memakai build dengan `vcs.revision=21440132d392…`, `ENV=development`, `GRADIOL_SKIP_AUTOMIGRATE=1`, DB/Redis lokal, dan `GET /api/health` → 200. Port `8080`, Supabase, dan produksi tidak dipakai.
- **Gerbang Go:** `go vet ./...`, `go test ./...`, dan `go build ./...` lulus. `gofmt -l` pada 13 berkas Go yang disentuh ADM-0/ADM-1 menghasilkan 0 berkas. `gofmt -l .` melaporkan 45 berkas karena CRLF repo-wide; setelah normalisasi sementara hanya tujuh berkas lama yang tidak disentuh ADM yang belum terformat (`app/app.go`, `cmd/debug/main.go`, `cmd/seed/main.go`, `dto/auth.go`, `handler/auth.go`, `handler/auth_oauth_test.go`, `middleware/auth_fix_test.go`). Tidak ada file yang dinormalisasi paksa dalam commit ini.
- **E2E nyata:** `E2E_STRICT=1 E2E_BACKEND=1 node e2e/run-all.mjs` exit 0; `e2e/admin-real.mjs` 29 pass / 0 fail, `e2e/w10-axe.mjs` 41 pass / 0 fail dengan `/admin` 1440 terang dan 375 gelap masing-masing serious/critical = 0, console error = 0, overflow = 0, `b6-pages` 21/0 dan `oauth-smoke` 14/0. frontend `3000`/`3001` di-restart dari build yang sama. Percobaan anteseden gagal di `oauth-smoke` (placeholder OAuth belum ada di proses `8081`) dan `b6-pages` (reconnect menyalin API sebelum metadata halaman tersimpan); perbaikannya hanya pada lingkungan proses dan penguatan uji frontend, bukan pelemahan test atau perubahan kode backend.
- **OAuth smoke:** pada percobaan pertama `oauth-smoke` gagal 2 pemeriksaan karena proses backend `8081` tidak memuat `GOOGLE_CLIENT_ID`/`GITHUB_CLIENT_ID`. Saya me-restart `8081` dari biner yang sama dengan nilai placeholder uji lokal hanya di lingkungan proses (tidak ditulis ke `.env`, berkas, commit, atau balasan); redirect smoke lalu 14 pass / 0 fail. Persetujuan penyedia penuh tetap belum teruji dan tidak dijalankan.
- **Fixture B2:** DB verifikasi dibuat baru sehingga belum ada versi dengan `view.positions`; satu baris `document_versions` uji lokal (ID `...e205`, versi `9999`) ditambahkan langsung di DB `15432`. Tidak ada skema/migrasi dan baris itu tidak masuk commit. Setelah fixture, `e2e/b2-restore.mjs` 12 pass / 0 fail.
- **Status akhir:** perubahan backend baru hanya ada di `main` lokal dan **belum** diterapkan produksi/staging. Produksi/staging, alur login OAuth penyedia penuh, pembaca layar fisik, dan perangkat sentuh belum teruji. Audit log aksi admin tetap ditunda karena membutuhkan tabel/migrasi baru. Tidak ada push, PR, atau merge.
