package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pudin.eu.org/app-monitor/internal/database"
)

const (
	// BcryptCost 12: mahal untuk brute force, masih < 300 ms di server ini.
	BcryptCost     = 12
	SessionTTL     = 12 * time.Hour
	CookieName     = "appmon_session"
	MaxAttempts    = 5
	LockDuration   = 15 * time.Minute
	minPasswordLen = 12
)

var (
	ErrInvalidCredentials = errors.New("username atau password salah")
	ErrLocked             = errors.New("akun terkunci sementara, coba lagi nanti")
	ErrWeakPassword       = fmt.Errorf("password minimal %d karakter, harus ada huruf besar, huruf kecil, dan angka", minPasswordLen)
	reUpper               = regexp.MustCompile(`[A-Z]`)
	reLower               = regexp.MustCompile(`[a-z]`)
	reDigit               = regexp.MustCompile(`[0-9]`)
)

// Service menangani autentikasi berbasis sesi.
type Service struct {
	DB *sql.DB
}

func New(db *sql.DB) *Service { return &Service{DB: db} }

// SeedAdmin membuat akun admin default bila belum ada akun sama sekali.
// Mengembalikan password plaintext hanya saat akun baru dibuat.
func (s *Service) SeedAdmin(username string) (password string, created bool, err error) {
	n, err := database.CountUsers(s.DB)
	if err != nil {
		return "", false, err
	}
	if n > 0 {
		return "", false, nil
	}

	pw, err := RandomPassword(16)
	if err != nil {
		return "", false, err
	}
	hash, err := Hash(pw)
	if err != nil {
		return "", false, err
	}
	if _, err := database.CreateUser(s.DB, username, hash, true); err != nil {
		return "", false, err
	}
	return pw, true, nil
}

// ResetAdmin memaksa password admin kembali ke nilai baru dan wajib ganti lagi.
func (s *Service) ResetAdmin(username string) (string, error) {
	u, err := database.UserByUsername(s.DB, username)
	if err != nil {
		pw, err := RandomPassword(16)
		if err != nil {
			return "", err
		}
		hash, err := Hash(pw)
		if err != nil {
			return "", err
		}
		if _, err := database.CreateUser(s.DB, username, hash, true); err != nil {
			return "", err
		}
		return pw, nil
	}

	pw, err := RandomPassword(16)
	if err != nil {
		return "", err
	}
	hash, err := Hash(pw)
	if err != nil {
		return "", err
	}
	if err := database.SetPassword(s.DB, u.ID, hash, true); err != nil {
		return "", err
	}
	if err := database.DeleteUserSessions(s.DB, u.ID); err != nil {
		return "", err
	}
	return pw, nil
}

// Login memverifikasi kredensial dan mengembalikan token sesi.
func (s *Service) Login(username, password, ip, ua string) (token string, mustChange bool, err error) {
	u, err := database.UserByUsername(s.DB, strings.TrimSpace(username))
	if err != nil {
		// Waktu hash dummy: menyamakan respons untuk user tidak dikenal.
		Hash("dummy-password-for-timing")
		return "", false, ErrInvalidCredentials
	}

	if !u.LockedUntil.IsZero() && time.Now().Before(u.LockedUntil) {
		return "", false, ErrLocked
	}

	if err := Verify(u.PasswordHash, password); err != nil {
		_ = database.RecordFailure(s.DB, u.ID, MaxAttempts, LockDuration)
		return "", false, ErrInvalidCredentials
	}

	_ = database.TouchLogin(s.DB, u.ID)

	raw, hash, err := newToken()
	if err != nil {
		return "", false, err
	}
	if err := database.CreateSession(s.DB, hash, u.ID, time.Now().Add(SessionTTL), ip, ua); err != nil {
		return "", false, err
	}
	return raw, u.MustChangePassword, nil
}

// Authenticate memvalidasi token sesi menjadi user.
func (s *Service) Authenticate(token string) (*database.User, error) {
	if token == "" {
		return nil, sql.ErrNoRows
	}
	return database.SessionUser(s.DB, hashToken(token))
}

// Logout mencabut sesi.
func (s *Service) Logout(token string) {
	if token == "" {
		return
	}
	_ = database.DeleteSession(s.DB, hashToken(token))
}

// ChangePassword mengganti password user lalu mencabut semua sesinya.
func (s *Service) ChangePassword(u *database.User, oldPassword, newPassword string) error {
	if err := Verify(u.PasswordHash, oldPassword); err != nil {
		return errors.New("password lama salah")
	}
	if err := ValidatePassword(newPassword); err != nil {
		return err
	}
	if newPassword == oldPassword {
		return errors.New("password baru tidak boleh sama dengan yang lama")
	}
	hash, err := Hash(newPassword)
	if err != nil {
		return err
	}
	if err := database.SetPassword(s.DB, u.ID, hash, false); err != nil {
		return err
	}
	return database.DeleteUserSessions(s.DB, u.ID)
}

// ---- primitif ----

// Hash membuat bcrypt hash dengan cost tetap.
func Hash(password string) (string, error) {
	if len(password) > 72 {
		return "", errors.New("password terlalu panjang (maksimal 72 byte)")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Verify membandingkan password dengan hash.
func Verify(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

// ValidatePassword menegakkan kebijakan minimum.
func ValidatePassword(pw string) error {
	if len(pw) < minPasswordLen {
		return ErrWeakPassword
	}
	if !reUpper.MatchString(pw) || !reLower.MatchString(pw) || !reDigit.MatchString(pw) {
		return ErrWeakPassword
	}
	return nil
}

// RandomPassword membuat password acak yang memenuhi kebijakan.
func RandomPassword(n int) (string, error) {
	const upper = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	const lower = "abcdefghijkmnopqrstuvwxyz"
	const digit = "23456789"
	// Simbol dipilih yang aman di form-urlencoded, shell, dan URL:
	// hindari + % & # karena berubah arti saat di-encode/di-copy.
	const symbol = "!@^*-_="
	sets := []string{upper, lower, digit, symbol}

	out := make([]byte, 0, n)
	// Satu karakter dari tiap set agar selalu memenuhi kebijakan.
	for _, s := range sets {
		ch, err := pick(s)
		if err != nil {
			return "", err
		}
		out = append(out, ch)
	}
	all := upper + lower + digit + symbol
	for len(out) < n {
		ch, err := pick(all)
		if err != nil {
			return "", err
		}
		out = append(out, ch)
	}
	// Acak posisi supaya tidak selalu berpola.
	for i := len(out) - 1; i > 0; i-- {
		j, err := randInt(i + 1)
		if err != nil {
			return "", err
		}
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

func pick(set string) (byte, error) {
	i, err := randInt(len(set))
	if err != nil {
		return 0, err
	}
	return set[i], nil
}

func randInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

// newToken membuat token 256-bit dan hash SHA-256-nya.
func newToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = hex.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ConstantTimeEqual membandingkan dua string tanpa bocor waktu.
func ConstantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// ---- cookie ----

// SetCookie memasang cookie sesi.
func SetCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(SessionTTL.Seconds()),
	})
}

// ClearCookie menghapus cookie sesi.
func ClearCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// TokenFromRequest membaca token dari cookie.
func TokenFromRequest(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
