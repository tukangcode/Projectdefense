package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"civil-defense/internal/models"
)

type Store struct {
	DB *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{DB: db}
}

func nullStr(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func nullFloat(nf sql.NullFloat64) *float64 {
	if nf.Valid {
		v := nf.Float64
		return &v
	}
	return nil
}

// nullFloatPtr is the write side of nullFloat: nil becomes SQL NULL so a
// cleared field really clears instead of storing 0.
func nullFloatPtr(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullInt64(ni sql.NullInt64) *int64 {
	if ni.Valid {
		v := ni.Int64
		return &v
	}
	return nil
}

func nullEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullIntPtr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// ---------- Users ----------

func (s *Store) GetUserByLogin(ctx context.Context, login string) (*models.User, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, username, COALESCE(email,''), password_hash, full_name, role, is_active,
		       bio, COALESCE(avatar_path,''), last_login, login_attempts, locked_until
		FROM users
		WHERE lower(username) = lower(?) OR (email IS NOT NULL AND lower(email) = lower(?))
		LIMIT 1`, login, login)
	return scanUser(row)
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, username, COALESCE(email,''), password_hash, full_name, role, is_active,
		       bio, COALESCE(avatar_path,''), last_login, login_attempts, locked_until
		FROM users WHERE id = ? LIMIT 1`, id)
	return scanUser(row)
}

func scanUser(row *sql.Row) (*models.User, error) {
	u := &models.User{}
	var lastLogin, lockedUntil sql.NullString
	var isActive int
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.FullName, &u.Role,
		&isActive, &u.Bio, &u.AvatarPath, &lastLogin, &u.LoginAttempts, &lockedUntil)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.IsActive = isActive == 1
	if lastLogin.Valid {
		t, _ := time.Parse("2006-01-02 15:04:05", lastLogin.String)
		u.LastLogin = &t
	}
	if lockedUntil.Valid {
		t, _ := time.Parse("2006-01-02 15:04:05", lockedUntil.String)
		u.LockedUntil = &t
	}
	return u, nil
}

func (s *Store) UpdateLoginSuccess(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET login_attempts = 0, locked_until = NULL, last_login = datetime('now'),
		updated_at = datetime('now') WHERE id = ?`, id)
	return err
}

func (s *Store) UpdateLoginFailure(ctx context.Context, id int64, attempts int, lockedUntil *string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET login_attempts = ?, locked_until = ?, updated_at = datetime('now') WHERE id = ?`,
		attempts, lockedUntil, id)
	return err
}

func (s *Store) ListUsers(ctx context.Context) ([]models.User, error) {
	list, _, err := s.ListUsersPaged(ctx, "", "", 1000, 0)
	return list, err
}

// ListUsersPaged returns one page of accounts, optionally filtered by a search
// term and by role ("warga", "admin", "superadmin", or "" for all).
func (s *Store) ListUsersPaged(ctx context.Context, search, role string, limit, offset int) ([]models.User, int, error) {
	where := "1=1"
	args := []any{}
	if search != "" {
		where += ` AND (username LIKE ? OR email LIKE ? OR full_name LIKE ?)`
		like := "%" + search + "%"
		args = append(args, like, like, like)
	}
	if role != "" {
		where += ` AND role = ?`
		args = append(args, role)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, username, COALESCE(email,''), password_hash, full_name, role, is_active,
		       bio, COALESCE(avatar_path,''), last_login, login_attempts, locked_until
		FROM users WHERE `+where+` ORDER BY id LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.User
	for rows.Next() {
		var u models.User
		var lastLogin, lockedUntil sql.NullString
		var isActive int
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.FullName, &u.Role,
			&isActive, &u.Bio, &u.AvatarPath, &lastLogin, &u.LoginAttempts, &lockedUntil); err != nil {
			return nil, 0, err
		}
		u.IsActive = isActive == 1
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (s *Store) CreateUser(ctx context.Context, username, email, hash, fullName, role string, active bool) (int64, error) {
	a := 0
	if active {
		a = 1
	}
	// email is UNIQUE but nullable: citizens have no email, and "" would collide
	// across rows. Store NULL instead.
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO users (username, email, password_hash, full_name, role, is_active)
		VALUES (?, ?, ?, ?, ?, ?)`, username, nullEmpty(email), hash, fullName, role, a)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// CreateCitizen registers a self-service account. The role is fixed here — it is
// never taken from the caller — so the public registration form cannot mint an
// admin no matter what it posts.
func (s *Store) CreateCitizen(ctx context.Context, username, hash string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO users (username, email, password_hash, full_name, role, is_active)
		VALUES (?, NULL, ?, ?, 'warga', 1)`, username, hash, username)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UsernameTaken reports whether the username exists, case-insensitively.
func (s *Store) UsernameTaken(ctx context.Context, username string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE lower(username) = lower(?)`, username).Scan(&n)
	return n > 0, err
}

func (s *Store) UpdateUser(ctx context.Context, id int64, email, fullName, role string, active bool, hash *string) error {
	a := 0
	if active {
		a = 1
	}
	// NULL, not "": many citizens share the absence of an email, and "" would
	// violate the UNIQUE index on the second one.
	em := nullEmpty(email)
	if hash != nil && *hash != "" {
		_, err := s.DB.ExecContext(ctx, `
			UPDATE users SET email=?, full_name=?, role=?, is_active=?, password_hash=?, updated_at=datetime('now')
			WHERE id=?`, em, fullName, role, a, *hash, id)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET email=?, full_name=?, role=?, is_active=?, updated_at=datetime('now')
		WHERE id=?`, em, fullName, role, a, id)
	return err
}

// UserRoleCounts returns how many accounts exist per role, for the admin tabs.
func (s *Store) UserRoleCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT role, COUNT(*) FROM users GROUP BY role`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var role string
		var n int
		if err := rows.Scan(&role, &n); err != nil {
			return nil, err
		}
		out[role] = n
	}
	return out, rows.Err()
}

func (s *Store) SetUserActive(ctx context.Context, id int64, active bool) error {
	a := 0
	if active {
		a = 1
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET is_active=?, updated_at=datetime('now') WHERE id=?`, a, id)
	return err
}

