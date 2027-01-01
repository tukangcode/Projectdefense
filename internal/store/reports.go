package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"civil-defense/internal/models"
)

const reportSelectCols = `
	r.id, r.revision, r.priority, r.title, r.category_id, c.name, c.color, c.icon, COALESCE(r.description,''),
	COALESCE(r.location_name,''), r.latitude, r.longitude, r.region, r.incident_time,
	COALESCE(r.source,''), COALESCE(r.photo_path,''), COALESCE(r.reference_links,'[]'),
	COALESCE(r.image_links,'[]'), r.status, COALESCE(r.expires_at,''), r.radius_miles, r.zone_id,
	r.created_by, r.created_at, r.updated_at,
	COALESCE(r.reporter_name,''), COALESCE(r.reporter_contact,''), COALESCE(r.moderation_note,''),
	r.telegram_chat_id, r.telegram_message_id`

func (s *Store) HomeStats(ctx context.Context) (models.HomeStats, error) {
	var st models.HomeStats
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE status NOT IN ('selesai','belum_diverifikasi')`).Scan(&st.Active)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE date(created_at, 'localtime') = date('now', 'localtime') AND status != 'belum_diverifikasi'`).Scan(&st.Today)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE status IN ('diverifikasi','berlangsung')`).Scan(&st.Verified)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE status != 'belum_diverifikasi'`).Scan(&st.Total)
	return st, nil
}

func (s *Store) RecentReports(ctx context.Context, limit int) ([]models.Report, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT `+reportSelectCols+`
		FROM reports r
		JOIN categories c ON c.id = r.category_id
		WHERE r.status NOT IN ('selesai','belum_diverifikasi')
		ORDER BY r.created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReports(rows)
}

