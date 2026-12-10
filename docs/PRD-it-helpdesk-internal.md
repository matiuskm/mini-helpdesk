# PRD — IT Helpdesk & Issue Ticketing (Internal Karyawan)

| Item | Detail |
|---|---|
| Versi | 1.2 |
| Tanggal | 2026-12-11 |
| Penulis | Kris (PT Liberindo Global Teknologi / ZARVENIO), disusun dengan PRD Generator |
| Sumber | Prompt pengguna + panduan UI terlampir (`design/ui-design-system-v2.1.webp`) |
| Status | Draft untuk review |
| Dokumen terkait | `PRD-issue-ticketing-2026-12-10.md` (versi high level sebelumnya, ada WhatsApp). Dokumen ini menggantikannya untuk scope internal tanpa pihak ketiga berbayar. |

## 0. Keputusan, Asumsi, Pertanyaan Terbuka & Changelog

### 0.1 Keputusan yang sudah diambil (atas delegasi Kris)

| ID | Keputusan | Alasan |
|---|---|---|
| D-01 | **Backend: Laravel Go** (bukan Laravel Rust) | Lihat 0.2 |
| D-02 | Frontend: Next.js (App Router), TypeScript | Permintaan |
| D-03 | Database: PostgreSQL; pencarian pakai full-text search PostgreSQL | Tanpa Elasticsearch atau layanan search eksternal |
| D-04 | Queue: driver database (tanpa Redis) | Satu komponen lebih sedikit; volume tiket internal kecil |
| D-05 | Tanpa WhatsApp, SSO, atau layanan pihak ketiga berbayar | Permintaan. Email memakai SMTP milik perusahaan sendiri (opsional) |
| D-06 | Pengguna hanya karyawan internal; akun lokal dibuat Admin (tanpa pendaftaran mandiri) | Permintaan |
| D-07 | Bahasa ID dan EN (default ID); tema light, dark, dan ikut sistem | Permintaan |
| D-08 | Font dan ikon self-hosted (tanpa CDN Google Fonts) | Tanpa pihak ketiga, privasi, dan jalan di jaringan tertutup |
| D-09 | Pemindaian malware lampiran memakai ClamAV (open source, self-hosted) | Gratis, tanpa kirim file ke pihak luar |
| D-10 | Browser tidak pernah memegang token; sesi lewat cookie HttpOnly di origin yang sama (reverse proxy) | Cegah kebocoran kredensial ke frontend |
| D-11 | Tiket dibuat lewat portal web saja; tanpa email-to-ticket | Menghindari kompleksitas IMAP dan risiko spam; bisa fase berikutnya |
| D-12 | **Seluruh aplikasi dikemas dengan Docker (Docker Compose)**, termasuk reverse proxy, database, dan ClamAV; ada `INSTALL.md` langkah demi langkah | Memudahkan implementasi di server client |
| D-13 | Direktori proyek `/var/www/helpdesk`; domain lingkungan dev `https://helpdesk-dev.zarvenio.id` (DNS di Cloudflare) | Permintaan Kris |
| D-14 | **Kebijakan dependensi:** semua framework, library, dan image memakai versi stabil terbaru yang terverifikasi pada saat dipin; versi dipin eksak (tanpa `latest`), lockfile di-commit, dipindai tiap build dan tiap minggu | Banyak CVE baru; lihat 9.1 dan `docs/DEPENDENCY_POLICY.md` |
| D-16 | Endpoint API yang memakai sesi dipasang di grup `web` framework dengan path `/api/...` (sesi cookie + CSRF); grup `api` bawaan tidak punya sesi/CSRF | Terbukti di spike P-00 (Bagian 13) |
| D-17 | Hash password: bcrypt cost 12 (Argon2id tidak didukung Laravel Go 0.3.0); kebijakan password 12–64 karakter (batas input bcrypt 72 byte) | Hasil spike |
| D-18 | Email lewat transport SMTP kustom (`net/smtp`) yang dibuat di P-03; `MAIL_MAILER=log` sampai saat itu | Mailer bawaan hanya Resend/SES (berbayar) |
| D-15 | PostgreSQL dipin ke 18.x (patch terbaru), bukan 19.0 | 19.0 baru rilis (rilis .0 mayor); 18.x mendapat dukungan panjang. Bisa naik ke 19 setelah ada beberapa patch release |

### 0.2 Mengapa Laravel Go, bukan Laravel Rust

Keduanya adalah framework resmi dari tim Laravel dan baru rilis beta (Rust: 1 Des 2026, Go: 2 Des 2026), jadi **keduanya belum stabil**. Pembandingan berdasarkan halaman resmi yang dibaca saat menyusun dokumen ini:

| Aspek | Laravel Go | Laravel Rust |
|---|---|---|
| Status | Beta | Beta, rilis pra-1.0 boleh mengandung breaking change |
| Dasar teknis | `net/http` bawaan Go, goroutines | Axum + Tokio |
| Syarat versi | Tidak disebut di halaman pengumuman (cek di instalasi) | Rust 1.99+ |
| Lisensi | Tidak disebut di halaman pengumuman (**wajib dicek**) | MIT |
| Database | PostgreSQL, MySQL, MariaDB, SQLite | PostgreSQL (default), MySQL, SQLite |
| Fitur yang disebut | ORM, queue (database/Redis/SQS), auth, migrasi, validasi, mail, test helpers | Auth, validasi, queue, scheduler, file storage, test helpers, Inertia |
| i18n, upload file, scheduler, 2FA | Tidak disebut / belum terverifikasi | Tidak disebut / belum terverifikasi (2FA dan i18n tidak disebut) |
| Kurva belajar bagi tim | Lebih landai; build cepat; satu binary | Lebih curam (borrow checker); build lebih lambat |

**Pilihan: Laravel Go**, karena kurva belajar dan kecepatan iterasi lebih cocok untuk pengujian ini (tim terbiasa dengan PHP/Laravel), build cepat, dan deployment berupa satu binary. Rust punya keunggulan lisensi yang jelas dan tipe lebih ketat, tapi kemenangan itu tidak sebanding dengan biaya belajarnya untuk eksperimen ini.

**Risiko yang diakui:** (1) beta, API bisa berubah; (2) lisensi Go belum terverifikasi; (3) fitur i18n, upload, scheduler, SMTP, dan 2FA belum terdokumentasi di halaman yang dibaca. Karena itu **P-00 berisi spike teknis dengan gerbang lulus/gagal** (lihat Bagian 13). Mitigasi: kontrak API ditulis dengan OpenAPI sehingga backend bisa diganti (ke Laravel Rust atau Laravel PHP stabil) tanpa mengubah frontend.

### 0.3 Asumsi

| ID | Asumsi |
|---|---|
| A-01 | Satu organisasi, satu deployment (single-tenant), on-premise atau VPS milik perusahaan |
| A-02 | Skala awal: 500 karyawan, 15 agent IT, 3.000 tiket per bulan, 200 pengguna konkuren puncak |
| A-03 | Penyimpanan lampiran: 100 GB awal, tumbuh sesuai kebijakan retensi |
| A-04 | Jam kerja default Senin–Jumat 08:00–17:00 WIB, kalender libur dikelola Admin |
| A-05 | Data karyawan awal dimasukkan lewat import CSV (nama, email, departemen, lokasi, atasan) |
| A-06 | Server punya SMTP internal; jika tidak ada, notifikasi in-app tetap berjalan penuh |
| A-07 | Hanya web responsif (desktop, tablet, mobile browser); tidak ada aplikasi native |
| A-08 | Zona waktu default Asia/Jakarta; disimpan UTC di database |

### 0.4 Pertanyaan terbuka

| ID | Pertanyaan | Memblokir |
|---|---|---|
| Q-01 | ~~Lisensi Laravel Go~~ **Selesai:** MIT (FAQ resmi dan file `LICENSE.md` modul), minimum Go 1.27 | — |
| Q-02 | Apakah ada SMTP internal untuk email notifikasi? Jika tidak, email dikeluarkan dari MVP | P-03 |
| Q-03 | Kebijakan retensi tiket dan lampiran (default di dokumen ini: 3 tahun) | P-05 |
| Q-04 | Daftar kategori layanan dan katalog yang sebenarnya dipakai IT | P-04 |
| Q-05 | Apakah warna dan font di panduan UI sudah final (nilai di dokumen ini adalah estimasi dari gambar)? | P-00 |

### 0.5 Changelog
- v1.0 2026-12-11 — draft awal.
- v1.2 2026-12-11 — hasil spike P-00 (`docs/SPIKE-P00.md`): D-16 sampai D-18 (API berbasis sesi di grup `web`, bcrypt cost 12 karena Argon2id tidak didukung, SMTP kustom), OpenAPI spec-first, Q-01 selesai, health route `/healthz`, port proxy dapat diatur.
- v1.1 2026-12-11 — tambah keputusan D-12 sampai D-15 (Docker, domain dev, kebijakan versi dan keamanan dependensi, direktori proyek); versi komponen diverifikasi dan dipin (Bagian 9.1); FR-82/83 panduan instalasi; Q-01 diperbarui (lisensi MIT menurut FAQ resmi, versi minimum Go 1.27); P-00 mencakup Dockerfile dan `INSTALL.md`.

## 1. Ringkasan Eksekutif

