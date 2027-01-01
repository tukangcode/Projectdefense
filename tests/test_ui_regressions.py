"""UI regression coverage for Parts 0-4 of plan.md.

These checks deliberately exercise rendered form ownership and saved media links,
not just handlers with ideal handcrafted POST bodies.
Run through tests/run_all.py (isolated database and server).
"""

import json
import re
import sys
from html.parser import HTMLParser

from _common import admin_login, check, connect, csrf, get, location, login, post, session, summary


class SuccessfulControls(HTMLParser):
    """Small HTML form parser for text-like controls used by these pages."""

    def __init__(self, form_id):
        super().__init__()
        self.form_id = form_id
        self.inside = False
        self.fields = {}
        self.textarea = None
        self.select = None
        self.option = None

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == "form" and a.get("id") == self.form_id:
            self.inside = True
        associated = self.inside or a.get("form") == self.form_id
        if not associated:
            return
        if tag == "input":
            kind = a.get("type", "text")
            if a.get("name") and kind not in {"file", "button", "submit", "checkbox", "radio"}:
                self.fields[a["name"]] = a.get("value", "")
        elif tag == "textarea" and a.get("name"):
            self.textarea = {"name": a["name"], "value": ""}
        elif tag == "select" and a.get("name"):
            self.select = {"name": a["name"], "value": "", "first": False}
        elif tag == "option" and self.select is not None:
            value = a.get("value", "")
            if "selected" in a or not self.select["first"]:
                self.select["value"] = value
                self.select["first"] = True
            self.option = value

    def handle_data(self, data):
        if self.textarea is not None:
            self.textarea["value"] += data
        elif self.option is not None and self.select is not None and not self.select["value"]:
            self.select["value"] = self.option

    def handle_endtag(self, tag):
        if tag == "form" and self.inside:
            self.inside = False
        elif tag == "textarea" and self.textarea is not None:
            self.fields[self.textarea["name"]] = self.textarea["value"]
            self.textarea = None
        elif tag == "select" and self.select is not None:
            self.fields[self.select["name"]] = self.select["value"]
            self.select = None
            self.option = None
        elif tag == "option":
            self.option = None


print("== shared map assets are route-scoped ==")
st, _, body = get(session()[0], "/facilities")
check("directory does not load Leaflet CSS", "leaflet@1.9.4/dist/leaflet.css" not in body)
check("directory does not load Leaflet JS", "leaflet@1.9.4/dist/leaflet.js" not in body)
st, _, body = get(session()[0], "/")
check("home live preview loads Leaflet CSS", "leaflet@1.9.4/dist/leaflet.css" in body)
check("home live preview loads Leaflet JS", "leaflet@1.9.4/dist/leaflet.js" in body)
check("home preview script is route-scoped", '/static/js/home-preview.js' in body)
st, _, body = get(session()[0], "/map")
check("map loads Leaflet CSS", "leaflet@1.9.4/dist/leaflet.css" in body)
check("map loads Leaflet JS", "leaflet@1.9.4/dist/leaflet.js" in body)

print("== shared public shell and active navigation ==")
for route in ["/", "/map", "/facilities", "/emergency", "/about", "/donasi", "/gang"]:
    st, _, body = get(session()[0], route)
    check(f"shared shell main landmark: {route}", st == 200 and 'id="konten"' in body)
    check(f"one H1: {route}", body.count("<h1") == 1, f"count={body.count('<h1')}")
    check(f"active page exposed: {route}", 'aria-current="page"' in body)
    check(f"skip link present: {route}", 'href="#konten"' in body)
st, _, body = get(session()[0], "/map")
check("map uses shared navbar", 'id="publicNav"' in body)
check("map has mobile filter disclosure", 'data-bs-target="#mapFilters"' in body and 'id="mapFilters"' in body)
check("map filter controls have labels", 'for="filterRegion"' in body and 'for="filterCategory"' in body and 'for="filterStatus"' in body)
check("map satellite uses accurate label", "Satelit Live" not in body)
check("map has retry and empty-result feedback", 'id="mapRetry"' in body and 'id="mapEmptyText"' in body)
check("map has accessible location and announcement states", 'id="mapAnnouncer"' in body and 'id="mapLocationStatus"' in body)
st, _, map_script = get(session()[0], "/static/js/map.js")
check("map requests use generation and response checks", "requestGeneration" in map_script and "generation !== requestGeneration" in map_script and "if (!r.ok)" in map_script)
check("map fallback uses SSE state and configured interval", "sseConnected" in map_script and "window.MAP_POLL_SECONDS" in map_script and "!sseConnected && !fetchUpdating" in map_script)
check("map completed status dependency is synchronized", "syncCompletedFilter" in map_script and "form.status.value === 'selesai'" in map_script)
check("map geolocation reuses marker and has timeout", "userLocationMarker" in map_script and "timeout: 10000" in map_script and "restoreLocateButtons" in map_script)
check("map keeps Lapor action", 'href="/lapor"' in body)
check("map keeps Darurat action", 'href="/emergency"' in body)
for route in ["/masuk"]:
    st, _, body = get(session()[0], route)
    check(f"auth main landmark and H1: {route}", 'id="konten"' in body and body.count("<h1") == 1)