func (s *Store) CategoryStats(ctx context.Context) ([]models.Category, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id, c.name, c.slug, c.color, c.icon, c.is_active, c.sort_order,
		       COUNT(r.id) as total
		FROM categories c
		LEFT JOIN reports r ON c.id = r.category_id AND r.status NOT IN ('selesai','belum_diverifikasi')
		WHERE c.is_active = 1
		GROUP BY c.id
		ORDER BY total DESC, c.sort_order`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Category
	for rows.Next() {
		var c models.Category
		var active, total int
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Color, &c.Icon, &active, &c.SortOrder, &total); err != nil {
			return nil, err
		}
		c.IsActive = active == 1
		c.SortOrder = total
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanReports(rows *sql.Rows) ([]models.Report, error) {
	var out []models.Report
	for rows.Next() {
		r, err := scanReportRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

type scannable interface {
	Scan(dest ...any) error
}

func scanReportRow(sc scannable) (*models.Report, error) {
	var r models.Report
	var lat, lng sql.NullFloat64
	var createdBy, zoneID, tgChat, tgMsg sql.NullInt64
	var radius sql.NullFloat64
	if err := sc.Scan(&r.ID, &r.Revision, &r.Priority, &r.Title, &r.CategoryID, &r.CategoryName, &r.CategoryColor, &r.CategoryIcon,
		&r.Description, &r.LocationName, &lat, &lng, &r.Region, &r.IncidentTime,
		&r.Source, &r.PhotoPath, &r.ReferenceLinks, &r.ImageLinks, &r.Status, &r.ExpiresAt, &radius, &zoneID,
		&createdBy, &r.CreatedAt, &r.UpdatedAt,
		&r.ReporterName, &r.ReporterContact, &r.ModerationNote,
		&tgChat, &tgMsg); err != nil {
		return nil, err
	}
	r.Latitude = nullFloat(lat)
	r.Longitude = nullFloat(lng)
	r.RadiusMiles = nullFloat(radius)
	r.CreatedBy = nullInt64(createdBy)
	r.ZoneID = nullInt64(zoneID)
	r.TelegramChatID = nullInt64(tgChat)
	r.TelegramMessageID = nullInt64(tgMsg)
	return &r, nil
}

func (s *Store) MapReports(ctx context.Context, f models.MapFilters) ([]models.Report, error) {
	where := []string{"1=1"}
	args := []any{}

	if !f.ShowCompleted {
		where = append(where, "r.status != 'selesai'")
	}
	// Citizen submissions stay off the public map until moderated.
	if !f.ShowPending {
		where = append(where, "r.status != 'belum_diverifikasi'")
	}
	if f.IncidentDate != "" {
		where = append(where, "date(r.incident_time) = ?")
		args = append(args, f.IncidentDate)
	} else {
		window := f.EventWindow
		if window == "" {
			window = "24h"
		}
		if interval, ok := models.EventWindows[window]; ok {
			mod := sqliteInterval(interval)
			where = append(where, "r.incident_time >= datetime('now', 'localtime', ?)")
			args = append(args, mod)
		}
	}
	if f.Region != "" {
		where = append(where, "r.region = ?")
		args = append(args, f.Region)
	}
	if f.CategoryID > 0 {
		where = append(where, "r.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if f.Status != "" && models.ValidStatus(f.Status) {
		where = append(where, "r.status = ?")
		args = append(args, f.Status)
	}
	if f.ZoneID > 0 {
		where = append(where, "r.zone_id = ?")
		args = append(args, f.ZoneID)
	}

	q := fmt.Sprintf(`
		SELECT %s
		FROM reports r
		JOIN categories c ON c.id = r.category_id
		WHERE %s
		ORDER BY r.created_at DESC`, reportSelectCols, strings.Join(where, " AND "))

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReports(rows)
}

func sqliteInterval(mysqlInterval string) string {
	parts := strings.Fields(strings.ToUpper(mysqlInterval))
	if len(parts) != 2 {
		return "-24 hours"
	}
	n := parts[0]
	unit := strings.ToLower(parts[1])
	switch unit {
	case "hour":
		unit = "hours"
	case "day":
		unit = "days"
	case "month":
		unit = "months"
	case "year":
		unit = "years"
	}
	return "-" + n + " " + unit
}

// GetReport loads one report for the admin moderation views. It does not filter
// by status: staff need to see reports that are still belum_diverifikasi.
//
// The public detail page must not use this. Pending reports are hidden from the
// map and the home lists, so exposing them by sequential id would leak a report
// that has not been approved. Use GetPublicReport there.
func (s *Store) GetReport(ctx context.Context, id int64) (*models.Report, error) {
	return s.getReport(ctx, id, false)
}

// GetPublicReport is GetReport for anonymous callers: a report that is still
// awaiting moderation is returned as not found.
func (s *Store) GetPublicReport(ctx context.Context, id int64) (*models.Report, error) {
	return s.getReport(ctx, id, true)
}

func (s *Store) getReport(ctx context.Context, id int64, public bool) (*models.Report, error) {
	q := `
		SELECT r.id, r.revision, r.priority, r.title, r.category_id, c.name, c.color, c.icon, COALESCE(r.description,''),
		       COALESCE(r.location_name,''), r.latitude, r.longitude, r.region, r.incident_time,
		       COALESCE(r.source,''), COALESCE(r.photo_path,''), COALESCE(r.reference_links,'[]'),
		       COALESCE(r.image_links,'[]'), r.status, COALESCE(r.expires_at,''), r.radius_miles, r.zone_id,
		       r.created_by, COALESCE(u.username,''), COALESCE(z.name,''),
		       r.created_at, r.updated_at,
		       COALESCE(r.reporter_name,''), COALESCE(r.reporter_contact,''), COALESCE(r.moderation_note,''),
		       r.telegram_chat_id, r.telegram_message_id
		FROM reports r
		JOIN categories c ON c.id = r.category_id
		LEFT JOIN users u ON u.id = r.created_by
		LEFT JOIN zones z ON z.id = r.zone_id
		WHERE r.id = ?`
	if public {
		q += ` AND r.status != 'belum_diverifikasi'`
	}
	row := s.DB.QueryRowContext(ctx, q, id)
	var r models.Report
	var lat, lng, radius sql.NullFloat64
	var createdBy, zoneID, tgChat, tgMsg sql.NullInt64
	var reporterName, reporterContact, moderationNote string
	err := row.Scan(&r.ID, &r.Revision, &r.Priority, &r.Title, &r.CategoryID, &r.CategoryName, &r.CategoryColor, &r.CategoryIcon,
		&r.Description, &r.LocationName, &lat, &lng, &r.Region, &r.IncidentTime,
		&r.Source, &r.PhotoPath, &r.ReferenceLinks, &r.ImageLinks, &r.Status, &r.ExpiresAt, &radius, &zoneID,
		&createdBy, &r.Creator, &r.ZoneName, &r.CreatedAt, &r.UpdatedAt,
		&reporterName, &reporterContact, &moderationNote, &tgChat, &tgMsg)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Latitude = nullFloat(lat)
	r.Longitude = nullFloat(lng)
	r.RadiusMiles = nullFloat(radius)
	r.CreatedBy = nullInt64(createdBy)
	r.ZoneID = nullInt64(zoneID)
	if !public {
		r.ReporterName = reporterName
		r.ReporterContact = reporterContact
		r.ModerationNote = moderationNote
		r.TelegramChatID = nullInt64(tgChat)
		r.TelegramMessageID = nullInt64(tgMsg)
	}
	return &r, nil
}

func (s *Store) ListReportsAdmin(ctx context.Context, status, region string, categoryID int64, search string, limit, offset int) ([]models.Report, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if status != "" && models.ValidStatus(status) {
		where = append(where, "r.status = ?")
		args = append(args, status)
	}
	if region != "" {
		where = append(where, "r.region = ?")
		args = append(args, region)
	}
	if categoryID > 0 {
		where = append(where, "r.category_id = ?")
		args = append(args, categoryID)
	}
	if search != "" {
		where = append(where, "(r.title LIKE ? OR r.description LIKE ? OR r.location_name LIKE ?)")
		like := "%" + search + "%"
		args = append(args, like, like, like)
	}
	wsql := strings.Join(where, " AND ")

	var total int
	countArgs := append([]any{}, args...)
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports r WHERE `+wsql, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`
		SELECT %s
		FROM reports r
		JOIN categories c ON c.id = r.category_id
		WHERE %s
		ORDER BY r.created_at DESC
		LIMIT ? OFFSET ?`, reportSelectCols, wsql), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := scanReports(rows)
	return list, total, err
}

