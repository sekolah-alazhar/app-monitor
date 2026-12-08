package api

import (
	"net/http/httptest"
	"testing"
)

func TestSameHostOrigin(t *testing.T) {
	cases := []struct {
		name   string
		origin string
		host   string
		want   bool
	}{
		{"tanpa origin", "", "127.0.0.1:8087", true},
		{"host sama", "http://127.0.0.1:8087", "127.0.0.1:8087", true},
		{"host sama https", "https://monitor.contoh.tld", "monitor.contoh.tld", true},
		{"host beda", "https://evil.test", "monitor.contoh.tld", false},
		{"origin rusak", "://rusak", "monitor.contoh.tld", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/ws", nil)
			r.Host = tc.host
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if got := sameHostOrigin(r); got != tc.want {
				t.Errorf("sameHostOrigin = %v, mau %v", got, tc.want)
			}
		})
	}
}

func TestClampInt(t *testing.T) {
	if got := clampInt("60", 1, 1440, 60); got != 60 {
		t.Errorf("clampInt(60) = %d", got)
	}
	if got := clampInt("99999", 1, 1440, 60); got != 1440 {
		t.Errorf("clampInt(99999) = %d, mau 1440", got)
	}
	if got := clampInt("abc", 1, 1440, 60); got != 60 {
		t.Errorf("clampInt(abc) = %d, mau default 60", got)
	}
	if got := clampInt("-5", 1, 1440, 60); got != 1 {
		t.Errorf("clampInt(-5) = %d, mau 1", got)
	}
}
