# Panduan Instalasi — IT Helpdesk

Status dokumen: **P-00 selesai** — `docker compose` menjalankan `db`, `api`, `web`, dan `proxy`; sudah diuji di server dev (Ubuntu, Docker 29.10.1). Belum diuji di server bersih milik client (syarat PP-F17-01 di akhir P-05). Fitur aplikasi baru ada di fase berikutnya.

## 0. Gambaran

Seluruh sistem berjalan di Docker Compose: `proxy` (Caddy), `web` (Next.js), `api` (Laravel Go), `db` (PostgreSQL 18), `clamav` (opsional, profil `scan`), dan `cloudflared` (opsional, profil `tunnel`). Hanya `proxy` yang membuka port; database tidak pernah terbuka ke luar.

## 1. Prasyarat

| Item | Dev | Produksi (server client) |
|---|---|---|
| OS | Ubuntu 22.04/24.04 LTS 64-bit | sama |
| CPU | 2 vCPU | 2–4 vCPU |
| RAM | 2 GB (tanpa ClamAV) | **4 GB minimum, 8 GB disarankan** (dengan ClamAV) |
| Disk | 20 GB bebas | 100 GB+ (lampiran) dan ruang backup terpisah |
| Jaringan | Akses keluar ke registry Docker | Akses keluar untuk pull image dan update signature ClamAV (atau mirror internal) |
| Domain | `helpdesk-dev.zarvenio.id` (Cloudflare) | Domain milik client dengan DNS mengarah ke server |
| Hak akses | user dengan `sudo` | sama |

## 2. Instal Docker Engine + Compose

Ikuti panduan resmi: https://docs.docker.com/engine/install/ubuntu/ (apt repository). Ringkasnya:

```bash
sudo apt-get update && sudo apt-get install -y ca-certificates curl
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo $VERSION_CODENAME) stable" | sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
sudo apt-get update
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo usermod -aG docker $USER   # logout/login ulang agar berlaku
docker --version && docker compose version
```

## 3. Siapkan kode

```bash
cd /var/www/helpdesk          # atau direktori pilihan Anda
# kode diambil dari repositori (git clone) atau paket rilis
```

## 4. Konfigurasi `.env`

```bash
cp .env.example .env
chmod 600 .env
# Buat secret acak, lalu isi semua nilai CHANGE_ME:
openssl rand -base64 48
nano .env
```

Aturan: jangan commit `.env`; jangan memakai awalan `NEXT_PUBLIC_` untuk rahasia; simpan salinan `.env` di tempat aman terpisah dari server.

## 5. Atur akses dari internet (pilih satu)

### Opsi A — Cloudflare Tunnel (disarankan untuk dev: tidak ada port terbuka)
1. Cloudflare Dashboard → Zero Trust → Networks → Tunnels → Create tunnel → pilih Cloudflared.
2. Salin **token** tunnel ke `.env`: `CLOUDFLARE_TUNNEL_TOKEN=...`
3. Tambahkan **Public hostname**: `helpdesk-dev.zarvenio.id` → Service `HTTP` → `proxy:80`.
4. Di `.env`: `SITE_ADDRESS=http://:80` dan `PROXY_BIND=127.0.0.1`.
5. Jalankan dengan profil: `docker compose --profile tunnel up -d`.
6. Di Cloudflare, SSL/TLS mode **Full (strict)**; aktifkan "Always Use HTTPS".

### Opsi B — Domain langsung (server client)
1. Arahkan DNS A record domain ke IP publik server.
2. Buka port 80 dan 443 di firewall (hanya itu): `sudo ufw allow 80,443/tcp && sudo ufw enable`.
3. Di `.env`: `SITE_ADDRESS=helpdesk.contoh-client.co.id` dan `PROXY_BIND=0.0.0.0`. Caddy mengurus sertifikat HTTPS otomatis.
4. Hapus blok `trusted_proxies` di `deploy/caddy/Caddyfile` (jangan percaya header IP dari luar).
5. Jika server tidak punya akses internet publik (jaringan tertutup), pakai sertifikat dari CA internal dan atur di Caddyfile.

