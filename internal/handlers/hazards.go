package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"civil-defense/internal/feeds"
	"civil-defense/internal/models"
)

func (a *App) loadHazards(ctx context.Context) ([]models.HazardItem, []models.HazardItem, []models.WeatherSnapshot, map[string]feeds.FeedState) {
	states := make(map[string]feeds.FeedState)
	for _, name := range []string{"earthquakes", "hotspots", "weather"} {
		states[name] = a.Poller.State(name)
	}
	failed := func(name string) {
		state := states[name]
		state.Status = "error"
		states[name] = state
	}
	quakes := []models.HazardItem{}
	hotspots := []models.HazardItem{}
	weather := []models.WeatherSnapshot{}
	var err error
	if states["earthquakes"].Status != "disabled" {
		quakes, err = a.Store.ListActiveHazards(ctx, "earthquake", 50)
		if err != nil {
			failed("earthquakes")
			quakes = []models.HazardItem{}
		}
	}
	if states["hotspots"].Status != "disabled" {
		hotspots, err = a.Store.ListActiveHazards(ctx, "hotspot", 200)
		if err != nil {
			failed("hotspots")
			hotspots = []models.HazardItem{}
		}
	}
	if states["weather"].Status != "disabled" {
		weather, err = a.Store.ListWeatherSnapshots(ctx)
		if err != nil {
			failed("weather")
			weather = []models.WeatherSnapshot{}
		}
	}
	now := time.Now()
	for i := range weather {
		weather[i].Stale = weatherStale(weather[i].ObservedAt, now)
	}

	return quakes, hotspots, weather, states
}

// HazardsAPI serves cached external hazard telemetry (BMKG/USGS earthquakes,
// NASA FIRMS hotspots, and Open-Meteo weather + air quality snapshots).
func (a *App) HazardsAPI(w http.ResponseWriter, r *http.Request) {
	quakes, hotspots, weather, states := a.loadHazards(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"earthquakes": quakes,
		"hotspots":    hotspots,
		"weather":     weather,
		"meta": map[string]any{
			"feeds":             states,
			"firms_enabled":     states["hotspots"].Status != "disabled",
			"count_earthquakes": len(quakes),
			"count_hotspots":    len(hotspots),
		},
	})
}

// Open-Meteo returns local wall time for Asia/Makassar without an offset.
func weatherStale(observed string, now time.Time) bool {
	t, err := time.ParseInLocation("2006-01-02T15:04", observed, time.FixedZone("WITA", 8*3600))
	return err != nil || now.Sub(t) >= time.Hour || t.After(now.Add(5*time.Minute))
}

// BroadcastReport posts an approved/published report summary to the configured
// public Telegram channel (best-effort, asynchronous, never blocks HTTP).
func (a *App) BroadcastReport(rep *models.Report) {
	if rep == nil || a.Telegram == nil || !a.Telegram.Enabled() {
		return
	}
	target := strings.TrimSpace(a.Cfg.TelegramBroadcastChat)
	if target == "" {
		return
	}
	statusLabel := models.Statuses[rep.Status]
	if statusLabel == "" {
		statusLabel = rep.Status
	}
	loc := rep.LocationName
	if loc == "" {
		loc = rep.Region
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s\n", strings.ToUpper(statusLabel), rep.Title)
	if rep.CategoryName != "" {
		fmt.Fprintf(&b, "Kategori: %s\n", rep.CategoryName)
	}
	if loc != "" {
		fmt.Fprintf(&b, "Lokasi: %s\n", loc)
	}
	if rep.IncidentTime != "" {
		fmt.Fprintf(&b, "Waktu: %s\n", rep.IncidentTime)
	}
	if a.Cfg.AppURL != "" && rep.ID > 0 {
		fmt.Fprintf(&b, "\nDetail & Peta: %s%s/report/%d", a.Cfg.AppURL, a.Cfg.BasePath, rep.ID)
	}
	msg := b.String()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := a.Telegram.SendChannelMessage(ctx, target, msg); err != nil {
			log.Printf("telegram broadcast report %d: %v", rep.ID, err)
		}
	}()
}

// BroadcastHazard posts a critical external hazard (e.g., major or nearby
// earthquake) to the configured public Telegram channel.
func (a *App) BroadcastHazard(item models.HazardItem) {
	if a.Telegram == nil || !a.Telegram.Enabled() {
		return
	}
	target := strings.TrimSpace(a.Cfg.TelegramBroadcastChat)
	if target == "" {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[PERINGATAN %s] %s\n", strings.ToUpper(item.Source), item.Title)
	if item.Summary != "" {
		fmt.Fprintf(&b, "%s\n", item.Summary)
	}
	fmt.Fprintf(&b, "Koordinat: %.3f, %.3f\n", item.Latitude, item.Longitude)
	if a.Cfg.AppURL != "" {
		fmt.Fprintf(&b, "\nPantau peta: %s%s/map", a.Cfg.AppURL, a.Cfg.BasePath)
	}
	msg := b.String()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := a.Telegram.SendChannelMessage(ctx, target, msg); err != nil {
			log.Printf("telegram broadcast hazard %s: %v", item.ID, err)
		}
	}()
}
