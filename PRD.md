# PRD — App Monitor v2.0

**Produk:** App Monitor (Aplikasi Monitor Pro)
**Versi dokumen:** 2.0
**Status:** Final — siap implementasi
**Pemilik produk:** Pudin Saepudin
**Bahasa:** Go 1.24+ (server), JavaScript vanilla (klien)
**Database:** SQLite (embedded, CGO-free via `modernc.org/sqlite`)
**Distribusi:** satu binary statis — Linux (`amd64`, `arm64`) dan Windows (`amd64`)
**Repo:** `github.com/sekolah-alazhar/app-monitor`

---

## 1. Ringkasan

App Monitor adalah dashboard monitoring server **realtime**: CPU, RAM, disk, jaringan,
load average, dan uptime, dengan riwayat tersimpan di SQLite dan grafik bergerak
melalui WebSocket.

Versi 1.0 sudah berfungsi, tetapi belum layak dipublikasikan maupun dipasang sebagai
service: masih memakai dua CDN eksternal, path relatif, tanpa penanganan error yang
benar, tanpa batas pertumbuhan database, dan tanpa mekanisme shutdown yang bersih.

Versi 2.0 menulis ulang lapisan runtime tanpa mengubah **konsep struktur folder**
(`cmd/`, `internal/`, `web/`, `data/`) dan tanpa mengubah tampilan yang sudah dikenali
pengguna. Fokusnya: **satu binary, tanpa CDN, aman secara default, dan berhenti dengan rapi.**

### Keputusan produk penting

> **Aplikasi ini memakai login sejak v2.1.0.** Akun disimpan di SQLite
> (`users`), password di-hash bcrypt cost 12, sesi disimpan sebagai SHA-256
> dengan masa berlaku 12 jam. Saat pertama dijalankan, sistem membuat akun
> **admin** dengan password acak yang ditulis ke `admin-password.txt`
> (mode 0600) di samping database, dan **wajib diganti saat login pertama**.
> Semua halaman dan API (kecuali `/login`, `/static`, `/healthz`) menolak
> akses tanpa sesi valid; WebSocket juga menolak tanpa sesi.
>
> Kebijakan password: minimal 12 karakter, harus memuat huruf besar, huruf
> kecil, dan angka. Ganti password mencabut seluruh sesi lama.
> Pemulihan: `app-monitor --reset-admin`.

---

## 2. Latar Belakang & Masalah

| # | Masalah pada v1.0 | Dampak |
|---|---|---|
| 1 | `cdn.tailwindcss.com` + `cdn.jsdelivr.net` | UI mati bila CDN diblokir/down; risiko supply-chain; tidak bisa dipakai di server tanpa internet |
| 2 | `r.Static("./web/static")`, `LoadHTMLGlob("web/templates/*")`, DB `"./data/monitor.db"` | Gagal dijalankan dari direktori lain (systemd); tidak bisa jadi satu binary |
| 3 | `r.Run(":8087")` | Mendengarkan semua interface — panel terbuka ke jaringan |
| 4 | `CheckOrigin: return true` | Situs mana pun dapat membuka WebSocket ke server (CSWSH) |
| 5 | `ws://` hardcoded | WebSocket diblokir browser saat diakses via HTTPS |
| 6 | `CleanupOldData` tidak pernah dipanggil | Database tumbuh 8.640 baris/hari tanpa batas |
| 7 | `_ = database.Migrate` / `_ = SaveServerInfo` / collector `_` | Kegagalan senyap; aplikasi jalan dengan tabel kosong |
| 8 | Dua goroutine mengambil metrik tiap 10 detik | Sampling CPU ganda; angka tidak konsisten antara kartu dan riwayat |
| 9 | Tidak ada graceful shutdown & timeout HTTP | Proses menggantung saat restart; rentan Slowloris |
| 10 | Tanpa ping/pong & write deadline pada WS | Koneksi mati menumpuk |
| 11 | UI menampilkan 0% selama 10 detik pertama | Kesan "rusak" saat dibuka |

---

## 3. Tujuan

