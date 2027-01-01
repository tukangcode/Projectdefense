package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"civil-defense/internal/db"
	"civil-defense/internal/feeds"
	"civil-defense/internal/models"
	"civil-defense/internal/store"
	"civil-defense/internal/telegram"
)

func stabilityApp(t *testing.T) (*App, int64) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := conn.QueryRow("SELECT id FROM categories WHERE default_ttl_hours=24 LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return &App{Store: store.New(conn)}, id
}

func TestPendingExpiryAndModerationConflict(t *testing.T) {
	app, cat := stabilityApp(t)
	s := app.Store
	ctx := context.Background()
	incident := time.Now()
	now := incident.Format("2006-01-02 15:04:05")
	create := func(expiry string) *models.Report {
		t.Helper()
		id, err := s.CreateReport(ctx, &models.Report{
			CategoryID: cat, Title: "Fixture", Status: "belum_diverifikasi", IncidentTime: now, ExpiresAt: expiry,
		})
		if err != nil {
			t.Fatal(err)
		}
		rep, err := s.GetReport(ctx, id)
		if err != nil || rep == nil || rep.Revision != 1 {
			t.Fatalf("read report: %v %+v", err, rep)
		}
		return rep
	}
	old := create("2000-01-01 00:00:00")
	if n, err := s.ExpireDueReports(ctx); err != nil || n != 0 {
		t.Fatalf("pending expired: %d %v", n, err)
	}
	if r, err := s.GetPublicReport(ctx, old.ID); err != nil || r != nil {
		t.Fatalf("pending published: %v %+v", err, r)
	}
	if err := s.ApproveReport(ctx, old, ""); err != nil || old.Status != "selesai" {
		t.Fatalf("expired approval: %v %+v", err, old)
	}
	fresh := create("")
	stale := *fresh
	if err := s.ApproveReport(ctx, fresh, "ok"); err != nil || fresh.Status != "diverifikasi" ||
		fresh.ExpiresAt != incident.Add(24*time.Hour).Format("2006-01-02 15:04:05") {
		t.Fatalf("approval: %v %+v", err, fresh)
	}
	for _, err := range []error{
		s.ApproveReport(ctx, &stale, ""), s.RejectReport(ctx, stale.ID, stale.Revision, ""),
		s.RejectReport(ctx, fresh.ID, fresh.Revision, ""), s.DeleteReport(ctx, stale.ID, stale.Revision),
		s.UpdateReport(ctx, &stale),
	} {
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("expected conflict, got %v", err)
		}
	}
	got, err := s.GetPublicReport(ctx, fresh.ID)
	if err != nil || got == nil || got.ExpiresAt != fresh.ExpiresAt || got.Revision != 2 {
		t.Fatalf("stored approval: %v %+v", err, got)
	}
}

func TestTelegramPublishesWithoutInventingRegion(t *testing.T) {
	app, cat := stabilityApp(t)
	r := httptest.NewRequest("POST", "/telegram/webhook", nil)
	lat, lng := -0.45, 117.12
	d := &store.TelegramDraft{ChatID: 1, CategoryID: cat, Title: "Fixture", Latitude: &lat, Longitude: &lng}
	id, outcome := app.telegramCommit(r, d, &telegram.Message{MessageID: 7})
	if id == nil || outcome != "ingested" {
		t.Fatalf("telegram: %v %s", id, outcome)
	}
	got, err := app.Store.GetPublicReport(r.Context(), *id)
	if err != nil || got == nil || got.Region != "" || got.Status != "diverifikasi" ||
		got.Latitude == nil || *got.Latitude != lat || got.Longitude == nil || *got.Longitude != lng {
		t.Fatalf("published report: %v %+v", err, got)
	}
}

func TestOperationalMapWindowAndRegion(t *testing.T) {
	app, _ := stabilityApp(t)
	r := httptest.NewRequest("GET", "/api/map?region=Loa+Kulu", nil)
	f := app.parseFilters(r)
	if f.EventWindow != "24h" || f.Region != "Loa Kulu" {
		t.Fatalf("filters: %+v", f)
	}
	for _, region := range []string{"Loa Kulu", "Tenggarong"} {
		_, err := app.Store.CreateFacility(r.Context(), &models.Facility{
			Name: "Test", Type: "klinik", Region: region, IsActive: true,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	list, err := app.Store.MapFacilities(r.Context(), "klinik", f.Region)
	if err != nil || len(list) != 1 || list[0].Region != f.Region {
		t.Fatalf("facilities: %v %+v", err, list)
	}
}

func TestWeatherFreshnessWITA(t *testing.T) {
	now := time.Date(2026, 12, 1, 16, 30, 0, 0, time.UTC)
	for input, want := range map[string]bool{
		"2026-12-02T00:15": false, "2026-12-01T23:30": true,
		"2026-12-02T02:15": true, "": true,
	} {
		if weatherStale(input, now) != want {
			t.Errorf("wrong freshness for %q", input)
		}
	}
}

func TestHazardsUnavailableIsNotZero(t *testing.T) {
	app, _ := stabilityApp(t)
	read := func() map[string]feeds.FeedState {
		rec := httptest.NewRecorder()
		app.HazardsAPI(rec, httptest.NewRequest("GET", "/api/hazards", nil))
		var data struct {
			Meta struct {
				Feeds map[string]feeds.FeedState
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data.Meta.Feeds
	}
	if read()["weather"].Status != "disabled" {
		t.Fatal("poller off")
	}
	app.Poller = feeds.NewPoller(app.Store, "")
	if state := read(); state["hotspots"].Status != "disabled" || state["earthquakes"].Status != "pending" {
		t.Fatal(state)
	}
	if err := app.Store.DB.Close(); err != nil {
		t.Fatal(err)
	}
	if state := read(); state["earthquakes"].Status != "error" || state["weather"].Status != "error" {
		t.Fatal(state)
	}
}
