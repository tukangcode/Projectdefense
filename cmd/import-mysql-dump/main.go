package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"civil-defense/internal/config"
	"civil-defense/internal/db"
)

func main() {
	_ = godotenv.Load()
	dumpPath := flag.String("dump", "", "path to MySQL dump (required)")
	reset := flag.Bool("reset", true, "wipe existing sqlite tables before import")
	flag.Parse()

	if strings.TrimSpace(*dumpPath) == "" {
		log.Fatal("missing required -dump flag (path to MySQL dump file)")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB, "migrations"); err != nil {
		log.Fatal(err)
	}

	raw, err := os.ReadFile(*dumpPath)
	if err != nil {
		log.Fatal(err)
	}
	text := string(raw)

	ctx := context.Background()
	if *reset {
		for _, t := range []string{"audit_logs", "reports", "facilities", "emergency_contacts", "categories", "users", "zones"} {
			if _, err := sqlDB.ExecContext(ctx, `DELETE FROM `+t); err != nil {
				log.Fatal(err)
			}
		}
		log.Println("cleared existing rows")
	}

	type job struct {
		table string
		fn    func(*sql.DB, string) (int, error)
	}
	jobs := []job{
		{"users", importUsers},
		{"categories", importCategories},
		{"emergency_contacts", importEmergency},
		{"facilities", importFacilities},
		{"reports", importReports},
	}
	for _, j := range jobs {
		n, err := j.fn(sqlDB, text)
		if err != nil {
			log.Fatalf("%s: %v", j.table, err)
		}
		log.Printf("imported %s: %d rows", j.table, n)
	}

	// Reset admin password to bootstrap value so local login works after import.
	if cfg.BootstrapAdminPass != "" {
		hash, err := hashPass(cfg.BootstrapAdminPass)
		if err != nil {
			log.Fatal(err)
		}
		res, err := sqlDB.Exec(`UPDATE users SET password_hash = ?, login_attempts = 0, locked_until = NULL WHERE username = ?`,
			hash, cfg.BootstrapAdminUser)
		if err != nil {
			log.Fatal(err)
		}
		aff, _ := res.RowsAffected()
		log.Printf("reset password for %s (%d row)", cfg.BootstrapAdminUser, aff)
	}
	log.Println("done →", cfg.DBPath)
}

func hashPass(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

var insertRe = regexp.MustCompile(`(?is)INSERT INTO\s+\x60?(\w+)\x60?\s*\(([^)]+)\)\s*VALUES\s*(.+?);`)

func extractInserts(text, table string) [][]string {
	var out [][]string
	matches := insertRe.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		if !strings.EqualFold(m[1], table) {
			continue
		}
		cols := splitCSV(m[2])
		for i := range cols {
			cols[i] = strings.Trim(cols[i], " `")
		}
		rows := splitValueRows(m[3])
		for _, row := range rows {
			vals := parseValueTuple(row)
			if len(vals) == 0 {
				continue
			}
			mapped := make([]string, len(cols))
			// store as col=val pairs flattened: we'll rebuild by name
			rec := make(map[string]string, len(cols))
			for i, c := range cols {
				if i < len(vals) {
					rec[c] = vals[i]
				}
			}
			_ = mapped
			out = append(out, flattenMap(cols, rec))
		}
		_ = cols
	}
	return out
}

func flattenMap(cols []string, rec map[string]string) []string {
	out := make([]string, 0, len(cols)*2)
	for _, c := range cols {
		out = append(out, c, rec[c])
	}
	return out
}

func rowMap(flat []string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(flat); i += 2 {
		m[flat[i]] = flat[i+1]
	}
	return m
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func splitValueRows(s string) []string {
	s = strings.TrimSpace(s)
	var rows []string
	depth := 0
	start := -1
	inStr := false
	esc := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if ch == '\\' {
				esc = true
				continue
			}
			if ch == '\'' {
				inStr = false
			}
			continue
		}
		if ch == '\'' {
			inStr = true
			continue
		}
		if ch == '(' {
			if depth == 0 {
				start = i + 1
			}
			depth++
			continue
		}
		if ch == ')' {
			depth--
			if depth == 0 && start >= 0 {
				rows = append(rows, s[start:i])
				start = -1
			}
		}
	}
	return rows
}

func parseValueTuple(s string) []string {
	var vals []string
	var b strings.Builder
	inStr := false
	esc := false
	flush := func() {
		vals = append(vals, strings.TrimSpace(b.String()))
		b.Reset()
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if esc {
				b.WriteByte(ch)
				esc = false
				continue
			}
			if ch == '\\' {
				esc = true
				continue
			}
			if ch == '\'' {
				// look ahead for escaped ''
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				inStr = false
				continue
			}
			b.WriteByte(ch)
			continue
		}
		if ch == '\'' {
			inStr = true
			continue
		}
		if ch == ',' {
			flush()
			continue
		}
		b.WriteByte(ch)
	}
	flush()
	for i := range vals {
		if strings.EqualFold(vals[i], "NULL") {
			vals[i] = ""
		}
	}
	return vals
}

