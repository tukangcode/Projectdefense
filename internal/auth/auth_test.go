package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"civil-defense/internal/auth"
	"civil-defense/internal/config"
	"civil-defense/internal/db"
	"civil-defense/internal/store"
)

// These tests cover the boundary that matters most in this app: a citizen is
// authenticated but not staff. Before Sprint C.20 the only check on /admin was
// "is logged in", which meant any account could read the whole panel. The
// middleware split (RequireUser / RequireStaff / RequireSuperadmin) is what
// closes that, so it gets a real database and real sessions rather than mocks.

type fixture struct {
	svc *auth.Service
	st  *store.Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	// Migrations live at the repo root; tests run with cwd = this package.
	if err := db.Migrate(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := config.Config{
		AppName:       "KCD Test",
		AppEnv:        "development", // keeps the session cookie non-Secure
		SessionSecret: "test-session-secret-not-used-for-real",
	}
	sm := auth.NewSessionManager(cfg)

	return &fixture{
		svc: &auth.Service{
			Store:    store.New(conn),
			Sessions: sm,
			Cfg:      cfg,
			Limiter:  auth.NewLoginLimiter(100, time.Minute, time.Minute),
		},
		st: store.New(conn),
	}
}

// loginAs mints a session cookie the way a successful login would, by running a
// request through LoadAndSave and keeping the Set-Cookie header.
func (f *fixture) loginAs(t *testing.T, userID int64, username, role string) *http.Cookie {
	t.Helper()

	h := f.svc.Sessions.LoadAndSave(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.svc.EstablishSession(r, userID, username, role)
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("no session cookie was issued")
	}
	return cookies[0]
}

// hit runs a request through one middleware and reports the status + Location.
func (f *fixture) hit(t *testing.T, mw func(http.Handler) http.Handler, cookie *http.Cookie, path string) (int, string) {
	t.Helper()

	h := f.svc.Sessions.LoadAndSave(mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Header().Get("Location")
}

func (f *fixture) citizen(t *testing.T, name string) int64 {
	t.Helper()
	hash, err := auth.HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	id, err := f.st.CreateCitizen(context.Background(), name, hash)
	if err != nil {
		t.Fatalf("create citizen: %v", err)
	}
	return id
}

func (f *fixture) staff(t *testing.T, name, role string) int64 {
	t.Helper()
	hash, err := auth.HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	id, err := f.st.CreateUser(context.Background(), name, name+"@kcd.test", hash, name, role, true)
	if err != nil {
		t.Fatalf("create %s: %v", role, err)
	}
	return id
}

// ---------- anonymous ----------

func TestAnonymousIsRedirectedToLogin(t *testing.T) {
	f := newFixture(t)

	for _, tc := range []struct {
		name string
		mw   func(http.Handler) http.Handler
	}{
		{"RequireUser", f.svc.RequireUser},
		{"RequireStaff", f.svc.RequireStaff},
		{"RequireSuperadmin", f.svc.RequireSuperadmin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, loc := f.hit(t, tc.mw, nil, "/admin/reports")
			if code != http.StatusSeeOther {
				t.Fatalf("status = %d, want 303", code)
			}
			if !strings.HasPrefix(loc, "/masuk?next=") {
				t.Fatalf("Location = %q, want a /masuk?next= redirect", loc)
			}
			// the destination must survive the round trip
			if !strings.Contains(loc, "%2Fadmin%2Freports") {
				t.Fatalf("Location = %q, want the original path preserved", loc)
			}
		})
	}
}

// ---------- the core split ----------

func TestCitizenCanReportButNotAdmin(t *testing.T) {
	f := newFixture(t)
	id := f.citizen(t, "siti")
	cookie := f.loginAs(t, id, "siti", "warga")

	code, _ := f.hit(t, f.svc.RequireUser, cookie, "/lapor")
	if code != http.StatusOK {
		t.Fatalf("citizen on /lapor: status = %d, want 200", code)
	}

	code, loc := f.hit(t, f.svc.RequireStaff, cookie, "/admin")
	if code != http.StatusSeeOther {
		t.Fatalf("citizen on /admin: status = %d, want 303", code)
	}
	if loc != "/" {
		t.Fatalf("citizen on /admin: Location = %q, want /", loc)
	}
}

func TestStaffPassesBothGates(t *testing.T) {
	f := newFixture(t)
	adminID := f.staff(t, "petugas", "admin")
	cookie := f.loginAs(t, adminID, "petugas", "admin")

	if code, _ := f.hit(t, f.svc.RequireUser, cookie, "/lapor"); code != http.StatusOK {
		t.Fatalf("admin on /lapor: status = %d, want 200", code)
	}
	if code, _ := f.hit(t, f.svc.RequireStaff, cookie, "/admin"); code != http.StatusOK {
		t.Fatalf("admin on /admin: status = %d, want 200", code)
	}

	// but not the superadmin-only area
	code, loc := f.hit(t, f.svc.RequireSuperadmin, cookie, "/admin/users")
	if code != http.StatusSeeOther || loc != "/admin" {
		t.Fatalf("admin on /admin/users: status = %d, Location = %q, want 303 -> /admin", code, loc)
	}
}

func TestSuperadminReachesUserManagement(t *testing.T) {
	f := newFixture(t)
	id := f.staff(t, "bos", "superadmin")
	cookie := f.loginAs(t, id, "bos", "superadmin")

	if code, _ := f.hit(t, f.svc.RequireSuperadmin, cookie, "/admin/users"); code != http.StatusOK {
		t.Fatalf("superadmin on /admin/users: status = %d, want 200", code)
	}
}

// ---------- the session must follow the database ----------

// A forged or stale cookie must not be able to claim a role it does not have.
// refreshSession re-reads the account, so the database wins over the session.
func TestForgedSessionRoleIsOverriddenByDatabase(t *testing.T) {
	f := newFixture(t)
	id := f.citizen(t, "siti")

	// cookie says superadmin, database says warga
	cookie := f.loginAs(t, id, "siti", "superadmin")

	code, loc := f.hit(t, f.svc.RequireStaff, cookie, "/admin")
	if code != http.StatusSeeOther || loc != "/" {
		t.Fatalf("forged role: status = %d, Location = %q, want 303 -> / (database must win)", code, loc)
	}
}

func TestSuspendedAccountLosesAccessImmediately(t *testing.T) {
	f := newFixture(t)
	id := f.citizen(t, "siti")
	cookie := f.loginAs(t, id, "siti", "warga")

	if code, _ := f.hit(t, f.svc.RequireUser, cookie, "/lapor"); code != http.StatusOK {
		t.Fatalf("before suspension: status = %d, want 200", code)
	}

	if err := f.st.SetUserActive(context.Background(), id, false); err != nil {
		t.Fatalf("suspend: %v", err)
	}

	code, loc := f.hit(t, f.svc.RequireUser, cookie, "/lapor")
	if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/masuk?next=") {
		t.Fatalf("after suspension: status = %d, Location = %q, want a login redirect", code, loc)
	}
}

