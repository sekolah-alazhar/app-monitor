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
		raw, err := content.ReadFile("templates/index.html")
		if err != nil {
			c.String(http.StatusInternalServerError, "template tidak ditemukan")
			return
		}
		html := strings.ReplaceAll(string(raw), versionToken, version)

		// HTML tidak di-cache agar binary baru langsung terpakai.
		c.Header("Cache-Control", "no-cache, must-revalidate")
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
	}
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