st, _, body = get(session()[0], "/")
check("public information links are top-level", 'href="/about"' in body and 'href="/donasi"' in body and 'id="infoMenu"' not in body)
check("all special-area links are top-level", 'href="/gang"' in body and 'href="/risk"' in body and 'href="/eco"' in body)

print("== Part 7 special areas ==")
st, _, body = get(session()[0], "/gang")
check("special list has mobile list/map choice", 'data-area-view="list"' in body and 'data-area-view="map"' in body)
check("special list has retry feedback", 'id="areaListRetry"' in body and "if (!r.ok)" in body)
st, _, body = get(session()[0], "/gang/geng-simpang-empat")
check("special detail has current breadcrumb", 'aria-current="page"' in body)
check("special detail has selected-area deep link", 'href="/map?area=geng-simpang-empat"' in body)
check("special detail has readable update and report facts", "laporan di area ini" in body and "Diperbarui" in body)
check("map focuses selected special area", "selectedAreaSlug" in map_script and "selectedAreaFocused" in map_script and "a.slug === selectedAreaSlug" in map_script)

print("== Part 4 public content and task hierarchy ==")
st, _, body = get(session()[0], "/")
check("home has live operational hero", 'class="modern-fact"' in body and 'id="homeMapPreview"' in body)
check("home has moderated reporting journey", 'id="process-title"' in body and 'class="modern-report-grid"' in body)
check("home has clear hero actions", 'class="modern-hero-actions"' in body)
st, _, body = get(session()[0], "/donasi")
check("donation has no admin-facing copy", "Admin dapat mengedit" not in body and "Hubungi admin" not in body)
for route in ["/facilities", "/facility/25", "/emergency"]:
    st, _, body = get(session()[0], route)
    check(f"public detail/list hierarchy: {route}", body.count("<h1") == 1)
    if route == "/facility/25":
        check("callable detail phone when present", 'href="tel:' in body or ">Telepon</dt>" not in body)
    else:
        check(f"callable phone links: {route}", 'href="tel:' in body)
for route in ["/report/29", "/facility/25"]:
    st, _, body = get(session()[0], route)
    check(f"current breadcrumb: {route}", 'aria-current="page">Detail' in body)
    check(f"OSM attribution: {route}", "openstreetmap.org/copyright" in body)
    check(f"structured metadata: {route}", 'class="detail-meta"' in body)
for route in ["/masuk"]:
    st, _, body = get(session()[0], route)
    check(f"calm citizen auth introduction: {route}", 'class="auth-intro"' in body and "petugas" in body)
    check(f"auth return links: {route}", 'href="/emergency"' in body and 'href="/"' in body)

print("== /lapor rendered form ownership ==")
# Registration is closed; the fixture citizen is created from the dashboard.
db = connect()
db.execute("DELETE FROM users WHERE username = 'ui_regression_warga'")
db.commit()
db.close()
adm, st, _ = admin_login()
st, _, body = get(adm, "/admin/users")
st, _, _ = post(adm, "/admin/users", {
    "csrf_token": csrf(body), "username": "ui_regression_warga",
    "email": "ui_regression_warga@uji.test", "full_name": "UI Regression",
    "password": "rahasia123", "role": "warga", "is_active": "1"})
check("fixture citizen created from dashboard", st == 303, f"got {st}")
op, st, _ = login("ui_regression_warga", "rahasia123")
check("fixture citizen signed in", st == 303, f"got {st}")
st, _, body = get(op, "/lapor")
parser = SuccessfulControls("laporForm")
parser.feed(body)
fields = parser.fields
check("rendered latitude belongs to laporForm", "latitude" in fields)
check("rendered longitude belongs to laporForm", "longitude" in fields)
fields.update({
    "title": "UI regression pin", "category_id": "1",
    "description": "Submitted using controls associated by the rendered HTML.",
    "location_name": "Tenggarong", "latitude": "-0.456789",
    "longitude": "117.012345", "incident_time": "2026-11-12T09:00",
    "reporter_name": "UI Regression", "reporter_contact": "", "website": "",
})
st, h, _ = post(op, "/lapor", fields)
check("rendered form submission accepted", st == 303, f"got {st}: {location(h)}")
db = connect()
row = db.execute("SELECT latitude, longitude FROM reports WHERE title='UI regression pin'").fetchone()
check("selected pin persisted", row is not None and abs(row[0] + 0.456789) < 0.000001 and abs(row[1] - 117.012345) < 0.000001, str(row))

