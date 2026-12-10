package database

import (
	"database/sql"
	"time"
)

// User adalah akun yang boleh membuka dashboard.
type User struct {
	ID                 int64
	Username           string
	PasswordHash       string
	MustChangePassword bool
	FailedCount        int
	LockedUntil        time.Time
	LastLoginAt        time.Time
}

// MigrateAuth membuat tabel pengguna dan sesi. Idempoten.
func MigrateAuth(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id                   INTEGER PRIMARY KEY AUTOINCREMENT,
			username             TEXT NOT NULL UNIQUE,
			password_hash        TEXT NOT NULL,
			must_change_password INTEGER NOT NULL DEFAULT 1,
			failed_count         INTEGER NOT NULL DEFAULT 0,
			locked_until         TEXT NOT NULL DEFAULT '',
			last_login_at        TEXT NOT NULL DEFAULT '',
			created_at           TEXT NOT NULL,
			updated_at           TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token_hash TEXT PRIMARY KEY,
			user_id    INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			ip         TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at)`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// CountUsers mengembalikan jumlah akun.
func CountUsers(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser menyimpan akun baru.
func CreateUser(db *sql.DB, username, hash string, mustChange bool) (int64, error) {
	now := time.Now().Format(timeLayout)
	res, err := db.Exec(`
		INSERT INTO users(username, password_hash, must_change_password, created_at, updated_at)
		VALUES(?,?,?,?,?)`, username, hash, boolInt(mustChange), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UserByUsername mengambil akun berdasarkan nama.
func UserByUsername(db *sql.DB, username string) (*User, error) {
	return scanUser(db.QueryRow(`
		SELECT id, username, password_hash, must_change_password,
		       failed_count, locked_until, last_login_at
		FROM users WHERE username = ?`, username))
}

// UserByID mengambil akun berdasarkan id.
func UserByID(db *sql.DB, id int64) (*User, error) {
	return scanUser(db.QueryRow(`
		SELECT id, username, password_hash, must_change_password,
		       failed_count, locked_until, last_login_at
		FROM users WHERE id = ?`, id))
}

func scanUser(row *sql.Row) (*User, error) {
	var (
		u      User
		must   int
		locked string
		last   string
	)
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &must,
		&u.FailedCount, &locked, &last); err != nil {
		return nil, err
	}
	u.MustChangePassword = must != 0
	u.LockedUntil = parseTime(locked)
	u.LastLoginAt = parseTime(last)
	return &u, nil
}

// SetPassword mengganti hash dan status wajib-ganti.
func SetPassword(db *sql.DB, id int64, hash string, mustChange bool) error {
	_, err := db.Exec(`
		UPDATE users SET password_hash = ?, must_change_password = ?,
		                 failed_count = 0, locked_until = '', updated_at = ?
		WHERE id = ?`, hash, boolInt(mustChange), time.Now().Format(timeLayout), id)
	return err
}

// TouchLogin mencatat login sukses dan mereset penghitung gagal.
func TouchLogin(db *sql.DB, id int64) error {
	_, err := db.Exec(`
		UPDATE users SET failed_count = 0, locked_until = '', last_login_at = ?
		WHERE id = ?`, time.Now().Format(timeLayout), id)
	return err
}

// RecordFailure menambah penghitung gagal dan mengunci bila melewati batas.
func RecordFailure(db *sql.DB, id int64, maxAttempts int, lockFor time.Duration) error {
	var n int
	if err := db.QueryRow(`SELECT failed_count FROM users WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	n++
	locked := ""
	if n >= maxAttempts {
		locked = time.Now().Add(lockFor).Format(timeLayout)
		n = 0
	}
	_, err := db.Exec(`
		UPDATE users SET failed_count = ?, locked_until = ?, updated_at = ?
		WHERE id = ?`, n, locked, time.Now().Format(timeLayout), id)
	return err
}

// ---- sesi ----

// CreateSession menyimpan hash token sesi.
func CreateSession(db *sql.DB, tokenHash string, userID int64, expires time.Time, ip, ua string) error {
	_, err := db.Exec(`
		INSERT INTO sessions(token_hash, user_id, created_at, expires_at, ip, user_agent)
		VALUES(?,?,?,?,?,?)`,
		tokenHash, userID, time.Now().Format(timeLayout), expires.Format(timeLayout), ip, ua)
	return err
}

// SessionUser mengembalikan user pemilik sesi yang masih berlaku.
func SessionUser(db *sql.DB, tokenHash string) (*User, error) {
	var userID int64
	var expires string
	err := db.QueryRow(`
		SELECT user_id, expires_at FROM sessions WHERE token_hash = ?`, tokenHash).
		Scan(&userID, &expires)
	if err != nil {
		return nil, err
	}
	if exp := parseTime(expires); !exp.IsZero() && time.Now().After(exp) {
		return nil, sql.ErrNoRows
	}
	return UserByID(db, userID)
}

// DeleteSession mencabut satu sesi.
func DeleteSession(db *sql.DB, tokenHash string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteUserSessions mencabut semua sesi milik user.
func DeleteUserSessions(db *sql.DB, userID int64) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// PurgeExpiredSessions membersihkan sesi kedaluwarsa.
func PurgeExpiredSessions(db *sql.DB) (int64, error) {
	res, err := db.Exec(`DELETE FROM sessions WHERE expires_at < ?`,
		time.Now().Format(timeLayout))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---- util ----

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(timeLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
