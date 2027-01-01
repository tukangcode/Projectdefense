package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

// SessionCSRF is the session key holding the per-session CSRF token.
const SessionCSRF = "csrf_token"

// CSRFToken returns the session's CSRF token, creating one on first use.
// Templates render it into a hidden field; RequireCSRF validates it.
func (s *Service) CSRFToken(r *http.Request) string {
	if tok := s.Sessions.GetString(r.Context(), SessionCSRF); tok != "" {
		return tok
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	tok := hex.EncodeToString(b)
	s.Sessions.Put(r.Context(), SessionCSRF, tok)
	return tok
}

// csrfExemptPaths are the only paths allowed to skip CSRF validation. Each one
// is a machine-to-machine endpoint that authenticates itself by another means
// and never acts on behalf of a browser session.
//
// Keep this list tiny and explicit. Anything added here is reachable by a
// cross-site POST.
var csrfExemptPaths = map[string]bool{
	"/telegram/webhook": true, // authenticated by X-Telegram-Bot-Api-Secret-Token
}

// csrfExempt reports whether a request path may skip CSRF validation. The app
// can be mounted under a base path ("/kcd/telegram/webhook"), so the exempt
// paths are matched as a suffix: a prefixed mount must not disable the
// machine-to-machine endpoints.
func csrfExempt(path string) bool {
	if csrfExemptPaths[path] {
		return true
	}
	for p := range csrfExemptPaths {
		if strings.HasSuffix(path, p) {
			return true
		}
	}
	return false
}

// maxCSRFBody bounds non-exempt state-changing request bodies so an attacker
// cannot exhaust server memory during CSRF form parsing.
const maxCSRFBody = 8 << 20

// RequireCSRF rejects state-changing requests (POST/PUT/PATCH/DELETE) whose
// token does not match the session token. Safe methods pass through.
//
// The token is read from the X-CSRF-Token header when present, otherwise from
// the csrf_token form field (urlencoded or multipart).
func (s *Service) RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			next.ServeHTTP(w, r)
			return
		}

		if csrfExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxCSRFBody)

		want := s.Sessions.GetString(r.Context(), SessionCSRF)
		got := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))

		if got == "" {
			// Parsing here is safe: handlers call ParseForm/ParseMultipartForm
			// again and both are idempotent (the body is cached).
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				_ = r.ParseMultipartForm(maxCSRFBody)
			} else {
				_ = r.ParseForm()
			}
			got = strings.TrimSpace(r.FormValue("csrf_token"))
		}

		if want == "" || got == "" ||
			subtle.ConstantTimeCompare([]byte(want), []byte(got)) != 1 {
			s.Store.LogAudit(r.Context(), nil, "CSRF_REJECTED", "http", nil, r.URL.Path, "", s.Cfg.ClientIP(r), r.UserAgent())
			homeURL := s.Cfg.BasePath + "/"
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="id"><head><meta charset="utf-8">` +
				`<title>403</title><link href="https://cdn.jsdelivr.net/npm/bootstrap@5.3.2/dist/css/bootstrap.min.css" rel="stylesheet"></head>` +
				`<body class="p-5"><div class="container"><h1 class="h4">Sesi tidak valid (CSRF)</h1>` +
				`<p class="text-muted">Token keamanan tidak cocok atau sesi kedaluwarsa. Muat ulang halaman lalu coba lagi.</p>` +
				`<a class="btn btn-dark btn-sm" href="` + homeURL + `">Kembali ke beranda</a></div></body></html>`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
