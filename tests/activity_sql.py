"""Check delivery filtering, withdrawal, batching, expiry and migration roll-forward."""
from pathlib import Path
import sqlite3

db = sqlite3.connect(":memory:")
db.execute("PRAGMA foreign_keys=ON")
for f in sorted((Path(__file__).resolve().parents[1] / "migrations").glob("*.sql")):
    if f.name.startswith("019"):
        db.executemany("INSERT INTO users(username,password_hash) VALUES(?,'fixture')",
                       [(f"user{i}",) for i in range(7)])
        db.execute("""INSERT INTO reports(title,category_id,region,incident_time,status,created_by)
                      VALUES('Legacy',1,'Loa Kulu',datetime('now'),'diverifikasi',1)""")
    db.executescript(f.read_text())
assert db.execute("SELECT kind FROM incident_events").fetchall() == [("baseline",)]
assert db.execute("SELECT count(*) FROM notifications").fetchone() == (0,)
db.executemany("INSERT INTO alert_preferences VALUES(?,?,?,?,?,?)", [
    (1, "live", "", 0, 0, 1),  # author and subscriber, no duplicates
    (2, "daily", "Loa Kulu", 1, 1, 1),
    (3, "live", "Tenggarong", 0, 0, 1),
    (4, "live", "", 2, 0, 1),
    (5, "live", "", 0, 2, 1),
    (6, "live", "Loa Kulu", 1, 0, 0),
    (7, "off", "", 0, 0, 1),
])
db.execute("""INSERT INTO reports(title,category_id,region,incident_time,status,created_by,priority)
              VALUES('Fixture',1,'Loa Kulu',datetime('now'),'belum_diverifikasi',1,1)""")


def recipients():
    return db.execute("SELECT user_id,count(*) FROM notifications GROUP BY user_id ORDER BY user_id").fetchall()


assert recipients() == []
db.execute("UPDATE reports SET status='diverifikasi' WHERE id=2")
assert recipients() == [(1, 1), (2, 1), (6, 1)]
db.execute("UPDATE reports SET status='berlangsung' WHERE id=2")
db.execute("UPDATE reports SET status='selesai' WHERE id=2")
assert recipients() == [(1, 3), (2, 3), (6, 1)]
assert db.execute("""SELECT count(*) FROM notifications WHERE user_id=2 AND deliver_at>datetime('now')
    AND time(deliver_at,'+8 hours')='07:00:00'""").fetchone() == (3,)
db.execute("UPDATE reports SET status='belum_diverifikasi' WHERE id=2")
assert recipients() == [(1, 4)]
assert db.execute("SELECT count(*) FROM incident_events WHERE ticket=2 AND public=1").fetchone() == (0,)
db.execute("UPDATE reports SET status='diverifikasi', priority=2 WHERE id=2")
assert recipients() == [(1, 5), (2, 1), (5, 1), (6, 1)]
db.execute("DELETE FROM reports WHERE id=2")
assert recipients() == [] and not db.execute("PRAGMA foreign_key_check").fetchall()
print("Activity migration, privacy, deduplication, subscriptions, daily delivery and withdrawal passed")
