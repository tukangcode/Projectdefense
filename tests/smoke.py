"""Page smoke test: every public and admin page must render.

This catches the class of breakage that unit tests cannot see - a template that
references a field the handler stopped providing, a route wired to the wrong
handler, a nil map entry. It is deliberately shallow: status code and the
absence of "template error" in the body.

Anonymous routes are checked as a guest, admin routes as the seeded superadmin.
Gated routes are expected to redirect, and that is asserted too, so a
middleware that silently stops working shows up here.

Run:  python tests/run_all.py
      python tests/smoke.py
"""

import json
import sys
import urllib.request

from _common import BASE, check, connect, get, login, session, summary

db = connect()
rep_id = db.execute("SELECT id FROM reports ORDER BY id DESC LIMIT 1").fetchone()[0]
fac_id = db.execute("SELECT id FROM facilities ORDER BY id LIMIT 1").fetchone()[0]
area = db.execute("SELECT type, slug FROM special_areas LIMIT 1").fetchone()
db.close()
area_type, area_slug = (area[0], area[1]) if area else ("gang", "x")

# (path, allowed status codes)
PUBLIC = [
    ("/", (200,)),
    ("/map", (200,)),
    ("/emergency", (200,)),
    ("/about", (200,)),
    ("/donasi", (200,)),
    ("/gang", (200,)),
    ("/risk", (200,)),
    ("/eco", (200,)),
    ("/ekonomi", (301,)),  # deliberate alias for the "eco" type
    ("/facilities", (200,)),
    ("/peta", (200,)),
    (f"/report/{rep_id}", (200,)),
    (f"/facility/{fac_id}", (200,)),
    (f"/{area_type}/{area_slug}", (200,)),
    ("/api/map?event_window=1y&show_completed=1", (200,)),
    ("/api/map", (200,)),
    ("/healthz", (200,)),
    ("/masuk", (200,)),
    ("/daftar", (200,)),  # trusted-user signup: Latin passphrase ceremony
    # gated: an anonymous visitor is redirected to the login page
    ("/lapor", (303,)),
    ("/admin", (303,)),
]

ADMIN = [
    "/admin",
    "/admin/reports",
    "/admin/reports/new",
    f"/admin/reports/{rep_id}/edit",
    "/admin/reports?status=belum_diverifikasi",
    "/admin/facilities",
    "/admin/facilities/new",
    f"/admin/facilities/{fac_id}/edit",
    "/admin/categories",
    "/admin/contacts",
    "/admin/dedicated-maps",
    "/admin/zones",
    "/admin/regions",
    "/admin/special-areas",
    "/admin/special-areas?type=gang",
    "/admin/special-areas?type=risk",
    "/admin/special-areas?type=eco",
    "/admin/users",
    "/admin/users?role=warga",
    "/admin/settings",
    "/admin/pages",
    "/admin/telegram",
    "/admin/api/resolve-region?lat=-0.4&lng=117.0",
]

print("== public pages (anonymous) ==")
guest, _ = session()
for path, allowed in PUBLIC:
    st, _, body = get(guest, path)
    check(f"{st} {path}", st in allowed and "template error" not in body,
          f"status {st}, allowed {allowed}")

print("\n== admin pages (superadmin) ==")
admin, st, h = login("admin", "Admin123!", "/admin")
check(f"login -> {st}", st == 303, f"got {st} ({h.get('Location', '')})")

for path in ADMIN:
    st, _, body = get(admin, path)
    check(f"{st} {path}", st == 200 and "template error" not in body,
          f"status {st}")

print("\n== map payload ==")
for label, url in [
    ("map default (public)", "/api/map?event_window=1y"),
    ("map with completed", "/api/map?event_window=1y&show_completed=1"),
]:
    with urllib.request.urlopen(BASE + url, timeout=30) as r:
        d = json.loads(r.read().decode())
    counts = (len(d["reports"]), len(d.get("facilities", [])),
              len(d.get("special_areas", [])))
    print("   %-22s reports=%d facilities=%d special_areas=%d" % ((label,) + counts))
    check(f"{label} returns reports", counts[0] > 0, counts)

sys.exit(summary())
