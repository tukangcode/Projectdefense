package handlers

import (
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"civil-defense/internal/auth"
	"civil-defense/internal/config"
	"civil-defense/internal/feeds"
	"civil-defense/internal/models"
	"civil-defense/internal/realtime"
	"civil-defense/internal/store"
	"civil-defense/internal/telegram"
	"civil-defense/internal/web"
)

type App struct {
	PushKey string
	Cfg    config.Config
	Store  *store.Store
	Auth   *auth.Service
	Tmpl   *web.Templates
	Hub    *realtime.Hub
	Poller *feeds.Poller
	Submit *auth.LoginLimiter // per-IP throttle for public /lapor submissions
	// Register throttles self-service signups per IP. Reuses LoginLimiter:
	// Fail() counts an event, Allowed() checks the budget.
	Register *auth.LoginLimiter

	// Telegram ingest (Sprint C.16). Telegram may be nil when no token is set;
	// every caller must check Telegram.Enabled() first.
	Telegram      *telegram.Client
	TelegramChats *auth.LoginLimiter // per-chat ingest quota
}

type pageData map[string]any

func (a *App) base(r *http.Request, title string) pageData {
	ft, fm := a.Auth.PopFlash(r)
	p := r.URL.Path
	if a.Cfg.BasePath != "" && strings.HasPrefix(p, a.Cfg.BasePath) {
		p = strings.TrimPrefix(p, a.Cfg.BasePath)
		if p == "" {
			p = "/"
		}
	}
	activeNav := ""
	switch {
	case p == "/":
		activeNav = "home"
	case p == "/map" || strings.HasPrefix(p, "/report/"):
		activeNav = "map"
	case p == "/lapor":
		activeNav = "lapor"
	case p == "/emergency":
		activeNav = "emergency"
	case p == "/facilities" || strings.HasPrefix(p, "/facility/"):
		activeNav = "facilities"
	case p == "/gang" || strings.HasPrefix(p, "/gang/"):
		activeNav = "gang"
	case p == "/risk" || strings.HasPrefix(p, "/risk/"):
		activeNav = "risk"
	case p == "/eco" || strings.HasPrefix(p, "/eco/"):
		activeNav = "eco"
	case p == "/peta" || strings.HasPrefix(p, "/peta/"):
		activeNav = "dedicated-maps"
	case p == "/about":
		activeNav = "about"
	case p == "/donasi":
		activeNav = "donasi"
	}
	avatar := ""
	if id := a.Auth.UserID(r); id != 0 {
		if u, _ := a.Store.GetUserByID(r.Context(), id); u != nil {
			avatar = u.AvatarPath
		}
	}
	return pageData{
		"AppName":           a.siteName(r.Context()),
		"Title":             title,
		"LoggedIn":          a.Auth.IsLoggedIn(r),
		"Username":          a.Auth.Username(r),
		"UserAvatar":        avatar,
		"Role":              a.Auth.Role(r),
		"RoleLabel":         models.RoleLabels[a.Auth.Role(r)],
		"IsStaff":           a.Auth.IsStaff(r),
		"IsCitizen":         a.Auth.IsCitizen(r),
		"FlashType":         ft,
		"FlashMsg":          fm,
		"PollSeconds":       a.Cfg.MapPollSeconds,
		"Regions":           a.Store.ListRegionNames(r.Context()),
		"Statuses":          models.Statuses,
		"StatusOrder":       models.StatusOrder,
		"FacilityTypes":     models.FacilityTypes,
		"EventWindowLabels": models.EventWindowLabels,
		"ActiveNav":         activeNav,
		"CSRFToken":         a.Auth.CSRFToken(r),
		"PendingCount":      a.pendingCount(r),
		"Query":             r.URL.Query(),
	}
}

// SettingSiteName overrides the branded app name everywhere (navbar, page
// titles, landing copy). Absent falls back to APP_NAME from the environment.
const SettingSiteName = "site_name"

// siteName resolves the public display name: admin-editable setting first,
// environment default second.
func (a *App) siteName(ctx context.Context) string {
	if v := strings.TrimSpace(a.Store.GetSetting(ctx, SettingSiteName)); v != "" {
		return v
	}
	return a.Cfg.AppName
}

// pendingCount is the moderation badge shown in the admin sidebar.
func (a *App) pendingCount(r *http.Request) int {
	if !a.Auth.IsLoggedIn(r) || !a.Auth.IsStaff(r) {
		return 0
	}
	n, _ := a.Store.PendingReportCount(r.Context())
	return n
}

func (a *App) notifyMap(reason string) {
	_, _ = a.Store.BumpMapVersion(context.Background())
	if a.Hub != nil {
		a.Hub.Bump(reason)
	}
}

func (a *App) render(w http.ResponseWriter, name string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.Tmpl.Render(w, name, data); err != nil {
		http.Error(w, "template error: "+err.Error(), 500)
	}
}

func (a *App) clientIP(r *http.Request) string {
	return a.Cfg.ClientIP(r)
}

