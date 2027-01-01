package models

import "time"

// Account roles. 'warga' is a citizen: authenticated, but only ever allowed to
// submit reports. Trusted contributor roles ('mod', 'intel', 'responder',
// 'media') are created by superadmins in the dashboard — public self-service
// registration is disabled and only ever minted 'warga' anyway. Staff roles
// ('mod', 'admin', 'superadmin') may use the admin panel.
const (
	RoleCitizen    = "warga"
	RoleModerator  = "mod"
	RoleIntel      = "intel"
	RoleResponder  = "responder"
	RoleMedia      = "media"
	RoleAdmin      = "admin"
	RoleSuperadmin = "superadmin"
)

// Roles lists every valid role, for admin forms and validation.
var Roles = []string{RoleCitizen, RoleModerator, RoleIntel, RoleResponder, RoleMedia, RoleAdmin, RoleSuperadmin}

// RoleLabels maps a role key to its human-readable label for the UI.
var RoleLabels = map[string]string{
	RoleCitizen:    "Warga",
	RoleModerator:  "Moderator",
	RoleIntel:      "Intel Provider",
	RoleResponder:  "Emergency Responder",
	RoleMedia:      "Journalist / Media",
	RoleAdmin:      "Admin",
	RoleSuperadmin: "Superadmin",
}

// Passphrase is the Latin trust ceremony at /daftar: a randomly shown phrase
// about hope, resilience, dignity, or responsibility that must be typed back
// to sign up. It filters bots and frames signup as a commitment.
type Passphrase struct {
	Latin       string
	Translation string
	Theme       string
}

// LatinPhrases is the pool the Telegram bot draws from when it asks a reporter
// to type a line back before a report is published. They are short classical
// proverbs, taken from the public "Latin proverbs" collection on Wikiquote and
// stripped of punctuation so a phone keyboard can reproduce them. The list is
// not secret: the check is that the sender read the one line the bot just
// showed and typed that exact line, which a script posting blindly cannot do.
var LatinPhrases = []string{
	"Acta non verba",
	"Age quod agis",
	"Audaces fortuna iuvat",
	"Audi vide tace",
	"Aut inveniam viam aut faciam",
	"Bis dat qui cito dat",
	"Carpe diem",
	"Cave ab homine unius libri",
	"Citius venit malum quam revertitur",
	"Cogitationes posteriores sunt saniores",
	"Consuetudo altera natura est",
	"Contritium praecedit superbia",
	"Corruptio optimi pessima",
	"Crede quod habes et habes",
	"Curae canitiem inducunt",
	"De gustibus non est disputandum",
	"Diem vesper commendat",
	"Dii facientes adiuvant",
	"Divide et impera",
	"Docendo discimus",
	"Dum spiro spero",
	"Dum vita est spes est",
	"Errare humanum est",
	"Et ipsa scientia potestas est",
	"Ex malis moribus bonae leges natae sunt",
	"Ex nihilo nihil fit",
	"Exceptio probat regulam",
	"Extremis malis extrema remedia",
	"Facilis descensus averni",
	"Factis ut credam facis",
	"Festina lente",
	"Fides facit fidem",
	"Fidite nemini",
	"Finis origine pendet",
	"Forma bonum fragile est",
	"Fortes fortuna iuvat",
	"Fronti nulla fides",
	"Gloriosum est iniurias oblivisci",
	"Gutta cavat lapidem",
	"Historia est vitae magistra",
	"Hodie mihi cras tibi",
	"Homo cogitat deus iudicat",
	"Honor sequitur fugientem",
	"Hostium munera non munera",
}

var Passphrases = []Passphrase{
	{"Dum spiro, spero", "Selama masih bernapas, masih ada harapan.", "Harapan"},
	{"Spes numquam moritur", "Harapan tidak pernah mati.", "Harapan"},
	{"Spes vincit tenebras", "Harapan mengalahkan kegelapan.", "Harapan"},
	{"Per aspera ad astra", "Melalui jalan berat, menuju bintang-bintang.", "Ketangguhan"},
	{"In adversis fortiter", "Tetap teguh di tengah kesulitan.", "Ketangguhan"},
	{"Resurgo cotidie", "Setiap hari bangkit kembali.", "Ketangguhan"},
	{"Dignitas humana sacra est", "Martabat manusia adalah suci.", "Martabat"},
	{"Honeste vivere, alterum non laedere", "Hidup jujur, tidak merugikan orang lain.", "Martabat"},
	{"Custodia civium, officium nostrum", "Menjaga warga adalah tugas kami.", "Tanggung jawab"},
	{"Vigilantia est officium", "Kewaspadaan adalah kewajiban.", "Tanggung jawab"},
}

// ValidRole reports whether s is a known role.
func ValidRole(s string) bool {
	for _, r := range Roles {
		if r == s {
			return true
		}
	}
	return false
}

