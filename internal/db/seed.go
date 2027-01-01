package db

import (
	"context"
	"database/sql"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

func SeedIfEmpty(ctx context.Context, db *sql.DB, adminUser, adminPass string) error {
	var userCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return err
	}
	if userCount > 0 {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO users (username, email, password_hash, full_name, role)
		VALUES (?, ?, ?, ?, ?)`,
		adminUser, "admin@komodos.defense", string(hash), "Administrator", "superadmin",
	)
	if err != nil {
		return fmt.Errorf("seed admin: %w", err)
	}

	categories := []struct {
		name, slug, color, icon string
		sort, ttl               int
	}{
		{"Mati Listrik", "mati-listrik", "#ffc107", "bolt", 1, 24},
		{"Gangguan Air", "gangguan-air", "#0dcaf0", "droplet", 2, 48},
		{"Kebakaran", "kebakaran", "#dc3545", "fire", 3, 0},
		{"Kecelakaan", "kecelakaan", "#fd7e14", "car-front", 4, 0},
		{"Kerusuhan", "kerusuhan", "#6f42c1", "people", 5, 0},
		{"Konsentrasi Polisi", "konsentrasi-polisi", "#0d6efd", "shield", 6, 0},
		{"Konsentrasi Aparat", "konsentrasi-aparat", "#198754", "shield-shaded", 7, 0},
		{"Penutupan Jalan", "penutupan-jalan", "#6610f2", "sign-stop", 8, 12},
		{"Bencana Lainnya", "bencana-lainnya", "#6c757d", "exclamation-circle", 9, 0},
		{"Demonstrasi", "demonstrasi", "#6f42c1", "demonstration", 20, 24},
		{"Razia", "razia", "#0d6efd", "raid", 21, 12},
		{"Baku Tembak", "baku-tembak", "#dc3545", "gunfire", 22, 12},
		{"Amber Alert Anak Hilang", "amber-alert", "#d63384", "amber", 23, 72},
		{"Pencurian", "pencurian", "#fd7e14", "theft", 24, 48},
		{"Perampokan", "perampokan", "#b02a37", "robbery", 25, 48},
		{"Orang dengan Gangguan Jiwa", "gangguan-jiwa", "#20c997", "mental-health", 26, 48},
		{"Pengungsi", "pengungsi", "#0dcaf0", "refugee", 27, 168},
		{"Serangan Udara", "serangan-udara", "#212529", "airstrike", 28, 24},
		{"Pasukan Darat (Infanteri)", "pasukan-darat", "#495057", "infantry", 29, 24},
		{"Kendaraan Militer", "kendaraan-militer", "#343a40", "military-vehicle", 30, 24},
	}
	for _, c := range categories {
		var ttl any
		if c.ttl > 0 {
			ttl = c.ttl
		}
		_, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO categories (name, slug, color, icon, sort_order, default_ttl_hours)
			VALUES (?, ?, ?, ?, ?, ?)`, c.name, c.slug, c.color, c.icon, c.sort, ttl)
		if err != nil {
			return fmt.Errorf("seed category %s: %w", c.slug, err)
		}
	}

	contacts := []struct {
		name, phone, category, region string
	}{
		{"Polres Kutai Kartanegara", "0541-661110", "Polisi", "Semua Wilayah"},
		{"Damkar Tenggarong", "0541-661113", "Pemadam Kebakaran", "Tenggarong"},
		{"RSUD Aji Muhammad Parikesit", "0541-661234", "Rumah Sakit", "Tenggarong"},
		{"BPBD Kutai Kartanegara", "0541-661115", "BPBD", "Semua Wilayah"},
		{"PLN Tenggarong", "123", "Listrik", "Tenggarong"},
		{"PDAM Tenggarong", "0541-661118", "Air", "Tenggarong"},
	}
	for i, c := range contacts {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO emergency_contacts (name, phone, category, region, sort_order)
			VALUES (?, ?, ?, ?, ?)`, c.name, c.phone, c.category, c.region, i+1)
		if err != nil {
			return fmt.Errorf("seed contact: %w", err)
		}
	}

	return tx.Commit()
}
