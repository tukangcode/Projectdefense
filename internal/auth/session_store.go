package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"time"
)

// SQLiteSessionStore persists scs sessions in SQLite so server restarts do not
// log out users or break active CSRF tokens. Cookie tokens are hashed with
// HMAC-SHA256(secret, token) before hitting disk, so SESSION_SECRET protects
// stored sessions against database backup disclosure.
type SQLiteSessionStore struct {
	db     *sql.DB
	secret []byte
}

func NewSQLiteSessionStore(db *sql.DB, secret string) *SQLiteSessionStore {
	return &SQLiteSessionStore{
		db:     db,
		secret: []byte(secret),
	}
}

func (s *SQLiteSessionStore) hashToken(token string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *SQLiteSessionStore) Find(token string) ([]byte, bool, error) {
	var data []byte
	err := s.db.QueryRow(
		`SELECT data FROM sessions WHERE token = ? AND expiry > ?`,
		s.hashToken(token), time.Now().UnixNano(),
	).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func (s *SQLiteSessionStore) Commit(token string, b []byte, expiry time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO sessions (token, data, expiry) VALUES (?, ?, ?)
		 ON CONFLICT(token) DO UPDATE SET data = excluded.data, expiry = excluded.expiry`,
		s.hashToken(token), b, expiry.UnixNano(),
	)
	return err
}

func (s *SQLiteSessionStore) Delete(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token = ?`, s.hashToken(token))
	return err
}

// PruneExpired deletes expired session rows from SQLite.
func (s *SQLiteSessionStore) PruneExpired(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expiry <= ?`, time.Now().UnixNano())
	return err
}
