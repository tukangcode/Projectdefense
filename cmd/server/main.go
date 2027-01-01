package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"

	"civil-defense/internal/auth"
	"civil-defense/internal/config"
	"civil-defense/internal/db"
	"civil-defense/internal/feeds"
	"civil-defense/internal/handlers"
	"civil-defense/internal/push"
	"civil-defense/internal/realtime"
	"civil-defense/internal/store"
	"civil-defense/internal/telegram"
	"civil-defense/internal/web"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		log.Fatalf("upload dir: %v", err)
	}

	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer sqlDB.Close()

	if err := db.Migrate(sqlDB, findMigrationsDir()); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.SeedIfEmpty(ctx, sqlDB, cfg.BootstrapAdminUser, cfg.BootstrapAdminPass); err != nil {
		log.Fatalf("seed: %v", err)
	}

	st := store.New(sqlDB)
	// The Telegram idempotency log only needs to outlive Telegram's retry
	// window; 30 days is generous and keeps the table small.
	if err := st.PruneTelegramUpdates(context.Background(), 30*24*time.Hour); err != nil {
		log.Printf("telegram prune: %v", err)
	}
	hub := realtime.NewHub()
	if v, err := st.GetMapVersion(context.Background()); err == nil {
		hub.SetVersion(v)
	}

	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sm := auth.NewSessionManager(cfg)
	sessStore := auth.NewSQLiteSessionStore(sqlDB, cfg.SessionSecret)
	sm.Store = sessStore
	if err := sessStore.PruneExpired(runCtx); err != nil {
		log.Printf("session prune: %v", err)
	}
	authSvc := &auth.Service{Store: st, Sessions: sm, Cfg: cfg,
		Limiter: auth.NewLoginLimiter(10, 15*time.Minute, 15*time.Minute)}
	tmpl, err := web.Load()
	if err != nil {
		log.Fatalf("templates: %v", err)
	}
	app := &handlers.App{Cfg: cfg, Store: st, Auth: authSvc, Tmpl: tmpl, Hub: hub,
		Submit:        auth.NewLoginLimiter(5, time.Hour, time.Hour),
		Register:      auth.NewLoginLimiter(5, time.Hour, time.Hour),
		Telegram:      telegram.New(cfg.TelegramBotToken),
		TelegramChats: auth.NewLoginLimiter(10, time.Hour, time.Hour)}
	if contact := strings.TrimSpace(os.Getenv("WEB_PUSH_CONTACT")); contact != "" {
		sender, err := push.Open(cfg.DBPath+".vapid", contact)
		if err != nil {
			log.Printf("Web Push disabled: %v", err)
		} else {
			app.PushKey = sender.Public
			go sender.Run(runCtx, sqlDB)
		}
	}
	if cfg.TelegramAPIBase != "" {
		telegram.APIBase = cfg.TelegramAPIBase
	}
	if app.Telegram.Enabled() {
		secretState := "missing"
		if cfg.TelegramWebhookSecret != "" {
			secretState = "set"
		}
		log.Printf("telegram ingest: token configured, webhook secret %s", secretState)
	}

	// External hazard feeds poller (BMKG/USGS earthquakes, Open-Meteo weather+AQI,
	// optional NASA FIRMS Karhutla hotspots). Runs asynchronously so boot stays instant.
	if cfg.HazardsEnabled {
		poller := feeds.NewPoller(st, cfg.NASAFirmsKey)
		poller.OnUpdate = func(reason string) {
			hub.Bump(reason)
		}
		poller.OnNewCritical = app.BroadcastHazard
		app.Poller = poller
		poller.Start(runCtx)
	}

	// TTL auto-expire & expired-session prune ticker (stops cleanly on SIGTERM/SIGINT)
	go func() {
		expireTicker := time.NewTicker(2 * time.Minute)
		pruneTicker := time.NewTicker(10 * time.Minute)
		defer expireTicker.Stop()
		defer pruneTicker.Stop()
		expireOnce := func() {
			n, err := st.ExpireDueReports(runCtx)
			if err != nil {
				if runCtx.Err() == nil {
					log.Printf("expire: %v", err)
				}
			} else if n > 0 {
				log.Printf("auto-expired %d reports", n)
				_, _ = st.BumpMapVersion(runCtx)
				hub.Bump("expire")
			}
		}
		expireOnce()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-expireTicker.C:
				expireOnce()
			case <-pruneTicker.C:
				if err := sessStore.PruneExpired(runCtx); err != nil && runCtx.Err() == nil {
					log.Printf("session prune: %v", err)
				}
			}
		}
	}()

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(sm.LoadAndSave)
	r.Use(authSvc.RequireCSRF)
	// Handlers redirect with root-relative paths (http.Redirect("/masuk")).
	// When the app is mounted under a prefix, every Location they emit must
	// carry it, or the browser lands outside the app.
	if cfg.BasePath != "" {
		web.BasePath = cfg.BasePath
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				next.ServeHTTP(&basePathWriter{ResponseWriter: w, base: cfg.BasePath}, req)
			})
		})
	}

	register := func(r chi.Router) {
		staticDir := filepath.Join("web", "static")
		// Cloudflare (and any other proxy) caches /static for hours. Stamp every
		// asset URL with a fingerprint of the directory so a deploy that changes
		// main.js or the icon sprite is fetched fresh instead of served stale.
		web.AssetVersion = staticFingerprint(staticDir)
		// chi's Route matches by tail but does not rewrite the URL path, so the
		// strip prefix must include the mount prefix for the file servers to see
		// paths relative to their root.
		staticStrip, uploadsStrip := "/static/", "/uploads/"
		if cfg.BasePath != "" {
			staticStrip = cfg.BasePath + staticStrip
			uploadsStrip = cfg.BasePath + uploadsStrip
		}
		r.Handle("/static/*", http.StripPrefix(staticStrip, http.FileServer(http.Dir(staticDir))))
		r.Handle("/uploads/*", http.StripPrefix(uploadsStrip, http.FileServer(http.Dir(cfg.UploadDir))))
		if cfg.LegacyUploadDir != "" {
			if stInfo, err := os.Stat(cfg.LegacyUploadDir); err == nil && stInfo.IsDir() {
				legacyStrip := "/legacy/"
				if cfg.BasePath != "" {
					legacyStrip = cfg.BasePath + legacyStrip
				}
				r.Handle("/legacy/*", http.StripPrefix(legacyStrip, http.FileServer(http.Dir(cfg.LegacyUploadDir))))
			}
		}

	r.Get("/komodos-sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, "web/static/js/komodos-sw.js")
	})
	r.Get("/healthz", app.Healthz)
	r.Get("/", app.Home)
	r.Get("/map", app.MapPage)
	r.Get("/api/map", app.MapAPI)
	r.Get("/api/hazards", app.HazardsAPI)
	r.Get("/api/events", app.MapEvents)
	r.Get("/report/{id}", app.ReportDetail)
	r.Get("/facilities", app.Facilities)
	r.Get("/facility/{id}", app.FacilityDetail)
	r.Get("/emergency", app.Emergency)
	r.Get("/about", app.About)
	r.Get("/donasi", app.Donasi)
	r.Get("/peta", app.DedicatedMapList)
	r.Get("/peta/{slug}", app.DedicatedMapDetail)

	// Public authentication (Sprint C.20). One form for staff and citizens;
	// authorization is decided by role, not by which form you used.
	r.Get("/masuk", app.LoginGet)
	r.Post("/masuk", app.LoginPost)
	r.Get("/daftar", app.RegisterGet)
	r.Post("/daftar", app.RegisterPost)
	r.Post("/keluar", app.LogoutPost)

	// Old bookmarks and links still work: /admin/login is now just the shared
	// login page with a next= that lands staff in the panel.
	r.Get("/admin/login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/masuk?next=%2Fadmin", http.StatusMovedPermanently)
	})
	r.Get("/admin/logout", func(w http.ResponseWriter, r *http.Request) {
		// Legacy GET logout, kept so old bookmarks and links still work. The UI
		// uses POST /keluar (CSRF-protected); this path is a no-op for anyone
		// who is not already signed in.
		app.Auth.Logout(r)
		http.Redirect(w, r, "/masuk?logged_out=1", http.StatusSeeOther)
	})

	// Reporting requires an account. A citizen account is enough; this is the
	// only thing 'warga' can do, and RequireStaff below keeps them out of /admin.
	r.Group(func(pr chi.Router) {
		pr.Use(authSvc.RequireUser)
		pr.Get("/lapor", app.LaporGet)
		pr.Post("/lapor", app.LaporPost)
		pr.Get("/laporan-saya", app.MyReports)
		pr.Get("/laporan-saya/{id}", app.MyReports)
		pr.Post("/laporan-saya/{id}/jawab", app.Reply)
		pr.Get("/notifikasi", app.Notifications)
		pr.Post("/notifikasi/pengaturan", app.AlertPreferences)
		pr.Post("/notifikasi/baca", app.ReadAlert)
		pr.Get("/api/notifikasi", app.AlertCount)
		pr.Post("/api/notifikasi/perangkat", app.PushDevice)
		pr.Get("/profil", app.ProfileGet)
		pr.Post("/profil", app.ProfileSave)
		pr.Post("/profil/avatar", app.ProfileAvatar)
	})

	// Special areas: /gang /risk /eco (+ /{type}/{slug} detail).
	r.Get("/{type:gang|risk|eco}", app.SpecialAreaList)
	r.Get("/{type:gang|risk|eco}/{slug}", app.SpecialAreaDetail)
	// Friendly alias — the "eco" type is Ekonomi, so /ekonomi should not 404.
	r.Get("/ekonomi", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/eco", http.StatusMovedPermanently)
	})

	// Telegram ingest (Sprint C.16). This path is the only CSRF exemption in the
	// app; it authenticates itself with X-Telegram-Bot-Api-Secret-Token, enforces
	// an admin-managed chat allowlist, and requires a typed Latin passphrase
	// before committing a report. See handlers.TelegramWebhook.
	r.Post(config.TelegramWebhookPath, app.TelegramWebhook)

	r.Group(func(ar chi.Router) {
		ar.Use(authSvc.RequireStaff)
		ar.Get("/admin", app.AdminDashboard)
		ar.Get("/admin/reports", app.AdminReports)
		ar.Post("/admin/reports/{id}/timeline", app.AdminActivity)
		ar.Get("/admin/reports/new", app.AdminReportForm)
		ar.Post("/admin/reports/new", app.AdminReportSave)
		ar.Get("/admin/reports/{id}/edit", app.AdminReportForm)
		ar.Post("/admin/reports/{id}", app.AdminReportSave)
		ar.Post("/admin/reports/{id}/delete", app.AdminReportDelete)
		ar.Post("/admin/reports/{id}/approve", app.AdminReportApprove)
		ar.Post("/admin/reports/{id}/reject", app.AdminReportReject)

		ar.Get("/admin/facilities", app.AdminFacilities)
		ar.Get("/admin/facilities/new", app.AdminFacilityForm)
		ar.Post("/admin/facilities/new", app.AdminFacilitySave)
		ar.Get("/admin/facilities/{id}/edit", app.AdminFacilityForm)
		ar.Post("/admin/facilities/{id}", app.AdminFacilitySave)
		ar.Post("/admin/facilities/{id}/delete", app.AdminFacilityDelete)

		ar.Get("/admin/contacts", app.AdminContacts)
		ar.Post("/admin/contacts", app.AdminContactSave)
		ar.Post("/admin/contacts/{id}/delete", app.AdminContactDelete)

		ar.Get("/admin/categories", app.AdminCategories)
		ar.Post("/admin/categories", app.AdminCategorySave)
		ar.Post("/admin/categories/{id}/delete", app.AdminCategoryDelete)

		ar.Get("/admin/zones", app.AdminZones)
		ar.Post("/admin/zones", app.AdminZoneSave)
		ar.Post("/admin/zones/{id}/delete", app.AdminZoneDelete)

		ar.Get("/admin/regions", app.AdminRegions)
		ar.Post("/admin/regions", app.AdminRegionSave)
		ar.Post("/admin/regions/{id}/delete", app.AdminRegionDelete)
		ar.Get("/admin/api/resolve-region", app.AdminResolveRegion)

		ar.Get("/admin/special-areas", app.AdminSpecialAreas)
		ar.Post("/admin/special-areas", app.AdminSpecialAreaSave)
		ar.Post("/admin/special-areas/{id}/delete", app.AdminSpecialAreaDelete)
		ar.Get("/admin/dedicated-maps", app.AdminDedicatedMaps)
		ar.Post("/admin/dedicated-maps", app.AdminDedicatedMapSave)
		ar.Post("/admin/dedicated-maps/{id}/delete", app.AdminDedicatedMapDelete)

		ar.Get("/admin/pages", app.AdminPages)
		ar.Post("/admin/pages", app.AdminPageSave)

		ar.Get("/admin/settings", app.AdminSettingsGet)
		ar.Post("/admin/settings", app.AdminSettingsPost)

		ar.Get("/admin/telegram", app.AdminTelegramGet)

		ar.Group(func(sr chi.Router) {
			sr.Use(authSvc.RequireSuperadmin)
			sr.Post("/admin/telegram", app.AdminTelegramSave)
			sr.Post("/admin/telegram/webhook", app.AdminTelegramWebhook)
			sr.Post("/admin/telegram/test", app.AdminTelegramTest)
			sr.Get("/admin/users", app.AdminUsers)
			sr.Post("/admin/users", app.AdminUserCreate)
			sr.Post("/admin/users/registration", app.AdminRegistrationToggle)
			sr.Post("/admin/users/{id}", app.AdminUserUpdate)
			sr.Post("/admin/users/{id}/toggle", app.AdminUserToggle)
			sr.Post("/admin/users/{id}/delete", app.AdminUserDelete)
		})

		ar.Get("/admin/stats", app.AdminStats)
		ar.Get("/admin/security", app.AdminSecurity)
	})
	}

	if cfg.BasePath != "" {
		r.Route(cfg.BasePath, register)
	} else {
		register(r)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("%s on %s (realtime=sse, db=%s)", cfg.AppName, cfg.HTTPAddr, cfg.DBPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatal(err)
		}
	case <-runCtx.Done():
		log.Printf("shutdown signal received; draining active connections...")
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown: %v", err)
		}
	}
}