Karyawan melaporkan masalah IT (laptop, jaringan, akses, aplikasi) dan meminta layanan (akun baru, perangkat, instalasi) lewat banyak jalur yang tidak terlacak. Sistem ini adalah aplikasi web helpdesk internal: karyawan membuat tiket lewat portal (bisa dari katalog layanan), tim IT menangani lewat antrean dengan SLA dan penugasan otomatis, dan manajemen melihat kinerja lewat dashboard. Referensi desain fitur diambil dari praktik umum helpdesk (Zendesk, Freshdesk, Jira Service Management, ServiceNow, ManageEngine ServiceDesk Plus, GLPI, osTicket, Zammad, Help Scout). Aplikasi berjalan sepenuhnya mandiri tanpa layanan pihak ketiga berbayar, dengan perhatian khusus pada keamanan lampiran dan ukuran file, dukungan dua bahasa (ID/EN), tema terang dan gelap, dan antarmuka mengikuti panduan UI hijau lembut terlampir.

## 2. Tujuan, Non-Tujuan & Metrik

**Tujuan**
- G-01: Semua permintaan IT tercatat sebagai tiket dengan pemilik, prioritas, dan status yang jelas.
- G-02: Respon dan penyelesaian terukur terhadap SLA, dengan eskalasi otomatis.
- G-03: Mengurangi tiket berulang lewat knowledge base dan katalog layanan.
- G-04: Lampiran dan data tiket aman: tidak ada malware, kebocoran antar-pengguna, atau penyalahgunaan penyimpanan.
- G-05: Nyaman dipakai dalam Bahasa Indonesia dan Inggris, di tema terang maupun gelap.

**Non-tujuan**
- WhatsApp, SSO, email-to-ticket, chat langsung, telepon/VoIP, chatbot/AI berbayar.
- Pengguna eksternal/pelanggan, multi-tenant, billing.
- Manajemen aset penuh (CMDB), change management ITIL penuh, manajemen proyek.
- Aplikasi mobile native dan terjemahan otomatis konten tiket.

**Metrik sukses**

| ID | Metrik | Target | Cara ukur |
|---|---|---|---|
| M-01 | Kepatuhan SLA respon pertama | ≥ 90% | Laporan SLA |
| M-02 | Kepatuhan SLA resolusi | ≥ 85% | Laporan SLA |
| M-03 | Waktu respon pertama median | ≤ 30 menit (P1–P2), ≤ 4 jam kerja (P3–P4) | Laporan |
| M-04 | CSAT | ≥ 4,2 dari 5 | Survei otomatis |
| M-05 | Tiket yang tertangani lewat artikel KB (deflection) | ≥ 15% setelah 3 bulan | Klik "terbantu" sebelum submit |
| M-06 | Lampiran terinfeksi yang lolos ke pengguna | 0 | Log pemindaian |
| M-07 | Skor aksesibilitas (Lighthouse) di tema terang dan gelap | ≥ 90 | CI |

## 3. Persona & Role

| Role | Deskripsi | Hak akses ringkas |
|---|---|---|
| **Employee** | Karyawan pemohon | Membuat tiket, melihat dan membalas tiket miliknya (dan tiket yang ia pantau), membaca KB publik internal, menilai CSAT, menyetujui permintaan jika ia atasan yang ditunjuk |
| **Agent** | Staf IT support | Menangani tiket tim yang ia ikuti, catatan internal, time tracking, canned response, menulis draf KB, melihat aset |
| **Team Lead** | Kepala tim IT | Semua hak Agent, ditambah: melihat semua tiket timnya, reassign, laporan tim, mempublikasikan KB, mengelola canned response dan aturan tim |
| **Admin** | Pengelola sistem | Semua fitur, ditambah user, role, SLA, kategori, katalog, kebijakan keamanan, audit log, pengaturan lampiran |

Aturan: otorisasi dicek di backend pada setiap endpoint. Employee tidak boleh melihat catatan internal, data agent, atau tiket orang lain (kecuali sebagai watcher atau approver).

## 4. Gambaran Sistem

```mermaid
flowchart LR
  U[Browser] -->|HTTPS| P[Reverse proxy Caddy]
  P -->|/| FE[Next.js]
  P -->|/api| API[Laravel Go API + worker]
  FE -->|SSR, cookie diteruskan| API
  API --> DB[(PostgreSQL)]
  API --> FS[(Volume lampiran)]
  API --> AV[ClamAV]
  API -->|opsional| SMTP[SMTP internal]
```

**Alur utama: membuat tiket**

```mermaid
sequenceDiagram
  participant E as Employee
  participant F as Next.js
  participant A as API
  participant V as ClamAV
  E->>F: Isi form (judul, kategori, dampak, urgensi, lampiran)
  F->>A: Saran artikel KB berdasarkan judul
  E->>F: Tetap kirim tiket
  F->>A: POST tiket + lampiran (cookie sesi + CSRF)
  A->>A: Validasi, hitung prioritas, SLA, assignment
  A->>V: Pindai lampiran (async)
  A-->>E: Nomor tiket HD-2026-000123
  A-->>A: Notifikasi ke tim/agent
```

**Siklus status tiket**

```mermaid
stateDiagram-v2
  [*] --> New
  New --> Open: ditugaskan
  Open --> InProgress: agent mulai
  InProgress --> Pending: menunggu pemohon / pihak lain / ditahan
  Pending --> InProgress: balasan atau lanjut
  InProgress --> Resolved: solusi diberikan
  Resolved --> Closed: konfirmasi atau auto-close 3 hari kerja
  Resolved --> InProgress: dibuka lagi (maks 7 hari)
  New --> Cancelled: dibatalkan pemohon
  Closed --> [*]
  Cancelled --> [*]
```

## 5. Spesifikasi Fitur

Prioritas MoSCoW. FR = functional requirement. Referensi pola: Zendesk/Freshdesk (inbox, macro), Jira Service Management/ServiceNow (katalog, SLA, approval), ServiceDesk Plus/GLPI (aset, impact-urgency), osTicket/Zammad (antrean, ringkas dan self-hosted), Help Scout (catatan internal, @mention).

### F-01 — Autentikasi & Sesi (Must)
- **Deskripsi:** Login akun lokal yang aman, tanpa SSO.
- FR-01 Login email dan password. Akun dibuat Admin atau lewat import; tidak ada pendaftaran mandiri.
- FR-02 Kebijakan password: minimal 12 karakter, tolak password umum/bocor (daftar lokal), tidak boleh sama dengan 5 password terakhir. Hash bcrypt cost 12 (D-17); panjang password 12–64 karakter.
- FR-03 Lockout bertahap setelah 5 kali gagal (15 menit), pesan error tidak membocorkan apakah email terdaftar.
- FR-04 2FA TOTP (RFC 6238) dengan kode pemulihan sekali pakai; wajib untuk Admin dan Team Lead, opsional untuk lainnya (Admin bisa mewajibkan semua).
- FR-05 Lupa password: token sekali pakai berumur 30 menit lewat email (jika SMTP ada); jika tidak, Admin mereset dan pengguna wajib ganti password saat login pertama.
- FR-06 Sesi: cookie `HttpOnly; Secure; SameSite=Lax`, idle timeout 30 menit, maksimum 12 jam, daftar sesi aktif dan tombol "keluar dari semua perangkat".
- FR-07 Proteksi CSRF untuk semua request yang mengubah data.
- **Aturan:** Login dan reset dibatasi rate limit per akun dan per IP; semua kejadian login dicatat di audit log.

### F-02 — Pengguna, Organisasi & Role (Must)
- FR-08 CRUD pengguna oleh Admin; nonaktifkan (bukan hapus) agar riwayat tetap utuh.
- FR-09 Import CSV: pratinjau, validasi baris, laporan error, dan idempotent berdasarkan email.
- FR-10 Atribut karyawan: departemen, lokasi/kantor, atasan langsung, nomor telepon internal, bahasa dan tema preferensi, zona waktu.
- FR-11 Tim IT (misalnya Helpdesk L1, Network, Aplikasi) dengan anggota dan lead.
- FR-12 Role: Employee, Agent, Team Lead, Admin (Bagian 3). Satu user satu role; keanggotaan tim terpisah.
- FR-13 Profil dan preferensi (bahasa, tema, notifikasi) bisa diubah sendiri.
- **Aturan:** Mengubah role, menonaktifkan user, dan reset 2FA hanya Admin dan masuk audit log; user nonaktif kehilangan semua sesi seketika.

### F-03 — Tiket Inti (Must)
- FR-14 Field: nomor (`HD-YYYY-NNNNNN`), tipe (Incident, Service Request, Question), judul (maks 150), deskripsi (rich text terbatas, di-sanitasi), kategori dua tingkat, dampak, urgensi, prioritas, status, pemohon, assignee, tim, tag, lokasi, aset terkait (opsional), tanggal jatuh tempo SLA, dibuat/diubah.
- FR-15 **Prioritas otomatis dari matriks dampak × urgensi** (di bawah); agent boleh mengubah dengan alasan yang tercatat.
- FR-16 Pemohon bisa membuatkan tiket atas nama orang lain hanya jika Agent ("on behalf of").
- FR-17 Watcher/CC: pemohon dan agent bisa menambah watcher; watcher melihat tiket dan menerima notifikasi, tidak bisa mengubah.
- FR-18 Hubungan tiket: duplikat/merge (pesan dan lampiran dipindah ke tiket induk), parent–child, related.
- FR-19 Pencarian full-text (judul, deskripsi, komentar, nomor) dan filter (status, prioritas, tim, assignee, kategori, tanggal, SLA, tag), dengan **saved view** pribadi dan bersama.
- FR-20 Aksi massal (assign, ubah status/prioritas, tambah tag) untuk Agent, dengan batas 100 tiket per aksi.
- FR-21 Pemohon boleh membatalkan tiket yang masih New; boleh membuka kembali tiket Resolved/Closed dalam 7 hari.
- FR-22 Tiket Resolved otomatis Closed setelah 3 hari kerja tanpa balasan; tiket Pending-pemohon diingatkan di hari ke-2 dan ke-5 dan otomatis Resolved di hari ke-7 (semua angka dapat diatur Admin).
- FR-23 Linimasa aktivitas lengkap (siapa mengubah apa, kapan) yang tidak bisa diedit.

