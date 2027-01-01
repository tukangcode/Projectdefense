package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/alexedwards/scs/v2"
	"golang.org/x/crypto/bcrypt"

	"civil-defense/internal/config"
	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

const (
	SessionUserID   = "user_id"
	SessionUsername = "username"
	SessionRole     = "user_role"
	SessionLoginAt  = "login_time"
	FlashKey        = "flash"
)

type Service struct {
	Store    *store.Store
	Sessions *scs.SessionManager
	Cfg      config.Config
	Limiter  *LoginLimiter
}

func NewSessionManager(cfg config.Config) *scs.SessionManager {
	sm := scs.New()
	sm.Lifetime = 2 * time.Hour
	sm.Cookie.Name = "komodos_session"
	sm.Cookie.HttpOnly = true
	sm.Cookie.SameSite = http.SameSiteStrictMode
	sm.Cookie.Secure = !cfg.IsDev()
	sm.Cookie.Persist = true
	if cfg.BasePath != "" {
		sm.Cookie.Path = cfg.BasePath
	}
	return sm
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Service) Login(ctx context.Context, username, password string) (ok bool, msg string) {
	u, err := s.Store.GetUserByLogin(ctx, username)
	if err != nil || u == nil {
		return false, "Username atau password salah."
	}
	if !u.IsActive {
		return false, "Akun Anda telah dinonaktifkan."
	}
	if u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
		rem := int(time.Until(*u.LockedUntil).Minutes()) + 1
		return false, fmt.Sprintf("Akun terkunci. Coba lagi dalam %d menit.", rem)
	}
	if !CheckPassword(u.PasswordHash, password) {
		attempts := u.LoginAttempts + 1
		var locked *string
		msg := "Password salah."
		if attempts >= 5 {
			until := time.Now().UTC().Add(15 * time.Minute).Format("2006-01-02 15:04:05")
			locked = &until
			attempts = 0
			msg = "Terlalu banyak percobaan gagal. Akun terkunci 15 menit."
		} else {
			left := 5 - attempts
			msg = fmt.Sprintf("Password salah. Sisa percobaan: %dx.", left)
		}
		_ = s.Store.UpdateLoginFailure(ctx, u.ID, attempts, locked)
		uid := u.ID
		s.Store.LogAudit(ctx, &uid, "LOGIN_FAILED", "users", &uid, "", "", "", "")
		return false, msg
	}
	_ = s.Store.UpdateLoginSuccess(ctx, u.ID)
	uid := u.ID
	s.Store.LogAudit(ctx, &uid, "LOGIN_SUCCESS", "users", &uid, "", "", "", "")
	return true, "Login berhasil."
}

func (s *Service) EstablishSession(r *http.Request, userID int64, username, role string) {
	s.Sessions.Put(r.Context(), SessionUserID, userID)
	s.Sessions.Put(r.Context(), SessionUsername, username)
	s.Sessions.Put(r.Context(), SessionRole, role)
	s.Sessions.Put(r.Context(), SessionLoginAt, time.Now().Unix())
	_ = s.Sessions.RenewToken(r.Context())
}

func (s *Service) Logout(r *http.Request) {
	if endpoint := s.Sessions.GetString(r.Context(), "push_endpoint"); endpoint != "" {
		_, _ = s.Store.DB.ExecContext(r.Context(), "DELETE FROM push_devices WHERE user_id=? AND endpoint=?", s.UserID(r), endpoint)
	}
	_ = s.Sessions.Destroy(r.Context())
}

func (s *Service) UserID(r *http.Request) int64 {
	return s.Sessions.GetInt64(r.Context(), SessionUserID)
}

func (s *Service) Username(r *http.Request) string {
	return s.Sessions.GetString(r.Context(), SessionUsername)
}

func (s *Service) Role(r *http.Request) string {
	return s.Sessions.GetString(r.Context(), SessionRole)
}

