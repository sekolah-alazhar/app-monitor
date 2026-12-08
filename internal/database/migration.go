package database

import "database/sql"

// Migrate membuat skema yang dibutuhkan. Idempoten dan aman dijalankan
// pada database v1.0 (kolom lama dipertahankan).
func Migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS server_info (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			hostname   TEXT NOT NULL DEFAULT '',
			os         TEXT NOT NULL DEFAULT '',
			kernel     TEXT NOT NULL DEFAULT '',
			arch       TEXT NOT NULL DEFAULT '',
			version    TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS monitor_logs (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			created_at DATETIME NOT NULL,
			cpu_usage  REAL NOT NULL DEFAULT 0,
			cpu_core   INTEGER NOT NULL DEFAULT 0,
			ram_total  INTEGER NOT NULL DEFAULT 0,
			ram_used   INTEGER NOT NULL DEFAULT 0,
			ram_usage  REAL NOT NULL DEFAULT 0,
			disk_total INTEGER NOT NULL DEFAULT 0,
			disk_used  INTEGER NOT NULL DEFAULT 0,
			disk_usage REAL NOT NULL DEFAULT 0,
			rx_bytes   INTEGER NOT NULL DEFAULT 0,
			tx_bytes   INTEGER NOT NULL DEFAULT 0,
			rx_speed   REAL NOT NULL DEFAULT 0,
			tx_speed   REAL NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_monitor_logs_created_at
		 ON monitor_logs(created_at)`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}
