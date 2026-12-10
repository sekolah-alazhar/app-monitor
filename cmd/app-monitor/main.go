package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"pudin.eu.org/app-monitor/internal/api"
	"pudin.eu.org/app-monitor/internal/auth"
	"pudin.eu.org/app-monitor/internal/collector"
	"pudin.eu.org/app-monitor/internal/config"
	"pudin.eu.org/app-monitor/internal/database"
	"pudin.eu.org/app-monitor/internal/scheduler"
	"pudin.eu.org/app-monitor/internal/system"
	ws "pudin.eu.org/app-monitor/internal/websocket"
	"pudin.eu.org/app-monitor/web"
)

// version diisi saat build: -X main.version=v2.0.0
var version = "dev"

func main() {
	var (
		showVersion  = flag.Bool("version", false, "cetak versi lalu keluar")
		printCfg     = flag.Bool("print-config", false, "cetak contoh konfigurasi")
		printService = flag.Bool("print-systemd", false, "cetak unit systemd")
		printNginx   = flag.Bool("print-nginx", false, "cetak contoh vhost nginx")
		resetAdmin   = flag.Bool("reset-admin", false, "reset password admin ke nilai acak baru")
	)
	flag.Parse()

	switch {
	case *showVersion:
		fmt.Printf("app-monitor %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	case *printCfg:
		fmt.Print(configExample())
		return
	case *printService:
		fmt.Print(systemdUnit())
		return
	case *printNginx:
		fmt.Print(nginxConf())
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "konfigurasi tidak valid: %v\n", err)
		os.Exit(2)
	}
	cfg.Version = version

	log := newLogger(cfg.LogLevel)
	log.Info("menjalankan app-monitor",
		"version", version, "addr", cfg.Addr, "db", cfg.DBPath,
		"interval", cfg.Interval.String(), "retain", cfg.Retain.String())

	// ---- database ----
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		log.Error("gagal membuka database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	// Migrasi gagal = berhenti. Jangan lanjut dengan tabel yang tidak siap.
	if err := database.Migrate(db); err != nil {
		log.Error("gagal migrasi database", "err", err)
		os.Exit(1)
	}
	if err := database.MigrateAuth(db); err != nil {
		log.Error("gagal migrasi tabel pengguna", "err", err)
		os.Exit(1)
	}

	authSvc := auth.New(db)

	// --reset-admin: pulihkan akses bila password admin hilang.
	if *resetAdmin {
		pw, err := authSvc.ResetAdmin(cfg.AdminUser)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gagal reset admin: %v\n", err)
			os.Exit(1)
		}
		path, err := writeAdminPassword(cfg, pw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "password baru: %s\n(file gagal ditulis: %v)\n", pw, err)
			os.Exit(0)
		}
		fmt.Printf("Password admin baru: %s\nDisimpan di: %s\n", pw, path)
		return
	}

	// Seed admin default hanya bila belum ada akun sama sekali.
	if pw, created, err := authSvc.SeedAdmin(cfg.AdminUser); err != nil {
		log.Error("gagal membuat admin awal", "err", err)
	} else if created {
		path, werr := writeAdminPassword(cfg, pw)
		if werr != nil {
			log.Warn("admin default dibuat, tetapi file password gagal ditulis",
				"user", cfg.AdminUser, "err", werr)
		} else {
			log.Warn("admin default dibuat — WAJIB ganti password saat login pertama",
				"user", cfg.AdminUser, "file", path)
		}
	}

	if err := database.SaveServerInfo(db,
		system.Hostname(), system.OSVersion(), system.Kernel(), system.Arch(), version,
	); err != nil {
		log.Warn("gagal menyimpan info server", "err", err)
	}

	// ---- komponen ----
	hub := ws.NewHub(log)
	handlers := api.New(db, hub, log, version, cfg.Interval, cfg.Retain)
	handlers.Auth = authSvc
	col := collector.New(cfg.DiskPath, log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hubDone := make(chan struct{})
	go hub.Run(hubDone)

	runner := &scheduler.Runner{
		Col: col, DB: db, Hub: hub, Handlers: handlers, Log: log,
		Interval:   cfg.Interval,
		Retain:     cfg.Retain,
		CleanEvery: cfg.CleanupInterval,
	}
	go runner.Run(ctx)

	// ---- HTTP ----
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger(log), securityHeaders())
	r.MaxMultipartMemory = 1 << 20

	// ---- rute publik ----
	r.GET("/login", handlers.LoginPage)
	r.POST("/login", handlers.LoginSubmit)
	r.POST("/logout", handlers.Logout)
	r.GET("/password", handlers.PasswordPage)
	r.POST("/password", handlers.PasswordSubmit)
	r.GET("/static/*filepath", web.Static())
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "version": version})
	})

	// ---- rute terlindungi ----
	auth := r.Group("/", handlers.RequireAuth, handlers.RequirePasswordChanged)
	auth.GET("/", web.Index(version))
	auth.GET("/api/summary", handlers.Summary)
	auth.GET("/api/history", handlers.History)
	auth.GET("/api/info", handlers.Info)
	auth.GET("/ws", handlers.WS)

	// Bersihkan sesi kedaluwarsa tiap jam.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := database.PurgeExpiredSessions(db); err == nil && n > 0 {
					log.Debug("sesi kedaluwarsa dibersihkan", "jumlah", n)
				}
			}
		}
	}()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("server siap", "url", "http://"+cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		log.Info("sinyal berhenti diterima, menutup dengan rapi")
	case err := <-errCh:
		log.Error("server berhenti tak terduga", "err", err)
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Warn("shutdown http tidak bersih", "err", err)
	}
	close(hubDone)

	// Beri kesempatan runner menyelesaikan penulisan terakhir.
	time.Sleep(150 * time.Millisecond)

	if err := db.Close(); err != nil {
		log.Warn("gagal menutup database", "err", err)
	}
	log.Info("shutdown selesai")
}

