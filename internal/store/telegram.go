package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// Setting keys used by the Telegram ingest. Secrets are intentionally absent:
// the bot token and webhook secret live only in the environment.
const (
	SettingTelegramEnabled       = "telegram_enabled"
	SettingTelegramAllowedChats  = "telegram_allowed_chats"
	SettingTelegramDefaultCatID  = "telegram_default_category_id"
	SettingTelegramIngestNotice  = "telegram_ingest_notice"
	SettingTelegramLastWebhookAt = "telegram_last_webhook_at"
)

// GetSetting returns a setting value, or "" when unset.
func (s *Store) GetSetting(ctx context.Context, key string) string {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return ""
	}
	return v
}

// SetSetting upserts a setting value.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO settings (key, value, updated_at) VALUES (?, ?, datetime('now'))
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = datetime('now')`,
		key, value)
	return err
}

// Settings returns every key/value pair, for the admin console.
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// ---------- Telegram ingest bookkeeping ----------

// ClaimTelegramUpdate records an update_id and reports whether this call was the
// first to see it. Telegram retries deliveries it believes failed, and a
// replayed update must never create a second report — the primary key on
// update_id makes the second claim a no-op.
func (s *Store) ClaimTelegramUpdate(ctx context.Context, updateID, chatID int64, kind string) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `
		INSERT OR IGNORE INTO telegram_updates (update_id, chat_id, kind)
		VALUES (?, ?, ?)`, updateID, chatID, kind)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// ReleaseTelegramUpdate forgets a claimed update so Telegram's retry is
// processed again. Used when the reply to the chat could not be delivered:
// keeping the claim would swallow the user's message for good.
func (s *Store) ReleaseTelegramUpdate(ctx context.Context, updateID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM telegram_updates WHERE update_id = ?`, updateID)
	return err
}