// IsStaffRole reports whether the role may use the admin panel. Moderators
// ('mod') work in the moderation queue, so they are staff too; intel,
// responder, and media are trusted reporters but not panel users.
func IsStaffRole(role string) bool {
	return role == RoleAdmin || role == RoleSuperadmin || role == RoleModerator
}

type User struct {
	ID            int64
	Username      string
	Email         string
	PasswordHash  string
	FullName      string
	Role          string
	IsActive      bool
	LastLogin     *time.Time
	LoginAttempts int
	LockedUntil   *time.Time
	Bio           string
	AvatarPath    string
}

// IsStaff reports whether this account may use the admin panel.
func (u User) IsStaff() bool { return IsStaffRole(u.Role) }

type Category struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Slug            string `json:"slug"`
	Color           string `json:"color"`
	Icon            string `json:"icon"`
	Description     string `json:"description,omitempty"`
	IsActive        bool   `json:"is_active"`
	SortOrder       int    `json:"sort_order"`
	DefaultTTLHours *int   `json:"default_ttl_hours,omitempty"`
}

type Report struct {
	Priority          int      `json:"priority"`
	Revision          int64    `json:"-"`
	ID                int64    `json:"id"`
	Title             string   `json:"title"`
	CategoryID        int64    `json:"category_id"`
	CategoryName      string   `json:"category_name,omitempty"`
	CategoryColor     string   `json:"color,omitempty"`
	CategoryIcon      string   `json:"icon,omitempty"`
	Description       string   `json:"description"`
	LocationName      string   `json:"location_name"`
	Latitude          *float64 `json:"latitude"`
	Longitude         *float64 `json:"longitude"`
	Region            string   `json:"region"`
	IncidentTime      string   `json:"incident_time"`
	Source            string   `json:"source"`
	PhotoPath         string   `json:"photo_path"`
	ReferenceLinks    string   `json:"reference_links"`
	ImageLinks        string   `json:"image_links"`
	Status            string   `json:"status"`
	ExpiresAt         string   `json:"expires_at,omitempty"`
	RadiusMiles       *float64 `json:"radius_miles,omitempty"`
	ZoneID            *int64   `json:"zone_id,omitempty"`
	ZoneName          string   `json:"zone_name,omitempty"`
	ReporterName      string   `json:"reporter_name,omitempty"`
	ReporterContact   string   `json:"reporter_contact,omitempty"`
	ModerationNote    string   `json:"moderation_note,omitempty"`
	TelegramChatID    *int64   `json:"telegram_chat_id,omitempty"`
	TelegramMessageID *int64   `json:"telegram_message_id,omitempty"`
	CreatedBy         *int64   `json:"created_by"`
	Creator           string   `json:"creator,omitempty"`
	CreatedAt         string   `json:"created_at"`
	UpdatedAt         string   `json:"updated_at"`
}

// PublicReport is the report shape served to anonymous callers by the map API.
// It deliberately omits the reporter's name and contact, the moderation note,
// and the Telegram chat and message ids: those exist for the moderation queue,
// not for the public map.
type PublicReport struct {
	ID             int64    `json:"id"`
	Title          string   `json:"title"`
	CategoryID     int64    `json:"category_id"`
	CategoryName   string   `json:"category_name,omitempty"`
	CategoryColor  string   `json:"color,omitempty"`
	CategoryIcon   string   `json:"icon,omitempty"`
	Description    string   `json:"description"`
	LocationName   string   `json:"location_name"`
	Latitude       *float64 `json:"latitude"`
	Longitude      *float64 `json:"longitude"`
	Region         string   `json:"region"`
	IncidentTime   string   `json:"incident_time"`
	Source         string   `json:"source"`
	PhotoPath      string   `json:"photo_path"`
	ReferenceLinks string   `json:"reference_links"`
	ImageLinks     string   `json:"image_links"`
	Status         string   `json:"status"`
	ExpiresAt      string   `json:"expires_at,omitempty"`
	RadiusMiles    *float64 `json:"radius_miles,omitempty"`
	ZoneID         *int64   `json:"zone_id,omitempty"`
	ZoneName       string   `json:"zone_name,omitempty"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

// PublicReportFrom copies the public fields of a report.
func PublicReportFrom(r Report) PublicReport {
	return PublicReport{
		ID: r.ID, Title: r.Title, CategoryID: r.CategoryID, CategoryName: r.CategoryName,
		CategoryColor: r.CategoryColor, CategoryIcon: r.CategoryIcon, Description: r.Description,
		LocationName: r.LocationName, Latitude: r.Latitude, Longitude: r.Longitude, Region: r.Region,
		IncidentTime: r.IncidentTime, Source: r.Source, PhotoPath: r.PhotoPath,
		ReferenceLinks: r.ReferenceLinks, ImageLinks: r.ImageLinks, Status: r.Status,
		ExpiresAt: r.ExpiresAt, ZoneID: r.ZoneID, ZoneName: r.ZoneName,
		RadiusMiles: r.RadiusMiles,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

type Facility struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Region      string  `json:"region"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Phone       string  `json:"phone"`
	Address     string  `json:"address"`
	Description string  `json:"description"`
	Icon        string  `json:"icon"`
	PhotoPath   string  `json:"photo_path,omitempty"`
	IsActive    bool    `json:"is_active"`
	SortOrder   int     `json:"sort_order"`
}

