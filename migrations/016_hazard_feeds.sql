-- Automated external hazard feeds (BMKG/USGS earthquakes, NASA FIRMS hotspots)
-- and regional weather + air quality snapshots (Open-Meteo).
-- Kept separate from citizen reports so sensor telemetry never pollutes the
-- moderation queue or citizen incident statistics.

CREATE TABLE IF NOT EXISTS hazard_items (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    source TEXT NOT NULL,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    severity TEXT NOT NULL DEFAULT 'info',
    latitude REAL NOT NULL,
    longitude REAL NOT NULL,
    magnitude REAL,
    depth_km REAL,
    observed_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    meta_json TEXT NOT NULL DEFAULT '{}',
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_hazard_items_kind_exp ON hazard_items(kind, expires_at);

CREATE TABLE IF NOT EXISTS weather_snapshots (
    station_key TEXT PRIMARY KEY,
    station_name TEXT NOT NULL,
    latitude REAL NOT NULL,
    longitude REAL NOT NULL,
    temperature_c REAL NOT NULL DEFAULT 0,
    humidity_pct INTEGER NOT NULL DEFAULT 0,
    rain_mm REAL NOT NULL DEFAULT 0,
    wind_kmh REAL NOT NULL DEFAULT 0,
    weather_code INTEGER NOT NULL DEFAULT 0,
    weather_label TEXT NOT NULL DEFAULT '',
    pm25 REAL,
    pm10 REAL,
    us_aqi INTEGER,
    aqi_label TEXT NOT NULL DEFAULT '',
    alert_level TEXT NOT NULL DEFAULT 'normal',
    alert_text TEXT NOT NULL DEFAULT '',
    observed_at TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