print("\n== report media links survive unrelated edits ==")
op, st, h = admin_login()
check("admin fixture login", st == 303, f"got {st}")
st, _, body = get(op, "/admin")
check("admin skip-link target exists", 'id="konten"' in body)
check("admin uses responsive offcanvas shell", 'class="admin-shell"' in body and 'id="adminSidebar"' in body and 'data-bs-target="#adminSidebar"' in body)
check("admin sidebar exposes current page", 'aria-current="page"' in body)
st, _, body = get(op, "/admin/reports")
check("report filters have visible labels", 'for="reportSearch"' in body and 'for="reportStatus"' in body and 'for="reportCategory"' in body)
check("report pagination is bounded and accessible", 'aria-label="Halaman berikutnya"' in body and 'aria-current="page"' in body)
check("destructive confirmations use safe data attributes", 'data-confirm=' in body)
refs = ["https://example.com/one", "https://example.com/two"]
images = ["https://example.com/image-one.jpg"]
db.execute("""
    INSERT INTO reports (title, category_id, description, location_name, latitude, longitude,
                         region, incident_time, source, reference_links, image_links, status)
    VALUES ('UI media fixture', 1, 'fixture', 'Tenggarong', -0.4, 117.0,
            'Tenggarong', '2026-11-12 09:00:00', 'TEST', ?, ?, 'diverifikasi')
""", (json.dumps(refs), json.dumps(images)))
report_id = db.execute("SELECT id FROM reports WHERE title='UI media fixture'").fetchone()[0]
db.commit()
st, _, body = get(op, f"/admin/reports/{report_id}/edit")
check("edit form renders", st == 200, f"got {st}")
for url in refs + images:
    check(f"existing URL rendered: {url.rsplit('/', 1)[-1]}", url in body)
_, _, list_body = get(op, "/admin/reports")
token = csrf(list_body)
st, h, _ = post(op, f"/admin/reports/{report_id}", {
    "csrf_token": token, "revision": "1", "title": "UI media fixture edited", "category_id": "1",
    "description": "only title intended to change", "location_name": "Tenggarong",
    "region": "Tenggarong", "latitude": "-0.4", "longitude": "117.0",
    "incident_time": "2026-11-12T09:00", "source": "TEST", "status": "diverifikasi",
    # Deliberately no media fields: older/custom clients must not erase metadata.
})
check("unrelated edit accepted", st == 303 and db.execute("SELECT revision FROM reports WHERE id=?", (report_id,)).fetchone()[0] == 2, f"got {st}")
row = db.execute("SELECT reference_links, image_links FROM reports WHERE id=?", (report_id,)).fetchone()
check("reference links preserved", row is not None and json.loads(row[0]) == refs, str(row))
check("image links preserved", row is not None and json.loads(row[1]) == images, str(row))
st, _, body = get(op, f"/report/{report_id}")
check("status uses shared semantic class", 'class="badge kcd-status--' in body)

print("\n== special-area geometry validation remains usable ==")
st, _, body = get(op, "/admin/special-areas?type=gang")
geo = re.search(r'<textarea[^>]*id="geojsonField"[^>]*>', body)
check("hidden GeoJSON control found", geo is not None)
check("hidden GeoJSON control is not natively required", geo is not None and not re.search(r"\srequired(?:\s|>|=)", geo.group(0)))

print("\n== invalid replacement password is rejected ==")
db.execute("""
    INSERT INTO users (username, email, password_hash, full_name, role, is_active)
    VALUES ('ui_password_user', 'ui-password@example.com', 'unchanged-hash', 'Before Edit', 'admin', 1)
""")
user_id = db.execute("SELECT id FROM users WHERE username='ui_password_user'").fetchone()[0]
db.commit()
st, _, body = get(op, "/admin/users")
st, h, _ = post(op, f"/admin/users/{user_id}", {
    "csrf_token": csrf(body), "full_name": "After Edit", "email": "ui-password@example.com",
    "role": "admin", "is_active": "1", "password": "short",
})
check("short replacement rejected without success", st == 303, f"got {st}")
row = db.execute("SELECT full_name, password_hash FROM users WHERE id=?", (user_id,)).fetchone()
check("account not partially updated", row == ("Before Edit", "unchanged-hash"), str(row))
st, _, body = get(op, "/admin/users")
check("password error shown", "Password baru" in body and ("8" in body or "72" in body))

# Clean only this suite's rows in the throwaway database.
db.execute("DELETE FROM reports WHERE title IN ('UI regression pin', 'UI media fixture edited')")
db.execute("DELETE FROM users WHERE username IN ('ui_regression_warga', 'ui_password_user')")
db.commit()
db.close()
sys.exit(summary())
