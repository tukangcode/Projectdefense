package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"civil-defense/internal/models"
)

type Activity struct {
	ID, Ticket, Revision int64
	Title, Label, Status string
	When, Kind, Message  string
	Priority             int
	Public, Mine, Unread bool
	Digest               bool
}

func (v Activity) Number() string { return fmt.Sprintf("KCD-%06d", v.Ticket) }

func (v Activity) State() string {
	if v.Status == "ditolak" {
		return "Ditolak"
	}
	return models.Statuses[v.Status]
}

func (v Activity) Level() string {
	return [...]string{"Normal", "Penting", "Mendesak"}[v.Priority]
}

var eventNames = map[string]string{
	"submitted": "Laporan diterima", "published": "Laporan disetujui",
	"baseline": "Status saat migrasi", "status": "Status berubah",
	"review": "Ditinjau kembali", "edited": "Data diperbarui",
	"update": "Perkembangan", "correction": "Koreksi",
	"question": "Petugas meminta informasi", "reply": "Jawaban pelapor",
	"rejected": "Laporan ditolak",
}

func (s *Store) Timeline(ctx context.Context, id int64, private bool) ([]Activity, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT e.id,e.kind,e.status,e.message,e.public,e.priority,
		       strftime('%d/%m/%Y %H:%M',e.created_at,'+8 hours')
		FROM incident_events e JOIN reports r ON r.id=e.report_id
		WHERE r.id=? AND (? OR (e.public=1 AND r.status!='belum_diverifikasi'))
		ORDER BY e.id DESC`, id, private)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Activity
	for rows.Next() {
		var v Activity
		if err := rows.Scan(&v.ID, &v.Kind, &v.Status, &v.Message, &v.Public, &v.Priority, &v.When); err != nil {
			return nil, err
		}
		v.Label = eventNames[v.Kind]
		list = append(list, v)
	}
	return list, rows.Err()
}

// AddActivity serializes conversation and moderation with the same revision.
// The caller enforces the staff gate for every action except a reporter reply.
func (s *Store) AddActivity(ctx context.Context, id, revision, actor int64, kind, message string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	condition := ""
	switch kind {
	case "update", "correction":
		condition = "status!='belum_diverifikasi'"
	case "question":
		condition = "status='belum_diverifikasi' AND created_by IS NOT NULL"
	case "reply":
		condition = `status='belum_diverifikasi' AND created_by=? AND
			(SELECT kind FROM incident_events WHERE report_id=reports.id ORDER BY id DESC LIMIT 1)='question'`
	default:
		return sql.ErrNoRows
	}
	args := []any{id, revision}
	if kind == "reply" {
		args = append(args, actor)
	}
	err = reportWriteResult(tx.ExecContext(ctx, `UPDATE reports SET revision=revision+1,
		updated_at=datetime('now') WHERE id=? AND revision=? AND `+condition, args...))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO incident_events(ticket,report_id,kind,status,message,public,priority)
		SELECT id,id,?,status,?,status!='belum_diverifikasi',priority FROM reports WHERE id=?`,
		kind, message, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) MyReports(ctx context.Context, uid, ticket int64, status string, offset int) ([]Activity, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT ticket,title,status,revision,priority,message,kind,
		       strftime('%d/%m/%Y %H:%M',stamp,'+8 hours')
		FROM (
			SELECT r.id AS ticket,r.title,r.status,r.revision,r.priority,coalesce(e.message,'') AS message,
				coalesce(e.kind,'') AS kind,coalesce(e.created_at,r.updated_at) AS stamp
			FROM reports r LEFT JOIN incident_events e ON e.id=(
				SELECT id FROM incident_events WHERE report_id=r.id ORDER BY id DESC LIMIT 1)
			WHERE r.created_by=?
			UNION ALL
			SELECT ticket,receipt_title,status,0,0,message,kind,created_at FROM incident_events WHERE receipt_user=?
		) WHERE (?=0 OR ticket=?) AND (?='' OR status=?)
		ORDER BY stamp DESC,ticket DESC LIMIT 21 OFFSET ?`, uid, uid, ticket, ticket, status, status, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Activity
	for rows.Next() {
		var v Activity
		if err := rows.Scan(&v.Ticket, &v.Title, &v.Status, &v.Revision, &v.Priority, &v.Message, &v.Kind, &v.When); err != nil {
			return nil, err
		}
		v.Public = v.Status != "belum_diverifikasi" && v.Status != "ditolak"
		list = append(list, v)
	}
	return list, rows.Err()
}

type Preferences struct {
	Frequency, Region string
	Category          int64
	Minimum           int
	Updates           bool
}

func (s *Store) Preferences(ctx context.Context, uid int64) (Preferences, error) {
	var p Preferences
	err := s.DB.QueryRowContext(ctx, `SELECT frequency,region,category_id,minimum,updates
		FROM alert_preferences WHERE user_id=?`, uid).Scan(&p.Frequency, &p.Region, &p.Category, &p.Minimum, &p.Updates)
	if err == sql.ErrNoRows {
		return Preferences{Frequency: "off", Updates: true}, nil
	}
	return p, err
}

func (s *Store) SavePreferences(ctx context.Context, uid int64, p Preferences) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO alert_preferences(user_id,frequency,region,category_id,minimum,updates)
		VALUES(?,?,?,?,?,?) ON CONFLICT(user_id) DO UPDATE SET frequency=excluded.frequency,
		region=excluded.region,category_id=excluded.category_id,minimum=excluded.minimum,updates=excluded.updates`,
		uid, p.Frequency, p.Region, p.Category, p.Minimum, p.Updates)
	if err != nil {
		return err
	}
	// Discard only queued entries that no longer match the new settings.
	_, err = tx.ExecContext(ctx, `DELETE FROM notifications WHERE user_id=? AND personal=0 AND deliver_at>datetime('now')
		AND (?!='daily' OR event_id NOT IN (
			SELECT e.id FROM incident_events e JOIN reports r ON r.id=e.report_id
			WHERE (?='' OR r.region=?) AND (?=0 OR r.category_id=?) AND e.priority>=?
			AND (? OR e.kind='published')))`, uid, p.Frequency, p.Region, p.Region, p.Category, p.Category, p.Minimum, p.Updates)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Unread(ctx context.Context, uid int64) (count int, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM notifications
		WHERE user_id=? AND read_at IS NULL AND deliver_at<=datetime('now')`, uid).Scan(&count)
	return
}

func (s *Store) Inbox(ctx context.Context, uid int64, offset int) ([]Activity, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT n.id,e.ticket,coalesce(r.title,e.receipt_title),e.kind,e.status,e.message,
			n.personal,n.read_at IS NULL,e.priority,strftime('%d/%m/%Y %H:%M',n.deliver_at,'+8 hours'),
			n.deliver_at>e.created_at
		FROM notifications n JOIN incident_events e ON e.id=n.event_id
		LEFT JOIN reports r ON e.report_id=r.id
		WHERE n.user_id=? AND n.deliver_at<=datetime('now')
		  AND ((n.personal=1 AND coalesce(e.receipt_user,r.created_by)=?) OR
		       (n.personal=0 AND e.public=1 AND r.status!='belum_diverifikasi'))
		ORDER BY n.deliver_at DESC,n.id DESC LIMIT 21 OFFSET ?`, uid, uid, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Activity
	for rows.Next() {
		var v Activity
		if err := rows.Scan(&v.ID, &v.Ticket, &v.Title, &v.Kind, &v.Status, &v.Message,
			&v.Mine, &v.Unread, &v.Priority, &v.When, &v.Digest); err != nil {
			return nil, err
		}
		v.Label = eventNames[v.Kind]
		list = append(list, v)
	}
	return list, rows.Err()
}