| # | Tujuan | Ukuran keberhasilan |
|---|---|---|
| 1 | Satu binary tanpa aset eksternal | `ldd` → not a dynamic executable; UI tampil dengan jaringan internet dimatikan |
| 2 | Aman secara default | Hanya listen `127.0.0.1`; WS menolak origin asing; CSP ketat tanpa `unsafe-inline` |
| 3 | Database terkendali | Retensi default 24 jam, pembersihan otomatis tiap jam |
| 4 | Konsisten | Satu snapshot dipakai untuk kartu, grafik, dan baris DB |
| 5 | Berhenti bersih | SIGINT/SIGTERM menutup koneksi & DB tanpa kehilangan data |
| 6 | Mudah dipasang | Linux & Windows dari satu tag rilis, tanpa Go terpasang |
| 7 | Struktur folder tetap | `cmd/ internal/ web/ data/` seperti konsep awal |

**Non-tujuan:** login/RBAC, multi-node/agent, alerting email/Telegram, penyimpanan
time-series eksternal (Prometheus/InfluxDB), histori lebih dari 7 hari.

---

## 4. Persona & Skenario

**Admin server (Pak Pudin).** Membuka dashboard di browser, ingin melihat dalam 2 detik:
CPU, RAM, disk, jaringan, load, uptime — dan tren 60 titik terakhir.

**Operator.** Ingin memastikan kolektor masih hidup: waktu snapshot terakhir, jumlah baris
tersimpan, dan status WebSocket.

**Pemasang baru.** Mengunduh binary dari GitHub Release, menjalankan `--print-config` dan
`--print-systemd`, lalu service aktif dalam < 5 menit tanpa memasang Go.

---

## 5. Ruang Lingkup

### 5.1 Dalam cakupan

1. Embed aset: template + CSS + JS + Chart.js ke dalam binary.
2. Konfigurasi lewat environment variable dengan default aman.
3. Satu loop koleksi: `collect → persist → broadcast`.
4. Pembersihan otomatis + retensi.
5. Penanganan error eksplisit, graceful shutdown, timeout server.
6. Header keamanan, CSP ketat, validasi origin WebSocket.
7. **Autentikasi: login sesi, admin default otomatis, wajib ganti password,
   rate limit login, lockout, reset via CLI.**
8. UI ditulis ulang tanpa Tailwind (CSS sendiri), Chart.js di-vendor.
9. `--version`, `--print-config`, `--print-systemd`, `--print-nginx`,
   `--reset-admin`.
10. Rilis lintas platform: Linux amd64/arm64, Windows amd64.
11. `README.md` berisi kisi-kisi pemasangan lengkap di server lain.
12. `systemd` unit + contoh vhost nginx.

### 5.2 Di luar cakupan

- Multi-user dengan peran/RBAC (hanya satu peran: admin).
- Pendaftaran mandiri (akun dibuat oleh admin lewat CLI/database).
- Dukungan macOS (bisa dikompilasi, tidak dirilis).
- Grafik lebih dari 24 jam (retensi default).

---

## 6. Arsitektur

```
                    ┌──────────────────────────────────────────┐
                    │            satu binary Go                │
                    │                                          │
  gopsutil ────────▶│  scheduler (ticker 10s)                  │
  cpu/mem/disk/net  │      │                                   │
  load/uptime       │      ├──▶ collect.Snapshot()             │
                    │      ├──▶ database.Insert(snapshot)      │
                    │      └──▶ hub.Broadcast(json)            │
                    │                                          │
  browser ◀── WS ───│  hub (ping/pong, buffer 8, slow-client  │
                    │       drop, origin check same-host)      │
  browser ◀── HTTP ─│  api: /api/summary /api/history /healthz │
                    │  web: index.html (embed) + /static       │
                    └──────────────────────────────────────────┘
                                    │
                              SQLite (file)
                                    │
                        cleanup tiap 1 jam (retensi)
```

**Alur data tunggal.** Scheduler membuat satu `Snapshot`; snapshot yang sama dipakai
untuk tiga tujuan (persist, broadcast, cache untuk `/api/summary`). Tidak ada sampling
kedua.

---

## 7. Spesifikasi Fungsional

### 7.1 Koleksi metrik

| Metrik | Sumber | Satuan |
|---|---|---|
| CPU usage | `cpu.Percent(0, false)` dengan interval internal | % (0–100) |
| CPU core | `runtime.NumCPU()` | jumlah |
| RAM total/used/usage | `mem.VirtualMemory()` | byte, % |
| Disk total/used/usage | `disk.Usage(APP_DISK_PATH)` | byte, % |
| RX/TX bytes | `net.IOCounters(false)` | byte |
| RX/TX speed | selisih byte / selang waktu nyata | byte/detik |
| Load 1/5/15 | `load.Avg()` | float |
| Uptime | `host.Uptime()` | detik |

