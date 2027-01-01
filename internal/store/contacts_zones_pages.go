package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"civil-defense/internal/geo"
	"civil-defense/internal/models"
)

// ---------- Emergency contacts ----------

func (s *Store) ListEmergencyContacts(ctx context.Context) ([]models.EmergencyContact, error) {
	list, _, err := s.ListEmergencyContactsAdmin(ctx, true, 500, 0)
	return list, err
}

func (s *Store) ListEmergencyContactsAdmin(ctx context.Context, activeOnly bool, limit, offset int) ([]models.EmergencyContact, int, error) {
	where := "1=1"
	args := []any{}
	if activeOnly {
		where += " AND is_active = 1"
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM emergency_contacts WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, name, phone, COALESCE(category,''), region, COALESCE(address,''),
		       COALESCE(pic_name,''), COALESCE(notes,''), is_active, sort_order
		FROM emergency_contacts WHERE `+where+`
		ORDER BY CASE WHEN region = 'Semua Wilayah' THEN 0 ELSE 1 END, region, sort_order, name
		LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.EmergencyContact
	for rows.Next() {
		var c models.EmergencyContact
		var active int
		if err := rows.Scan(&c.ID, &c.Name, &c.Phone, &c.Category, &c.Region, &c.Address,
			&c.PicName, &c.Notes, &active, &c.SortOrder); err != nil {
			return nil, 0, err
		}
		c.IsActive = active == 1
		out = append(out, c)
	}
	return out, total, rows.Err()
}

func (s *Store) GetEmergencyContact(ctx context.Context, id int64) (*models.EmergencyContact, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, phone, COALESCE(category,''), region, COALESCE(address,''),
		       COALESCE(pic_name,''), COALESCE(notes,''), is_active, sort_order
		FROM emergency_contacts WHERE id=?`, id)
	var c models.EmergencyContact
	var active int
	err := row.Scan(&c.ID, &c.Name, &c.Phone, &c.Category, &c.Region, &c.Address,
		&c.PicName, &c.Notes, &active, &c.SortOrder)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.IsActive = active == 1
	return &c, nil
}

func (s *Store) CreateEmergencyContact(ctx context.Context, c *models.EmergencyContact) (int64, error) {
	a := 0
	if c.IsActive {
		a = 1
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO emergency_contacts (name, phone, category, region, address, pic_name, notes, is_active, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Phone, c.Category, c.Region, c.Address, c.PicName, c.Notes, a, c.SortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateEmergencyContact(ctx context.Context, c *models.EmergencyContact) error {
	a := 0
	if c.IsActive {
		a = 1
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE emergency_contacts SET name=?, phone=?, category=?, region=?, address=?,
			pic_name=?, notes=?, is_active=?, sort_order=? WHERE id=?`,
		c.Name, c.Phone, c.Category, c.Region, c.Address, c.PicName, c.Notes, a, c.SortOrder, c.ID)
	return err
}

func (s *Store) DeleteEmergencyContact(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM emergency_contacts WHERE id=?`, id)
	return err
}

// ---------- Zones ----------

func (s *Store) ListZones(ctx context.Context, activeOnly bool) ([]models.Zone, error) {
	q := `SELECT id, name, slug, color, geojson, is_active, sort_order FROM zones`
	if activeOnly {
		q += ` WHERE is_active = 1`
	}
	q += ` ORDER BY sort_order, name`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Zone{}
	for rows.Next() {
		var z models.Zone
		var active int
		if err := rows.Scan(&z.ID, &z.Name, &z.Slug, &z.Color, &z.GeoJSON, &active, &z.SortOrder); err != nil {
			return nil, err
		}
		z.IsActive = active == 1
		out = append(out, z)
	}
	return out, rows.Err()
}

func (s *Store) GetZone(ctx context.Context, id int64) (*models.Zone, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, slug, color, geojson, is_active, sort_order FROM zones WHERE id=?`, id)
	var z models.Zone
	var active int
	err := row.Scan(&z.ID, &z.Name, &z.Slug, &z.Color, &z.GeoJSON, &active, &z.SortOrder)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	z.IsActive = active == 1
	return &z, nil
}

func (s *Store) CreateZone(ctx context.Context, z *models.Zone) (int64, error) {
	a := 0
	if z.IsActive {
		a = 1
	}
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO zones (name, slug, color, geojson, is_active, sort_order)
		VALUES (?, ?, ?, ?, ?, ?)`, z.Name, z.Slug, z.Color, z.GeoJSON, a, z.SortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateZone(ctx context.Context, z *models.Zone) error {
	a := 0
	if z.IsActive {
		a = 1
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE zones SET name=?, slug=?, color=?, geojson=?, is_active=?, sort_order=?,
			updated_at=datetime('now') WHERE id=?`,
		z.Name, z.Slug, z.Color, z.GeoJSON, a, z.SortOrder, z.ID)
	return err
}

func (s *Store) DeleteZone(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM zones WHERE id=?`, id)
	return err
}

// ResolveZoneID picks the smallest-area zone containing the point.
// Overlaps / enclaves are allowed: e.g. large "Wabah" + small "Safe Zone" inside →
// a pin in the safe enclave resolves to Safe Zone (smallest area wins).
// sort_order is only a tie-breaker when areas are equal.
func (s *Store) ResolveZoneID(ctx context.Context, lat, lng float64) *int64 {
	zones, err := s.ListZones(ctx, true)
	if err != nil {
		return nil
	}
	var bestID *int64
	bestArea := math.MaxFloat64
	bestSort := int(^uint(0) >> 1)
	for _, z := range zones {
		if !geo.PointInGeoJSON(lat, lng, z.GeoJSON) {
			continue
		}
		area := geo.ApproxAreaGeoJSON(z.GeoJSON)
		if area <= 0 {
			area = math.MaxFloat64 / 2
		}
		if area < bestArea || (area == bestArea && z.SortOrder < bestSort) {
			id := z.ID
			bestID = &id
			bestArea = area
			bestSort = z.SortOrder
		}
	}
	return bestID
}

// ---------- Site pages ----------

func (s *Store) GetSitePage(ctx context.Context, slug string) (*models.SitePage, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT slug, title, body_html, updated_at, updated_by FROM site_pages WHERE slug=?`, slug)
	var p models.SitePage
	var updatedBy sql.NullInt64
	err := row.Scan(&p.Slug, &p.Title, &p.BodyHTML, &p.UpdatedAt, &updatedBy)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.UpdatedBy = nullInt64(updatedBy)
	return &p, nil
}

func (s *Store) UpsertSitePage(ctx context.Context, slug, title, body string, userID *int64) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO site_pages (slug, title, body_html, updated_at, updated_by)
		VALUES (?, ?, ?, datetime('now'), ?)
		ON CONFLICT(slug) DO UPDATE SET
			title=excluded.title,
			body_html=excluded.body_html,
			updated_at=datetime('now'),
			updated_by=excluded.updated_by`,
		slug, title, body, nullIntPtr(userID))
	return err
}

func (s *Store) ListSitePages(ctx context.Context) ([]models.SitePage, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT slug, title, body_html, updated_at, updated_by FROM site_pages ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.SitePage
	for rows.Next() {
		var p models.SitePage
		var updatedBy sql.NullInt64
		if err := rows.Scan(&p.Slug, &p.Title, &p.BodyHTML, &p.UpdatedAt, &updatedBy); err != nil {
			return nil, err
		}
		p.UpdatedBy = nullInt64(updatedBy)
		out = append(out, p)
	}
	return out, rows.Err()
}

func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = fmt.Sprintf("zone-%d", time.Now().Unix())
	}
	return out
}
