package config

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPTrustedProxy(t *testing.T) {
	cfg := Config{
		TrustedProxies: parseTrustedProxies(""),
	}

	t.Run("untrusted peer cannot spoof X-Forwarded-For", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/masuk", nil)
		r.RemoteAddr = "203.0.113.50:43210"
		r.Header.Set("X-Forwarded-For", "198.51.100.7")
		r.Header.Set("X-Real-IP", "198.51.100.8")
		if got := cfg.ClientIP(r); got != "203.0.113.50" {
			t.Fatalf("ClientIP() = %q, want 203.0.113.50", got)
		}
	})

	t.Run("trusted loopback proxy uses rightmost untrusted X-Forwarded-For", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/masuk", nil)
		r.RemoteAddr = "127.0.0.1:55555"
		r.Header.Set("X-Forwarded-For", "1.1.1.1, 198.51.100.9, 127.0.0.1")
		if got := cfg.ClientIP(r); got != "198.51.100.9" {
			t.Fatalf("ClientIP() = %q, want 198.51.100.9", got)
		}
	})

	t.Run("trusted loopback proxy falls back to X-Real-IP", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/masuk", nil)
		r.RemoteAddr = "[::1]:55555"
		r.Header.Set("X-Real-IP", "198.51.100.12")
		if got := cfg.ClientIP(r); got != "198.51.100.12" {
			t.Fatalf("ClientIP() = %q, want 198.51.100.12", got)
		}
	})
}
