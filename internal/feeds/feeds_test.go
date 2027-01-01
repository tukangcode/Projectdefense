package feeds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"civil-defense/internal/db"
	"civil-defense/internal/store"
)

func TestParseBMKGJSON(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	raw := []byte(`{
		"Infogempa": {
			"gempa": [
				{
					"DateTime": "2026-12-16T08:30:00+00:00",
					"Coordinates": "-0.65,117.40",
					"Magnitude": "5.3",
					"Kedalaman": "12 km",
					"Wilayah": "35 km Tenggara Samarinda-KALTIM",
					"Potensi": "Tidak berpotensi tsunami",
					"Dirasakan": "III-IV Tenggarong, III Samarinda"
				},
				{
					"DateTime": "2026-12-10T01:00:00+00:00",
					"Coordinates": "-8.50,115.20",
					"Magnitude": "5.1",
					"Kedalaman": "20 km",
					"Wilayah": "Old quake should be filtered out",
					"Potensi": "Tidak berpotensi tsunami"
				}
			]
		}
	}`)

	items, err := ParseBMKGJSON(raw, now)
	if err != nil {
		t.Fatalf("ParseBMKGJSON error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items, want 1 (stale quake should be skipped)", len(items))
	}
	q := items[0]
	if q.Source != "BMKG" || q.Kind != "earthquake" {
		t.Fatalf("unexpected source/kind: %+v", q)
	}
	if q.Severity != "critical" {
		t.Fatalf("nearby Kaltim M5.3 severity = %q, want critical", q.Severity)
	}
	if q.Magnitude == nil || *q.Magnitude != 5.3 {
		t.Fatalf("magnitude = %v, want 5.3", q.Magnitude)
	}
}

func TestParseUSGSGeoJSON(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	recentMs := now.Add(-2 * time.Hour).UnixMilli()
	raw := []byte(`{
		"features": [
			{
				"id": "us7000abcd",
				"properties": {
					"mag": 5.4,
					"place": "Sulawesi, Indonesia",
					"time": ` + formatInt64(recentMs) + `,
					"url": "https://earthquake.usgs.gov/earthquakes/eventpage/us7000abcd",
					"tsunami": 0
				},
				"geometry": { "coordinates": [119.5, -1.2, 15.0] }
			},
			{
				"id": "us7000far",
				"properties": {
					"mag": 6.2,
					"place": "Chile",
					"time": ` + formatInt64(recentMs) + `,
					"url": "https://earthquake.usgs.gov/earthquakes/eventpage/us7000far",
					"tsunami": 0
				},
				"geometry": { "coordinates": [-71.5, -33.0, 20.0] }
			}
		]
	}`)

	items, err := ParseUSGSGeoJSON(raw, now)
	if err != nil {
		t.Fatalf("ParseUSGSGeoJSON error: %v", err)
	}
	if len(items) != 1 || items[0].ID != "usgs:us7000abcd" {
		t.Fatalf("got %+v, want only Indonesia feature", items)
	}
}

func TestParseFIRMSCSV(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	csvData := []byte(
		"latitude,longitude,bright_ti4,scan,track,acq_date,acq_time,satellite,instrument,confidence,version,bright_ti5,frp,daynight\n" +
			"-0.451,116.882,342.1,0.4,0.4,2026-12-16,0530,N,VIIRS,h,2.0NRT,295.0,24.5,D\n" +
			"-0.512,116.901,310.0,0.4,0.4,2026-12-16,0530,N,VIIRS,l,2.0NRT,290.0,3.1,D\n" +
			"-0.300,117.100,330.0,0.4,0.4,2026-12-16,0615,N,VIIRS,n,2.0NRT,292.0,11.2,D\n",
	)
	items, err := ParseFIRMSCSV(csvData, now)
	if err != nil {
		t.Fatalf("ParseFIRMSCSV error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d hotspots, want 2 (low confidence should be dropped)", len(items))
	}
	if items[0].Severity != "warning" || items[1].Severity != "advisory" {
		t.Fatalf("unexpected severities: %q, %q", items[0].Severity, items[1].Severity)
	}
}

func TestPollerWeatherAndStoreRoundTrip(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "hazards.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st := store.New(conn)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/forecast":
			_, _ = w.Write([]byte(`{"current":{"time":"2026-12-16T17:30","temperature_2m":31.2,"relative_humidity_2m":78,"precipitation":12.4,"rain":12.4,"weather_code":95,"wind_speed_10m":22.0}}`))
		case "/aqi":
			_, _ = w.Write([]byte(`{"current":{"time":"2026-12-16T17:00","pm2_5":68.5,"pm10":84.0,"us_aqi":158}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewPoller(st, "")
	p.OMForecastURL = srv.URL + "/forecast"
	p.OMAQIURL = srv.URL + "/aqi"
	p.Stations = []Station{{Key: "tenggarong", Name: "Tenggarong", Lat: -0.415, Lng: 116.989}}

	p.syncWeather(context.Background())

	snaps, err := st.ListWeatherSnapshots(context.Background())
	if err != nil {
		t.Fatalf("ListWeatherSnapshots: %v", err)
	}
	if len(snaps) != 1 {
		t.Fatalf("got %d snapshots, want 1", len(snaps))
	}
	s := snaps[0]
	if s.StationName != "Tenggarong" || s.WeatherLabel != "Badai Petir" || s.AlertLevel != "warning" {
		t.Fatalf("unexpected snapshot: %+v", s)
	}
	if s.USAQI == nil || *s.USAQI != 158 || s.AQILabel != "Tidak Sehat" {
		t.Fatalf("unexpected AQI: %+v", s)
	}
}

func formatInt64(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func TestFeedRecoveryAndTimedOutRefresh(t *testing.T) {
	p := NewPoller(nil, "")
	p.record("earthquakes", true)
	ok := p.State("earthquakes")
	if ok.Status != "ok" || ok.LastSuccess == "" {
		t.Fatal(ok)
	}
	p.record("earthquakes", false)
	if bad := p.State("earthquakes"); bad.Status != "error" || bad.LastSuccess != ok.LastSuccess {
		t.Fatal(bad)
	}
	p.health["earthquakes"] = FeedState{Status: "ok", LastSuccess: time.Now().Add(-time.Hour).Format(time.RFC3339)}
	if p.State("earthquakes").Status != "stale" {
		t.Fatal("poller stopped without stale indication")
	}
	p.record("earthquakes", true)
	if p.State("earthquakes").Status != "ok" {
		t.Fatal("did not recover")
	}
}
