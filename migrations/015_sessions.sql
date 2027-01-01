-- Persistent HTTP sessions for scs so server restarts do not log users out.
-- Tokens are stored as HMAC-SHA256 digests keyed by SESSION_SECRET rather than
-- raw cookie values.
CREATE TABLE IF NOT EXISTS sessions (
    token TEXT PRIMARY KEY,
    data BLOB NOT NULL,
    expiry INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions(expiry);
