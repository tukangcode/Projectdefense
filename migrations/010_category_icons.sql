-- Sprint C.23b: switch report categories to the custom KCD sprite icons.
-- Old bootstrap names keep rendering via fallback, but the custom set is the
-- intended look. UPDATE only and safe to re-run.
UPDATE categories SET icon = 'power' WHERE name = 'Mati Listrik' AND icon = 'bolt';
UPDATE categories SET icon = 'water' WHERE name = 'Gangguan Air' AND icon = 'tint';
UPDATE categories SET icon = 'fire' WHERE name = 'Kebakaran' AND icon != 'fire';
UPDATE categories SET icon = 'crash' WHERE name = 'Kecelakaan' AND icon = 'car-crash';
UPDATE categories SET icon = 'riot' WHERE name = 'Kerusuhan' AND icon = 'users';
UPDATE categories SET icon = 'police' WHERE name = 'Konsentrasi Polisi' AND icon = 'shield-alt';
UPDATE categories SET icon = 'aparat' WHERE name = 'Konsentrasi Aparat' AND icon = 'user-shield';
UPDATE categories SET icon = 'road' WHERE name = 'Penutupan Jalan' AND icon != 'road';
UPDATE categories SET icon = 'alert' WHERE name = 'Bencana Lainnya' AND icon = 'exclamation-circle';
UPDATE categories SET icon = 'theft' WHERE name = 'Pencurian' AND icon IN ('geo-alt', 'handbag');
UPDATE categories SET icon = 'question' WHERE name = 'Insiden Lain / Misc' AND icon = 'question-circle';
