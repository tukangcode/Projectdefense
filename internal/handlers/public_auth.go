package handlers

import (
	"math/rand"
	"net/http"
	"regexp"
	"strings"

	"civil-defense/internal/auth"
	"civil-defense/internal/models"
)

// Public authentication: one login form for everybody (staff and citizens),
// plus self-service citizen registration.
//
// The split that matters is authorization, not authentication: a citizen is a
// real logged-in account, but RequireStaff keeps them out of /admin. See
// internal/auth/auth.go.

var (
	// usernames are lowercase, 3-32 chars, letters/digits/._-
	usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

	// bcrypt silently ignores everything past 72 bytes, so cap the input rather
	// than let two different long passwords hash to the same value.
	maxPasswordBytes = 72
	minPasswordBytes = 8
)

// registrationEnabled (see profile.go) drives the /daftar gate; superadmins
// flip it from Kelola Pengguna. The ceremony (Latin passphrase) is always on,
// and the role stays hardcoded to warga — trusted roles are dashboard-only.

// session key holding the Latin phrase currently shown on the register form.
const sessionPassphrase = "register_passphrase"

// pickPassphrase chooses a random ceremony phrase.
func pickPassphrase() models.Passphrase {
	return models.Passphrases[rand.Intn(len(models.Passphrases))]
}

// normalizePhrase compares typed Latin fairly: case and extra spaces around
// commas and edges do not matter, the words do.
func normalizePhrase(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
	return s
}

// putPassphrase renders a fresh ceremony phrase into the page data and the
// session, so the POST check always matches what was actually shown.
func (a *App) putPassphrase(r *http.Request, d map[string]any) models.Passphrase {
	if shown := a.Auth.Sessions.GetString(r.Context(), sessionPassphrase); shown != "" {
		for _, p := range models.Passphrases {
			if p.Latin == shown {
				d["PassLatin"] = p.Latin
				d["PassTranslation"] = p.Translation
				d["PassTheme"] = p.Theme
				return p
			}
		}
	}
	p := pickPassphrase()
	a.Auth.Sessions.Put(r.Context(), sessionPassphrase, p.Latin)
	d["PassLatin"] = p.Latin
	d["PassTranslation"] = p.Translation
	d["PassTheme"] = p.Theme
	return p
}

// homeFor picks the landing page for a role.
func homeFor(role string) string {
	if models.IsStaffRole(role) {
		return "/admin"
	}
	return "/lapor"
}

