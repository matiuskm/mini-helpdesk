# Hasil Spike P-00 — Laravel Go 0.3.0 (beta)

Tanggal: 2026-12-11. Lingkungan: toolbox container (Go 1.27.5, Node 26.15.0, Laravel CLI 0.5.2), PostgreSQL 18.7, framework `go.laravel.com v0.3.0`. Kode spike sudah dihapus dari repositori setelah pengujian.

| # | Item | Hasil | Bukti / keputusan |
|---|---|---|---|
| 1 | Lisensi & syarat versi | **LULUS** | File `LICENSE.md` modul framework dan scaffold: MIT. Minimum Go 1.27. |
| 2 | Sesi cookie + CSRF untuk SPA | **LULUS** | Rute di grup `web` (path `/api/...`): cookie `laravel_session` = `HttpOnly; Secure; SameSite=Lax`; `XSRF-TOKEN` = `Secure; SameSite=Lax` (sengaja bisa dibaca JS). POST tanpa token = 403, token salah = 403, token benar (`X-XSRF-TOKEN`) = 200. Rute grup `api` tidak punya sesi/CSRF, jadi endpoint yang memakai sesi harus di grup `web`. **Keputusan D-16.** |
| 3 | Hash password | **LULUS dengan penyesuaian** | bcrypt cost 12 terverifikasi (`$2y$12$…`). Argon2id **tidak didukung** framework. **Keputusan D-17:** pakai bcrypt cost 12 (memenuhi FR-02); bisa ditingkatkan lewat `BCRYPT_ROUNDS`. |
| 4 | Upload streaming + batas | **LULUS** | Batas per rute `.Limits(web.Limits{Uploads: 26<<20})`. File 10 MB = 200; body > 26 MiB = 413; memori kontainer tetap ± 6 MiB setelah upload 26 MB (ditulis ke file sementara). Tipe file disniff dari isi: ELF berkedok `.pdf` terdeteksi `application/x-elf`; PNG berkedok `.txt` terdeteksi `image/png` (mendukung ATT-01). Catatan: ukuran body mencakup overhead multipart. |
| 5 | Queue database + scheduler | **BELUM DIUJI** | Terdokumentasi (`queue:work`, `schedule:run`, tabel `jobs` dibuat migrasi scaffold). Dibuktikan di P-03 (PP-F07-01, PP-F09-01). Risiko: rendah. |
| 6 | Email SMTP | **TIDAK ADA BAWAAN** | Mailer bawaan: `resend`, `ses`, `log`, `failover` (berbayar/pihak ketiga). **Keputusan D-18:** tulis transport SMTP kustom (`Send(ctx, *mail.Email) error`) dengan `net/smtp`, dibuat dan diuji di P-03; sampai itu `MAIL_MAILER=log`. |
| 7 | i18n sisi server | **TIDAK ADA** | Tidak terdokumentasi. Sesuai rencana I-02: backend mengirim kode error; template email per bahasa dirender sendiri di P-03. |
| 8 | Fitur PostgreSQL | **LULUS** | `citext` + UNIQUE case-insensitive, `tsvector` generated + GIN (full-text), dan role aplikasi dengan hak `SELECT, INSERT` saja pada tabel audit: `UPDATE` dan `DELETE` ditolak. Migrasi framework mendukung `db.Exec` SQL mentah. Migrasi hanya maju (tanpa rollback): rollback = restore backup. |
| 9 | OpenAPI | **TIDAK ADA OTOMATIS** | **Keputusan:** spesifikasi ditulis spec-first (`docs/openapi.yaml`) dan dijaga lewat uji kontrak. |
| + | Health check | **LULUS** | `Health: "/healthz"` → 200 tanpa sesi, di host mana pun. Pemeriksaan lebih dalam (DB, queue, ClamAV, disk) dibuat di P-02. |
| + | Migrasi PostgreSQL 18.7 | **LULUS** | 3 migrasi scaffold berjalan. Temuan: image PostgreSQL 18+ harus mount volume di `/var/lib/postgresql` (bukan `…/data`); compose sudah diperbaiki. |
| + | TypeScript 7.0.2 + Next.js 16.5.1 | **LULUS** | `tsc --noEmit` bersih, `next build` sukses (Turbopack). Tidak perlu turun ke TS 6. |

**Gerbang PP-P00-01: LULUS.** Hanya item 5 yang belum diuji (tidak memblokir, dijadwalkan di P-03). Tidak perlu mengganti backend.

## Batas risiko yang tersisa
- Laravel Go masih beta: pin versi di `go.mod`/`go.sum`, baca catatan rilis sebelum tiap upgrade.
- Argon2id tidak tersedia; bcrypt dibatasi 72 byte input (perlu diketahui saat menetapkan batas panjang password; kebijakan 12–64 karakter).