**Matriks prioritas (default, dapat diubah Admin)**

| Dampak \ Urgensi | Tinggi | Sedang | Rendah |
|---|---|---|---|
| **Tinggi** (seluruh perusahaan / layanan kritis) | P1 Kritis | P2 Tinggi | P3 Sedang |
| **Sedang** (satu departemen / tim) | P2 Tinggi | P3 Sedang | P4 Rendah |
| **Rendah** (satu orang) | P3 Sedang | P4 Rendah | P4 Rendah |

### F-04 — Komunikasi Tiket (Must)
- FR-24 Balasan publik (terlihat pemohon) dan **catatan internal** (hanya Agent ke atas), dibedakan jelas di UI (warna dan label, bukan warna saja).
- FR-25 @mention agent di catatan internal memicu notifikasi.
- FR-26 Canned response/macro dengan variabel (`{{requester.name}}`, `{{ticket.number}}`), per bahasa; milik pribadi atau tim.
- FR-27 Time tracking: agent mencatat menit kerja per tiket (manual atau timer), dilaporkan per agent dan kategori.
- FR-28 Komentar tidak bisa dihapus; hanya bisa disunting dalam 5 menit dengan jejak revisi, atau ditarik oleh Admin dengan alasan.
- FR-29 Konten rich text di-sanitasi di server (allowlist tag) dan di-render aman di frontend; tautan eksternal diberi `rel="noopener noreferrer"`.

### F-05 — Lampiran Aman & Pengawasan Ukuran File (Must)
Detail aturan di Bagian 8.2. Ringkasan persyaratan:
- FR-30 Batas ukuran per file, per pesan, per tiket, dan kuota harian per pengguna (nilai default di 8.2), dapat diubah Admin hingga batas keras sistem.
- FR-31 Daftar tipe file yang diizinkan (allowlist), validasi ekstensi **dan** isi file (magic bytes), tolak jika tidak cocok.
- FR-32 File disimpan di luar web root dengan nama acak, dipindai ClamAV, dan hanya dapat diunduh lewat endpoint yang memeriksa otorisasi tiket.
- FR-33 Status file: `uploading → scanning → clean | infected | failed`; hanya `clean` yang bisa diunduh; `infected` dikarantina dan Admin diberi tahu.
- FR-34 Unggahan di-stream ke disk (tidak dimuat penuh ke memori) dengan pembatasan ukuran di reverse proxy dan di aplikasi.
- FR-35 Dashboard penyimpanan untuk Admin: total pemakaian, 10 pengguna/tiket terbesar, alert saat disk ≥ 80%.
- FR-36 Pembersihan terjadwal: file yatim (upload tak selesai) setelah 24 jam, dan retensi sesuai kebijakan (Q-03).

### F-06 — Katalog Layanan, Form Permintaan & Persetujuan (Should)
- FR-37 Katalog item layanan (contoh: Akun Baru, Reset Akses, Permintaan Laptop, Instalasi Software) dengan deskripsi, ikon, dan perkiraan waktu.
- FR-38 Tiap item punya form dinamis (teks, angka, pilihan, tanggal, lampiran) yang didefinisikan Admin lewat form builder sederhana, tervalidasi di backend.
- FR-39 Alur persetujuan: tidak ada, atasan langsung, atau daftar approver. Tiket menunggu approval sebelum masuk antrean; approver bisa setuju atau tolak dengan komentar.
- FR-40 Item katalog memetakan otomatis ke kategori, tim, prioritas awal, dan kebijakan SLA.
- **Aturan:** Approval kedaluwarsa dan diingatkan setelah 2 hari kerja, lalu dieskalasikan ke atasan approver.

### F-07 — SLA, Jam Kerja & Eskalasi (Must)
- FR-41 Kebijakan SLA per prioritas (default di bawah) dengan target respon pertama dan resolusi.
- FR-42 Kalender jam kerja dan hari libur; P1 dapat diatur 24×7.
- FR-43 Timer berhenti saat Pending (menunggu pemohon atau pihak ketiga) dan lanjut saat aktif kembali.
- FR-44 Peringatan di 75% dan 90% waktu, eskalasi saat terlewat: notifikasi ke Team Lead, lalu Admin, dan penanda "SLA breached".
- FR-45 Indikator SLA (sisa waktu, status) di daftar dan detail tiket.

| Prioritas | Respon pertama | Resolusi | Jam hitung |
|---|---|---|---|
| P1 Kritis | 15 menit | 4 jam | 24×7 |
| P2 Tinggi | 30 menit | 8 jam kerja | Jam kerja |
| P3 Sedang | 4 jam kerja | 3 hari kerja | Jam kerja |
| P4 Rendah | 8 jam kerja | 5 hari kerja | Jam kerja |

### F-08 — Antrean & Penugasan (Must)
- FR-46 Tiket baru masuk antrean tim sesuai kategori atau katalog.
- FR-47 Penugasan otomatis: round-robin atau beban terendah (jumlah tiket aktif), melewati agent yang berstatus tidak tersedia.
- FR-48 Status ketersediaan agent (Tersedia, Sibuk, Cuti) dan jadwal cuti; tiket dialihkan otomatis saat cuti.
- FR-49 "Ambil tiket" manual dari antrean, dan reassign/transfer dengan catatan.
- FR-50 Aturan otomasi sederhana: jika kategori = X maka tim = Y dan prioritas = Z; jika kata kunci memuat "VPN" maka tag = jaringan. Dikelola Admin/Team Lead.

### F-09 — Notifikasi (Must)
- FR-51 Notifikasi **in-app** (ikon lonceng, daftar, tandai dibaca) lewat polling 30 detik di MVP; SSE jadi peningkatan opsional.
- FR-52 **Email** lewat SMTP internal (jika tersedia, Q-02): tiket dibuat, dibalas, status berubah, SLA mendekati/terlewat, approval, @mention.
- FR-53 Preferensi per pengguna per jenis event dan kanal; event kritis (approval, SLA breach untuk Lead) tidak bisa dimatikan.
- FR-54 Semua isi notifikasi dan email dilokalisasi ke bahasa preferensi penerima; email dikirim lewat queue dengan retry dan batas laju.
- FR-55 Email tidak pernah memuat lampiran atau password; hanya tautan ke tiket.

### F-10 — Knowledge Base (Should)
- FR-56 Artikel dengan kategori, tag, dan visibilitas: Publik-internal (semua karyawan) atau Khusus-IT.
- FR-57 Alur: Draf → Review → Terbit; hanya Team Lead/Admin yang menerbitkan; versi dan riwayat revisi.
- FR-58 **Terjemahan per artikel** (ID dan EN) dengan fallback ke bahasa lain jika terjemahan belum ada.
- FR-59 Saran artikel otomatis saat pemohon mengetik judul tiket (pencarian PostgreSQL), dengan tombol "Ini menyelesaikan masalah saya" yang dihitung sebagai deflection.
- FR-60 Penilaian "membantu / tidak" per artikel; artikel dari tiket (Agent bisa "jadikan artikel").

### F-11 — Survei Kepuasan CSAT (Should)
- FR-61 Survei 1–5 bintang plus komentar opsional dikirim saat tiket Resolved; satu tanggapan per tiket, dapat diisi 7 hari.
- FR-62 Skor tampil di laporan per agent, tim, dan kategori; komentar bersifat internal.

### F-12 — Registri Aset Ringan (Could)
- FR-63 Daftar aset (nama, tipe, nomor seri, tag aset, pemegang, lokasi, status) dengan import CSV.
- FR-64 Tiket dapat ditautkan ke aset; riwayat tiket tampil di halaman aset. Bukan CMDB penuh.

### F-13 — Dashboard & Laporan (Should)
- FR-65 Dashboard Agent: tiket saya, hampir jatuh tempo, menunggu saya.
- FR-66 Dashboard Team Lead/Admin: volume per hari, status, prioritas, SLA, beban per agent, backlog umur tiket, CSAT, tren, dan 10 kategori teratas.
- FR-67 Laporan dengan filter periode dan ekspor CSV/XLSX (hanya Team Lead dan Admin; ekspor tercatat di audit log; sel diamankan dari formula injection).
- FR-68 Grafik mengikuti panduan UI (palet hijau, label jelas, tidak mengandalkan warna saja) dan bekerja di tema gelap.

### F-14 — Pengumuman & Insiden Besar (Could)
- FR-69 Banner pengumuman (maintenance, gangguan massal) yang dibuat Agent/Lead dengan jadwal tampil, dua bahasa, dan tingkat (info/peringatan).
- FR-70 Tiket baru yang cocok dengan insiden besar dapat dikaitkan ke satu tiket induk.

### F-15 — Administrasi, Audit & Retensi (Must)
- FR-71 Pengaturan: kategori, katalog, SLA, jam kerja, libur, matriks prioritas, kebijakan lampiran, kebijakan password/2FA, SMTP, branding (nama, logo).
- FR-72 **Audit log append-only**: login/logout/gagal, perubahan role/pengaturan, ekspor, akses dan unduh lampiran sensitif, pembatalan komentar, perubahan SLA; menyimpan aktor, aksi, objek, waktu, IP, user-agent. Hanya Admin yang membaca, tidak bisa diubah dari aplikasi.
- FR-73 Retensi: tiket Closed dianonimisasi atau diarsipkan setelah N bulan (default 36), lampiran dihapus lebih awal sesuai kebijakan.
- FR-74 Hak data pribadi (UU PDP): ekspor data seorang pengguna dan anonimisasi akun yang keluar tanpa merusak statistik tiket.