type EmergencyContact struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Category  string `json:"category"`
	Region    string `json:"region"`
	Address   string `json:"address"`
	PicName   string `json:"pic_name"`
	Notes     string `json:"notes"`
	IsActive  bool   `json:"is_active"`
	SortOrder int    `json:"sort_order"`
}

type Zone struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Color     string `json:"color"`
	GeoJSON   string `json:"geojson"`
	IsActive  bool   `json:"is_active"`
	SortOrder int    `json:"sort_order"`
}

// Region is an administrative wilayah boundary (Tenggarong, Loa Kulu, …).
// Separate from Zone (ops overlay). GeoJSON is empty until an admin draws it.
type Region struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Color     string `json:"color"`
	GeoJSON   string `json:"geojson"`
	IsActive  bool   `json:"is_active"`
	SortOrder int    `json:"sort_order"`
}

// HasPolygon reports whether the wilayah boundary has been drawn.
func (r Region) HasPolygon() bool { return len(r.GeoJSON) > 2 }

// SpecialArea is a typed polygon (GANG / Risk / ECO) with a rich info page.
// Rendered publicly at /gang, /risk, /eco and /{type}/{slug}.
type SpecialArea struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	Color     string `json:"color"`
	GeoJSON   string `json:"geojson"`
	Title     string `json:"title"`
	BodyHTML  string `json:"body_html"`
	PhotoPath string `json:"photo_path,omitempty"`
	IsActive  bool   `json:"is_active"`
	SortOrder int    `json:"sort_order"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// SpecialAreaType describes one public section (label, icon, colour, copy).
type SpecialAreaType struct {
	Key        string
	Label      string // navbar / page title
	ShortLabel string
	Icon       string // bootstrap icon, without "bi-"
	Color      string
	Tagline    string
	EmptyText  string
}

// SpecialAreaTypes is the ordered registry of supported types.
// Copy is Indonesian; adjust here if the client prefers other wording.
var SpecialAreaTypes = []SpecialAreaType{
	{
		Key:        "gang",
		Label:      "Area Geng",
		ShortLabel: "Geng",
		Icon:       "gang", // custom sprite (kcd-icons.svg)
		Color:      "#dc3545",
		Tagline:    "Kawasan rawan aktivitas geng dan gangguan keamanan.",
		EmptyText:  "Belum ada area geng yang dipetakan.",
	},
	{
		Key:        "risk",
		Label:      "Area Risiko",
		ShortLabel: "Risiko",
		Icon:       "risk", // custom sprite (kcd-icons.svg)
		Color:      "#fd7e14",
		Tagline:    "Kawasan rawan bencana dan risiko lingkungan.",
		EmptyText:  "Belum ada area risiko yang dipetakan.",
	},
	{
		Key:        "eco",
		Label:      "Area Ekonomi",
		ShortLabel: "Ekonomi",
		Icon:       "eco", // custom sprite (kcd-icons.svg)
		Color:      "#198754",
		Tagline:    "Kawasan ekonomi, pusat UMKM, dan aktivitas usaha warga.",
		EmptyText:  "Belum ada area ekonomi yang dipetakan.",
	},
}

// SpecialAreaTypeByKey returns the descriptor for a type key.
func SpecialAreaTypeByKey(key string) (SpecialAreaType, bool) {
	for _, t := range SpecialAreaTypes {
		if t.Key == key {
			return t, true
		}
	}
	return SpecialAreaType{}, false
}

// ValidSpecialAreaType reports whether key is a supported type.
func ValidSpecialAreaType(key string) bool {
	_, ok := SpecialAreaTypeByKey(key)
	return ok
}

type SitePage struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	BodyHTML  string `json:"body_html"`
	UpdatedAt string `json:"updated_at"`
	UpdatedBy *int64 `json:"updated_by,omitempty"`
}

type MapFilters struct {
	Region        string
	CategoryID    int64
	Status        string
	FacilityType  string
	IncidentDate  string
	EventWindow   string
	ShowCompleted bool
	ShowPending   bool
	ZoneID        int64
}

type HomeStats struct {
	Active   int
	Today    int
	Verified int
	Total    int
}
