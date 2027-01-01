package models

// Shared domain constants — single source of truth (ported from PHP interim fixes).

var Regions = []string{
	"Tenggarong",
	"Tenggarong Seberang",
	"Loa Kulu",
	"Loa Janan",
	"Sebulu",
	"Bukit Biru",
	"Rempanga",
}

var Statuses = map[string]string{
	"belum_diverifikasi": "Belum Diverifikasi",
	"diverifikasi":       "Diverifikasi",
	"berlangsung":        "Berlangsung",
	"selesai":            "Selesai",
}

// StatusOrder for stable UI iteration (Go map is unordered).
var StatusOrder = []string{
	"belum_diverifikasi",
	"diverifikasi",
	"berlangsung",
	"selesai",
}

var FacilityTypes = map[string]string{
	"lapangan":           "Lapangan",
	"puskesmas":          "Puskesmas",
	"station_pemadam":    "Station Pemadam",
	"rumah_sakit":        "Rumah Sakit",
	"klinik":             "Klinik",
	"markas_tentara":     "Markas Tentara",
	"brigade_volunter":   "Brigade Volunteer",
	"ambulan_lokal":      "Ambulan Lokal",
	"pasar":              "Pasar",
	"posban":             "Posban",
	"kantor_polis":       "Kantor Polisi",
	"distributor_pangan": "Distributor Pangan",
	"toko_besar":         "Toko Besar",
	"minimarket":         "Minimarket",
	"lainnya":            "Lainnya",
}

var EventWindows = map[string]string{
	"24h": "24 HOUR",
	"48h": "48 HOUR",
	"72h": "72 HOUR",
	"7d":  "7 DAY",
	"1m":  "1 MONTH",
	"3m":  "3 MONTH",
	"6m":  "6 MONTH",
	"1y":  "1 YEAR",
}

var EventWindowLabels = map[string]string{
	"24h": "Hari Ini (24 Jam)",
	"48h": "48 Jam Terakhir",
	"72h": "72 Jam Terakhir",
	"7d":  "Minggu Kemarin (7 Hari)",
	"1m":  "1 Bulan Terakhir",
	"3m":  "3 Bulan Terakhir",
	"6m":  "6 Bulan Terakhir",
	"1y":  "1 Tahun Terakhir",
}

func ValidRegion(region string) bool {
	for _, r := range Regions {
		if r == region {
			return true
		}
	}
	return false
}

func ValidStatus(status string) bool {
	_, ok := Statuses[status]
	return ok
}

func ValidFacilityType(t string) bool {
	_, ok := FacilityTypes[t]
	return ok
}
