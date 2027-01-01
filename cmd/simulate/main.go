package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"math/rand"
	"os"
	"time"

	"github.com/joho/godotenv"

	"civil-defense/internal/config"
	"civil-defense/internal/db"
)

// Approximate centers for Komodos regions (lat, lng)
var regionCenters = map[string][2]float64{
	"Tenggarong":          {-0.4120, 116.9900},
	"Tenggarong Seberang": {-0.3950, 116.9700},
	"Loa Kulu":            {-0.5000, 117.0200},
	"Loa Janan":           {-0.5800, 117.0800},
	"Sebulu":              {-0.2800, 116.9800},
	"Bukit Biru":          {-0.4500, 117.0500},
	"Rempanga":            {-0.4800, 117.0100},
}

type reportSpec struct {
	Title    string
	CatID    int64
	Desc     string
	Region   string
	Status   string
	HoursAgo int
	Source   string
}

type facilitySpec struct {
	Name, Type, Region, Phone, Address, Desc, Icon string
	Lat, Lng                                       float64
}

func main() {
	_ = godotenv.Load()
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

	ctx := context.Background()
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// Ensure categories exist (seed if empty)
	var catCount int
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&catCount)
	if catCount == 0 {
		if err := db.SeedIfEmpty(ctx, sqlDB, cfg.BootstrapAdminUser, cfg.BootstrapAdminPass); err != nil {
			log.Fatal(err)
		}
	}

	// Clear previous sim reports/facilities tagged by source/description pattern — keep imported if any,
	// but for demo we replace demo rows and add lots of fresh ones.
	_, _ = sqlDB.Exec(`DELETE FROM reports WHERE source = 'SIMULASI'`)
	_, _ = sqlDB.Exec(`DELETE FROM facilities WHERE description LIKE 'SIM:%'`)

	reports := buildReports()
	nRep := 0
	for _, r := range reports {
		c, ok := regionCenters[r.Region]
		if !ok {
			continue
		}
		lat := c[0] + (rng.Float64()-0.5)*0.06
		lng := c[1] + (rng.Float64()-0.5)*0.08
		loc := fmt.Sprintf("Area %s (sim)", r.Region)
		inc := time.Now().Add(-time.Duration(r.HoursAgo) * time.Hour).Format("2006-01-02 15:04:05")
		_, err := sqlDB.Exec(`
			INSERT INTO reports (title, category_id, description, location_name, latitude, longitude,
				region, incident_time, source, reference_links, image_links, status, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'SIMULASI', '[]', '[]', ?, 1)`,
			r.Title, r.CatID, r.Desc, loc, lat, lng, r.Region, inc, r.Status)
		if err != nil {
			log.Printf("report skip: %v", err)
			continue
		}
		nRep++
	}

	facilities := buildFacilities()
	nFac := 0
	for i, f := range facilities {
		_, err := sqlDB.Exec(`
			INSERT INTO facilities (name, type, region, latitude, longitude, phone, address, description, icon, is_active, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
			f.Name, f.Type, f.Region, f.Lat, f.Lng, f.Phone, f.Address, "SIM: "+f.Desc, f.Icon, i+1)
		if err != nil {
			log.Printf("facility skip: %v", err)
			continue
		}
		nFac++
	}

	var totalRep, totalFac, active int
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM reports`).Scan(&totalRep)
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM facilities WHERE is_active=1`).Scan(&totalFac)
	_ = sqlDB.QueryRow(`SELECT COUNT(*) FROM reports WHERE status != 'selesai'`).Scan(&active)

	log.Printf("simulation done: +%d reports, +%d facilities", nRep, nFac)
	log.Printf("db totals: reports=%d (active=%d), facilities=%d", totalRep, active, totalFac)
	log.Printf("open map with event_window=1y or 7d — default is 1y")
	_ = sqlDB
	_ = os.Stderr
}

func buildReports() []reportSpec {
	return []reportSpec{
		{"Mati Listrik sebagian Tenggarong", 1, "Padam bergilir sektor pasar hingga terminal. PLN belum konfirmasi durasi.", "Tenggarong", "diverifikasi", 3, ""},
		{"Gangguan air PDAM Rempanga", 2, "Tekanan air lemah sejak pagi, beberapa RT terdampak.", "Rempanga", "diverifikasi", 5, ""},
		{"Asap kebakaran lahan Loa Kulu", 3, "Asap terlihat dari jalan poros. Damkar menuju lokasi.", "Loa Kulu", "diverifikasi", 2, ""},
		{"Kecelakaan lalu lintas Loa Janan", 4, "Tabrakan 2 kendaraan, arus diperlambat satu jalur.", "Loa Janan", "diverifikasi", 8, ""},
		{"Penutupan jalan sementara Sebulu", 8, "Perbaikan drainase, dialihkan via jalur alternatif.", "Sebulu", "diverifikasi", 12, ""},
		{"Konsentrasi polisi sekitar pasar", 6, "Pengamanan rutin malam minggu.", "Tenggarong", "selesai", 30, ""},
		{"Mati lampu Bukit Biru", 1, "Padam total beberapa blok perumahan.", "Bukit Biru", "diverifikasi", 6, ""},
		{"Banjir genangan Rempanga", 9, "Genangan setelah hujan deras, motor sulit melintas.", "Rempanga", "diverifikasi", 4, ""},
		{"Gangguan air Loa Kulu", 2, "Pipa bocor diduga di jalur utama.", "Loa Kulu", "diverifikasi", 18, ""},
		{"Kebakaran rumah kosong", 3, "Api cepat dipadamkan, tidak ada korban.", "Tenggarong Seberang", "selesai", 40, ""},
		{"Kecelakaan motor di tikungan", 4, "Korban dibawa ke puskesmas, lalu lintas normal kembali.", "Sebulu", "diverifikasi", 10, ""},
		{"Penutupan jembatan sementara", 8, "Inspeksi struktur, estimasi 6 jam.", "Loa Janan", "diverifikasi", 1, ""},
		{"Kerumunan unjuk rasa kecil", 5, "Damai, dipantau aparat.", "Tenggarong", "diverifikasi", 20, ""},
		{"Konsentrasi aparat pos perbatasan", 7, "Patroli gabungan malam.", "Bukit Biru", "diverifikasi", 7, ""},
		{"Mati listrik bergilir Loa Janan", 1, "Jadwal pemeliharaan jaringan.", "Loa Janan", "diverifikasi", 15, ""},
		{"Pohon tumbang tutup sebagian jalan", 9, "Tim kebersihan membersihkan.", "Tenggarong Seberang", "diverifikasi", 9, ""},
		{"Bau gas / dugaan kebocoran", 9, "Warga diminta menjauh, dicek petugas.", "Rempanga", "diverifikasi", 2, ""},
		{"Kecelakaan truk vs motor", 4, "Kemacetan panjang arah Tenggarong.", "Loa Kulu", "diverifikasi", 14, ""},
		{"Padam listrik malam Sebulu", 1, "Sedang ditangani PLN.", "Sebulu", "diverifikasi", 0, ""},
		{"Genangan di depan pasar", 9, "Pasca hujan, drainase tersumbat.", "Tenggarong", "diverifikasi", 11, ""},
		{"Klinik penuh pasien demam", 9, "Antrian panjang, bukan wabah dikonfirmasi.", "Loa Kulu", "selesai", 50, ""},
		{"Penutupan jalan acara lokal", 8, "Sampai pukul 22.00 WITA.", "Bukit Biru", "diverifikasi", 3, ""},
		{"Asap kabut tipis", 3, "Dari lahan terbuka, pantauan berlanjut.", "Sebulu", "diverifikasi", 16, ""},
		{"Gangguan sinyal & listrik", 1, "Beberapa tower terdampak padam.", "Rempanga", "diverifikasi", 22, ""},
		{"Longsor kecil pinggir jalan", 9, "Satu jalur ditutup sementara.", "Loa Janan", "diverifikasi", 28, ""},
	}
}

func buildFacilities() []facilitySpec {
	return []facilitySpec{
		{"RSUD Aji Muhammad Parikesit", "rumah_sakit", "Tenggarong", "0541-661234", "Jl. A. Yani, Tenggarong", "RSUD utama Kukar", "hospital", -0.4125, 117.0055},
		{"Puskesmas Tenggarong", "puskesmas", "Tenggarong", "0541-661200", "Tenggarong", "Pelayanan kesehatan dasar", "hospital", -0.4067, 116.9924},
		{"Damkar Tenggarong", "station_pemadam", "Tenggarong", "0541-661113", "Tenggarong", "Base pemadam", "fire", -0.4172, 116.9861},
		{"Polres Kutai Kartanegara", "kantor_polis", "Tenggarong", "0541-661110", "Tenggarong", "Polres", "shield-fill-check", -0.4062, 116.9941},
		{"Lapangan Merdeka", "lapangan", "Tenggarong", "", "Tenggarong", "Titik kumpul / evakuasi", "trophy", -0.4312, 117.0167},
		{"Pasar Induk Tenggarong", "pasar", "Tenggarong", "", "Tenggarong", "Pusat distribusi", "shop", -0.4112, 117.0022},
		{"Puskesmas Loa Kulu", "puskesmas", "Loa Kulu", "0541-700111", "Loa Kulu", "Puskesmas kecamatan", "hospital", -0.5050, 117.0180},
		{"Pos Polisi Loa Kulu", "kantor_polis", "Loa Kulu", "110", "Loa Kulu", "Pos keamanan", "shield-fill-check", -0.4980, 117.0250},
		{"Ambulan Siaga Loa Kulu", "ambulan_lokal", "Loa Kulu", "", "Loa Kulu", "Titik ambulan lokal", "life-preserver", -0.5100, 117.0120},
		{"Puskesmas Sebulu", "puskesmas", "Sebulu", "", "Sebulu", "Layanan kesehatan", "hospital", -0.2850, 116.9850},
		{"Pos Pemadam Sebulu", "station_pemadam", "Sebulu", "", "Sebulu", "Unit pemadam", "fire", -0.2900, 116.9780},
		{"Klinik Loa Janan", "klinik", "Loa Janan", "", "Loa Janan", "Klinik 24 jam", "plus-circle-fill", -0.5750, 117.0750},
		{"Minimarket Center Rempanga", "minimarket", "Rempanga", "", "Rempanga", "Kebutuhan darurat", "cart-fill", -0.4780, 117.0080},
		{"Distributor Pangan Bukit Biru", "distributor_pangan", "Bukit Biru", "", "Bukit Biru", "Stok logistik", "basket-fill", -0.4520, 117.0480},
		{"Markas Relawan Tenggarong Seberang", "brigade_volunter", "Tenggarong Seberang", "", "Tenggarong Seberang", "Pos relawan", "people-fill", -0.3980, 116.9680},
		{"Posban Rempanga", "posban", "Rempanga", "", "Rempanga", "Pos bantuan", "pin-map", -0.4850, 117.0150},
	}
}

// silence unused in case build tags change
var _ = sql.ErrNoRows
