package api

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"pudin.eu.org/app-monitor/internal/auth"
	"pudin.eu.org/app-monitor/internal/database"
	"pudin.eu.org/app-monitor/web"
)

// loginLimiter membatasi percobaan login per IP di memori (10 / 5 menit).
type loginLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{hits: make(map[string][]time.Time)}
}

func (l *loginLimiter) allow(ip string) bool {
	const window = 5 * time.Minute
	const max = 10

	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	recent := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if now.Sub(t) < window {
			recent = append(recent, t)
		}
	}
	if len(recent) >= max {
		l.hits[ip] = recent
		return false
	}
	l.hits[ip] = append(recent, now)
	return true
}

var limiter = newLoginLimiter()

// secureCookie menentukan flag Secure berdasarkan koneksi/proxy.
func (h *Handlers) secureCookie(c *gin.Context) bool {
	if c.Request.TLS != nil {
		return true
	}
	return strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

// currentUser mengambil user dari sesi (nil atau error bila tidak ada).
func (h *Handlers) currentUser(c *gin.Context) *database.User {
	u, err := h.Auth.Authenticate(auth.TokenFromRequest(c.Request))
	if err != nil {
		return nil
	}
	return u
}

// OptionalAuth hanya menyimpan user ke context bila sesi valid.
func (h *Handlers) OptionalAuth(c *gin.Context) {
	if u := h.currentUser(c); u != nil {
		c.Set("user", u)
	}
	c.Next()
}

// RequireAuth menolak permintaan tanpa sesi valid.
// HTML diarahkan ke /login, API/WS mendapat 401.
func (h *Handlers) RequireAuth(c *gin.Context) {
	u := h.currentUser(c)
	if u == nil {
		if wantsJSON(c) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sesi tidak valid"})
			return
		}
		c.Redirect(http.StatusSeeOther, "/login")
		c.Abort()
		return
	}
	c.Set("user", u)
	c.Next()
}

// RequirePasswordChanged memaksa ganti password sebelum memakai dashboard.
func (h *Handlers) RequirePasswordChanged(c *gin.Context) {
	u, ok := c.Get("user")
	if !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	usr := u.(*database.User)
	if !usr.MustChangePassword {
		c.Next()
		return
	}
	if wantsJSON(c) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error": "wajib mengganti password terlebih dahulu",
		})
		return
	}
	c.Redirect(http.StatusSeeOther, "/password")
	c.Abort()
}

// LoginPage menampilkan formulir (redirect ke dashboard bila sudah masuk).
func (h *Handlers) LoginPage(c *gin.Context) {
	if u := h.currentUser(c); u != nil {
		if u.MustChangePassword {
			c.Redirect(http.StatusSeeOther, "/password")
			return
		}
		c.Redirect(http.StatusSeeOther, "/")
		return
	}
	h.LoginView(c, "", "")
}

// LoginView merender halaman login dengan pesan error.
func (h *Handlers) LoginView(c *gin.Context, username, errMsg string) {
	html := renderLogin(h.Version, username, errMsg)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", html)
}

// LoginSubmit memproses kredensial.
func (h *Handlers) LoginSubmit(c *gin.Context) {
	ip := c.ClientIP()
	if !limiter.allow(ip) {
		h.LoginView(c, "", "Terlalu banyak percobaan. Coba lagi dalam beberapa menit.")
		return
	}

	username := strings.TrimSpace(c.PostForm("username"))
	password := c.PostForm("password")

	token, mustChange, err := h.Auth.Login(username, password, ip, c.GetHeader("User-Agent"))
	if err != nil {
		msg := "Username atau password salah."
		if errors.Is(err, auth.ErrLocked) {
			msg = "Akun terkunci sementara karena percobaan gagal berulang."
		}
		h.Log.Warn("login gagal", "user", username, "ip", ip, "err", err)
		h.LoginView(c, username, msg)
		return
	}

	auth.SetCookie(c.Writer, token, h.secureCookie(c))
	h.Log.Info("login sukses", "user", username, "ip", ip, "wajib_ganti", mustChange)

	if mustChange {
		c.Redirect(http.StatusSeeOther, "/password")
		return
	}
	c.Redirect(http.StatusSeeOther, "/")
}

// Logout mencabut sesi dan menghapus cookie.
func (h *Handlers) Logout(c *gin.Context) {
	h.Auth.Logout(auth.TokenFromRequest(c.Request))
	auth.ClearCookie(c.Writer, h.secureCookie(c))
	c.Redirect(http.StatusSeeOther, "/login")
}

// PasswordPage menampilkan formulir ganti password.
func (h *Handlers) PasswordPage(c *gin.Context) {
	u := h.currentUser(c)
	if u == nil {
		c.Redirect(http.StatusSeeOther, "/login")
		return
	}
	h.PasswordView(c, u.Username, "")
}

// PasswordView merender halaman ganti password.
func (h *Handlers) PasswordView(c *gin.Context, username, errMsg string) {
	html := renderPassword(h.Version, username, errMsg)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", html)
}

// PasswordSubmit mengganti password lalu memaksa login ulang.
func (h *Handlers) PasswordSubmit(c *gin.Context) {
	u := h.currentUser(c)
	if u == nil {
		c.Redirect(http.StatusSeeOther, "/login")
		return
	}

	oldPw := c.PostForm("old_password")
	newPw := c.PostForm("new_password")
	confirm := c.PostForm("confirm_password")

	if newPw != confirm {
		h.PasswordView(c, u.Username, "Konfirmasi password tidak sama.")
		return
	}

	if err := h.Auth.ChangePassword(u, oldPw, newPw); err != nil {
		h.PasswordView(c, u.Username, err.Error())
		return
	}

	// Semua sesi sudah dicabut; cookie lama tidak berguna.
	auth.ClearCookie(c.Writer, h.secureCookie(c))
	h.Log.Info("password diganti", "user", u.Username, "ip", c.ClientIP())
	c.Redirect(http.StatusSeeOther, "/login?ok=1")
}

// wantsJSON menentukan bentuk respons berdasarkan path & Accept.
func wantsJSON(c *gin.Context) bool {
	if strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/ws" {
		return true
	}
	return strings.Contains(c.GetHeader("Accept"), "application/json")
}

// ---- render helper ----

var (
	renderLogin    = web.LoginHTML
	renderPassword = web.PasswordHTML
)
