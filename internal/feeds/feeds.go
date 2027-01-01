// Package feeds polls official external hazard and weather sources (BMKG/USGS
// earthquakes, Open-Meteo weather & PM2.5 air quality, and optional NASA FIRMS
// fire hotspots) and caches them in SQLite separately from citizen reports.
package feeds

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"civil-defense/internal/models"
	"civil-defense/internal/store"
)

const (
	defaultBMKGRecentURL = "https://data.bmkg.go.id/DataMKG/TEWS/gempaterkini.json"
	defaultBMKGFeltURL   = "https://data.bmkg.go.id/DataMKG/TEWS/gempadirasakan.json"
	defaultUSGSURL       = "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson"
	defaultOMForecastURL = "https://api.open-meteo.com/v1/forecast"
	defaultOMAQIURL      = "https://air-quality-api.open-meteo.com/v1/air-quality"
	defaultFIRMSBaseURL  = "https://firms.modaps.eosdis.nasa.gov/api/area/csv"

	// Kaltim reference point (Tenggarong) for distance & severity calculation.
	refLat = -0.415
	refLng = 116.989

	// East Kalimantan bounding box for NASA FIRMS (west,south,east,north).
	kaltimFIRMSBBox = "114.5,-2.5,119.5,2.5"

	maxFeedBytes = 4 << 20
)

type Station struct {
	Key  string
	Name string
	Lat  float64
	Lng  float64
}

var DefaultStations = []Station{
	{Key: "tenggarong", Name: "Tenggarong", Lat: -0.415, Lng: 116.989},
	{Key: "samarinda", Name: "Samarinda", Lat: -0.502, Lng: 117.153},
}

// Poller periodically refreshes external hazard & weather caches.
type Poller struct {
	healthMu sync.RWMutex
	health   map[string]FeedState

	Store *store.Store
	HTTP  *http.Client

	BMKGRecentURL string
	BMKGFeltURL   string
	USGSURL       string
	OMForecastURL string
	OMAQIURL      string
	FIRMSBaseURL  string
	NASAFirmsKey  string
	Stations      []Station

	// OnUpdate runs when new/updated hazard records are persisted (e.g. SSE bump).
	OnUpdate func(reason string)
	// OnNewCritical runs once for each newly observed critical earthquake (e.g. Telegram channel alert).
	OnNewCritical func(item models.HazardItem)
}

// FeedState tracks polling independently of the number of events returned.
type FeedState struct {
	Status      string `json:"status"`
	LastSuccess string `json:"last_success,omitempty"`
}

func (p *Poller) record(name string, ok bool) {
	p.healthMu.Lock()
	defer p.healthMu.Unlock()
	if p.health == nil {
		p.health = make(map[string]FeedState)
	}
	state := p.health[name]
	state.Status = "error"
	if ok {
		state.Status = "ok"
		state.LastSuccess = time.Now().UTC().Format(time.RFC3339)
	}
	p.health[name] = state
}

func (p *Poller) State(name string) FeedState {
	if p == nil || (name == "hotspots" && p.NASAFirmsKey == "") {
		return FeedState{Status: "disabled"}
	}
	p.healthMu.RLock()
	state, exists := p.health[name]
	p.healthMu.RUnlock()
	if !exists {
		return FeedState{Status: "pending"}
	}
	// Allow two normal polling cycles plus a margin for slow providers.
	window := map[string]time.Duration{"earthquakes": 12, "hotspots": 35, "weather": 45}
	last, err := time.Parse(time.RFC3339, state.LastSuccess)
	if state.Status == "ok" && (err != nil || time.Since(last) > window[name]*time.Minute) {
		state.Status = "stale"
	}
	return state
}

func NewPoller(st *store.Store, firmsKey string) *Poller {
	return &Poller{
		Store: st,
		HTTP: &http.Client{
			Timeout: 15 * time.Second,
		},
		BMKGRecentURL: defaultBMKGRecentURL,
		BMKGFeltURL:   defaultBMKGFeltURL,
		USGSURL:       defaultUSGSURL,
		OMForecastURL: defaultOMForecastURL,
		OMAQIURL:      defaultOMAQIURL,
		FIRMSBaseURL:  defaultFIRMSBaseURL,
		NASAFirmsKey:  strings.TrimSpace(firmsKey),
		Stations:      DefaultStations,
	}
}

