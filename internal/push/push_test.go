package push

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"civil-defense/internal/db"
)

type transport func(r *http.Request) (*http.Response, error)

func (fn transport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestLocalDelivery(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "test.vapid")
	s, err := Open(file, "mailto:test@example.org")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Open(file, "mailto:test@example.org")
	if err != nil || again.Public != s.Public {
		t.Fatal("signing key did not persist")
	}
	conn, err := db.Open(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = db.Migrate(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	endpoint := "https://fcm.googleapis.com/fcm/send/fixture-only"
	if !ValidEndpoint(endpoint) || ValidEndpoint("https://example.org/unlisted/domain") {
		t.Fatal("invalid push destination check")
	}
	for _, q := range []string{
		"INSERT INTO users(username,password_hash) VALUES('test','fixture')",
		"INSERT INTO incident_events(ticket,receipt_user,kind,status) VALUES(1,1,'rejected','ditolak'),(2,1,'rejected','ditolak')",
		"INSERT INTO push_devices(endpoint,user_id,checked_until) VALUES('"+endpoint+"',1,datetime('now','-1 hour'))",
		"UPDATE notifications SET deliver_at=datetime('now','-1 minute')",
	} {
		if _, err := conn.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	calls, code := 0, 201
	s.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") ||
			r.ContentLength != 0 || r.URL.String() != endpoint {
			t.Fatal("expected empty signed push")
		}
		return &http.Response{StatusCode: code, Body: http.NoBody}, nil
	})
	for i := 0; i < 2; i++ {
		if err := s.flush(context.Background(), conn); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("expected one coalesced signal, got %d", calls)
	}
	code = 410
	if _, err := conn.Exec("UPDATE push_devices SET checked_until=datetime('now','-1 hour')"); err != nil {
		t.Fatal(err)
	}
	if err := s.flush(context.Background(), conn); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM push_devices").Scan(&n); err != nil || n != 0 {
		t.Fatal("expired device was retained")
	}
}
