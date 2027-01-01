-- Sprint C.21: trusted contributor roles.
--
-- Public self-registration is disabled. Accounts are created by superadmins in
-- the dashboard. Four roles join the model:
--   mod        staff - moderation queue and CRUD, no user management
--   intel      reporter - trusted Intel Provider, /lapor only
--   responder  reporter - trusted Emergency Responder, /lapor only
--   media      reporter - trusted Journalist/Media, /lapor only
--
-- SQLite cannot ALTER a CHECK constraint, so `users` is rebuilt exactly like
-- 007_citizen_accounts.sql: creator references are parked in temp tables
-- (dropping `users` performs an implicit DELETE that would null them), and
-- defer_foreign_keys keeps the DROP check valid at COMMIT.
--
-- NOTE: the migration runner splits on every semicolon and only strips lines
-- that begin with "--". Never put a semicolon inside a trailing comment.

PRAGMA defer_foreign_keys = ON;

CREATE TEMP TABLE keep_report_creator AS
    SELECT id, created_by FROM reports WHERE created_by IS NOT NULL;

CREATE TEMP TABLE keep_audit_user AS
    SELECT id, user_id FROM audit_logs WHERE user_id IS NOT NULL;

CREATE TABLE users_new (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    username       TEXT NOT NULL UNIQUE,
    email          TEXT UNIQUE,
    password_hash  TEXT NOT NULL,
    full_name      TEXT NOT NULL DEFAULT '',
    role           TEXT NOT NULL DEFAULT 'warga'
                   CHECK(role IN ('warga', 'mod', 'intel', 'responder',
                                  'media', 'admin', 'superadmin')),
    is_active      INTEGER NOT NULL DEFAULT 1,
    last_login     TEXT,
    login_attempts INTEGER NOT NULL DEFAULT 0,
    locked_until   TEXT,
    created_at     TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at     TEXT NOT NULL DEFAULT (datetime('now'))
);

INSERT INTO users_new (id, username, email, password_hash, full_name, role, is_active,
                       last_login, login_attempts, locked_until, created_at, updated_at)
SELECT id, username, email, password_hash, full_name, role, is_active,
       last_login, login_attempts, locked_until, created_at, updated_at
FROM users;

DROP TABLE users;

ALTER TABLE users_new RENAME TO users;

UPDATE reports
   SET created_by = (SELECT k.created_by FROM keep_report_creator k WHERE k.id = reports.id)
 WHERE id IN (SELECT id FROM keep_report_creator);

UPDATE audit_logs
   SET user_id = (SELECT k.user_id FROM keep_audit_user k WHERE k.id = audit_logs.id)
 WHERE id IN (SELECT id FROM keep_audit_user);

DROP TABLE keep_report_creator;

DROP TABLE keep_audit_user;

CREATE INDEX IF NOT EXISTS idx_users_role ON users(role, is_active);

UPDATE audit_logs SET user_id = NULL
 WHERE user_id IS NOT NULL AND user_id NOT IN (SELECT id FROM users);

UPDATE reports SET created_by = NULL
 WHERE created_by IS NOT NULL AND created_by NOT IN (SELECT id FROM users);
