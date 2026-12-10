# App Monitor

Dashboard monitoring server **realtime** — CPU, RAM, disk, jaringan, load average, dan
uptime — dalam **satu binary** tanpa dependensi runtime.

- **Bahasa:** Go (stdlib + Gin + gopsutil), frontend JavaScript vanilla
- **Database:** SQLite tertanam (`modernc.org/sqlite`, tanpa CGO)
- **Distribusi:** Linux `amd64` / `arm64`, Windows `amd64`
- **Login sesi** — akun di SQLite, admin default dibuat otomatis, wajib ganti password

```
┌────────────┐   HTTP/WS   ┌──────────────────────────┐
│  Browser   │◀───────────▶│  app-monitor (1 binary)  │
└────────────┘             │  collector → SQLite      │
                           │  hub → WebSocket         │
                           └──────────────────────────┘
```

---

## 1. Fitur

| Fitur | Keterangan |
|---|---|
| Metrik realtime | CPU per-core agregat, RAM, disk, RX/TX, load 1/5/15, uptime |
| Riwayat | SQLite, retensi default 24 jam, pembersihan otomatis tiap jam |
| WebSocket | Push tiap 10 detik, ping/pong, reconnect otomatis di klien |
| Grafik | 3 gauge + 3 line chart (Chart.js **lokal**, bukan CDN) |
| Satu binary | Template, CSS, JS, Chart.js ditanam (`go:embed`) |
| Tanpa internet | UI tetap berfungsi penuh di server terisolasi |
| **Login** | Sesi cookie HttpOnly, bcrypt cost 12, lockout, rate limit |
| **Admin default** | Dibuat otomatis saat pertama jalan → wajib ganti password |
| Aman default | Listen `127.0.0.1`, CSP ketat, tolak WebSocket origin asing |
| Lintas platform | Linux & Windows dari tag rilis yang sama |
| CLI | `--version`, `--print-config`, `--print-systemd`, `--print-nginx`, `--reset-admin` |

---

## 2. Struktur Folder

```
app-monitor/
├── cmd/app-monitor/main.go      entry point, flag, HTTP server, shutdown
├── internal/
│   ├── config/                  env → Config + validasi
│   ├── collector/               snapshot tunggal (CPU/RAM/disk/net)
│   ├── system/                  hostname, OS, kernel, load, uptime (lintas OS)
│   ├── models/                  Snapshot & LogRow
│   ├── database/                SQLite (WAL), migrasi, insert, history, cleanup
│   ├── scheduler/               satu loop: collect → persist → broadcast
│   ├── websocket/               hub, ping/pong, slow-client drop
│   └── api/                     /api/summary, /api/history, /api/info, /ws
├── web/
│   ├── web.go                   //go:embed templates & static
│   ├── templates/index.html
│   └── static/{css,js,vendor}   app.css, app.js, chart.umd.min.js
├── deploy/
│   ├── app-monitor.service
│   └── nginx.conf
├── data/                        (dibuat saat jalan) SQLite
├── PRD.md
├── Makefile
└── go.mod
```

---

## 3. Kebutuhan

| Komponen | Minimal |
|---|---|
| OS | Linux kernel 3.10+ (amd64/arm64) · Windows 10/Server 2016+ (amd64) |
| Go | **hanya untuk build dari source** (1.24+) |
| RAM | 32 MB |
| Disk | 50 MB (binary + database) |
| Port | `8087` (default, loopback) |

Untuk menjalankan binary rilis **tidak perlu Go**.

---

## 4. Konfigurasi

Semua lewat environment variable.

