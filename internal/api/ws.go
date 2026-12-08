package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	ws "pudin.eu.org/app-monitor/internal/websocket"
)

// upgrader menolak origin asing. Ini mencegah situs lain membuka WebSocket
// ke dashboard (cross-site WebSocket hijacking).
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     sameHostOrigin,
}

// sameHostOrigin mengizinkan koneksi tanpa Origin (klien non-browser) atau
// Origin yang host-nya sama dengan Host permintaan.
func sameHostOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// WS menangani upgrade WebSocket dan mendaftarkan klien ke hub.
func (h *Handlers) WS(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		// Upgrade sudah menulis respons error sendiri (403/400).
		h.Log.Debug("upgrade websocket gagal", "err", err, "ip", c.ClientIP())
		return
	}

	client := &ws.Client{
		Conn: conn,
		Send: make(chan []byte, 8),
	}

	// Kirim snapshot terakhir segera agar klien tidak menunggu satu interval.
	if s, ok := h.Snapshot(); ok {
		if b, err := marshal(s); err == nil {
			select {
			case client.Send <- b:
			default:
			}
		}
	}

	h.Hub.Register <- client

	go client.WritePump()
	go client.ReadPump(func() {
		h.Hub.Unregister <- client
	})
}