### F-16 — Multi-bahasa & Tema (Must)
Lihat Bagian 8.3 dan 8.4.
- FR-75 Bahasa ID dan EN untuk seluruh UI, email, notifikasi, label status, dan pesan error; default ID; pilihan disimpan per pengguna.
- FR-76 Tema Light, Dark, dan System; pilihan disimpan per pengguna dan di cookie agar tidak berkedip (no FOUC) saat dimuat.
- FR-77 Format tanggal, waktu, dan angka mengikuti bahasa dan zona waktu pengguna.

### F-17 — Operasional & Pemeliharaan (Must)
- FR-78 Health check `/healthz` (aplikasi hidup, tanpa sesi; terbukti di P-00) dan pemeriksaan dalam (DB, queue, ClamAV, disk) di P-02.
- FR-79 Backup harian terenkripsi (dump PostgreSQL dan lampiran), retensi 30 hari, uji restore terjadwal; alert jika backup gagal.
- FR-80 Log terstruktur dengan redaksi data sensitif; panduan instalasi, upgrade, dan rollback.
- FR-81 Migrasi database terversi dan dapat diulang; seeder demo (tidak aktif di production).
- FR-82 **Seluruh sistem berjalan dengan satu perintah Docker Compose**; Dockerfile `api` dan `web` multi-stage, non-root, dengan versi dipin.
- FR-83 **`INSTALL.md`** berisi langkah instalasi dari server kosong: prasyarat, instalasi Docker, konfigurasi `.env` dan secret, DNS dan TLS (Cloudflare Tunnel atau domain langsung), start, migrasi, pembuatan Admin pertama, verifikasi, backup/restore, upgrade, rollback, dan troubleshooting. Diuji di server bersih (PP-F17-01).

## 6. Fitur Tambahan yang Disarankan (di luar scope, untuk keputusan nanti)

| Fitur | Prioritas | Alasan | Usaha |
|---|---|---|---|
| Email-to-ticket (IMAP) | Could | Jalur alternatif bagi yang enggan buka portal | M |
| SSE/WebSocket untuk notifikasi real-time | Should | Lebih responsif daripada polling | S–M |
| Manajemen perubahan (change request + approval CAB) | Could | Praktik ITIL | L |
| CMDB penuh dan hubungan antar aset | Could | Analisis dampak | L |
| Integrasi chat internal (Teams/Slack) | Could | Gratis tapi pihak ketiga; tidak termasuk batasan sekarang | M |
| Ringkasan atau saran balasan berbasis AI lokal | Could | Efisiensi agent; perlu model self-hosted | L |
| Portal status layanan | Could | Transparansi gangguan | S |

## 7. Model Data & Skema Database

**ERD**

```mermaid
erDiagram
  DEPARTMENT ||--o{ USER : memiliki
  USER ||--o{ USER : atasan
  TEAM ||--o{ TEAM_MEMBER : beranggota
  USER ||--o{ TEAM_MEMBER : anggota
  CATEGORY ||--o{ CATEGORY : sub
  CATEGORY ||--o{ TICKET : mengelompokkan
  CATALOG_ITEM ||--o{ TICKET : asal
  SLA_POLICY ||--o{ TICKET : berlaku
  USER ||--o{ TICKET : pemohon
  USER ||--o{ TICKET : assignee
  TEAM ||--o{ TICKET : menangani
  TICKET ||--o{ COMMENT : berisi
  TICKET ||--o{ ATTACHMENT : memiliki
  COMMENT ||--o{ ATTACHMENT : melampirkan
  TICKET ||--o{ TICKET_EVENT : mencatat
  TICKET ||--o{ TICKET_WATCHER : dipantau
  TICKET ||--o{ TICKET_LINK : terhubung
  TICKET ||--o{ APPROVAL : butuh
  TICKET ||--o{ TIME_ENTRY : waktu
  TICKET ||--o| CSAT : dinilai
  TICKET }o--o{ ASSET : terkait
  KB_ARTICLE ||--o{ KB_TRANSLATION : terjemahan
  USER ||--o{ NOTIFICATION : menerima
  USER ||--o{ AUDIT_LOG : aktor
```

**Entitas ringkas** (kolom audit `created_at`, `updated_at` ada di semua tabel; semua waktu UTC `timestamptz`; ID memakai UUID v7 agar berurutan dan tidak bisa ditebak).

| Tabel | Kolom utama |
|---|---|
| `users` | id, email (unik), name, password_hash, role, department_id, manager_id, location, phone, locale, theme, timezone, totp_secret_enc, must_change_password, is_active, last_login_at |
| `departments` | id, name, code |
| `teams`, `team_members` | id, name, lead_id, routing_mode; team_id, user_id, availability |
| `categories` | id, parent_id, name_id, name_en, default_team_id, is_active |
| `catalog_items` | id, category_id, name_id, name_en, form_schema (jsonb), approval_mode, default_priority, sla_policy_id |
| `tickets` | id, number (unik), type, title, description_html, category_id, catalog_item_id, impact, urgency, priority, status, requester_id, assignee_id, team_id, sla_policy_id, first_response_due_at, resolution_due_at, first_responded_at, resolved_at, closed_at, sla_paused_at, form_data (jsonb), search_vector |
| `comments` | id, ticket_id, author_id, kind (public/internal), body_html, edited_until, retracted_at |
| `attachments` | id, ticket_id, comment_id, uploader_id, original_name, storage_key, mime, size_bytes, sha256, scan_status, scanned_at |
| `ticket_events` | id, ticket_id, actor_id, type, old_value, new_value, created_at (append-only) |
| `ticket_watchers`, `ticket_links`, `tags`, `ticket_tags` | relasi |
| `approvals` | id, ticket_id, approver_id, status, comment, decided_at, due_at |
| `sla_policies` | id, priority, first_response_minutes, resolution_minutes, clock (business/24x7) |
| `business_hours`, `holidays` | hari, jam mulai/selesai; tanggal, nama |
| `canned_responses` | id, owner_id/team_id, title, body_id, body_en |
| `time_entries` | id, ticket_id, user_id, minutes, note |
| `kb_articles`, `kb_translations` | id, category_id, visibility, status, version; article_id, locale, title, body_html |
| `csat` | id, ticket_id (unik), score, comment, answered_at |
| `assets`, `ticket_assets` | id, name, type, serial, tag, holder_id, location, status; relasi |
| `notifications` | id, user_id, type, payload (jsonb), read_at |
| `announcements` | id, level, title_id/en, body_id/en, starts_at, ends_at |
| `settings` | key, value (jsonb) |
| `audit_logs` | id, actor_id, action, object_type, object_id, ip, user_agent, meta (jsonb), created_at (hanya INSERT) |
| `sessions`, `login_attempts` | dikelola framework / keamanan |

**DDL inti (PostgreSQL)** — potongan tabel paling penting; DDL lengkap dihasilkan sebagai migrasi di P-00 dan P-01.

```sql
CREATE TYPE user_role AS ENUM ('employee','agent','team_lead','admin');
CREATE TYPE ticket_status AS ENUM ('new','open','in_progress','pending','resolved','closed','cancelled');
CREATE TYPE scan_status AS ENUM ('uploading','scanning','clean','infected','failed');

CREATE TABLE users (
  id uuid PRIMARY KEY,
  email citext NOT NULL UNIQUE,
  name text NOT NULL,
  password_hash text NOT NULL,
  role user_role NOT NULL DEFAULT 'employee',
  department_id uuid REFERENCES departments(id),
  manager_id uuid REFERENCES users(id),
  locale text NOT NULL DEFAULT 'id' CHECK (locale IN ('id','en')),
  theme text NOT NULL DEFAULT 'system' CHECK (theme IN ('light','dark','system')),
  timezone text NOT NULL DEFAULT 'Asia/Jakarta',
  totp_secret_enc bytea,
  must_change_password boolean NOT NULL DEFAULT false,
  is_active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE tickets (
  id uuid PRIMARY KEY,
  number text NOT NULL UNIQUE,
  type text NOT NULL CHECK (type IN ('incident','request','question')),
  title varchar(150) NOT NULL,
  description_html text NOT NULL,
  category_id uuid REFERENCES categories(id),
  catalog_item_id uuid REFERENCES catalog_items(id),
  impact smallint NOT NULL CHECK (impact BETWEEN 1 AND 3),
  urgency smallint NOT NULL CHECK (urgency BETWEEN 1 AND 3),
  priority smallint NOT NULL CHECK (priority BETWEEN 1 AND 4),
  status ticket_status NOT NULL DEFAULT 'new',
  requester_id uuid NOT NULL REFERENCES users(id),
  assignee_id uuid REFERENCES users(id),
  team_id uuid REFERENCES teams(id),
  first_response_due_at timestamptz,
  resolution_due_at timestamptz,
  first_responded_at timestamptz,
  resolved_at timestamptz,
  closed_at timestamptz,
  sla_paused_at timestamptz,
  form_data jsonb,
  search_vector tsvector,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX tickets_status_prio ON tickets (status, priority, resolution_due_at);
CREATE INDEX tickets_requester ON tickets (requester_id, created_at DESC);
CREATE INDEX tickets_assignee ON tickets (assignee_id, status);
CREATE INDEX tickets_search ON tickets USING gin (search_vector);

CREATE TABLE attachments (
  id uuid PRIMARY KEY,
  ticket_id uuid NOT NULL REFERENCES tickets(id),
  comment_id uuid REFERENCES comments(id),
  uploader_id uuid NOT NULL REFERENCES users(id),
  original_name text NOT NULL,
  storage_key text NOT NULL UNIQUE,         -- UUID acak, bukan nama asli
  mime text NOT NULL,
  size_bytes bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 26214400),
  sha256 char(64) NOT NULL,
  scan_status scan_status NOT NULL DEFAULT 'uploading',
  scanned_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
  id bigserial PRIMARY KEY,
  actor_id uuid,
  action text NOT NULL,
  object_type text,
  object_id text,
  ip inet,
  user_agent text,
  meta jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
-- Append-only: cabut UPDATE/DELETE dari role aplikasi
REVOKE UPDATE, DELETE ON audit_logs FROM app_user;
```