func (s *Store) CreateReport(ctx context.Context, r *models.Report) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO reports (title, category_id, description, location_name, latitude, longitude,
			region, incident_time, source, photo_path, reference_links, image_links, status,
			expires_at, radius_miles, zone_id, created_by, reporter_name, reporter_contact, moderation_note,
			telegram_chat_id, telegram_message_id, priority)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Title, r.CategoryID, r.Description, r.LocationName, r.Latitude, r.Longitude,
		r.Region, r.IncidentTime, r.Source, nullEmpty(r.PhotoPath), nullEmpty(r.ReferenceLinks),
		nullEmpty(r.ImageLinks), r.Status, nullEmpty(r.ExpiresAt), nullFloatPtr(r.RadiusMiles),
		nullIntPtr(r.ZoneID), r.CreatedBy,
		nullEmpty(r.ReporterName), nullEmpty(r.ReporterContact), nullEmpty(r.ModerationNote),
		nullIntPtr(r.TelegramChatID), nullIntPtr(r.TelegramMessageID), r.Priority)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateReport(ctx context.Context, r *models.Report) error {
	res, err := s.DB.ExecContext(ctx, `
		UPDATE reports SET revision=revision+1, priority=?, title=?, category_id=?, description=?, location_name=?, latitude=?, longitude=?,
			region=?, incident_time=?, source=?, photo_path=?, reference_links=?, image_links=?,
			status=?, expires_at=?, radius_miles=?, zone_id=?, updated_at=datetime('now'),
			reporter_name=?, reporter_contact=?, moderation_note=?
		WHERE id=? AND revision=?`,
		r.Priority, r.Title, r.CategoryID, r.Description, r.LocationName, r.Latitude, r.Longitude,
		r.Region, r.IncidentTime, r.Source, nullEmpty(r.PhotoPath), nullEmpty(r.ReferenceLinks),
		nullEmpty(r.ImageLinks), r.Status, nullEmpty(r.ExpiresAt), nullFloatPtr(r.RadiusMiles), nullIntPtr(r.ZoneID),
		nullEmpty(r.ReporterName), nullEmpty(r.ReporterContact), nullEmpty(r.ModerationNote), r.ID, r.Revision)
	return reportWriteResult(res, err)
}