func (s *Store) CountSuperadmins(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role='superadmin' AND is_active=1`).Scan(&n)
	return n, err
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	return err
}

func (s *Store) UpdateProfile(ctx context.Context, id int64, fullName, email string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET full_name=?, email=?, updated_at=datetime('now') WHERE id=?`, fullName, email, id)
	return err
}

func (s *Store) UpdatePassword(ctx context.Context, id int64, hash string) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE users SET password_hash=?, updated_at=datetime('now') WHERE id=?`, hash, id)
	return err
}

func (s *Store) EmailTaken(ctx context.Context, email string, excludeID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email IS NOT NULL AND lower(email)=lower(?) AND id!=?`, email, excludeID).Scan(&n)
	return n > 0, err
}

func (s *Store) UsernameOrEmailTaken(ctx context.Context, username, email string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE lower(username)=lower(?) OR (email IS NOT NULL AND lower(email)=lower(?))`, username, email).Scan(&n)
	return n > 0, err
}

// ---------- Categories ----------

func (s *Store) ListCategories(ctx context.Context, activeOnly bool) ([]models.Category, error) {
	q := `SELECT id, name, slug, color, icon, COALESCE(description,''), is_active, sort_order, default_ttl_hours FROM categories`
	if activeOnly {
		q += ` WHERE is_active = 1`
	}
	q += ` ORDER BY sort_order, name`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Category
	for rows.Next() {
		var c models.Category
		var active int
		var ttl sql.NullInt64
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Color, &c.Icon, &c.Description, &active, &c.SortOrder, &ttl); err != nil {
			return nil, err
		}
		c.IsActive = active == 1
		if ttl.Valid {
			v := int(ttl.Int64)
			c.DefaultTTLHours = &v
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCategory(ctx context.Context, id int64) (*models.Category, error) {
	row := s.DB.QueryRowContext(ctx, `
		SELECT id, name, slug, color, icon, COALESCE(description,''), is_active, sort_order, default_ttl_hours
		FROM categories WHERE id=?`, id)
	var c models.Category
	var active int
	var ttl sql.NullInt64
	err := row.Scan(&c.ID, &c.Name, &c.Slug, &c.Color, &c.Icon, &c.Description, &active, &c.SortOrder, &ttl)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.IsActive = active == 1
	if ttl.Valid {
		v := int(ttl.Int64)
		c.DefaultTTLHours = &v
	}
	return &c, nil
}

func (s *Store) UpdateCategoryTTL(ctx context.Context, id int64, hours *int) error {
	var v any
	if hours != nil {
		v = *hours
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE categories SET default_ttl_hours=? WHERE id=?`, v, id)
	return err
}

// ---------- Meta / SSE version ----------

func (s *Store) GetMapVersion(ctx context.Context) (int64, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM app_meta WHERE key='map_version'`).Scan(&v)
	if err == sql.ErrNoRows {
		return 1, nil
	}
	if err != nil {
		return 1, err
	}
	var n int64
	fmt.Sscanf(v, "%d", &n)
	if n < 1 {
		n = 1
	}
	return n, nil
}

func (s *Store) BumpMapVersion(ctx context.Context) (int64, error) {
	var cur int64 = 1
	_ = s.DB.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM app_meta WHERE key='map_version'`).Scan(&cur)
	next := cur + 1
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO app_meta (key, value) VALUES ('map_version', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, fmt.Sprintf("%d", next))
	return next, err
}

// ---------- Audit ----------

func (s *Store) LogAudit(ctx context.Context, userID *int64, action, table string, recordID *int64, oldV, newV, ip, ua string) {
	_, _ = s.DB.ExecContext(ctx, `
		INSERT INTO audit_logs (user_id, action, table_name, record_id, old_values, new_values, ip_address, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, userID, action, table, recordID, nullEmpty(oldV), nullEmpty(newV), ip, ua)
}

func (s *Store) ClearAllData(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range []string{"audit_logs", "reports", "facilities", "emergency_contacts", "categories", "users", "zones", "site_pages"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+t); err != nil {
			return err
		}
	}
	return tx.Commit()
}
