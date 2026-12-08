package websocket

import (
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	WriteWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 25 * time.Second
)

// Client adalah satu koneksi WebSocket.
type Client struct {
	Conn *websocket.Conn
	Send chan []byte
}

// Hub mengatur fan-out snapshot ke semua klien.
// Klien lambat diputus agar tidak memblokir pengiriman ke klien lain.
type Hub struct {
	Clients    map[*Client]bool
	Broadcast  chan []byte
	Register   chan *Client
	Unregister chan *Client

	mu  sync.RWMutex
	log *slog.Logger
}

func NewHub(log *slog.Logger) *Hub {
	return &Hub{
		Clients:    make(map[*Client]bool),
		Broadcast:  make(chan []byte, 16),
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		log:        log,
	}
}

// Run menjalankan loop hub sampai channel done ditutup.
func (h *Hub) Run(done <-chan struct{}) {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			h.mu.Lock()
			for c := range h.Clients {
				close(c.Send)
				delete(h.Clients, c)
			}
			h.mu.Unlock()
			return

		case c := <-h.Register:
			h.mu.Lock()
			h.Clients[c] = true
			h.mu.Unlock()
			h.log.Debug("klien tersambung", "total", h.Count())

		case c := <-h.Unregister:
			h.mu.Lock()
			if _, ok := h.Clients[c]; ok {
				delete(h.Clients, c)
				close(c.Send)
			}
			h.mu.Unlock()
			h.log.Debug("klien terputus", "total", h.Count())

		case msg := <-h.Broadcast:
			h.mu.Lock()
			for c := range h.Clients {
				select {
				case c.Send <- msg:
				default:
					close(c.Send)
					delete(h.Clients, c)
				}
			}
			h.mu.Unlock()

		case <-ticker.C:
			h.mu.RLock()
			for c := range h.Clients {
				c.Conn.SetWriteDeadline(time.Now().Add(WriteWait))
				if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					go func(cl *Client) { h.Unregister <- cl }(c)
				}
			}
			h.mu.RUnlock()
		}
	}
}

// Count mengembalikan jumlah klien aktif.
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.Clients)
}

// WritePump mengirim pesan dari channel ke koneksi.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(WriteWait))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(WriteWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// ReadPump menunggu pesan/penutupan klien dan memperbarui deadline.
func (c *Client) ReadPump(onClose func()) {
	defer func() {
		onClose()
		c.Conn.Close()
	}()

	c.Conn.SetReadLimit(4096)
	c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		if _, _, err := c.Conn.ReadMessage(); err != nil {
			return
		}
		c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	}
}
