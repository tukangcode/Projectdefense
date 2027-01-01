package store

import (
	"context"
	"time"
)

// StatusCount is one bucket of the reports-by-status / by-category totals.
type StatusCount struct {
	Key   string
	Label string
	Count int
}

// DailyCount is one day of report volume.
type DailyCount struct {
	Day   string // YYYY-MM-DD
	Count int
}

// ReportStatusTotals counts reports per status, public-safe order.
func (s *Store) ReportStatusTotals(ctx context.Context) ([]StatusCount, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT status, COUNT(*) FROM reports GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatusCount{}
	for rows.Next() {
		var c StatusCount
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ReportCategoryTotals counts reports per category (active categories only,
// ordered by sort order) so the chart matches the public taxonomy.
func (s *Store) ReportCategoryTotals(ctx context.Context) ([]StatusCount, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.name, COUNT(r.id)
		  FROM categories c LEFT JOIN reports r ON r.category_id = c.id
		 WHERE c.is_active = 1
		 GROUP BY c.id, c.name, c.sort_order
		 ORDER BY c.sort_order, c.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatusCount{}
	for rows.Next() {
		var c StatusCount
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ReportDailyVolume counts reports created per day for the last n days.
func (s *Store) ReportDailyVolume(ctx context.Context, days int) ([]DailyCount, error) {
	since := time.Now().AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `
		SELECT substr(created_at, 1, 10) AS day, COUNT(*)
		  FROM reports
		 WHERE substr(created_at, 1, 10) >= ?
		 GROUP BY day ORDER BY day`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDay := map[string]int{}
	order := []DailyCount{}
	for rows.Next() {
		var d DailyCount
		if err := rows.Scan(&d.Day, &d.Count); err != nil {
			return nil, err
		}
		byDay[d.Day] = d.Count
		order = append(order, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// fill the gapless day range so the chart has no holes
	out := []DailyCount{}
	start, _ := time.Parse("2006-01-02", since)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		out = append(out, DailyCount{Day: day, Count: byDay[day]})
	}
	return out, nil
}

// SourceTotals counts reports per intake channel (web form vs Telegram bot).
func (s *Store) SourceTotals(ctx context.Context) ([]StatusCount, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT COALESCE(NULLIF(source,''), 'web'), COUNT(*) FROM reports GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StatusCount{}
	for rows.Next() {
		var c StatusCount
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
