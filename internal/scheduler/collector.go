package scheduler

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"time"

	"pudin.eu.org/app-monitor/internal/api"
	"pudin.eu.org/app-monitor/internal/collector"
	"pudin.eu.org/app-monitor/internal/database"
	"pudin.eu.org/app-monitor/internal/websocket"
)

// Runner menjalankan satu loop koleksi: ambil snapshot → simpan → broadcast.
// Satu snapshot dipakai untuk ketiga tujuan sehingga angkanya identik.
type Runner struct {
	Col        *collector.Collector
	DB         *sql.DB
	Hub        *websocket.Hub
	Handlers   *api.Handlers
	Log        *slog.Logger
	Interval   time.Duration
	Retain     time.Duration
	CleanEvery time.Duration
}

// Run berjalan sampai ctx dibatalkan.
func (r *Runner) Run(ctx context.Context) {
	// Koleksi pertama langsung, jangan menunggu satu interval.
	r.tick(ctx)

	collectTicker := time.NewTicker(r.Interval)
	cleanTicker := time.NewTicker(r.CleanEvery)
	defer collectTicker.Stop()
	defer cleanTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-collectTicker.C:
			r.tick(ctx)
		case <-cleanTicker.C:
			r.cleanup(ctx)
		}
	}
}

func (r *Runner) tick(ctx context.Context) {
	snap := r.Col.Collect()

	// Simpan; kegagalan tidak mematikan proses.
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := database.Insert(writeCtx, r.DB, snap)
	cancel()
	if err != nil {
		r.Log.Error("gagal menyimpan snapshot",
			"err", err, "disk_penuh", database.IsNoSpace(err))
	}

	// Cache untuk /api/summary dan payload WebSocket.
	r.Handlers.SetSnapshot(snap)

	if b, err := json.Marshal(snap); err == nil {
		select {
		case r.Hub.Broadcast <- b:
		default:
			// Hub sibuk; lewati frame ini daripada memblokir kolektor.
		}
	}
}

func (r *Runner) cleanup(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	n, err := database.Cleanup(c, r.DB, r.Retain)
	if err != nil {
		r.Log.Error("gagal membersihkan data lama", "err", err)
		return
	}
	total, _ := database.Count(c, r.DB)
	if n > 0 {
		r.Log.Info("data lama dibersihkan",
			"dihapus", n, "tersisa", total, "retensi", r.Retain.String())
	} else {
		r.Log.Debug("pembersihan selesai", "tersisa", total)
	}
}
