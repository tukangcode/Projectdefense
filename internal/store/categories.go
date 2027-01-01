package store

import (
	"context"
	"errors"

	"civil-defense/internal/models"
)

// ErrCategoryInUse is returned by DeleteCategory when reports still reference it.
var ErrCategoryInUse = errors.New("kategori masih dipakai laporan")

// CreateCategory inserts a new category and returns its id.
func (s *Store) CreateCategory(ctx context.Context, c *models.Category) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO categories (name, slug, color, icon, description, is_active, sort_order, default_ttl_hours)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Slug, c.Color, c.Icon, nullEmpty(c.Description), boolInt(c.IsActive), c.SortOrder, ttlValue(c.DefaultTTLHours))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateCategory saves all editable category fields.
func (s *Store) UpdateCategory(ctx context.Context, c *models.Category) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE categories SET name=?, slug=?, color=?, icon=?, description=?, is_active=?,
		       sort_order=?, default_ttl_hours=?
		WHERE id=?`,
		c.Name, c.Slug, c.Color, c.Icon, nullEmpty(c.Description), boolInt(c.IsActive),
		c.SortOrder, ttlValue(c.DefaultTTLHours), c.ID)
	return err
}

// DeleteCategory removes a category, refusing while reports still reference it.
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE category_id=?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrCategoryInUse
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM categories WHERE id=?`, id)
	return err
}

// CategorySlugTaken reports whether slug is already used by another category.
func (s *Store) CategorySlugTaken(ctx context.Context, slug string, excludeID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM categories WHERE slug=? AND id<>?`, slug, excludeID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// CountReportsForCategory returns how many reports use the category.
func (s *Store) CountReportsForCategory(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE category_id=?`, id).Scan(&n)
	return n, err
}

// CategoryReportCounts returns report counts keyed by category id (all statuses).
func (s *Store) CategoryReportCounts(ctx context.Context) (map[int64]int, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT category_id, COUNT(*) FROM reports GROUP BY category_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]int)
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func ttlValue(hours *int) any {
	if hours == nil {
		return nil
	}
	return *hours
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
