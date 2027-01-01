-- Guided Telegram reporting.
--
-- A report from Telegram is collected one step at a time and only written to
-- `reports` once every required field is present. Until then it lives here, one
-- row per chat. Nothing in this table is public: the draft is discarded or
-- promoted, never rendered.
--
-- SQLite cannot add a NOT NULL column without a default to an existing table,
-- so the step is backfilled in a second statement.
ALTER TABLE telegram_sessions ADD COLUMN step TEXT NOT NULL DEFAULT 'lokasi';
ALTER TABLE telegram_sessions ADD COLUMN category_id INTEGER;
ALTER TABLE telegram_sessions ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE telegram_sessions ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE telegram_sessions ADD COLUMN location_name TEXT NOT NULL DEFAULT '';
ALTER TABLE telegram_sessions ADD COLUMN photo_path TEXT NOT NULL DEFAULT '';
-- SQLite has no "add column if missing", and a failed migration is retried
-- from the top, so tolerate the column already existing. The tag must sit in
-- the same statement as the ALTER (comments are split with the statement).
-- duplicate-column-ok
ALTER TABLE telegram_sessions ADD COLUMN passphrase TEXT NOT NULL DEFAULT '';

UPDATE telegram_sessions SET step = 'kejadian' WHERE latitude IS NOT NULL AND longitude IS NOT NULL;