func TestDeletedAccountLosesAccessImmediately(t *testing.T) {
	f := newFixture(t)
	id := f.citizen(t, "siti")
	cookie := f.loginAs(t, id, "siti", "warga")

	if err := f.st.DeleteUser(context.Background(), id); err != nil {
		t.Fatalf("delete: %v", err)
	}

	code, loc := f.hit(t, f.svc.RequireUser, cookie, "/lapor")
	if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/masuk?next=") {
		t.Fatalf("after deletion: status = %d, Location = %q, want a login redirect", code, loc)
	}
}

func TestDemotedStaffLosesAdminImmediately(t *testing.T) {
	f := newFixture(t)
	id := f.staff(t, "petugas", "admin")
	cookie := f.loginAs(t, id, "petugas", "admin")

	if code, _ := f.hit(t, f.svc.RequireStaff, cookie, "/admin"); code != http.StatusOK {
		t.Fatalf("before demotion: status = %d, want 200", code)
	}

	if _, err := f.st.DB.Exec(`UPDATE users SET role = 'warga' WHERE id = ?`, id); err != nil {
		t.Fatalf("demote: %v", err)
	}

	code, loc := f.hit(t, f.svc.RequireStaff, cookie, "/admin")
	if code != http.StatusSeeOther || loc != "/" {
		t.Fatalf("after demotion: status = %d, Location = %q, want 303 -> /", code, loc)
	}
}

// ---------- registration cannot mint privilege ----------

func TestCreateCitizenIgnoresRoleEscalation(t *testing.T) {
	f := newFixture(t)

	hash, err := auth.HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	id, err := f.st.CreateCitizen(context.Background(), "penyusup", hash)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	u, err := f.st.GetUserByID(context.Background(), id)
	if err != nil || u == nil {
		t.Fatalf("load user: %v", err)
	}
	if u.Role != "warga" {
		t.Fatalf("role = %q, want warga", u.Role)
	}
	if u.Email != "" {
		t.Fatalf("email = %q, want empty (NULL in the database)", u.Email)
	}
}

func TestSQLiteSessionStorePersistsAndHashesTokens(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sessions.db")
	conn, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	s1 := auth.NewSQLiteSessionStore(conn, "secret-one")
	if err := s1.Commit("raw-cookie-token", []byte("payload"), time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Raw token must never be stored verbatim in the database.
	var storedToken string
	if err := conn.QueryRow(`SELECT token FROM sessions LIMIT 1`).Scan(&storedToken); err != nil {
		t.Fatalf("select token: %v", err)
	}
	if storedToken == "raw-cookie-token" {
		t.Fatalf("raw cookie token was stored unhashed in SQLite")
	}

	// A new store instance with the same secret (simulating server restart) finds it.
	s2 := auth.NewSQLiteSessionStore(conn, "secret-one")
	got, found, err := s2.Find("raw-cookie-token")
	if err != nil || !found || string(got) != "payload" {
		t.Fatalf("Find after restart = (%q, %v, %v), want (payload, true, nil)", got, found, err)
	}

	// Rotating SESSION_SECRET invalidates existing sessions.
	sRotated := auth.NewSQLiteSessionStore(conn, "secret-two")
	if _, found, err := sRotated.Find("raw-cookie-token"); err != nil || found {
		t.Fatalf("Find with rotated secret = (found=%v, err=%v), want (false, nil)", found, err)
	}

	// Expired rows are ignored by Find and removed by PruneExpired.
	if err := s2.Commit("expired-token", []byte("old"), time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("commit expired: %v", err)
	}
	if _, found, err := s2.Find("expired-token"); err != nil || found {
		t.Fatalf("Find expired = (found=%v, err=%v), want (false, nil)", found, err)
	}
	if err := s2.PruneExpired(context.Background()); err != nil {
		t.Fatalf("prune: %v", err)
	}
	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("remaining sessions after prune = %d, want 1", count)
	}
}