func findMigrationsDir() string {
	for _, c := range []string{"migrations", filepath.Join("..", "migrations")} {
		if _, err := os.Stat(filepath.Join(c, "001_init.sql")); err == nil {
			return c
		}
	}
	return "migrations"
}

// basePathWriter prefixes every root-relative Location header with the mount
// prefix. Paths that already carry it, absolute URLs, and protocol-relative
// URLs are left alone. It also preserves http.Flusher and Unwrap so SSE
// streaming works when BASE_PATH is configured.
type basePathWriter struct {
	http.ResponseWriter
	base        string
	wroteHeader bool
}

func (b *basePathWriter) WriteHeader(code int) {
	if b.wroteHeader {
		return
	}
	b.wroteHeader = true
	if loc := b.Header().Get("Location"); strings.HasPrefix(loc, "/") &&
		loc != b.base && !strings.HasPrefix(loc, b.base+"/") && !strings.HasPrefix(loc, "//") {
		b.Header().Set("Location", b.base+loc)
	}
	b.ResponseWriter.WriteHeader(code)
}

func (b *basePathWriter) Write(p []byte) (int, error) {
	if !b.wroteHeader {
		b.WriteHeader(http.StatusOK)
	}
	return b.ResponseWriter.Write(p)
}

func (b *basePathWriter) Flush() {
	if f, ok := b.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (b *basePathWriter) Unwrap() http.ResponseWriter {
	return b.ResponseWriter
}


// staticFingerprint returns a short content hash of the static asset tree. It is
// appended to asset URLs as ?v=... so a proxy that caches /static for hours
// hands out the new file right after a deploy. Unreadable files are skipped
// rather than failing startup; a missing directory yields "".
func staticFingerprint(dir string) string {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil || len(files) == 0 {
		return ""
	}
	sort.Strings(files)

	h := sha256.New()
	for _, path := range files {
		rel, _ := filepath.Rel(dir, path)
		_, _ = io.WriteString(h, rel)
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		_, _ = io.Copy(h, f)
		_ = f.Close()
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}
