-- Sprint A.5.1: Wilayah (administrative regions) as GeoJSON polygons.
-- Separate layer from `zones` (ops overlays). geojson NULL until admin draws.
-- reports.region / facilities.region stay TEXT (synced from regions.name).

PRAGMA foreign_keys = OFF;

CREATE TABLE IF NOT EXISTS regions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    color TEXT NOT NULL DEFAULT '#0d6efd',
    geojson TEXT,
    is_active INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_regions_active ON regions(is_active, sort_order);
CREATE INDEX IF NOT EXISTS idx_regions_slug ON regions(slug);

-- Seed the 7 wilayah names currently hardcoded in models.Regions.
-- geojson intentionally NULL: admin draws each boundary in /admin/regions.
INSERT OR IGNORE INTO regions (name, slug, color, sort_order) VALUES
('Tenggarong',          'tenggarong',          '#dc3545', 1),
('Tenggarong Seberang', 'tenggarong-seberang', '#fd7e14', 2),
('Loa Kulu',            'loa-kulu',            '#0d6efd', 3),
('Loa Janan',           'loa-janan',           '#198754', 4),
('Sebulu',              'sebulu',              '#6f42c1', 5),
('Bukit Biru',          'bukit-biru',          '#0dcaf0', 6),
('Rempanga',            'rempanga',            '#d63384', 7);

PRAGMA foreign_keys = ON;
