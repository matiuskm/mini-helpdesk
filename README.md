# IT Helpdesk (Internal) — ZARVENIO

Aplikasi helpdesk/issue ticketing untuk karyawan internal. Stack: Laravel Go (beta) + Next.js + PostgreSQL, dikemas dengan Docker.

- Spesifikasi: `docs/PRD-it-helpdesk-internal.md` (v1.1)
- Instalasi: `INSTALL.md`
- Kebijakan dependensi & keamanan: `docs/DEPENDENCY_POLICY.md`
- Panduan UI: `docs/design/ui-design-system-v2.1.webp`
- Dev: https://helpdesk-dev.zarvenio.id

Status: folder dan kerangka infrastruktur siap; kode aplikasi dimulai di fase P-00.

## Branch
- `main` — branch utama, hanya berisi kode yang sudah stabil.
- `dev` — branch kerja dan yang dipasang di server dev (https://helpdesk-dev.zarvenio.id). Setelah stabil, `dev` di-merge ke `main`.