// Start runs an initial asynchronous sync and then polls on fixed intervals
// until ctx is cancelled.
func (p *Poller) Start(ctx context.Context) {
	go func() {
		// Initial fetch shortly after boot so startup is never blocked.
		p.syncAll(ctx, false)

		quakeTick := time.NewTicker(5 * time.Minute)
		weatherTick := time.NewTicker(20 * time.Minute)
		hotspotTick := time.NewTicker(15 * time.Minute)
		pruneTick := time.NewTicker(30 * time.Minute)
		defer quakeTick.Stop()
		defer weatherTick.Stop()
		defer hotspotTick.Stop()
		defer pruneTick.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-quakeTick.C:
				p.syncEarthquakes(ctx, true)
			case <-weatherTick.C:
				p.syncWeather(ctx)
			case <-hotspotTick.C:
				if p.NASAFirmsKey != "" {
					p.syncHotspots(ctx)
				}
			case <-pruneTick.C:
				if n, err := p.Store.PruneExpiredHazards(ctx); err != nil && ctx.Err() == nil {
					log.Printf("feeds: prune hazards: %v", err)
				} else if n > 0 && p.OnUpdate != nil {
					p.OnUpdate("hazards_prune")
				}
			}
		}
	}()
}

func (p *Poller) syncAll(ctx context.Context, emitAlerts bool) {
	p.syncEarthquakes(ctx, emitAlerts)
	p.syncWeather(ctx)
	if p.NASAFirmsKey != "" {
		p.syncHotspots(ctx)
	}
}

func (p *Poller) syncEarthquakes(ctx context.Context, emitAlerts bool) {
	items, src, err := p.FetchEarthquakes(ctx)
	if err != nil {
		p.record("earthquakes", false)
		if ctx.Err() == nil {
			log.Printf("feeds: earthquakes (%s): %v", src, err)
		}
		return
	}
	inserted, err := p.Store.UpsertHazardItems(ctx, items)
	p.record("earthquakes", err == nil)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("feeds: save earthquakes: %v", err)
		}
		return
	}
	if len(inserted) > 0 {
		if p.OnUpdate != nil {
			p.OnUpdate("hazards_quake")
		}
		if emitAlerts && p.OnNewCritical != nil {
			for _, it := range inserted {
				if it.Severity == "critical" {
					p.OnNewCritical(it)
				}
			}
		}
	}
}

func (p *Poller) syncWeather(ctx context.Context) {
	stations := p.Stations
	if len(stations) == 0 {
		stations = DefaultStations
	}
	updated := 0
	for _, st := range stations {
		snap, err := p.FetchWeather(ctx, st)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("feeds: weather %s: %v", st.Key, err)
			}
			continue
		}
		if err := p.Store.UpsertWeatherSnapshot(ctx, snap); err != nil {
			if ctx.Err() == nil {
				log.Printf("feeds: save weather %s: %v", st.Key, err)
			}
			continue
		}
		updated++
	}
	p.record("weather", updated == len(stations))
	if updated > 0 && p.OnUpdate != nil {
		p.OnUpdate("hazards_weather")
	}
}

func (p *Poller) syncHotspots(ctx context.Context) {
	items, err := p.FetchHotspots(ctx)
	if err != nil {
		p.record("hotspots", false)
		if ctx.Err() == nil {
			log.Printf("feeds: nasa firms hotspots: %v", err)
		}
		return
	}
	inserted, err := p.Store.UpsertHazardItems(ctx, items)
	p.record("hotspots", err == nil)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("feeds: save hotspots: %v", err)
		}
		return
	}
	if len(inserted) > 0 && p.OnUpdate != nil {
		p.OnUpdate("hazards_hotspot")
	}
}

func (p *Poller) getBytes(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Komodos-CivilDefense/1.0 (+https://komodos.defense)")
	req.Header.Set("Accept", "application/json, text/csv, */*")
	client := p.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes))
}

