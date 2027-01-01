-- Admin-managed thematic map pages. They reference existing map data through filters.
CREATE TABLE dedicated_maps (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  description TEXT NOT NULL DEFAULT '',
  icon TEXT NOT NULL DEFAULT 'map',
  color TEXT NOT NULL DEFAULT '#06525c',
  region TEXT NOT NULL DEFAULT '',
  category_id INTEGER NOT NULL DEFAULT 0,
  facility_type TEXT NOT NULL DEFAULT '',
  event_window TEXT NOT NULL DEFAULT '1y',
  is_active INTEGER NOT NULL DEFAULT 1,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_dedicated_maps_public ON dedicated_maps(is_active, sort_order, name);
