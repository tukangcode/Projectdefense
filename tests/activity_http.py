"""Exercise v0.6 against the isolated clean-install server."""
import json
import secrets
from _common import csrf, get, login, post, session


def exercise_activity(conn, admin):
    def page(client, path):
        code, _, body = get(client, path)
        assert code == 200, (path, code, body[:200])
        return body

    def submit(client, path, token, expected=303, **fields):
        code, _, body = post(client, path, dict(fields, csrf_token=token))
        assert code == expected, (path, code, body[:200])

    def account(name):
        password = secrets.token_hex(12)
        submit(admin, "/admin/users", csrf(page(admin, "/admin/users")), username=name,
               email=name+"@example.test", full_name=name, password=password, role="warga", is_active="1")
        client, code, _ = login(name, password, "/lapor")
        assert code == 303
        return client, csrf(page(client, "/lapor"))

    owner, own = account("testowner")
    watcher, sub = account("testreader")
    anon, _ = session()
    assert get(anon, "/laporan-saya")[0] == 303
    assert get(anon, "/notifikasi")[0] == 303
    token = csrf(page(admin, "/admin/reports"))
    cat = str(conn.execute("SELECT id FROM categories WHERE is_active=1 AND default_ttl_hours IS NULL LIMIT 1").fetchone()[0])
    submit(watcher, "/notifikasi/pengaturan", sub, frequency="live", region="Loa Kulu",
           category=cat, minimum="0", updates="1")
    inbox = page(watcher, "/notifikasi")
    assert "Loa Kulu" in inbox and 'id="push-settings"' in inbox
    assert "showNotification" in page(anon, "/komodos-sw.js")
    submit(watcher, "/api/notifikasi/perangkat", sub, 400, action="enable", endpoint="https://example.org/unsupported")
    # No actual push service is contacted. Remove the fixture before creating reports.
    device = "https://fcm.googleapis.com/fcm/send/fixture-only"
    submit(watcher, "/api/notifikasi/perangkat", sub, 204, action="enable", endpoint=device)
    assert 'data-enabled="yes"' in page(watcher, "/notifikasi")
    submit(watcher, "/api/notifikasi/perangkat", sub, 204, action="disable", endpoint=device)
    assert conn.execute("SELECT count(*) FROM push_devices").fetchone()[0] == 0

    def create(title):
        submit(owner, "/lapor", own, title=title, category_id=cat, latitude="-0.4",
               longitude="117.0", region="Loa Kulu", description="Test Komodos")
        ticket = conn.execute("SELECT id FROM reports WHERE title=?", (title,)).fetchone()[0]
        assert "KCD-%06d" % ticket in page(owner, "/lapor?ok=1")
        return ticket

    def count(client):
        return json.loads(page(client, "/api/notifikasi"))["unread"]

    ticket = create("Test banjir v06")
    private = f"/laporan-saya/{ticket}"
    public = f"/report/{ticket}"
    staff = f"/admin/reports/{ticket}"
    assert "Test banjir v06" in page(owner, "/laporan-saya?status=belum_diverifikasi")
    assert get(watcher, private)[0] == 404
    assert get(anon, public)[0] != 200 and count(watcher) == 0
    submit(admin, staff+"/timeline", token, kind="question", message="Pertanyaan privat", revision="1")
    assert "Pertanyaan privat" in page(owner, private) and count(owner) == 1
    submit(watcher, private+"/jawab", sub, 409, message="Tidak sah", revision="2")
    submit(owner, private+"/jawab", own, message="Jawaban privat", revision="2")
    assert "Jawaban privat" in page(admin, staff+"/edit")
    assert "Jawaban baru dari pelapor" in page(admin, "/admin/reports")
    assert "Test Komodos" in page(owner, private)
    submit(admin, staff+"/approve", token, revision="3", moderation_note="Internal only")
    assert count(watcher) == 1 and count(owner) == 2
    submit(admin, staff+"/timeline", token, kind="update", message="Air surut", revision="4")
    submit(admin, staff+"/timeline", token, 409, kind="update", message="Ulang", revision="4")
    submit(admin, staff+"/timeline", token, kind="correction", message="Koreksi tinggi air", revision="5")
    body = page(anon, public)
    assert "Air surut" in body and "Koreksi tinggi air" in body
    assert "privat" not in body and "Internal only" not in body
    assert count(watcher) == 3 and "privat" not in page(watcher, "/notifikasi")
    submit(watcher, "/notifikasi/baca", sub, id="all")
    assert count(watcher) == 0 and count(owner) == 4
    second = create("Test tolak v06")
    submit(admin, f"/admin/reports/{second}/reject", token, reason="Perlu data baru", revision="1")
    assert "Perlu data baru" in page(owner, f"/laporan-saya/{second}")
    assert get(watcher, f"/laporan-saya/{second}")[0] == 404
    assert "Perlu data baru" not in page(watcher, "/notifikasi")
    assert not conn.execute("SELECT 1 FROM reports WHERE id=?", (second,)).fetchone()
    print("Activity HTTP isolation, replies, timeline, moderation and inbox passed")
