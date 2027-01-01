package store

import (
	"context"
	"database/sql"
	"math"

	"civil-defense/internal/geo"
	"civil-defense/internal/models"
)

// ---------- Wilayah / regions (administrative boundaries) ----------
//
// Separate from zones (ops overlays). A region may exist without a drawn
// polygon (geojson NULL) during migration — filters must keep working then.

const regionCols = `id, name, slug, color, COALESCE(geojson,''), is_active, sort_order`

func scanRegion(sc interface{ Scan(...any) error }) (models.Region, error) {
	var r models.Region
	var active int
	err := sc.Scan(&r.ID, &r.Name, &r.Slug, &r.Color, &r.GeoJSON, &active, &r.SortOrder)
	r.IsActive = active == 1
	return r, err
}

func (s *Store) ListRegions(ctx context.Context, activeOnly bool) ([]models.Region, error) {
	q := `SELECT ` + regionCols + ` FROM regions`
	if activeOnly {
		q += ` WHERE is_active = 1`
	}
	q += ` ORDER BY sort_order, name`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Region{}
	for rows.Next() {
		r, err := scanRegion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRegionNames returns active region names in display order, falling back to
// the hardcoded list if the table is empty (fresh DB before migration seed).
func (s *Store) ListRegionNames(ctx context.Context) []string {
	list, err := s.ListRegions(ctx, true)
	if err != nil || len(list) == 0 {
		return models.Regions
	}
	names := make([]string, 0, len(list))
	for _, r := range list {
		names = append(names, r.Name)
	}
	return names
}

func (s *Store) GetRegion(ctx context.Context, id int64) (*models.Region, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+regionCols+` FROM regions WHERE id=?`, id)
	r, err := scanRegion(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) GetRegionBySlug(ctx context.Context, slug string) (*models.Region, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT `+regionCols+` FROM regions WHERE slug=?`, slug)
	r, err := scanRegion(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) CreateRegion(ctx context.Context, r *models.Region) (int64, error) {
	a := 0
	if r.IsActive {
		a = 1
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO regions (name, slug, color, geojson, is_active, sort_order)
		VALUES (?, ?, ?, ?, ?, ?)`,
		r.Name, r.Slug, r.Color, nullEmpty(r.GeoJSON), a, r.SortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateRegion(ctx context.Context, r *models.Region) error {
	a := 0
	if r.IsActive {
		a = 1
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE regions SET name=?, slug=?, color=?, geojson=?, is_active=?, sort_order=?,
			updated_at=datetime('now') WHERE id=?`,
		r.Name, r.Slug, r.Color, nullEmpty(r.GeoJSON), a, r.SortOrder, r.ID)
	return err
}

func (s *Store) DeleteRegion(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM regions WHERE id=?`, id)
	return err
}

// RenameRegion also updates the denormalised TEXT columns so existing filters
// and list pages keep showing the right wilayah name.
func (s *Store) RenameRegion(ctx context.Context, oldName, newName string) error {
	if oldName == "" || newName == "" || oldName == newName {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE reports SET region=? WHERE region=?`, newName, oldName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE alert_preferences SET region=? WHERE region=?`, newName, oldName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE facilities SET region=? WHERE region=?`, newName, oldName); err != nil {
		return err
	}
	return tx.Commit()
}

// ResolveRegionID returns the smallest-area active region containing the point.
// Overlapping wilayah: smallest containing polygon wins (same rule as zones).
// Regions without a drawn polygon are skipped.
func (s *Store) ResolveRegionID(ctx context.Context, lat, lng float64) *int64 {
	list, err := s.ListRegions(ctx, true)
	if err != nil {
		return nil
	}
	var bestID *int64
	bestArea := math.MaxFloat64
	bestSort := int(^uint(0) >> 1)
	for _, r := range list {
		if !r.HasPolygon() || !geo.PointInGeoJSON(lat, lng, r.GeoJSON) {
			continue
		}
		area := geo.ApproxAreaGeoJSON(r.GeoJSON)
		if area <= 0 {
			area = math.MaxFloat64 / 2
		}
		if area < bestArea || (area == bestArea && r.SortOrder < bestSort) {
			id := r.ID
			bestID = &id
			bestArea = area
			bestSort = r.SortOrder
		}
	}
	return bestID
}

// ResolveRegionName is ResolveRegionID but returns the name for the TEXT column.
// Empty string means "no drawn wilayah contains this point".
func (s *Store) ResolveRegionName(ctx context.Context, lat, lng float64) string {
	id := s.ResolveRegionID(ctx, lat, lng)
	if id == nil {
		return ""
	}
	r, err := s.GetRegion(ctx, *id)
	if err != nil || r == nil {
		return ""
	}
	return r.Name
}

// CountReportsInRegionPolygon counts reports whose pin falls inside the region's
// polygon. Runtime query, never stored.
func (s *Store) CountReportsInRegionPolygon(ctx context.Context, regionID int64) (int, error) {
	r, err := s.GetRegion(ctx, regionID)
	if err != nil || r == nil || !r.HasPolygon() {
		return 0, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT latitude, longitude FROM reports WHERE latitude IS NOT NULL AND longitude IS NOT NULL`)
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
		if geo.PointInGeoJSON(lat, lng, r.GeoJSON) {
			n++
		}
	}
	return n, rows.Err()
}