// ---------- Earthquakes (BMKG primary + USGS fallback) ----------

type bmkgEnvelope struct {
	Infogempa struct {
		Gempa []bmkgGempa `json:"gempa"`
	} `json:"Infogempa"`
}

type bmkgGempa struct {
	Tanggal     string `json:"Tanggal"`
	Jam         string `json:"Jam"`
	DateTime    string `json:"DateTime"`
	Coordinates string `json:"Coordinates"`
	Lintang     string `json:"Lintang"`
	Bujur       string `json:"Bujur"`
	Magnitude   string `json:"Magnitude"`
	Kedalaman   string `json:"Kedalaman"`
	Wilayah     string `json:"Wilayah"`
	Potensi     string `json:"Potensi"`
	Dirasakan   string `json:"Dirasakan"`
}

type usgsEnvelope struct {
	Features []struct {
		ID         string `json:"id"`
		Properties struct {
			Mag     *float64 `json:"mag"`
			Place   string   `json:"place"`
			Time    int64    `json:"time"` // ms since epoch
			URL     string   `json:"url"`
			Tsunami int      `json:"tsunami"`
		} `json:"properties"`
		Geometry struct {
			Coordinates []float64 `json:"coordinates"` // [lng, lat, depth]
		} `json:"geometry"`
	} `json:"features"`
}

// FetchEarthquakes tries BMKG first (recent + felt), then falls back to USGS
// filtered to Indonesia if BMKG is unreachable.
func (p *Poller) FetchEarthquakes(ctx context.Context) ([]models.HazardItem, string, error) {
	items, err := p.fetchBMKG(ctx)
	if err == nil && len(items) > 0 {
		return items, "BMKG", nil
	}
	usgsItems, uErr := p.fetchUSGS(ctx)
	if uErr == nil {
		return usgsItems, "USGS", nil
	}
	if err != nil {
		return nil, "BMKG+USGS", fmt.Errorf("bmkg: %v; usgs: %w", err, uErr)
	}
	return nil, "USGS", uErr
}

func (p *Poller) fetchBMKG(ctx context.Context) ([]models.HazardItem, error) {
	seen := map[string]models.HazardItem{}
	var firstErr error
	for _, endpoint := range []string{p.BMKGRecentURL, p.BMKGFeltURL} {
		if strings.TrimSpace(endpoint) == "" {
			continue
		}
		raw, err := p.getBytes(ctx, endpoint)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		parsed, err := ParseBMKGJSON(raw, time.Now().UTC())
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, it := range parsed {
			seen[it.ID] = it
		}
	}
	if len(seen) == 0 && firstErr != nil {
		return nil, firstErr
	}
	out := make([]models.HazardItem, 0, len(seen))
	for _, it := range seen {
		out = append(out, it)
	}
	return out, nil
}

