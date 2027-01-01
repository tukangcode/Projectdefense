package web

import (
	"strings"
	"testing"
)

// The citizen report form renders the Amber-alert radius picker from a
// map[string]string. A map lookup for a missing key yields an invalid value,
// and handing that to a string function aborts template execution half-way
// through the page — the reader gets truncated HTML and a 200. This test fails
// if the picker cannot render with the keys the handler actually sets.
func TestLaporRadiusPickerRenders(t *testing.T) {
	tmpl, err := Load()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	data := map[string]any{
		// Exactly what LaporGet sets on a first visit.
		"Form":       map[string]string{"reporter_name": "admin"},
		"Categories": nil,
		"Errors":     map[string]string{},
		"BasePath":   "/kcd",
		"Title":      "Lapor Kejadian",
	}

	var sb strings.Builder
	if err := tmpl.Render(&sb, "page_lapor.html", data); err != nil {
		t.Fatalf("render page_lapor.html: %v", err)
	}
	out := sb.String()

	for _, want := range []string{
		`id="laporRadiusWrap"`,
		`name="radius_miles"`,
		`<option value="1" >1 mil</option>`,
		`<option value="50" >50 mil</option>`,
		// the form must run to the end, not stop at the radius block
		`</form>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered form is missing %q", want)
		}
	}
	if n := strings.Count(out, " mil</option>"); n != len(radiusOptions) {
		t.Errorf("got %d radius options, want %d", n, len(radiusOptions))
	}
}

// A stored radius must pre-select the matching option when the form is shown
// again after a validation error.
func TestLaporRadiusPickerKeepsValue(t *testing.T) {
	tmpl, err := Load()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	data := map[string]any{
		"Form":       map[string]string{"radius_miles": "20"},
		"Categories": nil,
		"Errors":     map[string]string{},
		"BasePath":   "/kcd",
		"Title":      "Lapor Kejadian",
	}

	var sb strings.Builder
	if err := tmpl.Render(&sb, "page_lapor.html", data); err != nil {
		t.Fatalf("render page_lapor.html: %v", err)
	}
	if !strings.Contains(sb.String(), `<option value="20" selected>20 mil</option>`) {
		t.Error("radius 20 was not pre-selected after a failed submit")
	}
}

// Render must not leak a partial page when a template fails: the caller needs a
// clean error so it can answer 500 instead of showing half a form.
func TestRenderIsAtomic(t *testing.T) {
	tmpl, err := Load()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	var sb strings.Builder
	// "title" on a map is fine, but this template expects fields the map does
	// not have; any execution error must leave the buffer empty.
	err = tmpl.Render(&sb, "page_lapor.html", map[string]any{"Form": 42})
	if err == nil {
		t.Skip("template accepted an unexpected data shape; nothing to assert")
	}
	if sb.Len() != 0 {
		t.Fatalf("partial output written before the error: %d bytes", sb.Len())
	}
}

func TestSanitizeRichHTML(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		forbid    []string
		mustKeep  []string
	}{
		{
			name:     "safe formatting and link",
			in:       `<p>Halo <strong>dunia</strong> <a href="https://example.com" target="_blank">tautan</a></p>`,
			forbid:   []string{"<script", "onerror"},
			mustKeep: []string{"<p>", "<strong>dunia</strong>", `href="https://example.com"`, `rel="noopener noreferrer"`},
		},
		{
			name:   "javascript href stripped",
			in:     `<a href="javascript:alert(1)">klik</a>`,
			forbid: []string{"javascript:", "alert(1)"},
			mustKeep: []string{"<a>klik</a>"},
		},
		{
			name:   "slash event handler stripped",
			in:     `<img/onerror=alert(1) src="/uploads/a.jpg" alt="ok">`,
			forbid: []string{"onerror", "alert(1)"},
			mustKeep: []string{`src="/uploads/a.jpg"`, `alt="ok"`},
		},
		{
			name:   "nested script tag stripped",
			in:     `<scr<script>ipt>alert(1)</scr</script>ipt>`,
			forbid: []string{"<script", "</script"},
		},
		{
			name:   "svg and iframe dropped completely",
			in:     `<p>Aman</p><svg onload="alert(1)"><script>alert(2)</script></svg><iframe src="https://evil.test"></iframe>`,
			forbid: []string{"<svg", "<iframe", "<script", "alert("},
			mustKeep: []string{"<p>Aman</p>"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeRichHTML(tc.in)
			lower := strings.ToLower(got)
			for _, bad := range tc.forbid {
				if strings.Contains(lower, strings.ToLower(bad)) {
					t.Errorf("SanitizeRichHTML(%q) = %q, still contains forbidden %q", tc.in, got, bad)
				}
			}
			for _, want := range tc.mustKeep {
				if !strings.Contains(got, want) {
					t.Errorf("SanitizeRichHTML(%q) = %q, missing expected %q", tc.in, got, want)
				}
			}
		})
	}
}

func TestHomeAndMapTemplatesRenderWithHazards(t *testing.T) {
	tmpl, err := Load()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}

	aqi := 42
	pm25 := 9.5
	homeData := map[string]any{
		"AppName":         "Komodos",
		"Title":           "Beranda",
		"Stats":           map[string]any{"Active": 3},
		"CatStats":        []any{},
		"PassLatin":       "Cura, Honor, Veritas",
		"PassTranslation": "Kepedulian, Kehormatan, Kebenaran",
		"Weather": []map[string]any{
			{
				"StationName":  "Tenggarong",
				"TemperatureC": 30.0,
				"HumidityPct":  75,
				"RainMm":       0.0,
				"WindKmh":      12.0,
				"WeatherLabel": "Cerah Berawan",
				"PM25":         &pm25,
				"USAQI":        &aqi,
				"AQILabel":     "Baik",
				"AlertLevel":   "normal",
				"AlertText":    "",
			},
		},
		"QuakeCount":   2,
		"HotspotCount": 4,
		"LatestQuake":  map[string]any{"Title": "Gempa M5.1 — Kaltim"},
	}
	var sb strings.Builder
	if err := tmpl.Render(&sb, "page_home.html", homeData); err != nil {
		t.Fatalf("render page_home.html: %v", err)
	}
	out := sb.String()
	for _, want := range []string{"Tenggarong", "AQI 42", "2 gempa", "4 hotspot", "Gempa M5.1"} {
		if !strings.Contains(out, want) {
			t.Errorf("page_home.html missing %q", want)
		}
	}

	mapData := map[string]any{
		"AppName":           "Komodos",
		"Title":             "Peta Kejadian",
		"PollSeconds":       60,
		"InitialQueryJSON":  `""`,
		"Filters":           map[string]any{"Region": "", "CategoryID": int64(0), "Status": "", "ZoneID": int64(0), "FacilityType": "", "IncidentDate": "", "EventWindow": "1y", "ShowCompleted": false},
		"Statuses":          map[string]string{},
		"StatusOrder":       []string{},
		"FacilityTypes":     map[string]string{},
		"EventWindowLabels": map[string]string{},
	}
	sb.Reset()
	if err := tmpl.Render(&sb, "map.html", mapData); err != nil {
		t.Fatalf("render map.html: %v", err)
	}
	if !strings.Contains(sb.String(), `id="hazardStatusBar"`) {
		t.Error("map.html missing hazardStatusBar")
	}
}
