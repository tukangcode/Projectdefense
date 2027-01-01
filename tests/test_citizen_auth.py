"""Sprint C.20/C.21: the /lapor login gate with registration closed.

Registration at /daftar is disabled; accounts (including citizens) are created
by superadmins in the dashboard. Covers: anonymous redirects, the closed
registration door, dashboard account creation for every role, the role split
(citizen/mod/intel vs staff), submission attribution, logout, and open-redirect
hardening.

Run:  python tests/run_all.py      (recommended - isolated database)
      python tests/test_citizen_auth.py
"""

import re
import sys

from _common import (BASE, check, connect, csrf, get, location, login, post,
                     session, summary)

FIXTURE = "wargauji01"      # citizen, created from the dashboard
MOD_FIXTURE = "moduji01"    # moderator (staff)
INTEL_FIXTURE = "inteluji01"  # intel provider (non-staff reporter)
PASSWORD = "rahasia123"

# Start from a clean slate so a re-run does not hit the duplicate-username path.
db = connect()
db.execute("DELETE FROM reports WHERE created_by IN "
           "(SELECT id FROM users WHERE username LIKE '%uji%')")
db.execute("DELETE FROM users WHERE username LIKE '%uji%'")
db.commit()
db.close()

print("== anonymous access ==")
op, _ = session()
st, h, _ = get(op, "/lapor")
check("GET /lapor -> 303", st == 303, f"got {st}")
check("GET /lapor redirects to /masuk?next=%2Flapor",
      "/masuk?next=%2Flapor" in location(h), location(h))

st, h, _ = get(op, "/admin")
check("GET /admin -> 303", st == 303, f"got {st}")
check("GET /admin redirects to /masuk with next=/admin",
      "/masuk?next=%2Fadmin" in location(h), location(h))

st, h, _ = get(op, "/admin/login")
check("GET /admin/login -> 301", st == 301, f"got {st}")
check("/admin/login -> /masuk?next=%2Fadmin",
      location(h) == "/masuk?next=%2Fadmin", location(h))

st, _, body = get(op, "/masuk")
check("GET /masuk -> 200", st == 200, f"got {st}")
check("/masuk has csrf token", csrf(body) is not None)
check("/masuk links to /daftar", "/daftar" in body)

st, _, body = get(op, "/daftar")
check("GET /daftar -> 200", st == 200, f"got {st}")
tok = csrf(body)
check("/daftar has csrf token", tok is not None)
check("/daftar has honeypot", 'name="website"' in body)
check("/daftar shows the Latin ceremony", 'lang="la"' in body, "")
check("/daftar has passphrase input", 'name="passphrase"' in body, "")

print("\n== registration passphrase ceremony ==")
op, _ = session()
st, _, body = get(op, "/daftar")
tok = csrf(body)

st, _, _ = post(op, "/daftar", {
    "csrf_token": tok, "username": "daftaruji01", "password": PASSWORD,
    "password_confirm": PASSWORD, "passphrase": "", "website": ""})
check("empty passphrase rejected (400)", st == 400, f"got {st}")

st, _, _ = post(op, "/daftar", {
    "csrf_token": tok, "username": "daftaruji01", "password": PASSWORD,
    "password_confirm": PASSWORD, "passphrase": "veni vidi vici",
    "website": ""})
check("wrong passphrase rejected (400)", st == 400, f"got {st}")

# the phrase rotates on every rendered form, so read it from the latest page
st, _, body = get(op, "/daftar")
m = re.search(r'lang="la">&ldquo;(.+?)&rdquo;</p>', body)
check("ceremony phrase present on the page", m is not None, "")
latin = m.group(1) if m else ""
st, h, _ = post(op, "/daftar", {
    "csrf_token": tok, "username": "daftaruji01", "password": PASSWORD,
    "password_confirm": PASSWORD, "passphrase": latin, "website": ""})
check("typed ceremony phrase accepted (303)", st == 303, f"got {st}")
check("register redirects to /lapor", location(h) == "/lapor", location(h))

db = connect()
row = db.execute(
    "SELECT role FROM users WHERE username = 'daftaruji01'").fetchone()
check("ceremony signup created a warga", row is not None and row[0] == "warga", str(row))
db.close()

print("\n== dashboard account creation (superadmin) ==")
adm, st, _ = login("admin", "Admin123!", "/admin")
check("superadmin login -> 303", st == 303, f"got {st}")
st, _, body = get(adm, "/admin/users")
check("GET /admin/users -> 200", st == 200, f"got {st}")
tok = csrf(body)
check("create form offers the new roles",
      all(x in body for x in ("Moderator", "Intel Provider",
                              "Emergency Responder", "Journalist / Media")), "")

def dashboard_create(username, role):
    st, _, _ = post(adm, "/admin/users", {
        "csrf_token": tok,
        "username": username,
        "email": f"{username}@uji.test",
        "full_name": username,
        "password": PASSWORD,
        "role": role,
        "is_active": "1",
    })
    return st

for name, role in [(FIXTURE, "warga"), (MOD_FIXTURE, "mod"),
                   (INTEL_FIXTURE, "intel")]:
    st = dashboard_create(name, role)
    check(f"create {role} account -> 303", st == 303, f"got {st}")

db = connect()
rows = {u: r for u, r in db.execute(
    "SELECT username, role FROM users WHERE username LIKE '%uji%'")}
db.close()
check("citizen stored as warga", rows.get(FIXTURE) == "warga", str(rows))
check("moderator stored as mod", rows.get(MOD_FIXTURE) == "mod", str(rows))
check("intel stored as intel", rows.get(INTEL_FIXTURE) == "intel", str(rows))