func (s *Service) IsLoggedIn(r *http.Request) bool {
	id := s.UserID(r)
	if id == 0 {
		return false
	}
	loginAt := s.Sessions.GetInt64(r.Context(), SessionLoginAt)
	if loginAt == 0 {
		return false
	}
	return time.Since(time.Unix(loginAt, 0)) < 2*time.Hour
}

func (s *Service) SetFlash(r *http.Request, typ, msg string) {
	s.Sessions.Put(r.Context(), FlashKey, typ+"|"+msg)
}

func (s *Service) PopFlash(r *http.Request) (typ, msg string) {
	raw := s.Sessions.PopString(r.Context(), FlashKey)
	if raw == "" {
		return "", ""
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] == '|' {
			return raw[:i], raw[i+1:]
		}
	}
	return "info", raw
}

// ---------- authorization ----------
//
// Three levels, and they must never be confused:
//
//	RequireUser   any authenticated account, citizen or staff. Gates /lapor.
//	RequireStaff  role admin or superadmin. Gates every /admin route.
//	RequireSuperadmin  role superadmin. Gates user management and Telegram policy.
//
// Before citizen accounts existed, RequireLogin meant "is logged in" and was
// applied to /admin. That is no longer sufficient: a 'warga' account is logged
// in but must never reach the admin panel.

// IsStaff reports whether the session belongs to a panel role (admin,
// superadmin, or moderator).
func (s *Service) IsStaff(r *http.Request) bool {
	return models.IsStaffRole(s.Role(r))
}

// IsCitizen reports whether the session belongs to a citizen account.
func (s *Service) IsCitizen(r *http.Request) bool {
	return s.Role(r) == "warga"
}

// refreshSession re-reads the account behind the session and keeps the session
// honest. Without this, suspending or demoting an account has no effect until
// the 2 hour session expires — the cookie alone decides who you are.
//
// Returns false when the account no longer exists or is suspended; the caller
// then treats the request as anonymous. A database error also denies, because
// failing open here would silently disable every authorization check.
func (s *Service) refreshSession(r *http.Request) bool {
	id := s.UserID(r)
	if id == 0 {
		return false
	}
	u, err := s.Store.GetUserByID(r.Context(), id)
	if err != nil || u == nil || !u.IsActive {
		s.Logout(r)
		return false
	}
	if u.Role != s.Role(r) {
		s.Sessions.Put(r.Context(), SessionRole, u.Role)
	}
	if u.Username != s.Username(r) {
		s.Sessions.Put(r.Context(), SessionUsername, u.Username)
	}
	return true
}

// gate is the shared preamble for the three middlewares: it returns true when
// the request may proceed, and has already redirected the client otherwise.
func (s *Service) gate(w http.ResponseWriter, r *http.Request, want func() bool) bool {
	if !s.IsLoggedIn(r) || !s.refreshSession(r) {
		s.SetFlash(r, "warning", "Silakan masuk terlebih dahulu.")
		http.Redirect(w, r, "/masuk?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return false
	}
	if !want() {
		s.SetFlash(r, "error", "Akses ditolak.")
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return false
	}
	return true
}

// RequireUser allows any logged-in account and sends guests to the login page
// with a next= parameter so they land where they were going.
func (s *Service) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.gate(w, r, func() bool { return true }) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireStaff is the admin gate. A logged-in citizen is bounced to the home
// page rather than the login form — they are authenticated, just not staff.
func (s *Service) RequireStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.gate(w, r, func() bool { return s.IsStaff(r) }) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireSuperadmin narrows further, to user management and policy changes.
func (s *Service) RequireSuperadmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.IsLoggedIn(r) || !s.refreshSession(r) {
			s.SetFlash(r, "warning", "Silakan masuk terlebih dahulu.")
			http.Redirect(w, r, "/masuk?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		if s.Role(r) != "superadmin" {
			s.SetFlash(r, "error", "Akses ditolak.")
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