Catatan: soft delete tidak dipakai untuk tiket (tiket tidak dihapus, hanya dianonimisasi sesuai retensi). Teks pencarian memakai konfigurasi `simple` plus stemming `indonesian`/`english` sesuai bahasa artikel.

## 8. Persyaratan Non-Fungsional

| ID | Kategori | Target terukur |
|---|---|---|
| NFR-01 | Performa | p95 < 400 ms untuk list dan detail tiket pada 200 pengguna konkuren, 100.000 tiket |
| NFR-02 | Performa FE | LCP < 2,5 detik di jaringan kantor; bundle awal < 200 KB gzip untuk halaman daftar tiket |
| NFR-03 | Ketersediaan | 99,5% per bulan di luar maintenance terjadwal |
| NFR-04 | Backup | RPO ≤ 24 jam, RTO ≤ 4 jam; restore diuji tiap kuartal |
| NFR-05 | Keamanan | Mengacu OWASP ASVS Level 2; tanpa temuan Critical/High di audit dependensi dan pemindaian |
| NFR-06 | Aksesibilitas | WCAG 2.2 AA di kedua tema, termasuk navigasi keyboard dan screen reader |
| NFR-07 | Privasi | Selaras UU PDP; data tidak keluar dari server perusahaan |
| NFR-08 | Observability | Log terstruktur, metrik dasar, health check, redaksi data sensitif |
| NFR-09 | Pemeliharaan | Cakupan unit/integrasi ≥ 70% untuk backend, e2e untuk alur kritis, migrasi dapat diulang |
| NFR-10 | Kompatibilitas | Dua versi terakhir Chrome, Edge, Firefox, Safari; layar 360 px ke atas |

### 8.1 Keamanan Aplikasi

| ID | Kontrol |
|---|---|
| SEC-01 | RBAC dicek di backend pada setiap endpoint; uji IDOR otomatis untuk semua resource ber-ID |
| SEC-02 | Password bcrypt cost 12 (D-17), lockout, 2FA TOTP, kode pemulihan; rahasia TOTP dienkripsi di database |
| SEC-03 | Sesi cookie `HttpOnly; Secure; SameSite=Lax`, CSRF token, idle dan absolute timeout, revoke sesi |
| SEC-04 | Tidak ada token atau secret di frontend: tanpa `NEXT_PUBLIC_*` untuk rahasia, source map production dimatikan atau tidak dipublikasikan, pemindaian bundle di CI |
| SEC-05 | TLS wajib (HSTS), enkripsi disk atau volume, backup terenkripsi |
| SEC-06 | Header keamanan: CSP ketat (tanpa `unsafe-inline` skrip), `X-Content-Type-Options: nosniff`, `Referrer-Policy`, `Permissions-Policy`, `frame-ancestors 'none'` |
| SEC-07 | Validasi skema semua input di backend; query terparameter; sanitasi HTML rich text dengan allowlist; encoding output |
| SEC-08 | Rate limiting: login, reset password, upload, pencarian, API umum |
| SEC-09 | Audit log append-only (FR-72) dengan role database yang tidak boleh UPDATE/DELETE |
| SEC-10 | Rahasia (kunci DB, SMTP, kunci enkripsi) hanya di environment atau secret store server dengan izin ketat; tidak di Git; pemindaian secret di pre-commit dan CI; rotasi terdokumentasi |
| SEC-11 | Log dan pesan error tidak memuat password, token, atau isi tiket sensitif; pesan error ke klien generik |
| SEC-12 | Hardening: database tidak terbuka di luar jaringan internal Docker, hanya 80/443 terbuka, update dependensi berkala, `govulncheck` dan `npm audit` di CI |
| SEC-13 | Akun nonaktif dan role yang berubah berlaku seketika (sesi dicabut) |
| SEC-14 | Ekspor CSV/XLSX dilindungi dari formula injection (awalan `=`, `+`, `-`, `@` dinetralkan) |

### 8.2 Lampiran: Ukuran File & Keamanan

**Batas ukuran (default, dapat diubah Admin, tidak boleh melewati batas keras)**

| Batas | Default | Batas keras |
|---|---|---|
| Ukuran per file | 10 MB | 25 MB |
| Jumlah file per balasan/pembuatan tiket | 5 | 10 |
| Total ukuran per balasan | 25 MB | 50 MB |
| Total lampiran per tiket | 100 MB | 250 MB |
| Kuota unggah per pengguna per hari | 200 MB | 1 GB |
| Dimensi gambar | 8.000 × 8.000 px dan ≤ 40 megapiksel | sama (anti decompression bomb) |
| Panjang nama file | 150 karakter | 255 |

Pembatasan ditegakkan **berlapis**: reverse proxy (`request_body max_size` 26 MB pada endpoint upload), middleware aplikasi (hentikan stream saat melewati batas), dan validasi basis data (`CHECK` pada `size_bytes`). Server tidak pernah memuat seluruh file ke memori.

**Tipe file yang diizinkan (allowlist)**

| Kelompok | Ekstensi |
|---|---|
| Gambar | png, jpg/jpeg, webp, gif |
| Dokumen | pdf, txt, log, csv, docx, xlsx, pptx, odt, ods |
| Arsip | zip (tidak pernah diekstrak oleh server) |

**Ditolak:** executable dan skrip (exe, msi, bat, cmd, ps1, sh, js, vbs, jar, apk, dll, scr), HTML/SVG/XML (risiko XSS), dokumen dengan makro (docm, xlsm, pptm), file ber-ekstensi ganda (misalnya `laporan.pdf.exe`), file tanpa ekstensi, dan setiap file yang magic bytes-nya tidak cocok dengan ekstensi.

**Alur dan kontrol**

| ID | Kontrol |
|---|---|
| ATT-01 | Validasi ekstensi allowlist **dan** deteksi tipe dari isi file; tidak mempercayai `Content-Type` dari klien |
| ATT-02 | Nama file asli dinormalisasi (hapus path, karakter kontrol, Unicode bidi) hanya untuk tampilan; penyimpanan memakai `storage_key` UUID acak |
| ATT-03 | Penyimpanan di luar web root; tidak pernah disajikan langsung oleh web server |
| ATT-04 | Unduhan lewat endpoint terotorisasi: header `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox`; pratinjau inline hanya gambar yang dire-encode |
| ATT-05 | Pemindaian ClamAV asinkron; file belum `clean` tidak bisa diunduh; `infected` dikarantina dan masuk audit log serta notifikasi Admin; jika ClamAV mati, file tetap `scanning` dan tidak bisa diunduh (fail closed) |
| ATT-06 | Gambar diproses ulang (re-encode) untuk membuang metadata dan payload tersembunyi; PDF dan Office tidak diubah tetapi dipindai |
| ATT-07 | ZIP tidak diekstrak oleh server; batas rasio kompresi dan jumlah entri diperiksa saat pindai (anti zip bomb) |
| ATT-08 | Checksum SHA-256 disimpan; file yang berubah di disk terdeteksi saat unduh |
| ATT-09 | Otorisasi unduhan memeriksa hak pada tiket (pemohon, watcher, agent tim, lead, admin); lampiran catatan internal tidak terlihat Employee |
| ATT-10 | Pemantauan: dashboard pemakaian disk, alert di 80% dan 90%, laporan pengunggah terbesar, dan job pembersihan file yatim |
| ATT-11 | Pelanggaran (file ditolak, terinfeksi, kuota habis) dicatat dan dihitung rate-limit per pengguna |

### 8.3 Multi-bahasa (ID/EN)

- I-01 Frontend memakai pustaka i18n untuk Next.js (rekomendasi: `next-intl`) dengan berkas pesan `id.json` dan `en.json`; default ID, bahasa dari preferensi pengguna, lalu header `Accept-Language`.
- I-02 Backend mengembalikan **kode error dan parameter** (bukan kalimat) sehingga frontend yang menerjemahkan; email dan notifikasi dirender di backend dari template per bahasa.
- I-03 Konten buatan pengguna (tiket, komentar) tidak diterjemahkan otomatis. Konten yang dikelola (kategori, katalog, SLA name, KB, canned response, pengumuman) menyimpan field ID dan EN.
- I-04 CI memeriksa kunci terjemahan yang hilang atau tidak terpakai, dan placeholder yang tidak konsisten.
- I-05 Tidak ada teks yang di-hardcode di komponen; tanggal, waktu, dan angka diformat sesuai locale dan zona waktu pengguna.
- I-06 Layout menyesuaikan teks yang lebih panjang (ID biasanya lebih panjang dari EN); tidak ada lebar tetap pada tombol dan tab.

### 8.4 Tema & Panduan UI

Antarmuka mengikuti **UI Design System v2.1** (`design/ui-design-system-v2.1.webp`): gaya soft-UI hijau dengan permukaan bertingkat, sudut membulat, dan aksen krem/persik. Nilai warna di bawah adalah **estimasi dari gambar** dan akan dikunci saat P-00 (Q-05).

