package store

import (
	"context"
	"database/sql"
	"civil-defense/internal/models"
)

const dedicatedMapCols = `id, name, slug, COALESCE(description,''), COALESCE(icon,'map'), COALESCE(color,'#06525c'), COALESCE(region,''), category_id, COALESCE(facility_type,''), COALESCE(event_window,'1y'), is_active, sort_order`

func scanDedicatedMap(sc interface{ Scan(...any) error }) (*models.DedicatedMap, error) {
	m := &models.DedicatedMap{}
	var active int
	err := sc.Scan(&m.ID, &m.Name, &m.Slug, &m.Description, &m.Icon, &m.Color, &m.Region, &m.CategoryID, &m.FacilityType, &m.EventWindow, &active, &m.SortOrder)
	m.IsActive = active == 1
	return m, err
}

func (s *Store) ListDedicatedMaps(ctx context.Context, activeOnly bool) ([]models.DedicatedMap, error) {
	q := `SELECT ` + dedicatedMapCols + ` FROM dedicated_maps`
	if activeOnly {
		q += ` WHERE is_active=1`
	}
	q += ` ORDER BY sort_order, name`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.DedicatedMap{}
	for rows.Next() {
		m, err := scanDedicatedMap(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (s *Store) GetDedicatedMap(ctx context.Context, id int64) (*models.DedicatedMap, error) {
	m, err := scanDedicatedMap(s.DB.QueryRowContext(ctx, `SELECT `+dedicatedMapCols+` FROM dedicated_maps WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

func (s *Store) GetDedicatedMapBySlug(ctx context.Context, slug string, activeOnly bool) (*models.DedicatedMap, error) {
	q := `SELECT ` + dedicatedMapCols + ` FROM dedicated_maps WHERE slug=?`
	if activeOnly {
		q += ` AND is_active=1`
	}
	m, err := scanDedicatedMap(s.DB.QueryRowContext(ctx, q, slug))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

func (s *Store) CreateDedicatedMap(ctx context.Context, m *models.DedicatedMap) (int64, error) {
	a := 0
	if m.IsActive {
		a = 1
	}
	r, err := s.DB.ExecContext(ctx, `INSERT INTO dedicated_maps (name,slug,description,icon,color,region,category_id,facility_type,event_window,is_active,sort_order) VALUES (?,?,?,?,?,?,?,?,?,?,?)`, m.Name, m.Slug, m.Description, m.Icon, m.Color, m.Region, m.CategoryID, m.FacilityType, m.EventWindow, a, m.SortOrder)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateDedicatedMap(ctx context.Context, m *models.DedicatedMap) error {
	a := 0
	if m.IsActive {
		a = 1
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE dedicated_maps SET name=?,slug=?,description=?,icon=?,color=?,region=?,category_id=?,facility_type=?,event_window=?,is_active=?,sort_order=?,updated_at=datetime('now') WHERE id=?`, m.Name, m.Slug, m.Description, m.Icon, m.Color, m.Region, m.CategoryID, m.FacilityType, m.EventWindow, a, m.SortOrder, m.ID)
	return err
}

func (s *Store) DeleteDedicatedMap(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM dedicated_maps WHERE id=?`, id)
	return err
}