func (s *Store) MarkRead(ctx context.Context, uid, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE notifications SET read_at=datetime('now')
		WHERE user_id=? AND (id=? OR ?=0) AND read_at IS NULL AND deliver_at<=datetime('now')`, uid, id, id)
	return err
}

// OwnDetails is a deliberately narrow projection without internal moderation fields.
func (s *Store) OwnDetails(ctx context.Context, id, uid int64) (models.Report, error) {
	var r models.Report
	err := s.DB.QueryRowContext(ctx, `
		SELECT c.name,r.incident_time,r.region,coalesce(r.location_name,''),coalesce(r.description,'')
		FROM reports r JOIN categories c ON c.id=r.category_id
		WHERE r.id=? AND r.created_by=?`, id, uid).Scan(&r.CategoryName, &r.IncidentTime, &r.Region, &r.LocationName, &r.Description)
	return r, err
}

// ConversationStates fetches only the latest exchange for pending rows on this admin page.
func (s *Store) ConversationStates(ctx context.Context, list []models.Report) (map[int64]string, error) {
	result := make(map[int64]string)
	var ids []any
	for _, r := range list {
		if r.Status == "belum_diverifikasi" {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return result, nil
	}
	marks := strings.Repeat("?,", len(ids)-1) + "?"
	rows, err := s.DB.QueryContext(ctx, `
		SELECT report_id,kind FROM incident_events
		WHERE id IN (SELECT max(id) FROM incident_events WHERE report_id IN (`+marks+`) GROUP BY report_id)
		AND kind IN ('question','reply')`, ids...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return result, err
		}
		result[id] = kind
	}
	return result, rows.Err()
}