| Variabel | Default | Keterangan |
|---|---|---|
| `APP_ADDR` | `127.0.0.1:8087` | Alamat listen. **Jangan** `0.0.0.0` tanpa firewall |
| `APP_DB` | `./data/monitor.db` | Lokasi SQLite; direktori dibuat otomatis |
| `APP_INTERVAL` | `10s` | Interval koleksi (min 2s) |
| `APP_RETAIN` | `24h` | Retensi baris (min 1h) |
| `APP_CLEANUP_INTERVAL` | `1h` | Interval pembersihan (min 5m) |
| `APP_DISK_PATH` | `/` (Linux) · `C:\` (Windows) | Mount point yang dipantau |
| `APP_LOG_LEVEL` | `info` | `debug` · `info` · `warn` · `error` |
| `APP_ADMIN_USER` | `admin` | Username akun yang dibuat otomatis saat pertama jalan |

Cetak contoh:

```bash
app-monitor --print-config
```

Nilai durasi menerima format Go (`10s`, `24h`, `1h30m`) **atau** angka polos yang
berarti detik (`30` = 30 detik).

---

## 5. Menjalankan — Linux (paling cepat)

```bash
# 1. unduh binary dari GitHub Release
curl -fL -o app-monitor-linux-amd64 \
  https://github.com/sekolah-alazhar/app-monitor/releases/latest/download/app-monitor-linux-amd64
curl -fL -O \
  https://github.com/sekolah-alazhar/app-monitor/releases/latest/download/SHA256SUMS

# 2. verifikasi checksum (opsional tapi disarankan)
sha256sum -c SHA256SUMS --ignore-missing

# 3. pasang / jalankan
chmod +x app-monitor-linux-amd64
./app-monitor-linux-amd64
# → server siap url=http://127.0.0.1:8087

# 4. buka http://127.0.0.1:8087 → login (lihat §6)
```

Database dibuat otomatis di `./data/monitor.db`.

### Uji cepat

```bash
curl -s http://127.0.0.1:8087/healthz
# {"status":"ok","version":"v2.1.1"}

curl -s http://127.0.0.1:8087/api/summary | head -c 200
```

---

## 6. Login & akun

### 6.1 Admin default

Saat pertama dijalankan (database belum punya akun), aplikasi membuat akun:

```
username: admin
password: <acak 16 karakter>
```

Kredensial ditulis ke **`admin-password.txt`** (mode `0600`) di direktori database:

```bash
# Linux
sudo cat /var/lib/app-monitor/admin-password.txt

# Windows (PowerShell, jalankan sebagai Administrator)
Get-Content "C:\ProgramData\app-monitor\admin-password.txt"
```

Password juga tidak dicetak ke log — hanya path file-nya.

### 6.2 Login pertama

1. Buka dashboard → diarahkan ke `/login`.
2. Masuk dengan akun di atas.
3. **Sistem langsung memaksa ganti password** (`/password`) — dashboard belum bisa dipakai.
4. Password baru: minimal **12 karakter**, harus ada **huruf besar, huruf kecil, angka**.
5. Setelah disimpan, semua sesi lama dicabut → login ulang dengan password baru.

### 6.3 Lupa password / akun terkunci

```bash
# Linux (sebagai root)
sudo /usr/local/bin/app-monitor --reset-admin
```
```powershell
# Windows (PowerShell sebagai Administrator)
& "C:\app-monitor\app-monitor.exe" --reset-admin
```

Perintah ini membuat password acak baru, memperbarui `admin-password.txt`, mencabut
semua sesi, dan menandai akun wajib ganti password lagi. Aplikasi **tidak perlu**
dihentikan, tetapi restart service disarankan agar sesi lama benar-benar hilang.

### 6.4 Menambah akun lain

Belum ada antarmuka manajemen user (di luar cakupan). Akun tambahan bisa dibuat
dengan `--reset-admin` untuk akun `admin`, atau langsung di SQLite (hash bcrypt
cost 12) memakai `APP_ADMIN_USER` untuk mengganti nama akun yang di-seed.

---

## 7. Menjalankan sebagai service (systemd)

### 7.1 User & direktori

```bash
sudo useradd -r -s /usr/sbin/nologin -d /var/lib/app-monitor -m appmon
sudo install -d -o appmon -g appmon -m 0750 /var/lib/app-monitor
sudo install -d -o root -g appmon -m 0750 /etc/app-monitor
```

### 7.2 Binary

```bash
sudo install -o root -g root -m 0755 app-monitor /usr/local/bin/app-monitor
app-monitor --version
```

### 7.3 Environment

```bash
app-monitor --print-config | sudo tee /etc/app-monitor/app-monitor.env
sudo chown root:appmon /etc/app-monitor/app-monitor.env
sudo chmod 0640 /etc/app-monitor/app-monitor.env
```

Isi yang dipakai produksi:

```bash
APP_ADDR=127.0.0.1:8087
APP_DB=/var/lib/app-monitor/monitor.db
APP_INTERVAL=10s
APP_RETAIN=24h
APP_CLEANUP_INTERVAL=1h
APP_DISK_PATH=/
APP_LOG_LEVEL=info
```

### 7.4 Unit systemd

```bash
app-monitor --print-systemd | sudo tee /etc/systemd/system/app-monitor.service
sudo systemctl daemon-reload
sudo systemctl enable --now app-monitor
sudo systemctl status app-monitor --no-pager
```

Cek:

```bash
curl -s http://127.0.0.1:8087/healthz
journalctl -u app-monitor -f
```

### 7.5 Update

```bash
sudo systemctl stop app-monitor
sudo install -m 0755 app-monitor-baru /usr/local/bin/app-monitor
sudo systemctl start app-monitor
```

Tidak ada migrasi manual — skema dibuat/diperbarui otomatis saat start.

---

## 8. Menjalankan — Windows

### 8.1 Cara langsung

```powershell
# unduh
Invoke-WebRequest `
  -Uri https://github.com/sekolah-alazhar/app-monitor/releases/latest/download/app-monitor-windows-amd64.exe `
  -OutFile app-monitor.exe

