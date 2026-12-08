package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"pudin.eu.org/app-monitor/internal/system"
)

// Summary mengembalikan snapshot terakhir dari cache (tanpa query DB).
func (h *Handlers) Summary(c *gin.Context) {
	s, ok := h.Snapshot()
	if !ok {
		// Belum ada koleksi pertama: kirim status agar UI menampilkan
		// "menunggu data", bukan angka nol yang menyesatkan.
		c.JSON(http.StatusOK, gin.H{"ready": false})
		return
	}
	c.JSON(http.StatusOK, s)
}

// Info mengembalikan identitas mesin dan status proses.
func (h *Handlers) Info(c *gin.Context) {
	_, hasData := h.Snapshot()
	c.JSON(http.StatusOK, gin.H{
		"hostname":   system.Hostname(),
		"os":         system.OSVersion(),
		"kernel":     system.Kernel(),
		"arch":       system.Arch(),
		"version":    h.Version,
		"started_at": h.Started.Format(time.RFC3339),
		"app_uptime": int64(time.Since(h.Started).Seconds()),
		"interval":   h.Interval.String(),
		"retain":     h.Retain.String(),
		"clients":    h.Hub.Count(),
		"has_data":   hasData,
	})
}
