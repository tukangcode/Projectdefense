"""Integration smoke on a fresh temporary DB. No real feeds, credentials or Telegram."""
import json
import os
from pathlib import Path
import secrets
import sqlite3
import subprocess
import tempfile
import time
import urllib.error

ROOT = Path(__file__).resolve().parents[1]
ADDR = "127.0.0.1:18097"
os.environ["KCD_BASE"] = "http://" + ADDR
from _common import csrf, get, login, post, session
from activity_http import exercise_activity


def check_server(db, password):
    browser, _ = session()
    for _ in range(80):
        try:
            if db.exists() and get(browser, "/healthz")[0] == 200:
                break
        except urllib.error.URLError:
            pass
        time.sleep(.15)
    else:
        raise RuntimeError("test server failed to start")
    for path in ("/", "/map", "/emergency", "/api/hazards", "/static/vendor/leaflet.js"):
        status, _, body = get(browser, path)
        assert status == 200, (path, status, body[:100])
        if path == "/map":
            assert "/static/vendor/leaflet.js" in body and "unpkg.com" not in body
    assert json.loads(get(browser, "/api/map")[2])["meta"]["event_window"] == "24h"
    admin, status, _ = login("fixture", password, "/admin")
    assert status == 303
    for path in ("/admin/telegram", "/admin/regions", "/lapor"):
        status, _, body = get(admin, path)
        assert status == 200, (path, status, body[:100])
    conn = sqlite3.connect(db)
    try:
        report = conn.execute("""
            INSERT INTO reports (title,category_id,region,incident_time,status)
            SELECT 'Fixture', id, 'Loa Kulu', datetime('now','localtime'), 'belum_diverifikasi'
            FROM categories WHERE default_ttl_hours=24 LIMIT 1
        """).lastrowid
        conn.commit()
        status, _, form = get(admin, "/admin/reports")
        assert status == 200 and 'name="revision" value="1"' in form
        for action in ("approve", "approve", "reject", "delete"):
            token = csrf(get(admin, "/admin/reports")[2])
            status, _, _ = post(admin, f"/admin/reports/{report}/{action}", {"csrf_token": token, "revision": "1"})
            assert status == 303, (action, status)
            row = conn.execute("SELECT status,revision,expires_at FROM reports WHERE id=?", (report,)).fetchone()
            assert row and row[:2] == ("diverifikasi", 2) and row[2], (action, row)
        assert get(browser, f"/report/{report}")[0] == 200
        exercise_activity(conn, admin)
    finally:
        conn.close()
    print("Clean install, local assets, HTTP routes, approval and stale submissions passed")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        db = Path(work) / "test.db"
        password = secrets.token_hex(18)
        env = dict(os.environ, DB_PATH=str(db), UPLOAD_DIR=work, BASE_PATH="",
                   APP_ENV="development", WEB_PUSH_CONTACT="mailto:ops@example.org", HTTP_ADDR=ADDR, HAZARDS_ENABLED="false",
                   TELEGRAM_BOT_TOKEN="", TELEGRAM_WEBHOOK_SECRET="", TELEGRAM_BROADCAST_CHAT="",
                   BOOTSTRAP_ADMIN_USER="fixture", BOOTSTRAP_ADMIN_PASSWORD=password,
                   SESSION_SECRET=secrets.token_hex(32))
        server = subprocess.Popen([str(ROOT / "komodos.exe")], cwd=ROOT, env=env)
        try:
            check_server(db, password)
        finally:
            server.terminate()
            server.wait(timeout=15)