**Foundations**

| Token | Nilai |
|---|---|
| Layer permukaan | Base (rata), Raised (timbul), Inset (cekung, dipakai input), Pressed (ditekan) |
| Elevation | Lv1 Flat, Lv2 Hover, Lv3 Raised, Lv4 Focus (cincin hijau), Lv5 Popover (modal, dropdown) |
| Radius | 4, 8, 12, 16, 24 px (kontrol kecil 8, kartu 16, modal 24) |
| Border | 1 px tipis, 2 px reguler (fokus/aktif), 4 px tebal (penanda status) |
| Tipografi | H1 Bold 32, H2 Semibold 24, Body Regular 16. Keluarga huruf sans geometris (rekomendasi Plus Jakarta Sans) yang di-host sendiri via `next/font` |
| Ikon | Garis (outline), stroke 2 px, ujung membulat, warna hijau tua; pustaka open source (Lucide) |
| Spasi | Skala 4 px |

**Palet (estimasi)**

| Token | Light | Dark | Pemakaian |
|---|---|---|---|
| `--primary` | #1F6B4F | #4DB38A | Tombol utama, link, fokus |
| `--primary-soft` | #8FB9A1 | #2F5F4A | Badge, penanda aktif |
| `--sage-light` | #C9DCC1 | #243A30 | Latar chip, hover |
| `--cream` | #FBF0DF | #2A2A22 | Latar halaman (light), kartu hangat |
| `--peach` | #F8CDB4 | #5B3A28 | Peringatan lembut, prioritas tinggi |
| `--pink` | #F5D2D2 | #5A2E2E | Kritis/ditolak (lembut) |
| `--bg` | #F6EFE6 | #121A16 | Latar halaman |
| `--surface` | #FBF7F0 | #1A241E | Kartu dan panel |
| `--text` | #1E2A24 | #E7EFEA | Teks utama |
| `--danger` | #C23B3B | #F07C7C | Error, input tidak valid |

**Keputusan aksesibilitas:** gaya soft-UI mengandalkan bayangan lembut yang kontrasnya rendah. Karena itu semua kontrol interaktif (input, tombol sekunder, checkbox) **wajib** punya border 1 px dengan kontras ≥ 3:1 terhadap latar (WCAG 1.4.11), teks ≥ 4,5:1, dan status tidak hanya dibedakan dengan warna (selalu ada ikon atau teks). Tema gelap mengganti bayangan dengan sorot tipis di sisi atas dan gelap di sisi bawah. Semua tombol dan elemen fokus memakai cincin fokus 2 px yang terlihat jelas.

**Pemetaan komponen panduan ke aplikasi**

| Komponen panduan | Dipakai untuk |
|---|---|
| Buttons (Primary, Secondary, Disabled) | Aksi utama (Kirim, Simpan), sekunder (Batal), nonaktif saat belum valid |
| Input (ikon, valid, invalid) | Semua form; pesan error di bawah field, `aria-invalid` |
| Checkbox, Radio, Switch | Pilihan massal, pilihan tunggal, preferensi notifikasi dan tema |
| Slider | Filter rentang (mis. durasi) bila perlu |
| Tabs | Beranda tiket (Semua, Saya, Tim), detail tiket (Percakapan, Aktivitas, Aset) |
| Breadcrumbs | Navigasi KB dan admin |
| Stepper 4 langkah | Wizard permintaan katalog (Pilih → Isi form → Lampiran → Konfirmasi) dan penanda tahap tiket |
| Pagination | Daftar tiket, KB, audit log |
| Card, List items, Avatar | Item katalog, artikel KB, daftar tiket ringkas, agent |
| Badge | Prioritas dan status (lihat pemetaan di bawah) |
| Table (compact) | Daftar tiket, laporan, audit log |
| Modal konfirmasi | Batalkan tiket, tutup tiket, hapus aksi destruktif |
| Toast, Alert banner | Hasil aksi; pengumuman insiden dan maintenance |
| Progress bar | Progres unggah dan sisa waktu SLA |
| Spinner, Skeleton | Loading aksi dan loading daftar |
| Empty state | Tidak ada tiket, hasil pencarian kosong, dengan CTA |

**Pemetaan warna status dan prioritas**

| Nilai | Warna chip | Penanda tambahan |
|---|---|---|
| New | cream + border hijau | ikon titik |
| Open / In Progress | sage | ikon panah |
| Pending | peach | ikon jeda |
| Resolved / Closed | hijau tua (teks putih) | ikon centang |
| Cancelled | abu-abu | ikon silang |
| P1 Kritis | pink + border merah | ikon seru, teks "P1" |
| P2 Tinggi | peach | teks "P2" |
| P3 Sedang | cream | teks "P3" |
| P4 Rendah | sage-light | teks "P4" |

## 9. Rekomendasi Tech Stack

| Layer | Pilihan | Alasan | Trade-off | Alternatif |
|---|---|---|---|---|
| Backend | **Laravel Go** (beta) | Dipilih di 0.2: kurva belajar landai, build cepat, satu binary | Beta, API bisa berubah; ekosistem paket masih kecil | Laravel Rust (beta); Laravel PHP stabil sebagai rencana cadangan |
| Frontend | Next.js (App Router), TypeScript, Tailwind CSS | Permintaan; mudah memetakan design token ke CSS variable | Perlu disiplin agar tidak membocorkan secret ke bundle | — |
| UI kit | Komponen sendiri di atas Radix UI/shadcn (open source) | Aksesibel dan mudah di-skin sesuai panduan UI | Perlu kerja skin | Headless UI |
| i18n | `next-intl` | Mendukung App Router dan server components | — | `i18next` |
| Database | PostgreSQL 16+ | JSONB, full-text search, ACID | Perlu dikelola dan di-backup | MariaDB |
| Queue/Scheduler | Driver database bawaan framework | Tanpa Redis | Throughput terbatas, cukup untuk skala ini | Redis |
| Antivirus | ClamAV (container) | Open source, tanpa kirim file keluar | RAM ± 1–2 GB, pembaruan signature perlu akses keluar atau mirror internal | — (menolak layanan scan cloud) |
| Email | SMTP internal (opsional) | Tanpa layanan berbayar | Bergantung infrastruktur client; harus diverifikasi didukung framework (Q-02) | Notifikasi in-app saja |
| Penyimpanan file | Volume lokal | Sederhana, dalam kendali | Perlu masuk backup | MinIO |
| Reverse proxy | Caddy | HTTPS otomatis/mudah, route `/api` ke backend dan `/` ke Next.js (satu origin) | — | Nginx |
| Deployment | Docker Compose | Instalasi seragam | Single host | systemd |
| CI/CD | GitHub Actions/GitLab CI | Lint, test, `govulncheck`, `npm audit`, secret scan, pemindaian bundle | — | — |
| Testing | Test helper framework, Vitest, Playwright, axe-core | Unit, integrasi, e2e, aksesibilitas | — | — |
| Kontrak API | OpenAPI 3.1 (spec-first, ditulis manual; framework tidak menghasilkannya) | Memisahkan FE dan BE, memudahkan mengganti backend | Perlu uji kontrak agar spec tidak melenceng | — |

**Topologi:** satu host Docker Compose berisi `proxy` (Caddy), `web` (Next.js), `api` (Laravel Go + worker), `db` (PostgreSQL), dan `clamav` (profil `scan`). Hanya `proxy` yang membuka port. Environment: dev (`helpdesk-dev.zarvenio.id`), staging (opsional), production (server client).

**Hardening container:** image multi-stage; proses berjalan sebagai user non-root; `read_only` filesystem dengan `tmpfs` untuk `/tmp`; `cap_drop: [ALL]`; `no-new-privileges`; batas memori dan CPU per layanan; healthcheck; jaringan internal tanpa port terpublikasi kecuali `proxy`; secret lewat `.env` ber-izin 600 (bukan di image atau Git).

### 9.1 Versi Terverifikasi (diperiksa 2026-12-11)

Versi diambil dari registry resmi (npm, Docker Hub, nodejs.org) pada tanggal di atas. Aturan: dipin eksak, di-commit bersama lockfile, dan dicek ulang di awal P-00 sebelum dikunci.

| Komponen | Versi dipin | Catatan |
|---|---|---|
| Node.js (image `node:26.15.0-alpine`) | 26.15.0 (LTS "Lithium") | Rilis 2026-12-07 |
| Next.js | 16.5.1 | |
| React / React DOM | 19.3.1 | |
| TypeScript | 7.0.2 | Mayor baru; jika build Next.js bermasalah, turun ke seri 6.x terbaru dan catat |
| Tailwind CSS | 4.3.5 | |
| next-intl | 4.17.2 | |
| Radix UI (Dialog, dsb.) | 1.3.4 (contoh paket dialog) | Versi per paket dipin saat instalasi |
| lucide-react | 1.89.0 | |
| Go (image `golang:1.27.5`) | 1.27.5 | Laravel Go mensyaratkan Go ≥ 1.27 |
| Laravel Go | beta 0.x (nomor rilis eksak ditentukan saat scaffold, dipin di `go.mod`) | Halaman resmi tidak mencantumkan nomor rilis eksak |
| PostgreSQL | 18.7-alpine | Lihat D-15 |
| Caddy | 2.11.9-alpine | |
| ClamAV | 1.5.5 | Seri LTS 1.4.7 juga tersedia; pilih LTS jika client lebih mengutamakan stabilitas |

