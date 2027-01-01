package store

import (
	"context"
	"database/sql"
	"time"

	"civil-defense/internal/models"
)

// UpsertHazardItems inserts or updates external hazard items and returns the
// subset of items that were newly inserted (useful for one-shot alert dispatch).
func (s *Store) UpsertHazardItems(ctx context.Context, items []models.HazardItem) ([]models.HazardItem, error) {
	if len(items) == 0 {
		return nil, nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var inserted []models.HazardItem
	for _, it := range items {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM hazard_items WHERE id = ?`, it.ID).Scan(&exists); err != nil {
			return nil, err
		}
		meta := it.MetaJSON
		if meta == "" {
			meta = "{}"
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO hazard_items (
				id, kind, source, title, summary, severity, latitude, longitude,
				magnitude, depth_km, observed_at, expires_at, url, meta_json, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))
			ON CONFLICT(id) DO UPDATE SET
				source = excluded.source,
				title = excluded.title,
				summary = excluded.summary,
				severity = excluded.severity,
				latitude = excluded.latitude,
				longitude = excluded.longitude,
				magnitude = excluded.magnitude,
				depth_km = excluded.depth_km,
				observed_at = excluded.observed_at,
				expires_at = excluded.expires_at,
				url = excluded.url,
				meta_json = excluded.meta_json,
				updated_at = datetime('now')`,
			it.ID, it.Kind, it.Source, it.Title, it.Summary, it.Severity,
			it.Latitude, it.Longitude, nullFloatPtr(it.Magnitude), nullFloatPtr(it.DepthKm),
			it.ObservedAt, it.ExpiresAt, it.URL, meta,
		)
		if err != nil {
			return nil, err
		}
		if exists == 0 {
			inserted = append(inserted, it)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return inserted, nil
}

// ListActiveHazards returns non-expired hazard items for kind (or all kinds if empty).
func (s *Store) ListActiveHazards(ctx context.Context, kind string, limit int) ([]models.HazardItem, error) {
	if limit <= 0 {
		limit = 200
	}
	nowUTC := time.Now().UTC().Format(time.RFC3339)
	q := `
		SELECT id, kind, source, title, summary, severity, latitude, longitude,
		       magnitude, depth_km, observed_at, expires_at, url, meta_json, updated_at
		FROM hazard_items
		WHERE expires_at > ?`
	args := []any{nowUTC}
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY observed_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.HazardItem, 0)
	for rows.Next() {
		var it models.HazardItem
		var mag, depth sql.NullFloat64
		if err := rows.Scan(
			&it.ID, &it.Kind, &it.Source, &it.Title, &it.Summary, &it.Severity,
			&it.Latitude, &it.Longitude, &mag, &depth,
			&it.ObservedAt, &it.ExpiresAt, &it.URL, &it.MetaJSON, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		it.Magnitude = nullFloat(mag)
		it.DepthKm = nullFloat(depth)
		out = append(out, it)
	}
	return out, rows.Err()
}

// PruneExpiredHazards removes expired external hazard records.
func (s *Store) PruneExpiredHazards(ctx context.Context) (int64, error) {
	nowUTC := time.Now().UTC().Format(time.RFC3339)
	res, err := s.DB.ExecContext(ctx, `DELETE FROM hazard_items WHERE expires_at <= ?`, nowUTC)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UpsertWeatherSnapshot stores the latest weather + AQI reading for a station.
func (s *Store) UpsertWeatherSnapshot(ctx context.Context, w models.WeatherSnapshot) error {
	var aqi any
	if w.USAQI != nil {
		aqi = *w.USAQI
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO weather_snapshots (
			station_key, station_name, latitude, longitude,
			temperature_c, humidity_pct, rain_mm, wind_kmh,
			weather_code, weather_label, pm25, pm10, us_aqi, aqi_label,
			alert_level, alert_text, observed_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))
		ON CONFLICT(station_key) DO UPDATE SET
			station_name = excluded.station_name,
			latitude = excluded.latitude,
			longitude = excluded.longitude,
			temperature_c = excluded.temperature_c,
			humidity_pct = excluded.humidity_pct,
			rain_mm = excluded.rain_mm,
			wind_kmh = excluded.wind_kmh,
			weather_code = excluded.weather_code,
			weather_label = excluded.weather_label,
			pm25 = excluded.pm25,
			pm10 = excluded.pm10,
			us_aqi = excluded.us_aqi,
			aqi_label = excluded.aqi_label,
			alert_level = excluded.alert_level,
			alert_text = excluded.alert_text,
			observed_at = excluded.observed_at,
			updated_at = datetime('now')`,
		w.StationKey, w.StationName, w.Latitude, w.Longitude,
		w.TemperatureC, w.HumidityPct, w.RainMm, w.WindKmh,
		w.WeatherCode, w.WeatherLabel, nullFloatPtr(w.PM25), nullFloatPtr(w.PM10),
		aqi, w.AQILabel, w.AlertLevel, w.AlertText, w.ObservedAt,
	)
	return err
}

// ListWeatherSnapshots returns all cached station weather + AQI snapshots.
func (s *Store) ListWeatherSnapshots(ctx context.Context) ([]models.WeatherSnapshot, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT station_key, station_name, latitude, longitude,
		       temperature_c, humidity_pct, rain_mm, wind_kmh,
		       weather_code, weather_label, pm25, pm10, us_aqi, aqi_label,
		       alert_level, alert_text, observed_at, updated_at
		FROM weather_snapshots
		ORDER BY station_key ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.WeatherSnapshot, 0)
	for rows.Next() {
		var w models.WeatherSnapshot
		var pm25, pm10 sql.NullFloat64
		var aqi sql.NullInt64
		if err := rows.Scan(
			&w.StationKey, &w.StationName, &w.Latitude, &w.Longitude,
			&w.TemperatureC, &w.HumidityPct, &w.RainMm, &w.WindKmh,
			&w.WeatherCode, &w.WeatherLabel, &pm25, &pm10, &aqi, &w.AQILabel,
			&w.AlertLevel, &w.AlertText, &w.ObservedAt, &w.UpdatedAt,
		); err != nil {
			return nil, err
		}
		w.PM25 = nullFloat(pm25)
		w.PM10 = nullFloat(pm10)
		if aqi.Valid {
			v := int(aqi.Int64)
			w.USAQI = &v
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
