-- Sprint A: TTL expire, ongoing status, zones, facility photo, contacts PIC, CMS pages, map version

PRAGMA foreign_keys = OFF;

CREATE TABLE IF NOT EXISTS schema_migrations (
    name TEXT PRIMARY KEY,
    applied_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- app_meta for SSE cursor / map version
CREATE TABLE IF NOT EXISTS app_meta (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
INSERT OR IGNORE INTO app_meta (key, value) VALUES ('map_version', '1');

-- categories: default TTL hours (NULL = no auto-expire)
ALTER TABLE categories ADD COLUMN default_ttl_hours INTEGER;

-- facilities: medium photo
ALTER TABLE facilities ADD COLUMN photo_path TEXT;

-- emergency contacts: penanggung jawab + notes
ALTER TABLE emergency_contacts ADD COLUMN pic_name TEXT;
ALTER TABLE emergency_contacts ADD COLUMN notes TEXT;

-- zones (GeoJSON polygons)
CREATE TABLE IF NOT EXISTS zones (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    color TEXT NOT NULL DEFAULT '#0d6efd',
    geojson TEXT NOT NULL,
    is_active INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- site CMS pages
CREATE TABLE IF NOT EXISTS site_pages (
    slug TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    body_html TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_by INTEGER
);
INSERT OR IGNORE INTO site_pages (slug, title, body_html) VALUES
('about', 'Tentang', '<p>Pantau laporan kejadian, fasilitas publik, dan kontak darurat di wilayah Anda.</p>'),
('donasi', 'Donasi', '<p>Informasi saluran donasi resmi akan ditampilkan di sini. Hubungi admin untuk memperbarui halaman ini.</p>');

-- rebuild reports: add berlangsung status, expires_at, zone_id
CREATE TABLE IF NOT EXISTS reports_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    category_id INTEGER NOT NULL,
    description TEXT,
    location_name TEXT,
    latitude REAL,
    longitude REAL,
    region TEXT NOT NULL,
    incident_time TEXT NOT NULL,
    source TEXT,
    photo_path TEXT,
    reference_links TEXT,
    image_links TEXT,
    status TEXT NOT NULL DEFAULT 'belum_diverifikasi'
        CHECK(status IN ('belum_diverifikasi', 'diverifikasi', 'berlangsung', 'selesai')),
    expires_at TEXT,
    zone_id INTEGER,
    created_by INTEGER,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE RESTRICT,
    FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE SET NULL,
    FOREIGN KEY (zone_id) REFERENCES zones(id) ON DELETE SET NULL
);

INSERT INTO reports_new (
    id, title, category_id, description, location_name, latitude, longitude,
    region, incident_time, source, photo_path, reference_links, image_links,
    status, created_by, created_at, updated_at
)
SELECT
    id, title, category_id, description, location_name, latitude, longitude,
    region, incident_time, source, photo_path, reference_links, image_links,
    status, created_by, created_at, updated_at
FROM reports;

DROP TABLE reports;
ALTER TABLE reports_new RENAME TO reports;

CREATE INDEX IF NOT EXISTS idx_reports_status ON reports(status);
CREATE INDEX IF NOT EXISTS idx_reports_region ON reports(region);
CREATE INDEX IF NOT EXISTS idx_reports_created_at ON reports(created_at);
CREATE INDEX IF NOT EXISTS idx_reports_incident_time ON reports(incident_time);
CREATE INDEX IF NOT EXISTS idx_reports_category_id ON reports(category_id);
CREATE INDEX IF NOT EXISTS idx_reports_expires_at ON reports(expires_at);
CREATE INDEX IF NOT EXISTS idx_reports_zone_id ON reports(zone_id);

-- seed default TTL for outage-like categories (by slug if present)
UPDATE categories SET default_ttl_hours = 24 WHERE slug = 'mati-listrik' AND default_ttl_hours IS NULL;
UPDATE categories SET default_ttl_hours = 48 WHERE slug = 'gangguan-air' AND default_ttl_hours IS NULL;

-- seed example zones (simple rectangles around the default map center) — editable in admin
INSERT OR IGNORE INTO zones (id, name, slug, color, geojson, sort_order) VALUES
(1, 'Inti (Core)', 'inti', '#dc3545',
 '{"type":"Feature","properties":{"name":"Inti"},"geometry":{"type":"Polygon","coordinates":[[[116.95,-0.35],[117.05,-0.35],[117.05,-0.48],[116.95,-0.48],[116.95,-0.35]]]}}',
 1),
(2, 'Pinggiran (Outer)', 'pinggiran', '#fd7e14',
 '{"type":"Feature","properties":{"name":"Pinggiran"},"geometry":{"type":"Polygon","coordinates":[[[116.85,-0.25],[117.20,-0.25],[117.20,-0.60],[116.85,-0.60],[116.85,-0.25]]]}}',
 2),
(3, 'Perbatasan (Frontier)', 'perbatasan', '#6f42c1',
 '{"type":"Feature","properties":{"name":"Perbatasan"},"geometry":{"type":"Polygon","coordinates":[[[116.70,-0.10],[117.40,-0.10],[117.40,-0.80],[116.70,-0.80],[116.70,-0.10]]]}}',
 3);

PRAGMA foreign_keys = ON;
