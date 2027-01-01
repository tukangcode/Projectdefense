package models

// HazardItem is one automated external hazard record (earthquake or fire hotspot).
// Stored separately from citizen Reports so sensor feeds never pollute moderation.
type HazardItem struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`     // "earthquake" | "hotspot"
	Source     string   `json:"source"`   // "BMKG" | "USGS" | "NASA FIRMS"
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Severity   string   `json:"severity"` // "info" | "advisory" | "warning" | "critical"
	Latitude   float64  `json:"latitude"`
	Longitude  float64  `json:"longitude"`
	Magnitude  *float64 `json:"magnitude,omitempty"` // M for earthquakes, FRP (MW) for hotspots
	DepthKm    *float64 `json:"depth_km,omitempty"`  // km for earthquakes
	ObservedAt string   `json:"observed_at"`         // RFC3339 UTC
	ExpiresAt  string   `json:"expires_at"`          // RFC3339 UTC
	URL        string   `json:"url,omitempty"`
	MetaJSON   string   `json:"meta_json,omitempty"`
	UpdatedAt  string   `json:"updated_at,omitempty"`
}

// WeatherSnapshot holds the latest live weather and air quality reading for a
// monitored station (e.g., Tenggarong, Samarinda).
type WeatherSnapshot struct {
	Stale        bool     `json:"stale"`
	StationKey   string   `json:"station_key"`
	StationName  string   `json:"station_name"`
	Latitude     float64  `json:"latitude"`
	Longitude    float64  `json:"longitude"`
	TemperatureC float64  `json:"temperature_c"`
	HumidityPct  int      `json:"humidity_pct"`
	RainMm       float64  `json:"rain_mm"`
	WindKmh      float64  `json:"wind_kmh"`
	WeatherCode  int      `json:"weather_code"`
	WeatherLabel string   `json:"weather_label"`
	PM25         *float64 `json:"pm25,omitempty"`
	PM10         *float64 `json:"pm10,omitempty"`
	USAQI        *int     `json:"us_aqi,omitempty"`
	AQILabel     string   `json:"aqi_label"`
	AlertLevel   string   `json:"alert_level"` // "normal" | "advisory" | "warning"
	AlertText    string   `json:"alert_text,omitempty"`
	ObservedAt   string   `json:"observed_at"`
	UpdatedAt    string   `json:"updated_at"`
}