// ParseBMKGJSON decodes BMKG TEWS gempaterkini/gempadirasakan JSON into HazardItems.
func ParseBMKGJSON(raw []byte, now time.Time) ([]models.HazardItem, error) {
	var env bmkgEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	cutoff := now.Add(-72 * time.Hour)
	out := make([]models.HazardItem, 0, len(env.Infogempa.Gempa))
	for _, g := range env.Infogempa.Gempa {
		lat, lng, ok := parseBMKGCoords(g.Coordinates, g.Lintang, g.Bujur)
		if !ok {
			continue
		}
		obs, err := time.Parse(time.RFC3339, strings.TrimSpace(g.DateTime))
		if err != nil {
			continue
		}
		obs = obs.UTC()
		if obs.Before(cutoff) {
			continue
		}
		mag, err := strconv.ParseFloat(strings.TrimSpace(g.Magnitude), 64)
		if err != nil || math.IsNaN(mag) {
			continue
		}
		depth := parseDepthKm(g.Kedalaman)
		distKm := math.Round(haversineKm(refLat, refLng, lat, lng))

		potensi := strings.TrimSpace(g.Potensi)
		dirasakan := strings.TrimSpace(g.Dirasakan)
		wilayah := strings.TrimSpace(g.Wilayah)
		if wilayah == "" {
			wilayah = fmt.Sprintf("%.2f, %.2f", lat, lng)
		}

		tsunami := strings.Contains(strings.ToLower(potensi), "tsunami") &&
			!strings.Contains(strings.ToLower(potensi), "tidak berpotensi")
		sev := quakeSeverity(mag, distKm, tsunami)

		summaryParts := []string{fmt.Sprintf("M%.1f · Kedalaman %.0f km", mag, depth)}
		if potensi != "" {
			summaryParts = append(summaryParts, potensi)
		}
		if dirasakan != "" {
			summaryParts = append(summaryParts, "Dirasakan: "+dirasakan)
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"distance_km": distKm,
			"potensi":     potensi,
			"dirasakan":   dirasakan,
			"tsunami":     tsunami,
		})
		idHash := sha256.Sum256([]byte(fmt.Sprintf("%s:%.2f:%.2f:%.1f", obs.Format(time.RFC3339), lat, lng, mag)))
		magVal := mag
		depthVal := depth
		out = append(out, models.HazardItem{
			ID:         "bmkg:" + hex.EncodeToString(idHash[:8]),
			Kind:       "earthquake",
			Source:     "BMKG",
			Title:      fmt.Sprintf("Gempa M%.1f — %s", mag, wilayah),
			Summary:    strings.Join(summaryParts, " · "),
			Severity:   sev,
			Latitude:   lat,
			Longitude:  lng,
			Magnitude:  &magVal,
			DepthKm:    &depthVal,
			ObservedAt: obs.Format(time.RFC3339),
			ExpiresAt:  obs.Add(72 * time.Hour).Format(time.RFC3339),
			URL:        "https://warning.bmkg.go.id/",
			MetaJSON:   string(metaBytes),
		})
	}
	return out, nil
}

func (p *Poller) fetchUSGS(ctx context.Context) ([]models.HazardItem, error) {
	if strings.TrimSpace(p.USGSURL) == "" {
		return nil, errors.New("usgs url empty")
	}
	raw, err := p.getBytes(ctx, p.USGSURL)
	if err != nil {
		return nil, err
	}
	return ParseUSGSGeoJSON(raw, time.Now().UTC())
}

// ParseUSGSGeoJSON decodes USGS GeoJSON and keeps Indonesia-region quakes (last 72h).
func ParseUSGSGeoJSON(raw []byte, now time.Time) ([]models.HazardItem, error) {
	var env usgsEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	cutoff := now.Add(-72 * time.Hour)
	out := make([]models.HazardItem, 0)
	for _, f := range env.Features {
		if len(f.Geometry.Coordinates) < 2 || f.Properties.Mag == nil {
			continue
		}
		lng := f.Geometry.Coordinates[0]
		lat := f.Geometry.Coordinates[1]
		// Filter to Indonesia archipelago bounding box.
		if lat < -12.5 || lat > 7.5 || lng < 94.0 || lng > 142.0 {
			continue
		}
		obs := time.UnixMilli(f.Properties.Time).UTC()
		if obs.Before(cutoff) {
			continue
		}
		mag := *f.Properties.Mag
		depth := 0.0
		if len(f.Geometry.Coordinates) >= 3 {
			depth = f.Geometry.Coordinates[2]
		}
		distKm := math.Round(haversineKm(refLat, refLng, lat, lng))
		tsunami := f.Properties.Tsunami == 1
		sev := quakeSeverity(mag, distKm, tsunami)
		place := strings.TrimSpace(f.Properties.Place)
		if place == "" {
			place = fmt.Sprintf("%.2f, %.2f", lat, lng)
		}
		summary := fmt.Sprintf("M%.1f · Kedalaman %.0f km · %.0f km dari Tenggarong", mag, depth, distKm)
		if tsunami {
			summary += " · Potensi tsunami"
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"distance_km": distKm,
			"tsunami":     tsunami,
		})
		magVal := mag
		depthVal := depth
		id := strings.TrimSpace(f.ID)
		if id == "" {
			idHash := sha256.Sum256([]byte(fmt.Sprintf("%d:%.2f:%.2f", f.Properties.Time, lat, lng)))
			id = hex.EncodeToString(idHash[:8])
		}
		out = append(out, models.HazardItem{
			ID:         "usgs:" + id,
			Kind:       "earthquake",
			Source:     "USGS",
			Title:      fmt.Sprintf("Gempa M%.1f — %s", mag, place),
			Summary:    summary,
			Severity:   sev,
			Latitude:   lat,
			Longitude:  lng,
			Magnitude:  &magVal,
			DepthKm:    &depthVal,
			ObservedAt: obs.Format(time.RFC3339),
			ExpiresAt:  obs.Add(72 * time.Hour).Format(time.RFC3339),
			URL:        f.Properties.URL,
			MetaJSON:   string(metaBytes),
		})
	}
	return out, nil
}

