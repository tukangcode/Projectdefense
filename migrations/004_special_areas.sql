-- Sprint A.5.2: Special areas — GANG / Risk / ECO typed polygons with
-- dedicated public pages (/gang, /risk, /eco) and admin CRUD.

PRAGMA foreign_keys = OFF;

CREATE TABLE IF NOT EXISTS special_areas (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    type TEXT NOT NULL CHECK(type IN ('gang','risk','eco')),
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    color TEXT NOT NULL DEFAULT '#dc3545',
    geojson TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    body_html TEXT NOT NULL DEFAULT '',
    photo_path TEXT,
    is_active INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_special_areas_type ON special_areas(type);
CREATE INDEX IF NOT EXISTS idx_special_areas_active ON special_areas(is_active, type, sort_order);
CREATE INDEX IF NOT EXISTS idx_special_areas_slug ON special_areas(slug);

PRAGMA foreign_keys = ON;