# jalankan
$env:APP_DB = "C:\ProgramData\app-monitor\monitor.db"
$env:APP_ADDR = "127.0.0.1:8087"
$env:APP_DISK_PATH = "C:\"
.\app-monitor.exe
```

Buka `http://127.0.0.1:8087`.

> Catatan: metrik **load average** tidak tersedia di Windows dan akan tampil `0.00`.

### 8.2 Sebagai service (NSSM)

```powershell
# unduh NSSM, lalu:
nssm install AppMonitor "C:\app-monitor\app-monitor.exe"
nssm set AppMonitor AppDirectory "C:\app-monitor"
nssm set AppMonitor AppEnvironmentExtra APP_DB=C:\ProgramData\app-monitor\monitor.db APP_ADDR=127.0.0.1:8087 APP_DISK_PATH=C:\
nssm set AppMonitor Start SERVICE_AUTO_START
nssm start AppMonitor
```

### 8.3 Sebagai scheduled task (tanpa NSSM)

```powershell
$action  = New-ScheduledTaskAction -Execute "C:\app-monitor\app-monitor.exe" -WorkingDirectory "C:\app-monitor"
$trigger = New-ScheduledTaskTrigger -AtStartup
Register-ScheduledTask -TaskName "AppMonitor" -Action $action -Trigger $trigger -RunLevel Highest -User "SYSTEM"
```

---

## 9. Akses dari luar (nginx + TLS)

Aplikasi ini **tidak punya login**. Jangan buka port `8087` ke internet.

```bash
# 1. salin contoh vhost
app-monitor --print-nginx | sudo tee /etc/nginx/sites-available/monitor.contoh.tld
sudo ln -s /etc/nginx/sites-available/monitor.contoh.tld /etc/nginx/sites-enabled/
```

Sesuaikan `server_name` dan path sertifikat, lalu:

```bash
sudo nginx -t && sudo systemctl reload nginx
```

### 9.1 Basic Auth (lapis kedua, opsional)

```bash
sudo apt install apache2-utils
sudo htpasswd -c /etc/nginx/.htpasswd admin
```

Aktifkan di vhost:

```nginx
auth_basic "Monitor";
auth_basic_user_file /etc/nginx/.htpasswd;
```

### 9.2 Firewall

```bash
sudo ufw allow 80,443/tcp
sudo ufw deny 8087/tcp     # pastikan port aplikasi tidak terbuka
sudo ufw status
```

WebSocket otomatis memakai `wss://` karena klien memilih protokol berdasarkan
`location.protocol` — **tidak ada konfigurasi tambahan**.