### Opsi C — nginx yang sudah ada di server sebagai reverse proxy (dipakai di server dev)
Jika port 80/443 sudah dipakai nginx: set `PROXY_HTTP_PORT=8088` dan `PROXY_BIND=127.0.0.1` di `.env`, lalu pakai `deploy/nginx/helpdesk-dev.conf` sebagai contoh server block (TLS dari Let's Encrypt, `proxy_pass http://127.0.0.1:8088`). Detail dan catatan upgrade nginx: `docs/DEPLOY-DEV-SERVER.md`.

## 6. Jalankan

```bash
docker compose pull db proxy
docker compose build                 # membangun image api dan web
docker compose run --rm api migrate  # migrasi database (hanya maju; rollback = restore backup)
# Tanpa antivirus (RAM kecil / dev):
docker compose up -d
# Dengan antivirus (disarankan di produksi):
docker compose --profile scan up -d
docker compose ps
```

> ClamAV butuh beberapa menit pada start pertama untuk mengunduh signature; tunggu status `healthy`.

## 7. Migrasi database & Admin pertama *(tersedia setelah P-00/P-01)*

```bash
docker compose run --rm api migrate
# Perintah pembuatan Admin pertama ditambahkan di P-01 (admin:create); Admin wajib mengaktifkan 2FA saat login pertama.
```

## 8. Verifikasi

```bash
curl -fsS https://helpdesk-dev.zarvenio.id/healthz     # lokal: curl -H 'Host: helpdesk-dev.zarvenio.id' http://127.0.0.1:8088/healthz
docker compose ps                                       # semua layanan "running/healthy"
docker compose logs --tail=50 proxy
```
Checklist: HTTPS valid; login Admin berhasil; unggah file uji 1 MB berhasil; unggah file uji EICAR ditolak/dikarantina (jika ClamAV aktif); ganti bahasa ID/EN dan tema terang/gelap.

## 9. Backup & restore

```bash
# Backup (jadwalkan harian lewat cron)
docker compose exec -T db pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB" > backups/db-$(date +%F).dump
# Lampiran: salin volume/direktori storage aplikasi ke backups/ (ditentukan di P-00)
# Enkripsi dan salin ke lokasi di luar server (mis. gpg + rsync)

# Restore ke database kosong
docker compose exec -T db pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists < backups/db-YYYY-MM-DD.dump
```
Uji restore di server terpisah minimal tiap kuartal. Jangan menyimpan satu-satunya backup di server yang sama.

## 10. Upgrade & rollback

```bash
git pull                        # atau ganti paket rilis
docker compose pull
docker compose build
docker compose run --rm api migrate   # backup database SEBELUM langkah ini
docker compose up -d
```
Rollback: kembalikan tag/versi sebelumnya, `docker compose up -d`, dan restore backup database jika migrasi mengubah skema. **Selalu backup sebelum upgrade.**
Patch keamanan: ikuti `docs/DEPENDENCY_POLICY.md` (rebuild bulanan, patch Critical/High ≤ 7 hari).

## 11. Troubleshooting

| Gejala | Cek |
|---|---|
| Situs tidak terbuka | `docker compose ps`; `docker compose logs proxy`; status tunnel di Cloudflare Zero Trust |
| Redirect loop di Cloudflare | SSL/TLS mode harus Full (strict), bukan Flexible |
| `address already in use` pada port 80/443 | Sudah ada web server lain (mis. nginx). Set `PROXY_HTTP_PORT`/`PROXY_HTTPS_PORT` (mis. 8088/8443) di `.env`, lalu arahkan web server lama ke `http://127.0.0.1:8088` (reverse proxy), atau pakai Cloudflare Tunnel (Opsi A) yang tidak butuh port host |
| Database terus restart dengan pesan "data in /var/lib/postgresql/data" | PostgreSQL 18+ harus mount volume di `/var/lib/postgresql` (sudah diatur di compose) |
| Server lambat/OOM | `free -h`; matikan profil `scan` atau tambah RAM (ClamAV butuh 1–2 GB) |
| ClamAV tidak `healthy` | Tunggu unduh signature; cek akses keluar; `docker compose logs clamav` |
| IP pengguna tercatat salah di audit log | Periksa `trusted_proxies` di Caddyfile sesuai mode (tunnel vs langsung) |
| Disk penuh | `docker system df`; bersihkan image lama `docker image prune`; cek dashboard penyimpanan lampiran |
