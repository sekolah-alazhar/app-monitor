package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("APP_ADDR", "")
	t.Setenv("APP_INTERVAL", "")
	t.Setenv("APP_RETAIN", "")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load default gagal: %v", err)
	}
	if c.Addr == "" {
		t.Error("Addr kosong")
	}
	if c.Interval < 2*time.Second {
		t.Errorf("interval terlalu kecil: %s", c.Interval)
	}
	if c.Retain < time.Hour {
		t.Errorf("retensi terlalu kecil: %s", c.Retain)
	}
}

func TestLoadRejectsTinyInterval(t *testing.T) {
	t.Setenv("APP_INTERVAL", "500ms")
	if _, err := Load(); err == nil {
		t.Fatal("interval 500ms seharusnya ditolak")
	}
}

func TestLoadRejectsShortRetention(t *testing.T) {
	t.Setenv("APP_INTERVAL", "10s")
	t.Setenv("APP_RETAIN", "10m")
	if _, err := Load(); err == nil {
		t.Fatal("retensi 10m seharusnya ditolak")
	}
}

func TestEnvDurAcceptsSeconds(t *testing.T) {
	t.Setenv("APP_INTERVAL", "30")
	c, err := Load()
	if err != nil {
		t.Fatalf("Load gagal: %v", err)
	}
	if c.Interval != 30*time.Second {
		t.Errorf("interval = %s, mau 30s", c.Interval)
	}
}
