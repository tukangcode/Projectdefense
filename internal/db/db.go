package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

func Open(dbPath string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1) // SQLite: keep writes simple
	db.SetConnMaxLifetime(time.Hour)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	return db, nil
}

func Migrate(db *sql.DB, migrationsDir string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`); err != nil {
		return fmt.Errorf("schema_migrations: %w", err)
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".sql") {
			files = append(files, name)
		}
	}
	sort.Strings(files)

	for _, name := range files {
		var n int
		query := `SELECT COUNT(*) FROM schema_migrations WHERE name = ?`
		// An earlier distribution used a longer filename for the same region seed.
		// Never reinsert regions an administrator deliberately removed.
		if name == "013_regions.sql" || strings.HasPrefix(name, "013_regions_") {
			query += ` OR name = '013_regions.sql' OR name GLOB '013_regions_*.sql'`
		}
		if err := db.QueryRow(query, name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}

		tx, err := db.Begin()
		if err != nil {
			return err
		}
		stmts := splitSQL(string(raw))
		for _, stmt := range stmts {
			if _, err := tx.Exec(stmt); err != nil {
				// A statement tagged on its own line is allowed to fail with
				// exactly that SQLite error. This lets an ALTER that adds a
				// column be retried after a migration stopped halfway.
				if allowed := migrationAllows(stmt, err); allowed {
					continue
				}
				_ = tx.Rollback()
				return fmt.Errorf("migrate %s failed: %w\nstmt: %s", name, err, truncate(stmt, 160))
			}
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (name) VALUES (?)`, name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// migrationAllows reports whether a statement opted in to tolerating the error
// it just hit. The tag is a line of its own, "-- duplicate-column-ok", which
// splitSQL keeps attached to the statement.
func migrationAllows(stmt string, err error) bool {
	if strings.Contains(stmt, "duplicate-column-ok") &&
		strings.Contains(err.Error(), "duplicate column name") {
		return true
	}
	return false
}

func splitSQL(sqlText string) []string {
	// Trigger bodies contain semicolons. Only explicitly marked files use block delimiters.
	const marker = "-- kcd:statement"
	if strings.HasPrefix(sqlText, marker) {
		var blocks []string
		for _, part := range strings.Split(sqlText, marker) {
			if stmt := strings.TrimSpace(part); stmt != "" {
				blocks = append(blocks, stmt)
			}
		}
		return blocks
	}
	parts := strings.Split(sqlText, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.TrimSpace(p)
		if s == "" {
			continue
		}
		lines := strings.Split(s, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			trim := strings.TrimSpace(line)
			// Keep the retry tag: migrationAllows looks for it in the statement
			// text, and dropping it would make a re-run of a half-applied
			// migration fail instead of tolerating the existing column.
			if strings.HasPrefix(trim, "--") && !strings.Contains(trim, "duplicate-column-ok") {
				continue
			}
			kept = append(kept, line)
		}
		s = strings.TrimSpace(strings.Join(kept, "\n"))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