// safeNext returns next when it is a same-site path, else fallback.
//
// Anything that could become an absolute URL is rejected: "//evil.com" and
// "/\evil.com" are both treated as protocol-relative by browsers, so they are
// the classic open-redirect payloads. Backslashes and control characters are
// refused outright.
func safeNext(next, fallback string) string {
	if next == "" || len(next) > 512 {
		return fallback
	}
	if !strings.HasPrefix(next, "/") {
		return fallback
	}
	if strings.HasPrefix(next, "//") || strings.HasPrefix(next, `/\`) {
		return fallback
	}
	for _, r := range next {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return fallback
		}
	}
	// A citizen must never be sent to the admin panel by a crafted link.
	if strings.HasPrefix(next, "/admin") {
		return fallback
	}
	return next
}

// ---------- login ----------

func (a *App) LoginGet(w http.ResponseWriter, r *http.Request) {
	next := r.URL.Query().Get("next")
	if a.Auth.IsLoggedIn(r) {
		http.Redirect(w, r, safeNext(next, homeFor(a.Auth.Role(r))), http.StatusSeeOther)
		return
	}
	d := a.base(r, "Masuk")
	d["Next"] = next
	d["Username"] = ""
	d["Error"] = ""
	d["LoggedOut"] = r.URL.Query().Get("logged_out") == "1"
	d["RegistrationOpen"] = a.registrationEnabled(r.Context())
	a.putPassphrase(r, d)
	a.render(w, "page_login.html", d)
}

func (a *App) LoginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	username := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	password := r.FormValue("password")
	next := r.FormValue("next")

	d := a.base(r, "Masuk")
	d["Next"] = next
	d["Username"] = username
	d["RegistrationOpen"] = a.registrationEnabled(r.Context())
	a.putPassphrase(r, d)

	fail := func(code int, msg string) {
		d["Error"] = msg
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(code)
		a.render(w, "page_login.html", d)
	}

	ip := a.clientIP(r)
	if ok, wait := a.Auth.Limiter.Allowed(ip); !ok {
		mins := int(wait.Minutes()) + 1
		a.Store.LogAudit(r.Context(), nil, "LOGIN_BLOCKED_IP", "users", nil, ip, "", ip, r.UserAgent())
		fail(http.StatusTooManyRequests,
			"Terlalu banyak percobaan masuk dari alamat ini. Coba lagi dalam "+itoa(mins)+" menit.")
		return
	}

	if username == "" || password == "" {
		fail(http.StatusBadRequest, "Username dan password wajib diisi.")
		return
	}
	if len(username) > 50 || len(password) > 128 {
		fail(http.StatusBadRequest, "Input terlalu panjang.")
		return
	}

	ok, msg := a.Auth.Login(r.Context(), username, password)
	if !ok {
		a.Auth.Limiter.Fail(ip)
		fail(http.StatusUnauthorized, msg)
		return
	}
	u, _ := a.Store.GetUserByLogin(r.Context(), username)
	if u == nil {
		a.Auth.Limiter.Fail(ip)
		fail(http.StatusUnauthorized, "Login gagal.")
		return
	}
	a.Auth.Limiter.Succeed(ip)
	a.Auth.EstablishSession(r, u.ID, u.Username, u.Role)
	a.Auth.SetFlash(r, "success", "Selamat datang, "+u.Username+".")
	http.Redirect(w, r, safeNext(next, homeFor(u.Role)), http.StatusSeeOther)
}

// ---------- registration ----------

func (a *App) RegisterGet(w http.ResponseWriter, r *http.Request) {
	if !a.registrationEnabled(r.Context()) {
		d := a.base(r, "Pendaftaran Ditutup")
		d["RegistrationClosed"] = true
		a.putPassphrase(r, d)
		a.render(w, "page_register.html", d)
		return
	}
	if a.Auth.IsLoggedIn(r) {
		http.Redirect(w, r, homeFor(a.Auth.Role(r)), http.StatusSeeOther)
		return
	}
	d := a.base(r, "Daftar Akun")
	d["Error"] = ""
	d["Form"] = map[string]string{}
	a.putPassphrase(r, d)
	a.render(w, "page_register.html", d)
}

// RegisterPost creates a citizen account. Citizens can only ever submit
// reports; the role is hardcoded here and never read from the request.
func (a *App) RegisterPost(w http.ResponseWriter, r *http.Request) {
	if !a.registrationEnabled(r.Context()) {
		a.Auth.SetFlash(r, "warning", "Pendaftaran mandiri sedang ditutup. Hubungi admin untuk mendapatkan akun.")
		http.Redirect(w, r, "/masuk", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}

	username := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	password := r.FormValue("password")
	confirm := r.FormValue("password_confirm")

	d := a.base(r, "Daftar Akun")
	d["Form"] = map[string]string{"username": username}
	fail := func(code int, msg string) {
		d["Error"] = msg
		a.Auth.Sessions.Remove(r.Context(), sessionPassphrase)
		a.putPassphrase(r, d) // rotate: every failed attempt gets a fresh phrase
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(code)
		a.render(w, "page_register.html", d)
	}

	// Honeypot: real users never fill a hidden field.
	if strings.TrimSpace(r.FormValue("website")) != "" {
		a.Store.LogAudit(r.Context(), nil, "REGISTER_HONEYPOT", "users", nil, a.clientIP(r), "", a.clientIP(r), r.UserAgent())
		// Look identical to success so the bot does not learn anything.
		http.Redirect(w, r, "/masuk", http.StatusSeeOther)
		return
	}

	ip := a.clientIP(r)
	if a.Register != nil {
		if ok, wait := a.Register.Allowed(ip); !ok {
			mins := int(wait.Minutes()) + 1
			fail(http.StatusTooManyRequests,
				"Terlalu banyak pendaftaran dari alamat ini. Coba lagi dalam "+itoa(mins)+" menit.")
			return
		}
	}

	// Trust ceremony: the typed phrase must match the one shown on the form
	// (kept server-side in the session, never in a hidden field the bot could
	// copy). Comparing normalized, so case and spacing generosity are fine.
	if shown := a.Auth.Sessions.GetString(r.Context(), sessionPassphrase); shown == "" ||
		normalizePhrase(r.FormValue("passphrase")) != normalizePhrase(shown) {
		a.Store.LogAudit(r.Context(), nil, "REGISTER_PASSPHRASE_FAIL", "users", nil,
			a.clientIP(r), "", a.clientIP(r), r.UserAgent())
		fail(http.StatusBadRequest,
			"Kalimat Latin belum sama. Ketik ulang kalimat yang ditampilkan di atas.")
		return
	}

	switch {
	case !usernameRe.MatchString(username):
		fail(http.StatusBadRequest,
			"Username 3-32 karakter, hanya huruf kecil, angka, titik, garis bawah, atau strip.")
		return
	case len(password) < minPasswordBytes:
		fail(http.StatusBadRequest, "Password minimal 8 karakter.")
		return
	case len(password) > maxPasswordBytes:
		fail(http.StatusBadRequest, "Password maksimal 72 karakter.")
		return
	case password != confirm:
		fail(http.StatusBadRequest, "Konfirmasi password tidak sama.")
		return
	case strings.EqualFold(username, password):
		fail(http.StatusBadRequest, "Password tidak boleh sama dengan username.")
		return
	}

	taken, err := a.Store.UsernameTaken(r.Context(), username)
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal memeriksa username. Coba lagi.")
		return
	}
	if taken {
		fail(http.StatusConflict, "Username sudah dipakai. Pilih yang lain.")
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membuat akun. Coba lagi.")
		return
	}
	id, err := a.Store.CreateCitizen(r.Context(), username, hash)
	if err != nil {
		// A race between the check and the insert lands here as a UNIQUE error.
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			fail(http.StatusConflict, "Username sudah dipakai. Pilih yang lain.")
			return
		}
		fail(http.StatusInternalServerError, "Gagal membuat akun. Coba lagi.")
		return
	}

	if a.Register != nil {
		a.Register.Fail(ip) // count successful registrations, not typos
	}
	a.Auth.Sessions.Remove(r.Context(), sessionPassphrase)
	a.Store.LogAudit(r.Context(), &id, "REGISTER", "users", &id, "", username, ip, r.UserAgent())

	// Log the new citizen straight in; there is nothing to verify by email.
	a.Auth.EstablishSession(r, id, username, "warga")
	a.Auth.SetFlash(r, "success", "Akun dibuat. Silakan kirim laporan pertama Anda.")
	http.Redirect(w, r, "/lapor", http.StatusSeeOther)
}

// ---------- logout ----------

// LogoutPost destroys the session. It is POST + CSRF so that a random image tag
// on another site cannot sign people out.
func (a *App) LogoutPost(w http.ResponseWriter, r *http.Request) {
	a.Auth.Logout(r)
	http.Redirect(w, r, "/masuk?logged_out=1", http.StatusSeeOther)
}

// itoa is a tiny helper to avoid importing strconv in every handler file.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