func quakeSeverity(mag, distKm float64, tsunami bool) string {
	if tsunami || mag >= 6.0 || (distKm <= 350 && mag >= 4.5) {
		return "critical"
	}
	if mag >= 5.0 || distKm <= 500 {
		return "warning"
	}
	return "advisory"
}

func parseBMKGCoords(coords, lintang, bujur string) (lat, lng float64, ok bool) {
	if parts := strings.Split(strings.TrimSpace(coords), ","); len(parts) == 2 {
		la, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		ln, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err1 == nil && err2 == nil && !math.IsNaN(la) && !math.IsNaN(ln) &&
			la >= -90 && la <= 90 && ln >= -180 && ln <= 180 {
			return la, ln, true
		}
	}
	// Fallback: "0.45 LS" / "117.12 BT"
	la, ok1 := parseCompassCoord(lintang)
	ln, ok2 := parseCompassCoord(bujur)
	if ok1 && ok2 {
		return la, ln, true
	}
	return 0, 0, false
}

func parseCompassCoord(s string) (float64, bool) {
	fields := strings.Fields(strings.ToUpper(strings.TrimSpace(s)))
	if len(fields) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(v) {
		return 0, false
	}
	if len(fields) > 1 && (fields[1] == "LS" || fields[1] == "S" || fields[1] == "BB" || fields[1] == "W") {
		v = -math.Abs(v)
	}
	return v, true
}

func parseDepthKm(raw string) float64 {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.ReplaceAll(fields[0], ",", "."), 64)
	return v
}

// ---------- Weather & Air Quality (Open-Meteo) ----------

type omForecastResp struct {
	Current struct {
		Time          string  `json:"time"`
		Temperature2m float64 `json:"temperature_2m"`
		Humidity2m    int     `json:"relative_humidity_2m"`
		Precipitation float64 `json:"precipitation"`
		Rain          float64 `json:"rain"`
		WeatherCode   int     `json:"weather_code"`
		WindSpeed10m  float64 `json:"wind_speed_10m"`
	} `json:"current"`
}

type omAQIResp struct {
	Current struct {
		Time  string   `json:"time"`
		PM25  *float64 `json:"pm2_5"`
		PM10  *float64 `json:"pm10"`
		USAQI *int     `json:"us_aqi"`
	} `json:"current"`
}

