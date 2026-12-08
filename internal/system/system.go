package system

import (
	"fmt"
	"os"
	"runtime"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
)

// Hostname mengembalikan nama host, "unknown" bila gagal.
func Hostname() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "unknown"
	}
	return name
}

// OSVersion mengembalikan nama platform yang bisa dibaca manusia.
// Lintas platform: memakai gopsutil, bukan membaca /etc/os-release.
func OSVersion() string {
	info, err := host.Info()
	if err != nil {
		return runtime.GOOS
	}
	platform := titleCase(info.Platform)
	if info.PlatformVersion != "" {
		return fmt.Sprintf("%s %s", platform, info.PlatformVersion)
	}
	if platform != "" {
		return platform
	}
	return runtime.GOOS
}

// titleCase mengubah huruf pertama tiap kata menjadi kapital
// (gopsutil mengembalikan "ubuntu", "windows").
func titleCase(s string) string {
	r := []rune(s)
	upper := true
	for i, c := range r {
		if upper && c >= 'a' && c <= 'z' {
			r[i] = c - 32
		}
		upper = c == ' ' || c == '-' || c == '_'
	}
	return string(r)
}

// Kernel mengembalikan versi kernel (di Windows: build number).
func Kernel() string {
	info, err := host.Info()
	if err != nil || info.KernelVersion == "" {
		return "unknown"
	}
	return info.KernelVersion
}

// Arch mengembalikan arsitektur proses.
func Arch() string { return runtime.GOARCH }

// LoadAverage mengembalikan load 1/5/15 menit.
// Di Windows nilai ini tidak tersedia dan dikembalikan sebagai nol.
func LoadAverage() (float64, float64, float64) {
	avg, err := load.Avg()
	if err != nil || avg == nil {
		return 0, 0, 0
	}
	return avg.Load1, avg.Load5, avg.Load15
}

// Uptime mengembalikan umur sistem dalam detik.
func Uptime() int64 {
	up, err := host.Uptime()
	if err != nil {
		return 0
	}
	return int64(up)
}

// FormatUptime mengubah detik menjadi teks ringkas berbahasa Indonesia.
func FormatUptime(seconds int64) string {
	if seconds <= 0 {
		return "baru saja"
	}
	d := seconds / 86400
	h := (seconds % 86400) / 3600
	m := (seconds % 3600) / 60
	switch {
	case d > 0:
		return fmt.Sprintf("%d hari %d jam %d menit", d, h, m)
	case h > 0:
		return fmt.Sprintf("%d jam %d menit", h, m)
	default:
		return fmt.Sprintf("%d menit", m)
	}
}
