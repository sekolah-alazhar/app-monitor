package api

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"pudin.eu.org/app-monitor/internal/auth"
	"pudin.eu.org/app-monitor/internal/models"
	"pudin.eu.org/app-monitor/internal/websocket"
)

// marshal dipakai untuk payload WebSocket.
func marshal(v any) ([]byte, error) { return json.Marshal(v) }

// Handlers menyatukan dependensi yang dibutuhkan endpoint HTTP.
type Handlers struct {
	DB       *sql.DB
	Hub      *websocket.Hub
	Auth     *auth.Service
	Log      *slog.Logger
	Version  string
	Started  time.Time
	Interval time.Duration
	Retain   time.Duration

	mu      sync.RWMutex
	current models.Snapshot
	hasData atomic.Bool
}

func New(db *sql.DB, hub *websocket.Hub, log *slog.Logger, version string, interval, retain time.Duration) *Handlers {
	return &Handlers{
		DB:       db,
		Hub:      hub,
		Log:      log,
		Version:  version,
		Started:  time.Now(),
		Interval: interval,
		Retain:   retain,
	}
}

// SetSnapshot menyimpan snapshot terbaru untuk /api/summary.
func (h *Handlers) SetSnapshot(s models.Snapshot) {
	h.mu.Lock()
	h.current = s
	h.mu.Unlock()
	h.hasData.Store(true)
}

// Snapshot mengembalikan snapshot terakhir.
func (h *Handlers) Snapshot() (models.Snapshot, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.current, h.hasData.Load()
}
