package store

import (
	"context"
	"strings"
	"time"
)

// AuditEntry is one audit-log row for the security console.
type AuditEntry struct {
	ID        int64
	Username  string // may be "" (system/anonymous)
	Action    string
	Table     string
	RecordID  *int64
	IP        string
	UserAgent string
	CreatedAt time.Time
}

// ListAuditPaged returns one page of audit rows, newest first, optionally
// filtered by a search term across action / table / username / IP.
func (s *Store) ListAuditPaged(ctx context.Context, search string, limit, offset int) ([]AuditEntry, int, error) {
	where := "1=1"
	args := []any{}
	if search != "" {
		where += ` AND (a.action LIKE ? OR a.table_name LIKE ? OR COALESCE(u.username,'') LIKE ? OR a.ip_address LIKE ?)`
		like := "%" + search + "%"
		args = append(args, like, like, like, like)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM audit_logs a
		LEFT JOIN users u ON u.id = a.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT a.id, COALESCE(u.username,''), a.action, a.table_name, a.record_id,
		       COALESCE(a.ip_address,''), COALESCE(a.user_agent,''), a.created_at
		  FROM audit_logs a
		  LEFT JOIN users u ON u.id = a.user_id
		 WHERE `+where+`
		 ORDER BY a.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var created string
		if err := rows.Scan(&e.ID, &e.Username, &e.Action, &e.Table, &e.RecordID,
			&e.IP, &e.UserAgent, &created); err != nil {
			return nil, 0, err
		}
		e.CreatedAt, _ = time.Parse("2006-01-02 15:04:05", created)
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// CountLockedAccounts returns the number of currently locked-out accounts
// (failed-login lockout still in effect).
func (s *Store) CountLockedAccounts(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM users
		 WHERE locked_until IS NOT NULL AND locked_until > datetime('now')`).Scan(&n)
	return n, err
}

// trimAuditString guards against over-wide log rows from crafted user agents.
func trimAuditString(s string, n int) string {
	if len(s) > n {
		return strings.TrimSpace(s[:n]) + "…"
	}
	return s
}