Catatan: versi terbaru **tidak otomatis bebas CVE**. Karena itu setiap build wajib melewati `govulncheck`, `npm audit`, dan pemindaian image (Trivy), dan build gagal jika ada temuan Critical/High yang punya perbaikan.

## 10. Skenario Pengujian

Format Given / When / Then. Tipe: P = positif, N = negatif, E = edge, S = security, R = role, A = aksesibilitas/UI.

| ID | Fitur | Tipe | Skenario | Hasil yang diharapkan |
|---|---|---|---|---|
| TC-F01-01 | F-01 | P | Given akun aktif, when login benar | Sesi dibuat, cookie HttpOnly, tidak ada token di body/JS |
| TC-F01-02 | F-01 | N | Given 5 kali password salah | Akun terkunci 15 menit; pesan tidak membocorkan keberadaan akun |
| TC-F01-03 | F-01 | S | Given Admin tanpa 2FA aktif | Dipaksa menyiapkan 2FA sebelum masuk |
| TC-F01-04 | F-01 | E | Given sesi idle 31 menit | Request berikutnya ditolak, diarahkan ke login |
| TC-F01-05 | F-01 | S | Given request POST tanpa CSRF token | Ditolak 403 |
| TC-F02-01 | F-02 | P | Given Admin, when import CSV 500 baris dengan 3 baris error | 497 masuk, 3 dilaporkan, impor ulang tidak membuat duplikat |
| TC-F02-02 | F-02 | R | Given Agent, when membuka halaman manajemen user | 403 dari backend |
| TC-F02-03 | F-02 | S | Given user dinonaktifkan saat sedang login | Sesi dicabut seketika |
| TC-F03-01 | F-03 | P | Given Employee, when membuat tiket dampak Tinggi dan urgensi Tinggi | Prioritas P1, SLA P1 terpasang, nomor unik |
| TC-F03-02 | F-03 | R | Given Employee A, when membuka tiket Employee B lewat ID | 404/403 (uji IDOR lulus) |
| TC-F03-03 | F-03 | E | Given tiket Resolved 8 hari lalu, when pemohon membuka kembali | Ditolak, disarankan tiket baru |
| TC-F03-04 | F-03 | P | Given dua tiket duplikat, when di-merge | Komentar dan lampiran pindah ke induk, tiket anak Closed dengan tautan |
| TC-F03-05 | F-03 | E | Given aksi massal 150 tiket | Ditolak (maks 100) |
| TC-F04-01 | F-04 | R | Given catatan internal, when Employee membuka tiket | Catatan tidak terlihat di UI maupun API |
| TC-F04-02 | F-04 | S | Given komentar berisi `<script>` | Disanitasi, tidak tereksekusi |
| TC-F04-03 | F-04 | E | Given komentar disunting setelah 6 menit | Ditolak |
| TC-F05-01 | F-05 | P | Given file PDF 3 MB valid | Status scanning lalu clean, bisa diunduh |
| TC-F05-02 | F-05 | N | Given file 11 MB (batas 10 MB) | Ditolak sebelum seluruhnya diterima, pesan jelas dalam bahasa pengguna |
| TC-F05-03 | F-05 | S | Given `malware.pdf` yang isinya executable | Ditolak (magic bytes tidak cocok) |
| TC-F05-04 | F-05 | S | Given file uji EICAR | Status infected, dikarantina, tidak bisa diunduh, Admin diberi tahu |
| TC-F05-05 | F-05 | S | Given ClamAV dimatikan | File tetap scanning dan tidak bisa diunduh (fail closed) |
| TC-F05-06 | F-05 | S | Given `foto.svg` atau `laporan.pdf.exe` | Ditolak |
| TC-F05-07 | F-05 | E | Given gambar 12.000 × 12.000 px dengan ukuran kecil | Ditolak (batas dimensi) |
| TC-F05-08 | F-05 | R | Given lampiran di catatan internal, when Employee mengunduh | Ditolak |
| TC-F05-09 | F-05 | E | Given pengguna melewati kuota harian | Upload ditolak dengan info sisa kuota |
| TC-F05-10 | F-05 | S | Given nama file `../../etc/passwd` | Dinormalisasi, tidak ada akses di luar direktori penyimpanan |
| TC-F05-11 | F-05 | S | Given unduhan | Header `attachment`, `nosniff`, `sandbox` ada |
| TC-F06-01 | F-06 | P | Given item katalog dengan approval atasan | Tiket menunggu approval; setelah disetujui masuk antrean tim |
| TC-F06-02 | F-06 | N | Given form katalog dengan field wajib kosong | Ditolak oleh backend |
| TC-F06-03 | F-06 | E | Given approval tidak dijawab 2 hari kerja | Pengingat lalu eskalasi ke atasan approver |
| TC-F07-01 | F-07 | P | Given tiket P2 lewat 90% target | Peringatan terkirim ke assignee |
| TC-F07-02 | F-07 | E | Given tiket Pending-pemohon | Timer SLA berhenti dan lanjut saat dibalas |
| TC-F07-03 | F-07 | E | Given tiket dibuat Jumat 16:30 | Target dihitung dengan jam kerja dan hari libur |
| TC-F08-01 | F-08 | P | Given 3 agent tersedia | Tiket dibagi sesuai mode round-robin/beban terendah |
| TC-F08-02 | F-08 | E | Given agent berstatus Cuti | Tidak mendapat tiket baru; tiket aktif dialihkan |
| TC-F09-01 | F-09 | P | Given balasan baru | Pemohon mendapat notifikasi in-app dan email (jika SMTP aktif) dalam bahasa preferensinya |
| TC-F09-02 | F-09 | E | Given SMTP mati | Job email diulang dengan backoff; notifikasi in-app tetap jalan |
| TC-F10-01 | F-10 | P | Given artikel ber-ID dan EN, when pengguna EN membuka | Versi EN tampil; jika EN tidak ada, fallback ID dengan penanda |
| TC-F10-02 | F-10 | R | Given artikel Khusus-IT | Tidak terlihat Employee |
| TC-F11-01 | F-11 | E | Given survei sudah diisi | Pengiriman kedua ditolak |
| TC-F13-01 | F-13 | S | Given ekspor CSV berisi judul `=HYPERLINK(...)` | Sel dinetralkan |
| TC-F13-02 | F-13 | R | Given Agent mengekspor laporan | Ditolak |
| TC-F15-01 | F-15 | S | Given aksi login gagal, ekspor, ubah role | Masing-masing tercatat di audit log; role aplikasi tidak bisa UPDATE/DELETE tabel itu |
| TC-F16-01 | F-16 | P | Given pengguna memilih EN dan Dark | Seluruh UI EN dan gelap, bertahan setelah muat ulang tanpa berkedip |
| TC-F16-02 | F-16 | A | Given kedua tema | Kontras teks ≥ 4,5:1 dan batas kontrol ≥ 3:1; axe tanpa pelanggaran serius |
| TC-F16-03 | F-16 | E | Given kunci terjemahan hilang | CI gagal |
| TC-F17-01 | F-17 | P | Given backup, when restore di server uji | Data dan lampiran utuh |
| TC-SEC-01 | Lintas | S | Given build produksi frontend | Tidak ada secret, token, atau URL internal di bundle dan source map |
| TC-SEC-02 | Lintas | S | Given payload SQLi/XSS pada semua input utama | Tidak ada eksekusi atau kebocoran data |
| TC-NFR-01 | NFR | Load | Given 200 pengguna konkuren, 100.000 tiket | p95 < 400 ms pada daftar dan detail |
| TC-NFR-02 | NFR | Load | Given 20 unggahan 10 MB bersamaan | Memori API stabil (streaming), tidak ada kegagalan |

## 11. Passing Points

| ID | Kriteria lulus (objektif) |
|---|---|
| PP-F01-01 | TC-F01-01 sampai 05 lulus; hash Argon2id atau bcrypt ≥ 12 terverifikasi di database |
| PP-F02-01 | TC-F02-01 sampai 03 lulus; semua endpoint manajemen menolak non-Admin |
| PP-F03-01 | TC-F03-01 sampai 05 lulus; matriks prioritas sesuai tabel; uji IDOR otomatis lulus untuk semua resource tiket |
| PP-F04-01 | TC-F04-01 sampai 03 lulus; catatan internal tidak pernah ada di response API Employee |
| PP-F05-01 | TC-F05-01 sampai 11 lulus; pemindaian bekerja fail-closed; tidak ada file yang dapat diakses tanpa otorisasi |
| PP-F05-02 | Batas ukuran ditegakkan di proxy, aplikasi, dan DB; uji beban TC-NFR-02 lulus |
| PP-F06-01 | TC-F06-01 sampai 03 lulus; form builder menghasilkan form yang tervalidasi di backend |
| PP-F07-01 | TC-F07-01 sampai 03 lulus; perhitungan SLA cocok dengan hitungan manual pada 10 kasus uji |
| PP-F08-01 | TC-F08-01 sampai 02 lulus |
| PP-F09-01 | TC-F09-01 sampai 02 lulus; tidak ada lampiran atau password di email |
| PP-F10-01 | TC-F10-01 sampai 02 lulus; deflection tercatat |
| PP-F11-01 | TC-F11-01 lulus; skor muncul di laporan |
| PP-F13-01 | Angka dashboard cocok dengan data uji (selisih 0); TC-F13-01 sampai 02 lulus |
| PP-F15-01 | TC-F15-01 lulus; audit log tidak bisa diubah dari aplikasi |
| PP-F16-01 | TC-F16-01 sampai 03 lulus; Lighthouse aksesibilitas ≥ 90 di kedua tema; seluruh teks UI tersedia di ID dan EN |
| PP-F17-01 | TC-F17-01 lulus; `/healthz` mencakup DB, queue, ClamAV, disk; instalasi dari nol sesuai panduan berhasil |
| PP-SEC-01 | TC-SEC-01 sampai 02 lulus; `govulncheck` dan `npm audit` tanpa temuan Critical/High; secret scan bersih |
| PP-P00-01 | **Gerbang spike (lihat P-00):** semua item spike lulus atau ada keputusan tertulis untuk mengganti backend |
| PP-REL-01 | Semua fitur Must lulus; tidak ada bug Critical/High terbuka; NFR terpenuhi; dokumentasi lengkap |

