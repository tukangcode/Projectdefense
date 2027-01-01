-- New event categories for civil-defense reporting, plus the search radius
-- used by the missing-child (Amber) alert.
--
-- Categories are keyed by the unique slug, so re-running this file never
-- duplicates a row and never disturbs categories an admin renamed.

INSERT OR IGNORE INTO categories (name, slug, color, icon, sort_order, default_ttl_hours) VALUES
    ('Demonstrasi',              'demonstrasi',         '#6f42c1', 'demonstration',   20, 24),
    ('Razia',                    'razia',               '#0d6efd', 'raid',            21, 12),
    ('Baku Tembak',              'baku-tembak',         '#dc3545', 'gunfire',         22, 12),
    ('Amber Alert Anak Hilang',  'amber-alert',         '#d63384', 'amber',           23, 72),
    ('Pencurian',                'pencurian',           '#fd7e14', 'theft',           24, 48),
    ('Perampokan',               'perampokan',          '#b02a37', 'robbery',         25, 48),
    ('Orang dengan Gangguan Jiwa', 'gangguan-jiwa',     '#20c997', 'mental-health',   26, 48),
    ('Pengungsi',                'pengungsi',           '#0dcaf0', 'refugee',         27, 168),
    ('Serangan Udara',           'serangan-udara',      '#212529', 'airstrike',       28, 24),
    ('Pasukan Darat (Infanteri)', 'pasukan-darat',      '#495057', 'infantry',        29, 24),
    ('Kendaraan Militer',        'kendaraan-militer',   '#343a40', 'military-vehicle', 30, 24);

-- Radius (in miles) around the last known location, only meaningful for the
-- missing-child alert. NULL for every other category. The tag sits in the
-- same statement so a retry tolerates the column already existing.
-- duplicate-column-ok
ALTER TABLE reports ADD COLUMN radius_miles REAL;

CREATE INDEX IF NOT EXISTS idx_reports_radius ON reports(radius_miles);