// writeAdminPassword menyimpan kredensial awal di samping database (0600)
// agar bisa dibaca pemilik server tanpa tercetak di log.
func writeAdminPassword(cfg *config.Config, password string) (string, error) {
	dir := filepath.Dir(cfg.DBPath)
	if dir == "" || dir == "." {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "admin-password.txt")
	content := "username: " + cfg.AdminUser + "\npassword: " + password + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ---- logger ----
func newLogger(level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: lv})
	return slog.New(h)
}

// ---- middleware ----

// requestLogger mencatat ringkasan permintaan tanpa query string sensitif.
// Path diambil SEBELUM handler berjalan, karena handler static menulis ulang
// URL (membuang prefix /static) dan itu akan mengaburkan log.
func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		c.Next()
		if path == "/healthz" {
			return
		}
		log.Info("http",
			"method", c.Request.Method,
			"path", path,
			"status", c.Writer.Status(),
			"dur_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		)
	}
}

// securityHeaders memasang header pertahanan. CSP ketat: tidak ada
// 'unsafe-inline' karena seluruh CSS/JS dimuat dari file sendiri.
func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self'; "+
				"img-src 'self' data:; font-src 'self'; connect-src 'self' ws: wss:; "+
				"frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if c.Request.Header.Get("X-Forwarded-Proto") == "https" {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// ---- template teks ----

func configExample() string {
	return `# /etc/app-monitor/app-monitor.env
# Wajib: hanya loopback. Untuk akses publik pakai reverse proxy TLS.
APP_ADDR=127.0.0.1:8087
APP_DB=/var/lib/app-monitor/monitor.db
APP_INTERVAL=10s
APP_RETAIN=24h
APP_CLEANUP_INTERVAL=1h
APP_DISK_PATH=/
APP_LOG_LEVEL=info
`
}

func systemdUnit() string {
	return `[Unit]
Description=App Monitor — Real-time Server Monitoring
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=appmon
Group=appmon
EnvironmentFile=/etc/app-monitor/app-monitor.env
WorkingDirectory=/var/lib/app-monitor
ExecStart=/usr/local/bin/app-monitor
Restart=always
RestartSec=3
TimeoutStopSec=15

# Hardening
NoNewPrivileges=true
PrivateTmp=true
PrivateDevices=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
RestrictRealtime=true
LockPersonality=true
SystemCallArchitectures=native
ReadWritePaths=/var/lib/app-monitor
UMask=0077
LimitNOFILE=4096
MemoryMax=256M

[Install]
WantedBy=multi-user.target
`
}

func nginxConf() string {
	return `# /etc/nginx/sites-available/monitor.contoh.tld
server {
    listen 443 ssl http2;
    server_name monitor.contoh.tld;

    ssl_certificate     /etc/letsencrypt/live/monitor.contoh.tld/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/monitor.contoh.tld/privkey.pem;

    # Opsional: Basic Auth karena aplikasi tidak memakai login.
    # auth_basic "Monitor";
    # auth_basic_user_file /etc/nginx/.htpasswd;

    location / {
        proxy_pass http://127.0.0.1:8087;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # WebSocket butuh Upgrade.
    location /ws {
        proxy_pass http://127.0.0.1:8087;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_read_timeout 3600s;
    }
}
`
}