func (a *App) parseFilters(r *http.Request) models.MapFilters {
	q := r.URL.Query()
	f := models.MapFilters{
		Region:        q.Get("region"),
		Status:        q.Get("status"),
		FacilityType:  q.Get("facility_type"),
		IncidentDate:  q.Get("incident_date"),
		EventWindow:   q.Get("event_window"),
		ShowCompleted: q.Get("show_completed") == "1" || q.Get("show_completed") == "on",
	}
	if f.EventWindow == "" {
		// Keep the operational map recent. Historical windows remain selectable.
		f.EventWindow = "24h"
	}
	if f.IncidentDate != "" {
		if len(f.IncidentDate) != 10 {
			f.IncidentDate = ""
		}
	}
	if c := q.Get("category"); c != "" {
		if n, err := strconv.ParseInt(c, 10, 64); err == nil {
			f.CategoryID = n
		}
	}
	if z := q.Get("zone"); z != "" {
		if n, err := strconv.ParseInt(z, 10, 64); err == nil {
			f.ZoneID = n
		}
	}
	if !validRegionName(f.Region, a.Store.ListRegionNames(r.Context())) {
		f.Region = ""
	}
	if !models.ValidStatus(f.Status) {
		f.Status = ""
	}
	if !models.ValidFacilityType(f.FacilityType) {
		f.FacilityType = ""
	}
	if _, ok := models.EventWindows[f.EventWindow]; !ok && f.IncidentDate == "" {
		f.EventWindow = "24h"
	}
	return f
}

func (a *App) Healthz(w http.ResponseWriter, r *http.Request) {
	ver := int64(0)
	if a.Hub != nil {
		ver = a.Hub.Version()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "app": a.Cfg.AppName, "env": a.Cfg.AppEnv,
		"poll_s": a.Cfg.MapPollSeconds, "version": "0.6.0", "map_version": ver, "realtime": "sse",
	})
}

func (a *App) MapEvents(w http.ResponseWriter, r *http.Request) {
	if a.Hub == nil {
		http.Error(w, "sse unavailable", 503)
		return
	}
	a.Hub.ServeSSE(w, r)
}

func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, _ := a.Store.HomeStats(ctx)
	recent, _ := a.Store.RecentReports(ctx, 6)
	cats, _ := a.Store.CategoryStats(ctx)
	quakes, hotspots, weather, states := a.loadHazards(ctx)
	d := a.base(r, "Beranda")
	d["Page"] = "home"
	d["Stats"] = stats
	d["Recent"] = recent
	d["CatStats"] = cats
	d["ShowHazards"] = a.Poller != nil
	labels := map[string]string{
		"pending": "menunggu data", "disabled": "nonaktif",
		"error": "gagal diperbarui", "stale": "data lama",
	}
	d["WeatherNotice"] = labels[states["weather"].Status]
	d["QuakeNotice"] = labels[states["earthquakes"].Status]
	d["HotspotNotice"] = labels[states["hotspots"].Status]
	d["Weather"] = weather
	d["QuakeCount"] = len(quakes)
	d["HotspotCount"] = len(hotspots)
	if states["earthquakes"].Status == "ok" && len(quakes) > 0 {
		d["LatestQuake"] = quakes[0]
	}
	a.putPassphrase(r, d)
	a.render(w, "page_home.html", d)
}

func (a *App) MapPage(w http.ResponseWriter, r *http.Request) {
	cats, _ := a.Store.ListCategories(r.Context(), true)
	zones, _ := a.Store.ListZones(r.Context(), true)
	regions, _ := a.Store.ListRegions(r.Context(), true)
	f := a.parseFilters(r)
	qs, _ := json.Marshal(r.URL.RawQuery)
	d := a.base(r, "Peta Kejadian")
	d["Categories"] = cats
	d["Zones"] = zones
	d["RegionList"] = regions
	d["Filters"] = f
	d["InitialQueryJSON"] = template.JS(qs)
	a.render(w, "map.html", d)
}

func (a *App) MapAPI(w http.ResponseWriter, r *http.Request) {
	f := a.parseFilters(r)
	reports, err := a.Store.MapReports(r.Context(), f)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	facilities, err := a.Store.MapFacilities(r.Context(), f.FacilityType, f.Region)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	zones, _ := a.Store.ListZones(r.Context(), true)
	regions, _ := a.Store.ListRegions(r.Context(), true)
	specialAreas, _ := a.Store.ListSpecialAreas(r.Context(), "", true)
	ver := int64(1)
	if a.Hub != nil {
		ver = a.Hub.Version()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// The public map must not carry the reporter's contact, the moderation note,
	// or the Telegram chat the report came from. Those are staff-only and are
	// shown only in the moderation panel.
	publicReports := make([]models.PublicReport, 0, len(reports))
	for _, rp := range reports {
		publicReports = append(publicReports, models.PublicReportFrom(rp))
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"reports":       publicReports,
		"facilities":    facilities,
		"zones":         zones,
		"regions":       regions,
		"special_areas": specialAreas,
		"meta": map[string]any{
			"region":         f.Region,
			"event_window":   f.EventWindow,
			"poll_seconds":   a.Cfg.MapPollSeconds,
			"show_completed": f.ShowCompleted,
			"map_version":    ver,
			"realtime":       "sse",
		},
	})
}

func validRegionName(name string, allowed []string) bool {
	if name == "" {
		return true
	}
	for _, r := range allowed {
		if r == name {
			return true
		}
	}
	return false
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
