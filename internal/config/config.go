package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config adalah konfigurasi runtime yang seluruhnya berasal dari environment.
// Semua default dipilih agar aman: hanya loopback, retensi terbatas.
type Config struct {
	Addr            string
	DBPath          string
	Interval        time.Duration
	Retain          time.Duration
	CleanupInterval time.Duration
	DiskPath        string
	LogLevel        string
	AdminUser       string
	Version         string
}

// Load membaca environment dan memvalidasi nilainya.
func Load() (*Config, error) {
	c := &Config{
		Addr:            envStr("APP_ADDR", "127.0.0.1:8087"),
		DBPath:          envStr("APP_DB", "./data/monitor.db"),
		Interval:        envDur("APP_INTERVAL", 10*time.Second),
		Retain:          envDur("APP_RETAIN", 24*time.Hour),
		CleanupInterval: envDur("APP_CLEANUP_INTERVAL", time.Hour),
		DiskPath:        envStr("APP_DISK_PATH", defaultDiskPath()),
		LogLevel:        strings.ToLower(envStr("APP_LOG_LEVEL", "info")),
		AdminUser:       envStr("APP_ADMIN_USER", "admin"),
		Version:         "dev",
	}

	if c.Interval < 2*time.Second {
		return nil, fmt.Errorf("APP_INTERVAL minimal 2s (sekarang %s)", c.Interval)
	}
	if c.Retain < time.Hour {
		return nil, fmt.Errorf("APP_RETAIN minimal 1h (sekarang %s)", c.Retain)
	}
	if c.CleanupInterval < 5*time.Minute {
		return nil, fmt.Errorf("APP_CLEANUP_INTERVAL minimal 5m (sekarang %s)", c.CleanupInterval)
	}
	if strings.TrimSpace(c.Addr) == "" {
		return nil, fmt.Errorf("APP_ADDR tidak boleh kosong")
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return nil, fmt.Errorf("APP_DB tidak boleh kosong")
	}
	return c, nil
}

// defaultDiskPath memilih root mount sesuai sistem operasi.
func defaultDiskPath() string {
	if os.PathSeparator == '\\' {
		return `C:\`
	}
	return "/"
}

func envStr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envDur(key string, def time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return def
	}
	if d, err := time.ParseDuration(strings.TrimSpace(raw)); err == nil {
		return d
	}
	// Dukungan angka polos = detik.
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return time.Duration(n) * time.Second
	}
	return def
}
