# Deployment Server Dev (https://helpdesk-dev.zarvenio.id)

Server dev berbagi nginx dengan site lain. Aplikasi berjalan di Docker (proxy Caddy di `127.0.0.1:8088`), nginx host menjadi reverse proxy + TLS (Let's Encrypt, DNS tanpa proxy Cloudflare).

## Alur kerja branch
- `dev` — dipasang di server dev (`/var/www/helpdesk`, `git pull origin dev`).
- `main` — branch utama; menerima merge dari `dev` setelah stabil.

## nginx
- Konfigurasi site: `deploy/nginx/helpdesk-dev.conf` → salin ke `/etc/nginx/sites-available/zz-helpdesk-dev.<domain>` lalu symlink ke `sites-enabled`.
- **Awali nama file dengan `zz-`** agar site ini tidak menjadi `default_server` implisit (nginx memilih server pertama berdasarkan urutan alfabet nama file).
- Sertifikat: `sudo certbot certonly --nginx -d helpdesk-dev.zarvenio.id` (perpanjangan otomatis lewat `certbot.timer`).
- `X-Forwarded-For` ditimpa dengan `$remote_addr` dan `CF-Connecting-IP` dikosongkan supaya klien tidak bisa memalsukan IP (Caddy mempercayai header ini dari jaringan privat). Jika Cloudflare proxy dinyalakan nanti, tambahkan `set_real_ip_from` untuk rentang IP Cloudflare.
- Sintaks `http2 on;` (nginx ≥ 1.25.1) dipakai, bukan `listen ... http2`.

## Upgrade nginx dari paket Ubuntu (1.24) ke nginx.org stable (dilakukan 2026-12-11 → 1.30.9)
Repo: `https://nginx.org/packages/ubuntu noble nginx` (kunci penandatangan diverifikasi sidik jarinya; pin prioritas 900 di `/etc/apt/preferences.d/99nginx`).

Pelajaran penting:
1. **Jangan upgrade saat nginx lama hidup.** Skrip postinst nginx.org menjalankan *binary upgrade* langsung; dari build Ubuntu ke build nginx.org hasilnya nginx tanpa listener.
2. **Paket nginx.org menimpa `/etc/nginx/nginx.conf`** dengan default-nya (`user nginx`, tanpa `include sites-enabled`), meski memakai `--force-confold` karena `nginx-common` ikut dihapus. Pulihkan `nginx.conf` dari backup sebelum start, dan cek `ps` bahwa worker berjalan sebagai user yang benar (`www-data`).
3. Buat dulu `conf.d/default.conf` kosong agar server `localhost` bawaan nginx.org tidak mengambil alih port 80.
4. Urutan aman: backup `/etc/nginx` → hentikan nginx → pasang paket (blok auto-start lewat `policy-rc.d`) → pulihkan `nginx.conf` → `nginx -t` → start → cek semua site → rollback otomatis bila ada yang gagal (`apt install nginx=1.24.0-2ubuntu7.21 nginx-common=1.24.0-2ubuntu7.21 --allow-downgrades`).
5. Jeda layanan sekitar 10–20 detik.

## Catatan server dev baru (2026-12-11)
- Spesifikasi: 2 vCPU, 4 GB RAM, swap 2 GB (`swappiness=20`), Ubuntu 24.04. Server lama tetap sebagai cadangan sampai server baru lolos tes.
- Pengaman memori: earlyoom (`-m 5 -s 10`, `--avoid` sshd/dockerd/containerd/nginx/systemd/fail2ban-server). Build image selalu satu per satu: `DOCKER_BUILDKIT=0 docker build --memory 1500m --memory-swap 1500m -t helpdesk-<api|web>:dev ./<api|web>`, lalu `docker compose up -d --no-build` (jangan `up --build`: BuildKit tidak menghormati batas memori).
- Upgrade nginx 1.24 -> 1.30.9 dikerjakan saat belum ada site lain, dengan urutan aman di atas. Jebakan baru: `needrestart` menampilkan dialog whiptail ("Pending kernel upgrade") yang menggantung `apt-get` non-interaktif; jalankan dengan `NEEDRESTART_MODE=a` atau tutup dialognya.
- Sertifikat: `certbot certonly --webroot -w /var/www/html` (tanpa downtime; location ACME di config site memakai root yang sama). Didaftarkan tanpa email.
- `.env` butuh `HELPDESK_APP_DB_PASSWORD` (hex 64) selain secret lain; `PROXY_HTTP_PORT=8088`, `PROXY_HTTPS_PORT=8443`. Jangan menampilkan atau meng-commit `.env`.
- Service `migrate` harus memakai `migrate --force` (production mode menolak tanpa konfirmasi).
- Setelah `usermod -aG docker`, sesi lama belum punya grup baru; pakai `sg docker -c '...'` atau login ulang.
