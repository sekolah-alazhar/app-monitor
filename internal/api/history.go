package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"pudin.eu.org/app-monitor/internal/database"
)

// History mengembalikan riwayat untuk grafik.
//
// Query: ?minutes=60 (default 60, maks 1440) &limit=360 (default 360, maks 5000).
// Hasil selalu urut lama → baru agar grafik bergerak ke kanan.
func (h *Handlers) History(c *gin.Context) {
	minutes := clampInt(c.DefaultQuery("minutes", "60"), 1, 1440, 60)
	limit := clampInt(c.DefaultQuery("limit", "360"), 1, 5000, 360)

	since := time.Now().Add(-time.Duration(minutes) * time.Minute)

	rows, err := database.History(c.Request.Context(), h.DB, since, limit)
	if err != nil {
		h.Log.Error("gagal membaca riwayat", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membaca riwayat"})
		return
	}
	c.JSON(http.StatusOK, rows)
}

// clampInt mem-parse angka dengan batas aman.
func clampInt(raw string, min, max, def int) int {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}