**Aturan kecepatan jaringan:** dihitung dari selisih counter dibagi selang waktu
sebenarnya (`time.Since(lastAt).Seconds()`), bukan konstanta 10. Nilai pertama = 0.

**Aturan CPU:** `cpu.Percent(0, false)` memakai delta sejak panggilan sebelumnya sehingga
tidak memblokir 1 detik seperti v1.0. Panggilan pertama mengembalikan 0.

Kegagalan satu metrik **tidak** menggagalkan snapshot: nilai diisi 0, error dicatat ke log
dengan nama metrik, dan field `degraded: true` dikirim ke klien.

### 7.2 Siklus hidup

1. Baca konfigurasi; validasi (`APP_INTERVAL ≥ 2s`, retensi ≥ 1 jam).
2. Buka SQLite, `PRAGMA journal_mode=WAL`, `busy_timeout=5000`.
3. Migrasi skema (gagal → keluar dengan pesan jelas, bukan senyap).
4. Simpan info server (hostname, OS, kernel, arsitektur, versi).
5. Jalankan hub, scheduler, HTTP server.
6. Blokir sampai SIGINT/SIGTERM.
7. Shutdown: hentikan ticker → `http.Server.Shutdown(ctx 10s)` → tutup hub → tutup DB.

### 7.3 API HTTP

| Method | Path | Fungsi |
|---|---|---|
| GET | `/` | Dashboard (HTML dari embed) — **butuh sesi** |
| GET | `/login` | Formulir masuk |
| POST | `/login` | Verifikasi kredensial → cookie sesi |
| POST | `/logout` | Cabut sesi |
| GET | `/password` | Formulir ganti password (**wajib** pada login pertama) |
| POST | `/password` | Ganti password → cabut semua sesi |
| GET | `/static/*` | Aset (embed, cache 7 hari, `?v=<versi>`), publik |
| GET | `/api/summary` | Snapshot terakhir (cache) — **butuh sesi** |
| GET | `/api/history?minutes=60&limit=360` | Riwayat urut naik — **butuh sesi** |
| GET | `/api/info` | Identitas mesin & status — **butuh sesi** |
| GET | `/healthz` | `{"status":"ok"}` — publik, tidak menyentuh DB |
| GET | `/ws` | WebSocket snapshot — **butuh sesi + origin sama** |

**`/api/history`** — parameter `minutes` (default 60, maks 1440) dan `limit`
(default 360, maks 5000). Selalu `ORDER BY created_at ASC` agar grafik tidak terbalik.

### 7.4 WebSocket

- Upgrade hanya bila `Origin` kosong (klien non-browser) atau host-nya sama dengan `Host`.
- Server mengirim snapshot JSON tiap interval.
- Ping tiap 25 detik; `SetReadDeadline` 60 detik; `SetWriteDeadline` 10 detik.
- Buffer kirim 8 pesan; klien lambat diputus, bukan memblokir hub.
- Klien mengirim `{"type":"ping"}` → server menjawab `{"type":"pong"}`.

### 7.5 Antarmuka

Mempertahankan tampilan gelap yang sudah ada, dengan perbaikan:

- **Tanpa Tailwind.** CSS sendiri (`app.css`), ±350 baris, memakai CSS Grid.
- **Chart.js lokal** dari `/static/vendor/chart.umd.min.js`.
- Nilai awal diisi dari `/api/summary` — tidak ada lagi 0% selama 10 detik.
- Gauge donut, line chart CPU/RAM, chart RX/TX.
- Indikator status: `ONLINE` (hijau) / `RECONNECTING` (amber) / `OFFLINE` (merah).
- Reconnect WebSocket otomatis dengan backoff 1s → 15s.
- Format angka Indonesia; uptime dalam `hari jam menit`.
- Semua label Bahasa Indonesia.

### 7.6 Konfigurasi

| Variabel | Default | Keterangan |
|---|---|---|
| `APP_ADDR` | `127.0.0.1:8087` | Alamat listen |
| `APP_DB` | `./data/monitor.db` | Lokasi SQLite (dibuat otomatis) |
| `APP_INTERVAL` | `10s` | Interval koleksi (min 2s) |
| `APP_RETAIN` | `24h` | Retensi baris (min 1h) |
| `APP_DISK_PATH` | `/` | Mount point yang dipantau |
| `APP_CLEANUP_INTERVAL` | `1h` | Interval pembersihan |
| `APP_LOG_LEVEL` | `info` | `debug`/`info`/`warn`/`error` |
| `APP_ADMIN_USER` | `admin` | Username akun yang dibuat otomatis saat pertama jalan |

