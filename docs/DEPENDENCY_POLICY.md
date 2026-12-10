# Kebijakan Dependensi & Pemindaian Kerentanan

Tujuan: semua komponen memakai versi stabil terbaru yang terverifikasi, dan celah baru terdeteksi cepat.

## Aturan
1. **Pin eksak.** Tidak ada `latest`, tidak ada rentang bebas (`^`, `~`) untuk image dan binary. Image Docker dipin ke tag patch (dan digest `@sha256` setelah P-00).
2. **Lockfile wajib di-commit:** `package-lock.json` (atau pnpm-lock), `go.sum`.
3. **Verifikasi sumber.** Versi dicek dari registry resmi (npm, Docker Hub, nodejs.org, go proxy) sebelum dipin; tanggal verifikasi dicatat di PRD Bagian 9.1.
4. **Terbaru ≠ otomatis aman.** Versi terbaru tetap dipindai; rilis mayor baru (.0) dipertimbangkan risikonya (contoh: PostgreSQL 19.0, lihat D-15).
5. **Pemindaian wajib di CI (build gagal jika ada temuan Critical/High yang sudah punya perbaikan):**
   - Go: `govulncheck ./...`
   - Node: `npm audit --omit=dev --audit-level=high`
   - Image: `trivy image --severity CRITICAL,HIGH --ignore-unfixed <image>`
   - Secret: pemindai secret (gitleaks) di pre-commit dan CI
   - Bundle frontend: pindai hasil build untuk secret/token (TC-SEC-01)
6. **Pembaruan otomatis:** Renovate atau Dependabot membuat PR mingguan; patch keamanan dijadwalkan ≤ 7 hari untuk Critical/High.
7. **Rebuild image minimal bulanan** untuk menarik patch OS base image walau kode tidak berubah.
8. **Sumber paket:** hanya registry resmi; tidak ada paket dari tautan acak; tinjau paket baru (maintainer, unduhan, riwayat) sebelum ditambahkan; matikan install script yang tidak perlu (`npm ci --ignore-scripts` jika memungkinkan).
9. **Hardening container:** non-root, read-only filesystem, `cap_drop: ALL`, `no-new-privileges`, tanpa port terpublikasi kecuali proxy.
10. **Respons insiden CVE:** cek advisory → pindai → patch/pin → rebuild → deploy → catat di changelog.
