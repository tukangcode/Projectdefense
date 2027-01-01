ALTER TABLE reports ADD COLUMN priority INTEGER NOT NULL DEFAULT 0 CHECK(priority BETWEEN 0 AND 2);
CREATE INDEX reports_mine ON reports(created_by,id DESC);

-- A rejection receipt survives removal of the pending report, without media or contact details.
CREATE TABLE incident_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ticket INTEGER NOT NULL,
    report_id INTEGER REFERENCES reports(id) ON DELETE CASCADE,
    receipt_user INTEGER REFERENCES users(id) ON DELETE CASCADE,
    receipt_title TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL,
    status TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    public INTEGER NOT NULL DEFAULT 0,
    priority INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL DEFAULT (datetime('now')),
    CHECK((report_id=ticket AND report_id IS NOT NULL AND receipt_user IS NULL)
        OR (report_id IS NULL AND receipt_user IS NOT NULL AND kind='rejected' AND public=0))
);
CREATE INDEX incident_history ON incident_events(report_id,id DESC);
CREATE UNIQUE INDEX receipt_by_user ON incident_events(receipt_user,ticket) WHERE receipt_user IS NOT NULL;

-- One accurate snapshot, no fabricated past decisions and no unsolicited alerts.
INSERT INTO incident_events(ticket,report_id,kind,status,public,created_at)
SELECT id,id,'baseline',status,status!='belum_diverifikasi',updated_at FROM reports;

CREATE TABLE alert_preferences (
    user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    frequency TEXT NOT NULL CHECK(frequency IN ('off','live','daily')),
    region TEXT NOT NULL DEFAULT '',
    category_id INTEGER NOT NULL DEFAULT 0,
    minimum INTEGER NOT NULL DEFAULT 0 CHECK(minimum BETWEEN 0 AND 2),
    updates INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE notifications (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_id INTEGER NOT NULL REFERENCES incident_events(id) ON DELETE CASCADE,
    personal INTEGER NOT NULL,
    deliver_at TEXT NOT NULL DEFAULT (datetime('now')),
    read_at TEXT,
    UNIQUE(user_id,event_id)
);
CREATE INDEX notice_inbox ON notifications(user_id,deliver_at DESC,id DESC);
CREATE INDEX notice_event ON notifications(event_id);
CREATE TABLE push_devices (
    endpoint TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    checked_until TEXT NOT NULL DEFAULT (datetime('now')),
    failures INTEGER NOT NULL DEFAULT 0,
    retry_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX push_owner ON push_devices(user_id);