// reportWriteResult returns a conflict for an outdated form, even if two
// updates arrive within the same second.
func reportWriteResult(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return sql.ErrNoRows
	}
	return nil
}

// ApproveReport preserves a manual expiry. An old incident may already have
// ended by the time moderation finishes. Archive it without a live alert.
func (s *Store) ApproveReport(ctx context.Context, r *models.Report, note string) error {
	expiry := r.ExpiresAt
	if expiry == "" {
		cat, err := s.GetCategory(ctx, r.CategoryID)
		if err != nil {
			return err
		}
		if cat == nil {
			return sql.ErrNoRows
		}
		expiry = ComputeExpiresAt(r.IncidentTime, cat.DefaultTTLHours)
	}
	var status string
	err := s.DB.QueryRowContext(ctx, `
		UPDATE reports SET status=CASE WHEN datetime(?) <= datetime('now','localtime')
			THEN 'selesai' ELSE 'diverifikasi' END,
			expires_at=?, moderation_note=?, updated_at=datetime('now'), revision=revision+1
		WHERE id=? AND revision=? AND status='belum_diverifikasi'
		RETURNING status`, nullEmpty(expiry), nullEmpty(expiry), nullEmpty(note), r.ID, r.Revision).Scan(&status)
	if err == nil {
		r.Status, r.ExpiresAt = status, expiry
		r.Revision++
	}
	return err
}

func (s *Store) RejectReport(ctx context.Context, id, revision int64, reason string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO incident_events(ticket,receipt_user,receipt_title,kind,status,message)
		SELECT id,created_by,title,'rejected','ditolak',? FROM reports
		WHERE id=? AND revision=? AND status='belum_diverifikasi' AND created_by IS NOT NULL`,
		reason, id, revision)
	if err != nil {
		return err
	}
	if err := reportWriteResult(tx.ExecContext(ctx, `
		DELETE FROM reports WHERE id=? AND revision=? AND status='belum_diverifikasi'`, id, revision)); err != nil {
		return err
	}
	return tx.Commit()
}

// PendingReportCount returns how many citizen reports await moderation.
func (s *Store) PendingReportCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM reports WHERE status = 'belum_diverifikasi'`).Scan(&n)
	return n, err
}

func (s *Store) DeleteReport(ctx context.Context, id, revision int64) error {
	return reportWriteResult(s.DB.ExecContext(ctx, `DELETE FROM reports WHERE id=? AND revision=?`, id, revision))
}

// ExpireDueReports marks active reports past expires_at as selesai. Returns count.
func (s *Store) ExpireDueReports(ctx context.Context) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `
		UPDATE reports SET status='selesai', revision=revision+1, updated_at=datetime('now')
		WHERE status IN ('diverifikasi','berlangsung')
		  AND expires_at IS NOT NULL
		  AND expires_at != ''
		  AND datetime(expires_at) <= datetime('now', 'localtime')`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ComputeExpiresAt from category TTL + incident time (or now).
func ComputeExpiresAt(incidentTime string, ttlHours *int) string {
	if ttlHours == nil || *ttlHours <= 0 {
		return ""
	}
	base := time.Now()
	if incidentTime != "" {
		layouts := []string{"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02T15:04"}
		for _, l := range layouts {
			if t, err := time.ParseInLocation(l, incidentTime, time.Local); err == nil {
				base = t
				break
			}
		}
	}
	return base.Add(time.Duration(*ttlHours) * time.Hour).Format("2006-01-02 15:04:05")
}