print("\n== role landing pages ==")
op, st, h = login(MOD_FIXTURE, PASSWORD)
check("moderator login -> 303", st == 303, f"got {st}")
check("moderator lands on /admin", location(h) == "/admin", location(h))
st, _, _ = get(op, "/admin")
check("moderator can open /admin (200)", st == 200, f"got {st}")
st, _, body = get(op, "/map")
check("moderator sees an Admin button on /map", 'href="/admin"' in body, "")

op, st, h = login(INTEL_FIXTURE, PASSWORD)
check("intel login -> 303", st == 303, f"got {st}")
check("intel lands on /lapor", location(h) == "/lapor", location(h))
st, h, _ = get(op, "/admin")
check("intel GET /admin -> 303", st == 303, f"got {st}")
check("intel bounced to /", location(h) == "/", location(h))

print("\n== citizen is not staff ==")
op, st, h = login(FIXTURE, PASSWORD)
check("citizen login -> 303", st == 303, f"got {st}")
check("citizen login lands on /lapor", location(h) == "/lapor", location(h))

st, _, body = get(op, "/lapor")
check("citizen can open /lapor (200)", st == 200, f"got {st}")
check("/lapor shows the form", 'name="title"' in body)
check("/lapor names the signed-in account", FIXTURE in body)

st, h, _ = get(op, "/admin")
check("citizen GET /admin -> 303", st == 303, f"got {st}")
check("citizen bounced to /", location(h) == "/", location(h))

st, h, _ = get(op, "/admin/users")
check("citizen GET /admin/users -> 303", st == 303, f"got {st}")
check("citizen /admin/users bounced to /", location(h) == "/", location(h))

print("\n== the map page must show the same auth state as every other page ==")
st, _, body = get(op, "/map")
check("citizen can open /map (200)", st == 200, f"got {st}")
check("citizen sees no Admin button on /map", 'href="/admin"' not in body, "found /admin link")
check("citizen sees a Keluar button on /map", 'action="/keluar"' in body)

st, _, body = get(session()[0], "/map")
check("anonymous sees Masuk on /map", 'href="/masuk"' in body)
check("anonymous sees the Daftar button", 'href="/daftar"' in body)
check("anonymous sees no stale /admin/login link", 'href="/admin/login"' not in body)

print("\n== citizen submission ==")
st, _, body = get(op, "/lapor")
tok = csrf(body)
st, h, _ = post(op, "/lapor", {
    "csrf_token": tok,
    "title": "Uji akun warga",
    "category_id": "1",
    "description": "Laporan uji dari akun warga.",
    "location_name": "Tenggarong",
    "latitude": "-0.4029",
    "longitude": "116.9909",
    "incident_time": "2026-11-12T09:00",
    "reporter_name": "",
    "reporter_contact": "0812",
    "website": "",
})
check("submit -> 303", st == 303, f"got {st}")
check("submit redirects to /lapor?ok=1", location(h) == "/lapor?ok=1", location(h))

db = connect()
row = db.execute("""
    SELECT r.title, r.status, r.created_by, u.username, r.reporter_name
      FROM reports r LEFT JOIN users u ON u.id = r.created_by
     WHERE r.title = 'Uji akun warga' ORDER BY r.id DESC LIMIT 1""").fetchone()
check("report stored", row is not None, "no row")
if row:
    check("status is belum_diverifikasi", row[1] == "belum_diverifikasi", row[1])
    check("created_by points at the citizen", row[3] == FIXTURE, str(row[2:4]))
    check("reporter_name prefilled from account", row[4] == FIXTURE, row[4])

# A pending report must never leak onto the public map.
st, _, body = get(session()[0], "/api/map")
check("pending report absent from /api/map", "Uji akun warga" not in body)

db.execute("DELETE FROM reports WHERE title = 'Uji akun warga'")
db.commit()
db.close()

print("\n== logout ==")
st, _, body = get(op, "/lapor")
tok = csrf(body)
st, h, _ = post(op, "/keluar", {"csrf_token": tok})
check("POST /keluar -> 303", st == 303, f"got {st}")
check("logout redirects to /masuk?logged_out=1",
      location(h) == "/masuk?logged_out=1", location(h))
st, _, _ = get(op, "/lapor")
check("after logout /lapor is gated again", st == 303, f"got {st}")

print("\n== staff login ==")
op, st, h = login("admin", "Admin123!", "/admin")
check("staff login -> 303", st == 303, f"got {st}")
check("staff login lands on /admin", location(h) == "/admin", location(h))
st, _, _ = get(op, "/admin")
check("staff can open /admin (200)", st == 200, f"got {st}")
st, _, body = get(op, "/admin/users")
check("staff can open /admin/users (200)", st == 200, f"got {st}")
check("user list shows Warga badge", "Warga" in body, "")
check("user list shows Moderator badge", "Moderator" in body, "")

print("\n== open redirect ==")
for payload, label in [
    ("//evil.example.com", "next=//evil"),
    ("/\\evil.example.com", "next=/\\evil"),
    ("https://evil.example.com", "next=https://evil"),
]:
    op, st, h = login("admin", "Admin123!", payload)
    check(f"{label} is ignored", location(h) == "/admin", location(h))

# A citizen following a crafted /masuk?next=/admin link must not land in the
# panel; safeNext drops it and homeFor sends them to /lapor instead.
op, st, h = login(FIXTURE, PASSWORD, "/admin")
check("citizen next=/admin falls back to /lapor",
      location(h) == "/lapor", location(h))

print("\n== cleanup ==")
db = connect()
db.execute("DELETE FROM users WHERE username LIKE '%uji%'")
db.commit()
db.close()

print(f"\n(server: {BASE})")
sys.exit(summary())