// FetchWeather retrieves current weather + PM2.5/AQI for one station from Open-Meteo.
func (p *Poller) FetchWeather(ctx context.Context, st Station) (models.WeatherSnapshot, error) {
	fURL := fmt.Sprintf("%s?latitude=%.4f&longitude=%.4f&current=temperature_2m,relative_humidity_2m,precipitation,rain,weather_code,wind_speed_10m&timezone=%s",
		p.OMForecastURL, st.Lat, st.Lng, url.QueryEscape("Asia/Makassar"))
	rawF, err := p.getBytes(ctx, fURL)
	if err != nil {
		return models.WeatherSnapshot{}, fmt.Errorf("forecast: %w", err)
	}
	var fc omForecastResp
	if err := json.Unmarshal(rawF, &fc); err != nil {
		return models.WeatherSnapshot{}, fmt.Errorf("parse forecast: %w", err)
	}

	if _, err := time.Parse("2006-01-02T15:04", fc.Current.Time); err != nil {
		return models.WeatherSnapshot{}, fmt.Errorf("invalid forecast observation time: %w", err)
	}
	snap := models.WeatherSnapshot{
		StationKey:   st.Key,
		StationName:  st.Name,
		Latitude:     st.Lat,
		Longitude:    st.Lng,
		TemperatureC: fc.Current.Temperature2m,
		HumidityPct:  fc.Current.Humidity2m,
		RainMm:       math.Max(fc.Current.Rain, fc.Current.Precipitation),
		WindKmh:      fc.Current.WindSpeed10m,
		WeatherCode:  fc.Current.WeatherCode,
		WeatherLabel: WMOLabelID(fc.Current.WeatherCode),
		ObservedAt:   fc.Current.Time,
	}

	// AQI is best-effort so weather still updates if the AQI endpoint is slow.
	if strings.TrimSpace(p.OMAQIURL) != "" {
		aURL := fmt.Sprintf("%s?latitude=%.4f&longitude=%.4f&current=pm2_5,pm10,us_aqi&timezone=%s",
			p.OMAQIURL, st.Lat, st.Lng, url.QueryEscape("Asia/Makassar"))
		if rawA, err := p.getBytes(ctx, aURL); err == nil {
			var aq omAQIResp
			if json.Unmarshal(rawA, &aq) == nil {
				snap.PM25 = aq.Current.PM25
				snap.PM10 = aq.Current.PM10
				snap.USAQI = aq.Current.USAQI
				if aq.Current.USAQI != nil {
					snap.AQILabel = AQILabelID(*aq.Current.USAQI)
				}
			}
		}
	}

	snap.AlertLevel, snap.AlertText = computeWeatherAlert(snap)
	return snap, nil
}

// WMOLabelID maps WMO weather interpretation codes to concise Indonesian labels.
func WMOLabelID(code int) string {
	switch code {
	case 0:
		return "Cerah"
	case 1, 2:
		return "Cerah Berawan"
	case 3:
		return "Mendung"
	case 45, 48:
		return "Berkabut"
	case 51, 53, 55:
		return "Gerimis"
	case 61, 80:
		return "Hujan Ringan"
	case 63, 81:
		return "Hujan Sedang"
	case 65, 82:
		return "Hujan Lebat"
	case 95:
		return "Badai Petir"
	case 96, 99:
		return "Badai Petir Lebat"
	default:
		return "Berawan"
	}
}

// AQILabelID maps US AQI values to Indonesian air-quality bands.
func AQILabelID(aqi int) string {
	switch {
	case aqi <= 50:
		return "Baik"
	case aqi <= 100:
		return "Sedang"
	case aqi <= 150:
		return "Sensitif"
	case aqi <= 200:
		return "Tidak Sehat"
	case aqi <= 300:
		return "Sangat Tidak Sehat"
	default:
		return "Berbahaya"
	}
}

func computeWeatherAlert(w models.WeatherSnapshot) (level, text string) {
	var warns, advisories []string
	if w.USAQI != nil {
		if *w.USAQI > 150 {
			warns = append(warns, fmt.Sprintf("Kualitas udara %s (AQI %d)", w.AQILabel, *w.USAQI))
		} else if *w.USAQI > 100 {
			advisories = append(advisories, fmt.Sprintf("Udara kurang baik (AQI %d)", *w.USAQI))
		}
	}
	if w.WeatherCode >= 95 || w.RainMm >= 10 {
		warns = append(warns, w.WeatherLabel)
	} else if w.RainMm >= 2.5 || w.WeatherCode == 63 || w.WeatherCode == 65 || w.WeatherCode == 81 || w.WeatherCode == 82 {
		advisories = append(advisories, w.WeatherLabel)
	}
	if w.WindKmh >= 40 {
		warns = append(warns, fmt.Sprintf("Angin kencang %.0f km/j", w.WindKmh))
	} else if w.WindKmh >= 28 {
		advisories = append(advisories, fmt.Sprintf("Angin cukup kencang %.0f km/j", w.WindKmh))
	}
	if len(warns) > 0 {
		return "warning", strings.Join(warns, " · ")
	}
	if len(advisories) > 0 {
		return "advisory", strings.Join(advisories, " · ")
	}
	return "normal", ""
}

