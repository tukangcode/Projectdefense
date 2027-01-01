-- Complete wilayah list: all kecamatan of Kabupaten Kutai Kartanegara and
-- Kota Samarinda. Existing rows are kept (INSERT OR IGNORE on the unique
-- slug) because reports and facilities reference region names as TEXT.
--
-- Bukit Biru and Rempanga are kelurahan/desa, not kecamatan, but they were
-- seeded earlier and may already be attached to reports, so they stay in the
-- list and are moved to the end instead of being deleted.

INSERT OR IGNORE INTO regions (name, slug, color, sort_order) VALUES
    -- Kabupaten Kutai Kartanegara (20 kecamatan)
    ('Tenggarong',          'tenggarong',          '#dc3545', 1),
    ('Tenggarong Seberang', 'tenggarong-seberang', '#fd7e14', 2),
    ('Loa Kulu',            'loa-kulu',            '#0d6efd', 3),
    ('Loa Janan',           'loa-janan',           '#198754', 4),
    ('Sebulu',              'sebulu',              '#6f42c1', 5),
    ('Muara Badak',         'muara-badak',         '#d63384', 6),
    ('Samboja',             'samboja',             '#20c997', 7),
    ('Samboja Barat',       'samboja-barat',       '#0dcaf0', 8),
    ('Muara Jawa',          'muara-jawa',          '#6610f2', 9),
    ('Sanga Sanga',         'sanga-sanga',         '#e83e8c', 10),
    ('Anggana',             'anggana',             '#ffc107', 11),
    ('Muara Muntai',        'muara-muntai',        '#17a2b8', 12),
    ('Muara Wis',           'muara-wis',           '#28a745', 13),
    ('Kota Bangun',         'kota-bangun',         '#007bff', 14),
    ('Kota Bangun Darat',   'kota-bangun-darat',   '#6c757d', 15),
    ('Muara Kaman',         'muara-kaman',         '#b02a37', 16),
    ('Marang Kayu',         'marang-kayu',         '#0f5132', 17),
    ('Kenohan',             'kenohan',             '#084298', 18),
    ('Kembang Janggut',     'kembang-janggut',     '#664d03', 19),
    ('Tabang',              'tabang',              '#41464b', 20),
    -- Kota Samarinda (10 kecamatan)
    ('Samarinda Ulu',       'samarinda-ulu',       '#0d6efd', 21),
    ('Samarinda Kota',      'samarinda-kota',      '#198754', 22),
    ('Samarinda Ilir',      'samarinda-ilir',      '#6f42c1', 23),
    ('Samarinda Seberang',  'samarinda-seberang',  '#d63384', 24),
    ('Samarinda Utara',     'samarinda-utara',     '#fd7e14', 25),
    ('Sungai Kunjang',      'sungai-kunjang',      '#20c997', 26),
    ('Sambutan',            'sambutan',            '#0dcaf0', 27),
    ('Sungai Samarinda',    'sungai-samarinda',    '#6610f2', 28),
    ('Palaran',             'palaran',             '#e83e8c', 29),
    ('Loa Janan Ilir',      'loa-janan-ilir',      '#ffc107', 30);

-- Non-kecamatan rows seeded earlier: keep them, but order them last.
UPDATE regions SET sort_order = 90 WHERE slug = 'bukit-biru';
UPDATE regions SET sort_order = 91 WHERE slug = 'rempanga';
