-- Sprint C.16: Telegram bot ingest.
--
-- Threat model: everything arriving over Telegram is UNTRUSTED. A bot token
-- can leak, a group admin can be compromised, and anyone in an allowed chat
-- can post. So the ingest path is deliberately incapable of publishing: every
-- report it creates is 'belum_diverifikasi' and must be approved by a human in
-- the admin queue, exactly like a public /lapor submission.

-- Runtime policy (non-secret) editable from /admin/telegram. Secrets (bot
-- token, webhook secret) live only in the environment — never in the DB, never
-- in a template, never in an audit row.
CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- Replay / duplicate guard. Telegram retries any update it thinks failed, and
-- update_id is unique per bot, so this table is the idempotency key: the first
-- insert wins and every retry is acknowledged without doing work.
CREATE TABLE IF NOT EXISTS telegram_updates (
    update_id  INTEGER PRIMARY KEY,
    chat_id    INTEGER,
    kind       TEXT NOT NULL DEFAULT '',
    outcome    TEXT NOT NULL DEFAULT '',
    report_id  INTEGER,
    created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_tg_updates_created ON telegram_updates(created_at);

-- Last shared location per chat, so a citizen can drop a pin once and then send
-- several text reports against it. No message text is ever stored.
CREATE TABLE IF NOT EXISTS telegram_sessions (
    chat_id    INTEGER PRIMARY KEY,
    latitude   REAL,
    longitude  REAL,
    updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- Provenance for moderation: which chat and message produced this report.
ALTER TABLE reports ADD COLUMN telegram_chat_id INTEGER;
ALTER TABLE reports ADD COLUMN telegram_message_id INTEGER;

CREATE INDEX IF NOT EXISTS idx_reports_telegram_chat
    ON reports(telegram_chat_id, created_at);