// ---------- Fire Hotspots (NASA FIRMS VIIRS NRT CSV) ----------

// FetchHotspots queries NASA FIRMS VIIRS_SNPP_NRT over East Kalimantan (last 2 days).
func (p *Poller) FetchHotspots(ctx context.Context) ([]models.HazardItem, error) {
	if p.NASAFirmsKey == "" {
		return nil, nil
	}
	endpoint := fmt.Sprintf("%s/%s/VIIRS_SNPP_NRT/%s/2",
		strings.TrimRight(p.FIRMSBaseURL, "/"),
		url.PathEscape(p.NASAFirmsKey),
		kaltimFIRMSBBox,
	)
	raw, err := p.getBytes(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	return ParseFIRMSCSV(raw, time.Now().UTC())
}

// ParseFIRMSCSV parses NASA FIRMS VIIRS CSV rows into HazardItem hotspots.
func ParseFIRMSCSV(raw []byte, now time.Time) ([]models.HazardItem, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	latIdx, okLat := col["latitude"]
	lngIdx, okLng := col["longitude"]
	if !okLat || !okLng {
		return nil, errors.New("firms csv missing latitude/longitude columns")
	}

	field := func(row []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}

	cutoff := now.Add(-36 * time.Hour)
	out := make([]models.HazardItem, 0)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		if latIdx >= len(row) || lngIdx >= len(row) {
			continue
		}
		lat, err1 := strconv.ParseFloat(strings.TrimSpace(row[latIdx]), 64)
		lng, err2 := strconv.ParseFloat(strings.TrimSpace(row[lngIdx]), 64)
		if err1 != nil || err2 != nil || math.IsNaN(lat) || math.IsNaN(lng) ||
			lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			continue
		}

		conf := strings.ToLower(field(row, "confidence"))
		// Drop low-confidence detections to minimize false positives.
		if conf == "l" || conf == "low" {
			continue
		}

		acqDate := field(row, "acq_date")
		acqTime := field(row, "acq_time")
		obs := parseFIRMSTime(acqDate, acqTime, now)
		if obs.Before(cutoff) {
			continue
		}

		frp, _ := strconv.ParseFloat(field(row, "frp"), 64)
		sat := field(row, "satellite")
		if sat == "" {
			sat = "VIIRS"
		}
		sev := "advisory"
		confLabel := "Sedang"
		if conf == "h" || conf == "high" {
			sev = "warning"
			confLabel = "Tinggi"
		} else if frp >= 20 {
			sev = "warning"
		}

		frpVal := frp
		metaBytes, _ := json.Marshal(map[string]any{
			"confidence": confLabel,
			"satellite":  sat,
			"frp":        frp,
		})
		out = append(out, models.HazardItem{
			ID:         fmt.Sprintf("firms:%.3f:%.3f:%s:%s", lat, lng, acqDate, acqTime),
			Kind:       "hotspot",
			Source:     "NASA FIRMS",
			Title:      fmt.Sprintf("Titik Panas Karhutla (%.1f MW)", frp),
			Summary:    fmt.Sprintf("Kepercayaan: %s · Satelit %s · %.4f, %.4f", confLabel, sat, lat, lng),
			Severity:   sev,
			Latitude:   lat,
			Longitude:  lng,
			Magnitude:  &frpVal,
			ObservedAt: obs.Format(time.RFC3339),
			ExpiresAt:  obs.Add(36 * time.Hour).Format(time.RFC3339),
			URL:        "https://firms.modaps.eosdis.nasa.gov/map/",
			MetaJSON:   string(metaBytes),
		})
		if len(out) >= 250 {
			break
		}
	}
	return out, nil
}

func parseFIRMSTime(dateStr, timeStr string, fallback time.Time) time.Time {
	if dateStr == "" {
		return fallback.UTC()
	}
	for len(timeStr) < 4 {
		timeStr = "0" + timeStr
	}
	t, err := time.Parse("2006-01-02 1504", dateStr+" "+timeStr)
	if err != nil {
		return fallback.UTC()
	}
	return t.UTC()
}

func haversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const earthR = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthR * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