## 12. Matriks Keterlacakan

| Fitur | Prioritas | FR | Test Case | Passing Point | Fase |
|---|---|---|---|---|---|
| F-01 Autentikasi | Must | FR-01–07 | TC-F01-01–05 | PP-F01-01 | P-01 |
| F-02 Pengguna & organisasi | Must | FR-08–13 | TC-F02-01–03 | PP-F02-01 | P-01 |
| F-03 Tiket inti | Must | FR-14–23 | TC-F03-01–05 | PP-F03-01 | P-02 |
| F-04 Komunikasi | Must | FR-24–29 | TC-F04-01–03 | PP-F04-01 | P-02 |
| F-05 Lampiran aman | Must | FR-30–36 | TC-F05-01–11, TC-NFR-02 | PP-F05-01, PP-F05-02 | P-02 |
| F-06 Katalog & approval | Should | FR-37–40 | TC-F06-01–03 | PP-F06-01 | P-04 |
| F-07 SLA | Must | FR-41–45 | TC-F07-01–03 | PP-F07-01 | P-03 |
| F-08 Antrean & penugasan | Must | FR-46–50 | TC-F08-01–02 | PP-F08-01 | P-03 |
| F-09 Notifikasi | Must | FR-51–55 | TC-F09-01–02 | PP-F09-01 | P-03 |
| F-10 Knowledge base | Should | FR-56–60 | TC-F10-01–02 | PP-F10-01 | P-04 |
| F-11 CSAT | Should | FR-61–62 | TC-F11-01 | PP-F11-01 | P-04 |
| F-12 Aset ringan | Could | FR-63–64 | — (dirinci saat masuk jadwal) | — | P-05 |
| F-13 Dashboard & laporan | Should | FR-65–68 | TC-F13-01–02 | PP-F13-01 | P-05 |
| F-14 Pengumuman | Could | FR-69–70 | — (dirinci saat masuk jadwal) | — | P-05 |
| F-15 Admin, audit, retensi | Must | FR-71–74 | TC-F15-01 | PP-F15-01 | P-01, P-05 |
| F-16 Bahasa & tema | Must | FR-75–77 | TC-F16-01–03 | PP-F16-01 | P-00, berjalan di semua fase |
| F-17 Operasional | Must | FR-78–83 | TC-F17-01 | PP-F17-01 | P-00, P-05 |
| Keamanan lintas | Must | SEC-01–14, ATT-01–11 | TC-SEC-01–02 | PP-SEC-01 | Semua fase |

## 13. Milestone & Fase

Estimasi durasi tidak ditulis karena ukuran tim belum diketahui; urutan dan ketergantungan yang mengikat. Setiap fase berhenti untuk review.

| Fase | Nama | Fitur | Deliverable | Bergantung | Kriteria selesai |
|---|---|---|---|---|---|
| **P-00** | Setup, spike, dan fondasi UI | F-16 (dasar), F-17 (dasar) | Repo di `/var/www/helpdesk`, Dockerfile `api` dan `web`, Docker Compose, `INSTALL.md`, CI (lint, test, `govulncheck`, `npm audit`, Trivy untuk image, secret scan, pemindaian bundle), migrasi dasar, **design token & komponen dasar sesuai panduan UI (light/dark)**, kerangka i18n, kontrak OpenAPI awal, **spike backend** | — | PP-P00-01 dan aplikasi boot di server bersih |
| **P-01** | Identitas & akses | F-01, F-02, F-15 (audit dasar) | Login, 2FA, sesi, user, role, tim, import CSV, audit log | P-00 | PP-F01-01, PP-F02-01, PP-F15-01 |
| **P-02** | Tiket & lampiran aman | F-03, F-04, F-05 | Tiket lengkap, komentar, catatan internal, canned response, time tracking, lampiran dengan ClamAV | P-01 | PP-F03-01, PP-F04-01, PP-F05-01, PP-F05-02 |
| **P-03** | SLA, antrean, notifikasi | F-07, F-08, F-09 | SLA dan eskalasi, penugasan otomatis, notifikasi in-app dan email | P-02 | PP-F07-01, PP-F08-01, PP-F09-01 |
| **P-04** | Layanan mandiri | F-06, F-10, F-11 | Katalog, form dinamis, approval, KB bilingual, CSAT | P-03 | PP-F06-01, PP-F10-01, PP-F11-01 |
| **P-05** | Pelaporan & rilis | F-13, F-12, F-14, F-15 (retensi), F-17 | Dashboard, laporan, aset, pengumuman, retensi, backup/restore, hardening, dokumentasi | P-04 | PP-F13-01, PP-F17-01, PP-SEC-01, PP-REL-01 |

**Hasil spike: lihat `docs/SPIKE-P00.md` (gerbang LULUS pada 2026-12-11).** Daftar asli:

**Spike P-00 (gerbang lulus/gagal)** — setiap item dibuktikan dengan kode kecil yang berjalan:
1. Lisensi dan syarat versi Laravel Go terverifikasi (Q-01).
2. Autentikasi sesi berbasis cookie `HttpOnly` dengan CSRF, dan hashing Argon2id atau bcrypt ≥ 12.
3. TOTP 2FA (jika tidak ada bawaan: pakai pustaka Go standar untuk RFC 6238).
4. Upload streaming dengan batas ukuran, dan integrasi ke ClamAV lewat soket.
5. Queue database + scheduler berjalan sebagai worker.
6. Pengiriman email lewat SMTP generik.
7. Pesan/terjemahan sisi server untuk template email ID/EN.
8. Migrasi PostgreSQL termasuk `citext`, `tsvector`, GIN, dan role database tanpa UPDATE/DELETE pada `audit_logs`.
9. Menghasilkan dokumen OpenAPI dari rute.

Jika ≥ 2 item gagal tanpa jalan keluar yang wajar, hentikan dan ajukan penggantian backend (Laravel Rust atau Laravel PHP stabil) sambil mempertahankan kontrak OpenAPI dan frontend.

## 14. Risiko & Mitigasi

| Risiko | Kemungkinan | Dampak | Mitigasi |
|---|---|---|---|
| Laravel Go masih beta, API berubah atau ada bug | Tinggi | Sedang–Tinggi | Spike P-00, kunci versi, kontrak OpenAPI, rencana cadangan ganti backend |
| Lisensi Laravel Go belum jelas | Sedang | Tinggi | Q-01 harus dijawab sebelum P-01 |
| Lampiran berbahaya lolos | Sedang | Tinggi | ATT-01 sampai 11, fail closed, ClamAV, allowlist, unduhan sandboxed |
| Disk penuh akibat lampiran | Sedang | Tinggi | Kuota, batas keras, alert 80%/90%, pembersihan, retensi |
| Soft-UI sulit dibaca (kontras rendah) | Sedang | Sedang | Border wajib, uji kontras otomatis, tema gelap diuji sejak P-00 |
| Kebocoran kredensial ke frontend | Rendah | Tinggi | SEC-04, SEC-10, pemindaian bundle dan secret di CI, token tidak pernah ke browser |
| Server tanpa SMTP | Sedang | Rendah | Notifikasi in-app sebagai kanal utama |
| ClamAV butuh pembaruan signature | Sedang | Sedang | Mirror internal atau jadwal pembaruan manual; alert jika signature kedaluwarsa |
| Terjemahan tidak konsisten | Sedang | Rendah | Pemeriksaan CI, glosarium istilah, review native |
| Adopsi rendah karena karyawan lewat jalur lama | Sedang | Tinggi | Katalog yang jelas, KB, pengumuman peluncuran, UX ringan |
| Scope melebar | Tinggi | Sedang | Prioritas MoSCoW dan fase; perubahan lewat changelog PRD |

## 15. Glosarium

| Istilah | Arti |
|---|---|
| Incident / Service Request | Gangguan yang perlu dipulihkan / permintaan layanan standar |
| Impact × Urgency | Dua dimensi untuk menentukan prioritas |
| SLA | Service Level Agreement: target waktu respon dan resolusi |
| Deflection | Masalah selesai lewat artikel tanpa membuat tiket |
| CSAT | Customer Satisfaction |
| IDOR | Akses data orang lain dengan menebak/mengganti ID |
| Fail closed | Jika kontrol keamanan gagal, akses ditolak (bukan dilewatkan) |
| RPO / RTO | Batas kehilangan data / waktu pemulihan |
| Magic bytes | Byte awal file yang menandakan tipe sebenarnya |
| FOUC | Kilatan tampilan tema salah saat halaman dimuat |

## 16. Referensi

- Laravel Go, pengumuman beta: https://laravel.com/blog/introducing-laravel-for-go
- Laravel Rust, pengumuman beta: https://laravel.com/blog/introducing-laravel-for-rust
- Panduan UI: `design/ui-design-system-v2.1.webp`
- Pola fitur helpdesk: dirangkum dari praktik umum Zendesk, Freshdesk, Jira Service Management, ServiceNow, ManageEngine ServiceDesk Plus, GLPI, osTicket, Zammad, dan Help Scout (tanpa menyalin implementasi apa pun).
