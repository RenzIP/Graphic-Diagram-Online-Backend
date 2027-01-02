# Tata Kelola Keamanan GraDiOl (Backend)

Dokumen ini melengkapi mitigasi temuan tata kelola (F-06 pada LKM 06) dan
menjadi rujukan inventaris aset, klasifikasi, CIA, risk register, access control
matrix, serta checklist peninjauan rilis.

## Daftar dokumen

| Dokumen | Isi |
| --- | --- |
| [ASSET-INVENTORY.md](ASSET-INVENTORY.md) | Inventaris aset informasi, lokasi penyimpanan, klasifikasi sensitivitas, dan analisis CIA |
| [RISK-REGISTER.md](RISK-REGISTER.md) | Register risiko hidup (F-01 s.d. F-07) beserta status mitigasi dan retest |
| [ACCESS-CONTROL-MATRIX.md](ACCESS-CONTROL-MATRIX.md) | Matriks kontrol akses per role dan resource |
| [REVIEW-CHECKLIST.md](REVIEW-CHECKLIST.md) | Checklist peninjauan keamanan sebelum rilis/perubahan arsitektur |

## Kebijakan retensi log audit

- Tabel `audit_logs` menyimpan peristiwa autentikasi (`auth.login.success`,
  `auth.login.failed`, `auth.logout`, `auth.refresh.success`,
  `auth.password.changed`), penolakan akses (`access.unauthorized`,
  `access.denied`), pembatasan laju (`security.rate_limited`), dan perubahan data
  (`data.mutation`).
- Retensi default: **90 hari**. Pembersihan dilakukan berkala dengan
  `DELETE FROM audit_logs WHERE created_at < now() - interval '90 days'` (sesuai
  kebijakan operasional). Log tidak boleh memuat password, token, cookie, atau
  body permintaan.
- Akses baca `audit_logs` terbatas pada admin basis data/operasional.

## Alarm dan pemantauan

Indikator yang perlu dipantau (dapat dihubungkan ke log/SIEM):

| Pola | Ambang usulan | Sumber |
| --- | --- | --- |
| Login gagal beruntun | ≥ 5 kegagalan untuk identifier yang sama dalam 5 menit | `audit_logs.action = 'auth.login.failed'` |
| Lonjakan penolakan akses | ≥ 20 `access.denied`/`access.unauthorized` per IP dalam 1 menit | `audit_logs` |
| Pembatasan laju | ≥ 3 `security.rate_limited` per IP dalam 5 menit | `audit_logs` |
| Perubahan role admin | Setiap `data.mutation` pada `admin/users/:id/role` | `audit_logs` |
| Pencabutan sesi massal | Lonjakan `auth.logout` atau kenaikan `token_version` | `audit_logs` + `user_profiles` |

## Peninjauan berkala

- Risk register ditinjau setiap perubahan arsitektur/fitur keamanan dan sebelum rilis.
- Checklist pada [REVIEW-CHECKLIST.md](REVIEW-CHECKLIST.md) wajib dilampirkan pada
  pull request yang menyentuh autentikasi, otorisasi, data pengguna, atau skema DB.
