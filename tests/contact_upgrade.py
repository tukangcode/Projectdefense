"""Upgrade a pre-v0.5 SQLite database in memory and check seed-only corrections."""
from pathlib import Path
import sqlite3

db = sqlite3.connect(":memory:")
db.execute("PRAGMA foreign_keys=ON")
migrations = Path(__file__).resolve().parents[1] / "migrations"
for sql in sorted(migrations.glob("*.sql")):
    if sql.name.startswith("017_"):
        db.executemany("INSERT INTO emergency_contacts(name,phone,category,region,is_active) VALUES(?,?,?,?,?)", [
            ("Polres Kutai Kartanegara", "0541-661110", "Polisi", "Semua Wilayah", 1),
            ("Damkar Tenggarong", "0541-661113", "Pemadam Kebakaran", "Tenggarong", 1),
            ("RSUD Aji Muhammad Parikesit", "0541-661234", "Rumah Sakit", "Tenggarong", 0),
            ("BPBD Kutai Kartanegara", "0541-661115", "BPBD", "Semua Wilayah", 1),
            ("PDAM Tenggarong", "0541-661118", "Air", "Tenggarong", 1),
            ("Damkar Tenggarong", "custom", "Pemadam Kebakaran", "Tenggarong", 1),
        ])
        db.execute("""INSERT INTO reports(title, category_id, region, incident_time)
                      SELECT 'Existing', id, 'Loa Kulu', datetime('now') FROM categories LIMIT 1""")
    db.executescript(sql.read_text(encoding="utf-8"))
assert db.execute("SELECT phone, is_active FROM emergency_contacts ORDER BY id").fetchall() == [
    ("110", 1), ("0541-661009", 1), ("0541-661015", 0),
    ("0541-661115", 0), ("0541-661118", 0), ("custom", 1),
]
assert db.execute("SELECT revision FROM reports WHERE title='Existing'").fetchone() == (1,)
assert not db.execute("PRAGMA foreign_key_check").fetchall()
assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
print("SQLite upgrade passed")