// FinishTelegramUpdate records the outcome of a claimed update.
func (s *Store) FinishTelegramUpdate(ctx context.Context, updateID int64, outcome string, reportID *int64) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE telegram_updates SET outcome = ?, report_id = ? WHERE update_id = ?`,
		outcome, nullIntPtr(reportID), updateID)
	return err
}

// TelegramUpdate is one row of the ingest log (metadata only — no message text).
type TelegramUpdate struct {
	UpdateID  int64  `json:"update_id"`
	ChatID    int64  `json:"chat_id"`
	Kind      string `json:"kind"`
	Outcome   string `json:"outcome"`
	ReportID  *int64 `json:"report_id,omitempty"`
	CreatedAt string `json:"created_at"`
}

// RecentTelegramUpdates lists the newest ingest rows for the admin console.
func (s *Store) RecentTelegramUpdates(ctx context.Context, limit int) ([]TelegramUpdate, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT update_id, COALESCE(chat_id,0), kind, outcome, report_id, created_at
		FROM telegram_updates ORDER BY update_id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TelegramUpdate
	for rows.Next() {
		var u TelegramUpdate
		var repID sql.NullInt64
		if err := rows.Scan(&u.UpdateID, &u.ChatID, &u.Kind, &u.Outcome, &repID, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.ReportID = nullInt64(repID)
		out = append(out, u)
	}
	return out, rows.Err()
}

// TelegramStats summarises ingest activity for the admin console.
type TelegramStats struct {
	Total     int
	Ingested  int
	Rejected  int
	Last24h   int
	LastError string
}

// TelegramIngestStats aggregates the ingest log.
func (s *Store) TelegramIngestStats(ctx context.Context) (TelegramStats, error) {
	var st TelegramStats
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM telegram_updates`).Scan(&st.Total)
	_ = s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM telegram_updates WHERE outcome = 'ingested'`).Scan(&st.Ingested)
	_ = s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM telegram_updates WHERE outcome LIKE 'rejected%'`).Scan(&st.Rejected)
	_ = s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM telegram_updates WHERE created_at >= datetime('now','-1 day')`).Scan(&st.Last24h)
	_ = s.DB.QueryRowContext(ctx, `
		SELECT outcome FROM telegram_updates
		WHERE outcome LIKE 'rejected%' ORDER BY update_id DESC LIMIT 1`).Scan(&st.LastError)
	return st, nil
}

// PruneTelegramUpdates keeps the idempotency log bounded. A day of history is
// plenty: Telegram itself gives up retrying long before that.
func (s *Store) PruneTelegramUpdates(ctx context.Context, keep time.Duration) error {
	days := int(keep.Hours() / 24)
	if days < 1 {
		days = 1
	}
	_, err := s.DB.ExecContext(ctx,
		`DELETE FROM telegram_updates WHERE created_at < datetime('now', ?)`,
		"-"+itoa(days)+" days")
	return err
}

// ---------- per-chat report draft ----------

// TelegramDraft is one in-progress report for a chat. It is promoted to a
// report only when Step is 'konfirmasi' and every required field is set.
type TelegramDraft struct {
	ChatID       int64
	Step         string
	CategoryID   int64
	Title        string
	Description  string
	LocationName string
	PhotoPath    string
	Passphrase   string
	Latitude     *float64
	Longitude    *float64
	UpdatedAt    string
}

// The steps, in the order the bot asks for them. 'konfirmasi' is not a
// question: it means the draft is complete and waiting for a yes.
const (
	TgStepLokasi     = "lokasi"
	TgStepKategori   = "kategori"
	TgStepKejadian   = "kejadian"
	TgStepFoto       = "foto"
	TgStepFrasa      = "frasa"
	TgStepKonfirmasi = "konfirmasi"
)

// TelegramDraftByChat returns the chat's draft, or nil when it has none.
func (s *Store) TelegramDraftByChat(ctx context.Context, chatID int64) (*TelegramDraft, error) {
	d := &TelegramDraft{ChatID: chatID}
	var cat sql.NullInt64
	var lat, lng sql.NullFloat64
	err := s.DB.QueryRowContext(ctx, `
		SELECT step, category_id, title, description, location_name, photo_path, passphrase,
		       latitude, longitude, updated_at
		FROM telegram_sessions WHERE chat_id = ?`, chatID).
		Scan(&d.Step, &cat, &d.Title, &d.Description, &d.LocationName, &d.PhotoPath, &d.Passphrase, &lat, &lng, &d.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if cat.Valid {
		d.CategoryID = cat.Int64
	}
	d.Latitude = nullFloat(lat)
	d.Longitude = nullFloat(lng)
	return d, nil
}

// SaveTelegramDraft upserts the whole draft. The caller decides the step.
func (s *Store) SaveTelegramDraft(ctx context.Context, d *TelegramDraft) error {
	var cat any
	if d.CategoryID > 0 {
		cat = d.CategoryID
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO telegram_sessions
			(chat_id, step, category_id, title, description, location_name, photo_path,
			 passphrase, latitude, longitude, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now'))
		ON CONFLICT(chat_id) DO UPDATE SET
			step = excluded.step, category_id = excluded.category_id,
			title = excluded.title, description = excluded.description,
			location_name = excluded.location_name, photo_path = excluded.photo_path,
			passphrase = excluded.passphrase,
			latitude = excluded.latitude, longitude = excluded.longitude,
			updated_at = datetime('now')`,
		d.ChatID, d.Step, cat, d.Title, d.Description, d.LocationName, d.PhotoPath,
		d.Passphrase, d.Latitude, d.Longitude)
	return err
}

// ClearTelegramDraft drops the chat's draft, including any stored photo path.
func (s *Store) ClearTelegramDraft(ctx context.Context, chatID int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM telegram_sessions WHERE chat_id = ?`, chatID)
	return err
}

// PruneTelegramDrafts drops drafts nobody finished. A half-filled report from
// days ago is not a report.
func (s *Store) PruneTelegramDrafts(ctx context.Context, maxAge time.Duration) error {
	hours := int(maxAge.Hours())
	if hours < 1 {
		hours = 1
	}
	_, err := s.DB.ExecContext(ctx,
		`DELETE FROM telegram_sessions WHERE updated_at < datetime('now', ?)`,
		"-"+itoa(hours)+" hours")
	return err
}

func parseSQLiteTime(v string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.Parse(layout, strings.TrimSpace(v)); err == nil {
			return t, nil
		}
	}
	return time.Time{}, sql.ErrNoRows
}

// itoa avoids pulling strconv in for one call site.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