---

## 10. API

| Method | Path | Keterangan |
|---|---|---|
| GET | `/` | Dashboard |
| GET | `/healthz` | `{"status":"ok","version":"..."}` |
| GET | `/api/summary` | Snapshot terakhir (cache, tanpa query DB) |
| GET | `/api/history?minutes=60&limit=360` | Riwayat urut lama → baru |
| GET | `/api/info` | Hostname, OS, kernel, arch, versi, interval, retensi |
| GET | `/ws` | WebSocket snapshot tiap interval |

Contoh `curl`:

```bash
curl -s http://127.0.0.1:8087/api/summary | jq
curl -s "http://127.0.0.1:8087/api/history?minutes=15&limit=50" | jq
```

Payload WebSocket identik dengan `/api/summary`.

---

## 11. Keamanan

| Kontrol | Nilai |
|---|---|
| Listen default | `127.0.0.1` — tidak terekspos |
| Login | Sesi cookie `HttpOnly` + `SameSite=Lax`, token 256-bit (SHA-256 di DB), 12 jam |
| Password | bcrypt cost 12 · min 12 karakter · huruf besar/kecil/angka |
| Lockout | 5 gagal → terkunci 15 menit; 10 percobaan / 5 menit per IP |
| Anti-enumerasi | Pesan seragam + hash dummy untuk username tak dikenal |
| CSP | `default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self' ws: wss:; frame-ancestors 'none'` |
| WebSocket | Wajib sesi valid **dan** origin sama; origin asing → `403` |
| Header | `nosniff`, `DENY`, `no-referrer`, Permissions-Policy |
| Timeout | read 10s · write 30s · idle 60s · header 5s |
| Tanpa CDN | Tidak ada permintaan pihak ketiga |
| Tanpa inline script | Semua JS/CSS dari `/static` |

**Yang belum ada:** multi-user/RBAC, 2FA, pendaftaran mandiri. Satu peran: admin.

Karena itu tetap disarankan:

- Jalankan di loopback atau jaringan privat; untuk publik pakai reverse proxy TLS.
- Jangan set `APP_ADDR=0.0.0.0` tanpa firewall.
- Ganti password default segera setelah login pertama (sistem memaksanya).

---

## 12. Build dari source

```bash
git clone https://github.com/sekolah-alazhar/app-monitor.git
cd app-monitor

make build      # binary untuk mesin ini
make test       # unit test
make vet        # static analysis
make release    # linux amd64/arm64 + windows amd64 + SHA256SUMS di dist/
```

Build manual:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=v2.1.1" \
  -o app-monitor ./cmd/app-monitor
```

---

## 13. Troubleshooting

| Gejala | Penyebab | Solusi |
|---|---|---|
| `konfigurasi tidak valid` | env salah | cek `APP_INTERVAL` ≥ 2s, `APP_RETAIN` ≥ 1h |
| UI kosong / 404 aset | binary lama | hapus cache browser; versi aset memakai `?v=` |
| Status `TERPUTUS` | WebSocket diblokir proxy | pastikan blok `location /ws` dengan header `Upgrade` |
| Data tidak masuk DB | disk penuh / permission | cek `journalctl -u app-monitor`; pastikan user `appmon` punya direktori |
| Load average `0.00` | Windows | normal, metrik tidak tersedia |
| Grafik kosong di awal | belum ada snapshot | tunggu satu interval (`APP_INTERVAL`) |
| Lupa password admin | kredensial hilang | `app-monitor --reset-admin`, baca `admin-password.txt` |
| Selalu diarahkan ke /password | wajib ganti password | ganti password (min 12, besar/kecil/angka) |
| Port dipakai | instance lain | `ss -tlnp \| grep 8087`, atau ubah `APP_ADDR` |

Log:

```bash
journalctl -u app-monitor -n 50 --no-pager
```

---

## 14. Lisensi & Kredit

Dibuat oleh **Pudin Saepudin**.
Chart.js © Chart.js Contributors (MIT), di-vendor di `web/static/vendor/`.