func importUsers(db *sql.DB, text string) (int, error) {
	rows := extractInserts(text, "users")
	n := 0
	for _, flat := range rows {
		m := rowMap(flat)
		_, err := db.Exec(`INSERT OR REPLACE INTO users
			(id, username, email, password_hash, full_name, role, is_active, last_login, login_attempts, locked_until, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?)`,
			atoi(m["id"]), m["username"], m["email"], m["password_hash"], m["full_name"], m["role"],
			atoi(m["is_active"]), m["last_login"], atoi(m["login_attempts"]), m["locked_until"],
			orNow(m["created_at"]), orNow(m["updated_at"]))
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func importCategories(db *sql.DB, text string) (int, error) {
	rows := extractInserts(text, "categories")
	n := 0
	for _, flat := range rows {
		m := rowMap(flat)
		_, err := db.Exec(`INSERT OR REPLACE INTO categories
			(id, name, slug, color, icon, description, is_active, sort_order, created_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?)`,
			atoi(m["id"]), m["name"], m["slug"], m["color"], m["icon"], m["description"],
			atoi(m["is_active"]), atoi(m["sort_order"]), orNow(m["created_at"]))
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func importEmergency(db *sql.DB, text string) (int, error) {
	rows := extractInserts(text, "emergency_contacts")
	n := 0
	for _, flat := range rows {
		m := rowMap(flat)
		_, err := db.Exec(`INSERT OR REPLACE INTO emergency_contacts
			(id, name, phone, category, region, address, is_active, sort_order, created_at)
			VALUES (?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?, ?)`,
			atoi(m["id"]), m["name"], m["phone"], m["category"], m["region"], m["address"],
			atoi(m["is_active"]), atoi(m["sort_order"]), orNow(m["created_at"]))
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func importFacilities(db *sql.DB, text string) (int, error) {
	rows := extractInserts(text, "facilities")
	n := 0
	for _, flat := range rows {
		m := rowMap(flat)
		_, err := db.Exec(`INSERT OR REPLACE INTO facilities
			(id, name, type, region, latitude, longitude, phone, address, description, icon, is_active, sort_order, created_at)
			VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?)`,
			atoi(m["id"]), m["name"], m["type"], m["region"], atof(m["latitude"]), atof(m["longitude"]),
			m["phone"], m["address"], m["description"], orDefault(m["icon"], "geo-alt"),
			atoi(m["is_active"]), atoi(m["sort_order"]), orNow(m["created_at"]))
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func importReports(db *sql.DB, text string) (int, error) {
	rows := extractInserts(text, "reports")
	n := 0
	for _, flat := range rows {
		m := rowMap(flat)
		var createdBy any
		if m["created_by"] != "" {
			createdBy = atoi(m["created_by"])
		} else {
			createdBy = nil
		}
		var lat, lng any
		if m["latitude"] != "" {
			lat = atof(m["latitude"])
		}
		if m["longitude"] != "" {
			lng = atof(m["longitude"])
		}
		refs := m["reference_links"]
		if refs == "" {
			refs = "[]"
		}
		imgs := m["image_links"]
		if imgs == "" {
			imgs = "[]"
		}
		_, err := db.Exec(`INSERT OR REPLACE INTO reports
			(id, title, category_id, description, location_name, latitude, longitude, region, incident_time,
			 source, photo_path, reference_links, image_links, status, created_by, created_at, updated_at)
			VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?)`,
			atoi(m["id"]), m["title"], atoi(m["category_id"]), m["description"], m["location_name"],
			lat, lng, m["region"], m["incident_time"], m["source"], remapPhoto(m["photo_path"]),
			refs, imgs, orDefault(m["status"], "belum_diverifikasi"), createdBy,
			orNow(m["created_at"]), orNow(m["updated_at"]))
		if err != nil {
			return n, fmt.Errorf("row %s: %w", m["id"], err)
		}
		n++
	}
	return n, nil
}

func remapPhoto(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	// PHP stored assets/images/uploads/xxx — copy note: files stay on PHP host for now
	if strings.HasPrefix(p, "assets/images/uploads/") {
		return "legacy/" + strings.TrimPrefix(p, "assets/images/uploads/")
	}
	return p
}

func atoi(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func atof(s string) float64 {
	s = strings.TrimSpace(s)
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func orNow(s string) string {
	if strings.TrimSpace(s) == "" {
		return time.Now().Format("2006-01-02 15:04:05")
	}
	return s
}

func orDefault(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}
