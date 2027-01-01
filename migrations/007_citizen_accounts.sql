-- Sprint C.20: citizen accounts.
--
-- The public /lapor form is now login-gated. Citizens register with a username
-- and password only, so two constraints from 001 have to go:
--   email NOT NULL                    -> nullable (citizens have no email)
--   role CHECK admin/superadmin only  -> add 'warga'
--
-- SQLite cannot ALTER a CHECK constraint, so `users` must be rebuilt.
--
-- Two traps, both handled below:
--
-- 1. reports.created_by and audit_logs.user_id are FOREIGN KEY ... ON DELETE
--    SET NULL. Dropping `users` performs an implicit DELETE, which silently
--    nulls every creator reference. That would wipe the provenance of all
--    existing reports, so the references are copied into temp tables first and
--    restored immediately after the rebuild.
--
-- 2. The whole migration runs inside one transaction (db.Migrate), so PRAGMA
--    foreign_keys cannot be toggled here. defer_foreign_keys can be, and is:
--    the DROP is checked at COMMIT, by which point `users` exists again with
--    the same ids and every reference resolves.
--
-- Role model after this migration:
--   warga       citizen - can submit /lapor, cannot reach /admin
--   admin       staff   - moderation and CRUD
--   superadmin  staff   - everything, plus user management and Telegram policy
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
                   CHECK(role IN ('warga', 'admin', 'superadmin')),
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

-- Repair references left dangling by earlier user deletions. DeleteUser used to
-- ignore its own foreign-key error, so the user row survived while the audit
-- rows pointed at nothing.
UPDATE audit_logs SET user_id = NULL
 WHERE user_id IS NOT NULL AND user_id NOT IN (SELECT id FROM users);

UPDATE reports SET created_by = NULL
 WHERE created_by IS NOT NULL AND created_by NOT IN (SELECT id FROM users);
