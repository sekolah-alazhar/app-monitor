package collector

import (
	"log/slog"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"

	"pudin.eu.org/app-monitor/internal/models"
	"pudin.eu.org/app-monitor/internal/system"
)

// Collector menyimpan state antar-pengambilan (counter jaringan) sehingga
// kecepatan dihitung dari selisih waktu nyata, bukan konstanta.
type Collector struct {
	diskPath string
	log      *slog.Logger

	mu      sync.Mutex
	lastAt  time.Time
	lastRX  uint64
	lastTX  uint64
	started bool
}

func New(diskPath string, log *slog.Logger) *Collector {
	return &Collector{diskPath: diskPath, log: log}
}

// Collect mengambil satu snapshot. Kegagalan satu metrik tidak menggagalkan
// keseluruhan: nilainya 0 dan snapshot ditandai degraded.
func (c *Collector) Collect() models.Snapshot {
	now := time.Now()
	s := models.Snapshot{CollectedAt: now}

	// CPU: interval 0 = delta sejak panggilan sebelumnya (tidak memblokir).
	if pct, err := cpu.Percent(0, false); err != nil {
		c.log.Warn("gagal membaca cpu", "err", err)
		s.Degraded = true
	} else if len(pct) > 0 {
		s.CPUUsage = pct[0]
	}
	s.CPUCore = cpuCount()

	if vm, err := mem.VirtualMemory(); err != nil {
		c.log.Warn("gagal membaca memori", "err", err)
		s.Degraded = true
	} else {
		s.RAMTotal = vm.Total
		s.RAMUsed = vm.Used
		s.RAMUsage = vm.UsedPercent
	}

	if du, err := disk.Usage(c.diskPath); err != nil {
		c.log.Warn("gagal membaca disk", "path", c.diskPath, "err", err)
		s.Degraded = true
	} else {
		s.DiskTotal = du.Total
		s.DiskUsed = du.Used
		s.DiskUsage = du.UsedPercent
	}

	if io, err := net.IOCounters(false); err != nil || len(io) == 0 {
		if err != nil {
			c.log.Warn("gagal membaca jaringan", "err", err)
			s.Degraded = true
		}
	} else {
		rx, tx := io[0].BytesRecv, io[0].BytesSent

		c.mu.Lock()
		if c.started && now.After(c.lastAt) {
			elapsed := now.Sub(c.lastAt).Seconds()
			if elapsed > 0 {
				// Selisih negatif (counter reset) dijaga agar tidak underflow.
				if rx >= c.lastRX {
					s.RXSpeed = float64(rx-c.lastRX) / elapsed
				}
				if tx >= c.lastTX {
					s.TXSpeed = float64(tx-c.lastTX) / elapsed
				}
			}
		}
		c.lastRX, c.lastTX, c.lastAt, c.started = rx, tx, now, true
		c.mu.Unlock()

		s.RXBytes, s.TXBytes = rx, tx
	}

	s.Load1, s.Load5, s.Load15 = system.LoadAverage()
	s.Uptime = system.Uptime()

	return s
}

// cpuCount dipisah agar mudah diuji.
func cpuCount() int {
	n, err := cpu.Counts(true)
	if err != nil || n < 1 {
		return 1
	}
	return n
}
