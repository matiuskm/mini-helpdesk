# Progress — IT Helpdesk Internal
PRD: docs/PRD-it-helpdesk-internal.md (v1.1)  |  Started: 2026-12-11

| Phase | Status | Passing points | Evidence | Commit |
|---|---|---|---|---|
| P-00 Setup, spike, fondasi UI | **selesai, menunggu review** | PP-P00-01 PASS | `docs/SPIKE-P00.md`; 38/38 test web; scan bundle 0 temuan; Trivy 0 Critical/High; govulncheck bersih; npm audit 0 | belum (belum ada git) |
| P-01 Identitas & akses | todo | | | |
| P-02 Tiket & lampiran aman | todo | | | |
| P-03 SLA, antrean, notifikasi | todo | | | |
| P-04 Layanan mandiri | todo | | | |
| P-05 Pelaporan & rilis | todo | | | |

## Log
- 2026-12-11 pre-flight: graphify 0.9.119 ada; rtk tidak ada; go/docker/laravel CLI tidak ada; node host v20 (build dilakukan di container). Dipasang atas persetujuan Kris: rtk-oss 1.3.0 (checksum SHA-256 cocok, hook global `--hook-only`, backup settings.json di ~/.claude/settings.json.bak-pre-rtk), Docker 29.10.1 + Compose v5.8.1 (apt resmi). User `ubuntu` masuk grup docker (aktif setelah login ulang; sementara pakai `sudo docker`).
- Keterbatasan server dev: RAM 1,9 GB + swap 1,9 GB; ClamAV dimatikan; build berat dijalankan satu per satu.
- 2026-12-11 P-00: scaffold Laravel Go 0.3.0 (API-only, Inertia dibuang) di `api/`; Next.js 16.5.1 + token UI + ID/EN + tema terang/gelap di `web/`; Dockerfile non-root/read-only; compose menjalankan db+api+web+proxy (diuji lewat proxy: /healthz 200, /id /en 200, tema via cookie, header keamanan, batas body 413). Spike: lulus, lihat docs/SPIKE-P00.md. Temuan & perbaikan: border tema terang kurang kontras (2,95 jadi 3+), volume PG18 harus di /var/lib/postgresql, Caddy upstream salah port (8080 jadi 8000), 22 CVE HIGH `tar` bawaan npm di image web (npm dibuang dari runtime), port 80/443 dipakai nginx server (port proxy dibuat configurable).
- Belum dikerjakan di P-00: git init & commit (menunggu persetujuan), Playwright e2e, uji queue/scheduler (dijadwalkan P-03), pin image dengan digest @sha256.
- 2026-12-11 repo & server dev: repo GitHub publik `matiuskm/mini-helpdesk` (branch `main` = kerangka, `dev` = P-00); commit memakai identitas noreply GitHub. Domain https://helpdesk-dev.zarvenio.id aktif lewat nginx host (Let's Encrypt, DNS tanpa proxy). nginx diupgrade 1.24.0 -> 1.30.9 (nginx.org stable); dua percobaan gagal otomatis di-rollback (penyebab: binary upgrade oleh postinst, dan nginx.conf ditimpa paket) sebelum percobaan ketiga berhasil; semua site (kidsquest, ministerio, helpdesk) normal. Lihat docs/DEPLOY-DEV-SERVER.md.
