package store

import (
	"context"
	"database/sql"

	"civil-defense/internal/geo"
	"civil-defense/internal/models"
)

// ---------- Special areas (GANG / Risk / ECO) ----------

const specialAreaCols = `
	id, type, name, slug, color, geojson, title, COALESCE(body_html,''),
	COALESCE(photo_path,''), is_active, sort_order, updated_at`

func scanSpecialArea(sc interface{ Scan(...any) error }) (models.SpecialArea, error) {
	var s models.SpecialArea
	var active int
	err := sc.Scan(&s.ID, &s.Type, &s.Name, &s.Slug, &s.Color, &s.GeoJSON, &s.Title,
		&s.BodyHTML, &s.PhotoPath, &active, &s.SortOrder, &s.UpdatedAt)
	s.IsActive = active == 1
	return s, err
}

// ListSpecialAreas returns areas of one type, or all types when typeKey is "".
func (s *Store) ListSpecialAreas(ctx context.Context, typeKey string, activeOnly bool) ([]models.SpecialArea, error) {
	q := `SELECT ` + specialAreaCols + ` FROM special_areas WHERE 1=1`
	args := []any{}
	if typeKey != "" {
		q += ` AND type = ?`
		args = append(args, typeKey)
	}
	if activeOnly {
		q += ` AND is_active = 1`
	}
	q += ` ORDER BY sort_order, name`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SpecialArea{}
	for rows.Next() {
		a, err := scanSpecialArea(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetSpecialArea(ctx context.Context, id int64) (*models.SpecialArea, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+specialAreaCols+` FROM special_areas WHERE id=?`, id)
	a, err := scanSpecialArea(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// GetSpecialAreaBySlug scopes the lookup to a type so /gang/x and /risk/x can
// coexist without slug collisions across sections.
func (s *Store) GetSpecialAreaBySlug(ctx context.Context, typeKey, slug string) (*models.SpecialArea, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+specialAreaCols+`
		FROM special_areas WHERE type=? AND slug=?`, typeKey, slug)
	a, err := scanSpecialArea(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) CreateSpecialArea(ctx context.Context, a *models.SpecialArea) (int64, error) {
	active := 0
	if a.IsActive {
		active = 1
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO special_areas (type, name, slug, color, geojson, title, body_html, photo_path, is_active, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Type, a.Name, a.Slug, a.Color, a.GeoJSON, a.Title, a.BodyHTML,
		nullEmpty(a.PhotoPath), active, a.SortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateSpecialArea(ctx context.Context, a *models.SpecialArea) error {
	active := 0
	if a.IsActive {
		active = 1
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE special_areas SET type=?, name=?, slug=?, color=?, geojson=?, title=?,
			body_html=?, photo_path=?, is_active=?, sort_order=?, updated_at=datetime('now')
		WHERE id=?`,
		a.Type, a.Name, a.Slug, a.Color, a.GeoJSON, a.Title, a.BodyHTML,
		nullEmpty(a.PhotoPath), active, a.SortOrder, a.ID)
	return err
}

func (s *Store) DeleteSpecialArea(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM special_areas WHERE id=?`, id)
	return err
}

// CountSpecialAreaTypes returns "type -> count" for active areas, used for the
// public navbar badges and the admin tab counters.
func (s *Store) CountSpecialAreaTypes(ctx context.Context) map[string]int {
	out := map[string]int{}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT type, COUNT(*) FROM special_areas WHERE is_active = 1 GROUP BY type`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err == nil {
			out[k] = n
		}
	}
	return out
}

// CountReportsInGeoJSON counts reports whose pin falls inside the polygon.
// Runtime query only — nothing is stored.
func (s *Store) CountReportsInGeoJSON(ctx context.Context, geojson string) (int, error) {
	if len(geojson) < 3 {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT latitude, longitude FROM reports
		WHERE latitude IS NOT NULL AND longitude IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var lat, lng float64
		if err := rows.Scan(&lat, &lng); err != nil {
			return n, err
		}
		if geo.PointInGeoJSON(lat, lng, geojson) {
			n++
		}
	}
	return n, rows.Err()
}

// CountReportsInSpecialArea is CountReportsInGeoJSON for a saved area.
func (s *Store) CountReportsInSpecialArea(ctx context.Context, id int64) (int, error) {
	a, err := s.GetSpecialArea(ctx, id)
	if err != nil || a == nil {
		return 0, err
	}
	return s.CountReportsInGeoJSON(ctx, a.GeoJSON)
}
