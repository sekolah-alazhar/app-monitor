package database

import (
	"context"
	"database/sql"
	"time"

	"pudin.eu.org/app-monitor/internal/models"
)

// timeLayout dipakai konsisten untuk menyimpan & membandingkan waktu.
const timeLayout = "2006-01-02T15:04:05Z07:00"

// Insert menyimpan satu snapshot.
func Insert(ctx context.Context, db *sql.DB, s models.Snapshot) error {
	_, err := db.ExecContext(ctx, `
		INSERT INTO monitor_logs(
			created_at, cpu_usage, cpu_core,
			ram_total, ram_used, ram_usage,
			disk_total, disk_used, disk_usage,
			rx_bytes, tx_bytes, rx_speed, tx_speed
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		s.CollectedAt.Format(timeLayout),
		s.CPUUsage, s.CPUCore,
		s.RAMTotal, s.RAMUsed, s.RAMUsage,
		s.DiskTotal, s.DiskUsed, s.DiskUsage,
		s.RXBytes, s.TXBytes, s.RXSpeed, s.TXSpeed,
	)
	return err
}

// History mengembalikan riwayat urut lama → baru (siap untuk grafik).
func History(ctx context.Context, db *sql.DB, since time.Time, limit int) ([]models.LogRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT created_at, cpu_usage, ram_usage, disk_usage, rx_speed, tx_speed
		FROM monitor_logs
		WHERE created_at >= ?
		ORDER BY created_at ASC
		LIMIT ?`, since.Format(timeLayout), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.LogRow, 0, limit)
	for rows.Next() {
		var (
			ts            string
			cpu, ram, dsk float64
			rx, tx        float64
		)
		if err := rows.Scan(&ts, &cpu, &ram, &dsk, &rx, &tx); err != nil {
			return nil, err
		}
		out = append(out, models.LogRow{
			Time: ts, CPU: cpu, RAM: ram, Disk: dsk, RX: rx, TX: tx,
		})
	}
	return out, rows.Err()
}

// Cleanup menghapus baris lebih tua dari retensi dan mengembalikan jumlahnya.
func Cleanup(ctx context.Context, db *sql.DB, retain time.Duration) (int64, error) {
	cutoff := time.Now().Add(-retain).Format(timeLayout)
	res, err := db.ExecContext(ctx,
		`DELETE FROM monitor_logs WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Count mengembalikan jumlah baris tersimpan (untuk panel info).
func Count(ctx context.Context, db *sql.DB) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitor_logs`).Scan(&n)
	return n, err
}

// SaveServerInfo mencatat identitas mesin sekali saja.
func SaveServerInfo(db *sql.DB, hostname, osName, kernel, arch, version string) error {
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM server_info`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		// Perbarui versi agar panel info mencerminkan binary yang berjalan.
		_, err := db.Exec(`UPDATE server_info SET version = ? WHERE id = (SELECT MAX(id) FROM server_info)`, version)
		return err
	}
	_, err := db.Exec(`
		INSERT INTO server_info(hostname, os, kernel, arch, version)
		VALUES(?,?,?,?,?)`, hostname, osName, kernel, arch, version)
	return err
}
