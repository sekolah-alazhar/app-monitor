package models

import "time"

// Snapshot adalah satu titik pengukuran. Dipakai bersama oleh API, WebSocket,
// dan penyimpanan sehingga angkanya selalu identik di semua tempat.
type Snapshot struct {
	CPUUsage float64 `json:"cpu_usage"`
	CPUCore  int     `json:"cpu_core"`

	RAMTotal uint64  `json:"ram_total"`
	RAMUsed  uint64  `json:"ram_used"`
	RAMUsage float64 `json:"ram_usage"`

	DiskTotal uint64  `json:"disk_total"`
	DiskUsed  uint64  `json:"disk_used"`
	DiskUsage float64 `json:"disk_usage"`

	RXBytes uint64  `json:"rx_bytes"`
	TXBytes uint64  `json:"tx_bytes"`
	RXSpeed float64 `json:"rx_speed"`
	TXSpeed float64 `json:"tx_speed"`

	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`

	Uptime int64 `json:"uptime"`

	// Degraded menandai ada metrik yang gagal dikumpulkan pada snapshot ini.
	Degraded bool `json:"degraded"`

	CollectedAt time.Time `json:"collected_at"`
}

// LogRow adalah satu baris riwayat untuk grafik.
type LogRow struct {
	Time string  `json:"time"`
	CPU  float64 `json:"cpu"`
	RAM  float64 `json:"ram"`
	Disk float64 `json:"disk"`
	RX   float64 `json:"rx"`
	TX   float64 `json:"tx"`
}