Windows: `APP_DISK_PATH=C:\`.

---

## 8. Non-Fungsional

### 8.1 Keamanan (dengan login)

| Kontrol | Implementasi |
|---|---|
| Bind default | `127.0.0.1` — tidak terekspos jaringan |
| Autentikasi | Sesi cookie `HttpOnly` + `SameSite=Lax`, token 256-bit, disimpan sebagai SHA-256 |
| Password | bcrypt cost 12; kebijakan min 12 karakter + besar/kecil/angka |
| Sesi | Berlaku 12 jam; ganti password mencabut semua sesi; sesi kedaluwarsa dibersihkan tiap jam |
| Login | Rate limit 10 percobaan / 5 menit per IP + lockout 5 gagal / 15 menit per akun |
| Anti-enumerasi | Pesan seragam + hash dummy saat username tidak ada |
| Wajib ganti | Akun baru (seed/reset) tidak bisa memakai dashboard sebelum password diganti |
| Origin WS | Wajib sama-host; selain itu `403` |
| CSP | `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'self'; object-src 'none'` |
| Header lain | `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy` minimal, HSTS bila TLS |
| Body limit | 64 KB pada endpoint API |
| Timeout | Read 10s, Write 30s, Idle 60s, ReadHeader 5s |
| Tanpa CDN | Semua aset lokal → tidak ada permintaan pihak ketiga |
| Log | Tidak mencatat password/token; hanya username, IP, hasil login |

**Catatan:** aplikasi sudah memakai login, jadi reverse proxy TLS tidak lagi menjadi
satu-satunya kontrol. Tetap disarankan HTTPS agar cookie tidak dikirim polos.

### 8.2 Performa

- Idle CPU < 1% pada 2 vCPU dengan interval 10s.
- RAM < 60 MB (termasuk Chart.js di klien terpisah).
- `/api/summary` dari cache: < 5 ms.
- `/api/history` 720 baris: < 30 ms.
- Ukuran binary: 20–26 MB (SQLite murni Go).

### 8.3 Reliabilitas

- Error DB saat insert: log + lanjut (tidak mematikan proses).
- DB terkunci: `busy_timeout` 5s, WAL.
- Jaringan putus: klien reconnect otomatis.
- Restart: data lama tetap; tidak ada migrasi destruktif.

### 8.4 Kompatibilitas

- Linux kernel ≥ 3.10, amd64/arm64.
- Windows 10/Server 2016+, amd64.
- Browser: Chrome/Edge/Firefox/Safari dua versi terakhir.

---

## 9. Skema Database

```sql
CREATE TABLE IF NOT EXISTS server_info (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  hostname   TEXT NOT NULL,
  os         TEXT NOT NULL,
  kernel     TEXT NOT NULL,
  arch       TEXT NOT NULL,
  version    TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS monitor_logs (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at  DATETIME NOT NULL,
  cpu_usage   REAL NOT NULL,
  cpu_core    INTEGER NOT NULL,
  ram_total   INTEGER NOT NULL,
  ram_used    INTEGER NOT NULL,
  ram_usage   REAL NOT NULL,
  disk_total  INTEGER NOT NULL,
  disk_used   INTEGER NOT NULL,
  disk_usage  REAL NOT NULL,
  rx_bytes    INTEGER NOT NULL,
  tx_bytes    INTEGER NOT NULL,
  rx_speed    REAL NOT NULL,
  tx_speed    REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_monitor_logs_created_at ON monitor_logs(created_at);

CREATE TABLE IF NOT EXISTS users (
  id                   INTEGER PRIMARY KEY AUTOINCREMENT,
  username             TEXT NOT NULL UNIQUE,
  password_hash        TEXT NOT NULL,
  must_change_password INTEGER NOT NULL DEFAULT 1,
  failed_count         INTEGER NOT NULL DEFAULT 0,
  locked_until         TEXT NOT NULL DEFAULT '',
  last_login_at        TEXT NOT NULL DEFAULT '',
  created_at           TEXT NOT NULL,
  updated_at           TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  ip         TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
```

Retensi: `DELETE FROM monitor_logs WHERE created_at < datetime('now', ?)`.

---

## 10. Kontrak API

### `GET /api/summary`
```json
{
  "cpu_usage": 12.4, "cpu_core": 2,
  "ram_total": 3837661184, "ram_used": 1129025536, "ram_usage": 29.4,
  "disk_total": 63290032128, "disk_used": 29338697728, "disk_usage": 46.4,
  "rx_bytes": 123456789, "tx_bytes": 98765432,
  "rx_speed": 4507.5, "tx_speed": 7090.8,
  "load1": 0.12, "load5": 0.08, "load15": 0.03,
  "uptime": 148218,
  "degraded": false,
  "collected_at": "2026-12-08T13:02:54+07:00"
}
```

### `GET /api/history?minutes=60`
```json
[{"time":"2026-12-08T13:02:54+07:00","cpu":1.5,"ram":30.4,"disk":46.4,"rx":4.4,"tx":6.9}]
```

### `GET /api/info`
```json
{"hostname":"VPS1","os":"Ubuntu 24.04","kernel":"6.8.0-149","arch":"amd64",
 "version":"v2.0.0","started_at":"...","retain":"24h0m0s","interval":"10s"}
```

---

## 11. Kriteria Penerimaan

| # | Kriteria | Cara uji |
|---|---|---|
| 1 | Jalan tanpa internet | putuskan DNS/CDN; UI tetap tampil & chart jalan |
| 2 | Satu binary | pindahkan binary ke direktori kosong, jalankan → UI + DB dibuat |
| 3 | Bind loopback | `ss -tlnp` → `127.0.0.1:8087` |
| 4 | Origin asing ditolak | `curl -H 'Origin: https://evil.test' /ws` → 403 |
| 5 | CSP ketat | DevTools console tanpa pelanggaran |
| 6 | Data langsung tampil | buka halaman → nilai CPU/RAM bukan 0 dalam < 2 detik |
| 7 | Riwayat urut naik | grafik bergerak ke kanan |
| 8 | Retensi bekerja | `DELETE` otomatis terlihat di log; `COUNT(*)` stabil |
| 9 | Graceful shutdown | `kill -TERM` → log "shutdown selesai", tidak ada WAL tersisa |
| 10 | Lintas platform | binary Windows jalan di PowerShell, Linux di systemd |
| 11 | `--print-systemd`, `--print-nginx`, `--print-config` | mencetak template valid |
| 12 | `go vet` & `go test` | lulus |
| 13 | Login wajib | akses `/` tanpa sesi → redirect `/login`; `/api/*` → `401` |
| 14 | Admin default otomatis | DB kosong → akun `admin` dibuat + `admin-password.txt` (0600) |
| 15 | Wajib ganti password | login pertama → redirect `/password`; dashboard tetap terblokir |
| 16 | Ganti password mencabut sesi | cookie lama → `401`; password lama ditolak |
| 17 | Reset admin | `--reset-admin` menghasilkan password baru + file diperbarui |

---

## 12. Risiko & Mitigasi

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Tanpa login, salah bind ke `0.0.0.0` | Panel terbuka | Default loopback; peringatan di README; contoh nginx mewajibkan TLS |
| SQLite korup saat mati mendadak | Data hilang | WAL + `busy_timeout` + shutdown rapi |
| gopsutil gagal di container | Metrik 0 | `degraded:true`, log per metrik, UI menandai |
| Binary besar | Unduhan lambat | ±24 MB; arm64 tersedia |
| Chart.js di-vendor ketinggalan versi | Bug chart | Versi dipin di README + SHA256 |

---

## 13. Rencana Rilis

| Fase | Isi | Status |
|---|---|---|
| F1 | Config, collector snapshot tunggal, error handling | rencana |
| F2 | DB (WAL, migrasi, retensi), cleanup otomatis | rencana |
| F3 | Hub WS (ping/pong, origin), API, embed aset | rencana |
| F4 | UI tanpa Tailwind, Chart.js lokal, reconnect | rencana |
| F5 | CLI flags, systemd, nginx, README, PRD | rencana |
| F6 | Rilis Linux amd64/arm64 + Windows amd64 | rencana |

Versi: **v2.0.0**. Database v1.0 kompatibel (kolom lama dipertahankan; `server_info.version`
ditambahkan dengan `ALTER TABLE` aman).
