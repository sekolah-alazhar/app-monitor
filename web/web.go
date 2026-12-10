// Package web menyimpan aset UI yang ditanam ke dalam binary.
// Karena embed hanya bisa menjangkau file di dalam direktorinya, paket ini
// berada tepat di folder web/ sehingga templates/ dan static/ ikut terbawa.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed templates/*.html static
var content embed.FS

const versionToken = "__ASSET_VERSION__"

// Index menampilkan dashboard dari template yang ditanam.
// Token versi diganti agar aset tidak tersangkut cache saat binary diperbarui.
func Index(version string) gin.HandlerFunc {
	return func(c *gin.Context) {
		html, err := render("templates/index.html", version, nil)
		if err != nil {
			c.String(http.StatusInternalServerError, "template tidak ditemukan")
			return
		}
		c.Header("Cache-Control", "no-cache, must-revalidate")
		c.Data(http.StatusOK, "text/html; charset=utf-8", html)
	}
}

// LoginPage menampilkan formulir masuk. errMsg & username disisipkan ke template.
func LoginPage(version, username, errMsg string) gin.HandlerFunc {
	return func(c *gin.Context) {
		html, err := render("templates/login.html", version, map[string]string{
			"__ERROR__":    alertBox(errMsg),
			"__USERNAME__": htmlEscape(username),
		})
		if err != nil {
			c.String(http.StatusInternalServerError, "template tidak ditemukan")
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/html; charset=utf-8", html)
	}
}

// PasswordPage menampilkan formulir wajib ganti password.
func PasswordPage(version, username, errMsg string) gin.HandlerFunc {
	return func(c *gin.Context) {
		html, err := render("templates/password.html", version, map[string]string{
			"__ERROR__":    alertBox(errMsg),
			"__USERNAME__": htmlEscape(username),
		})
		if err != nil {
			c.String(http.StatusInternalServerError, "template tidak ditemukan")
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusOK, "text/html; charset=utf-8", html)
	}
}

// LoginHTML merender halaman login menjadi bytes (dipakai paket api).
func LoginHTML(version, username, errMsg string) []byte {
	b, _ := render("templates/login.html", version, map[string]string{
		"__ERROR__":    alertBox(errMsg),
		"__USERNAME__": htmlEscape(username),
	})
	return b
}

// PasswordHTML merender halaman ganti password.
func PasswordHTML(version, username, errMsg string) []byte {
	b, _ := render("templates/password.html", version, map[string]string{
		"__ERROR__":    alertBox(errMsg),
		"__USERNAME__": htmlEscape(username),
	})
	return b
}

// render membaca template dari embed lalu mengganti penanda.
func render(name, version string, extra map[string]string) ([]byte, error) {
	raw, err := content.ReadFile(name)
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(string(raw), versionToken, version)
	for k, v := range extra {
		s = strings.ReplaceAll(s, k, v)
	}
	return []byte(s), nil
}

// alertBox membuat kotak error; kosong bila tidak ada pesan.
func alertBox(msg string) string {
	if msg == "" {
		return ""
	}
	return `<div class="alert alert-err" role="alert">` + htmlEscape(msg) + `</div>`
}

// htmlEscape meng-escape lima karakter berbahaya.
func htmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return r.Replace(s)
}

// Static mengembalikan handler aset dengan cache panjang untuk berkas statis.
func Static() gin.HandlerFunc {
	sub, err := fs.Sub(content, "static")
	if err != nil {
		panic("aset static tidak ditemukan: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(sub))

	return func(c *gin.Context) {
		p := strings.TrimPrefix(c.Request.URL.Path, "/static")
		if p == "" {
			p = "/"
		}
		c.Request.URL.Path = p
		// URL aset memuat ?v=<versi>, jadi aman di-cache lama.
		c.Header("Cache-Control", "public, max-age=604800, immutable")
		fileServer.ServeHTTP(c.Writer, c.Request)
	}
}
