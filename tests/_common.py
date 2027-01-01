"""Shared helpers for the KCD HTTP test suites.

These are integration tests: they start from the real server binary and drive it
over HTTP, because the things worth checking (redirects, cookies, CSRF, role
gates) only exist at that level. Go unit tests cover the pure functions.

Environment:
    KCD_BASE   base URL of the running server   (default http://127.0.0.1:8080)
    KCD_DB     sqlite file to inspect           (default ../data/komodos.db)

Run everything through tests/run_all.py. It starts the server on its own port
against a throwaway copy of the database, so these suites never touch your dev
data and never fight with a dev server you already have open.
"""

import http.cookiejar
import os
import re
import sqlite3
import sys
import urllib.error
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(HERE)

BASE = os.environ.get("KCD_BASE", "http://127.0.0.1:8080").rstrip("/")
DB = os.environ.get("KCD_DB", os.path.join(REPO, "data", "komodos.db"))

_fails = 0
_checks = 0


# ---------- database ----------

def connect():
    """sqlite3 connection with foreign keys ON.

    Python's sqlite3 leaves foreign_keys OFF by default, which is how a raw
    DELETE in an earlier version of these tests left orphaned audit rows
    behind. Always go through this helper.
    """
    c = sqlite3.connect(DB)
    c.execute("PRAGMA foreign_keys = ON")
    return c


# ---------- assertions ----------

def check(name, cond, detail=""):
    global _fails, _checks
    _checks += 1
    if cond:
        print(f"  PASS  {name}")
    else:
        _fails += 1
        print(f"  FAIL  {name}  {detail}")


def summary():
    """Print the tally and return the process exit code."""
    if _fails == 0:
        print(f"\nALL PASS ({_checks} checks)")
        return 0
    print(f"\n{_fails} FAILURE(S) out of {_checks} checks")
    return _fails


# ---------- HTTP ----------

class NoRedirect(urllib.request.HTTPRedirectHandler):
    """Redirects are the thing under test, so never follow them."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def session():
    """A cookie-jar-backed opener that refuses to follow redirects."""
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(
        urllib.request.HTTPCookieProcessor(jar), NoRedirect())
    return opener, jar


def get(opener, path):
    req = urllib.request.Request(BASE + path, method="GET")
    try:
        r = opener.open(req, timeout=30)
        return r.status, r.headers, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.headers, e.read().decode("utf-8", "replace")


def post(opener, path, fields):
    data = urllib.parse.urlencode(fields).encode()
    req = urllib.request.Request(BASE + path, data=data, method="POST")
    req.add_header("Content-Type", "application/x-www-form-urlencoded")
    try:
        r = opener.open(req, timeout=30)
        return r.status, r.headers, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.headers, e.read().decode("utf-8", "replace")


def csrf(html):
    m = re.search(r'name="csrf_token" value="([^"]+)"', html)
    return m.group(1) if m else None


def location(headers):
    return headers.get("Location", "")


def login(username, password, next_path=""):
    """Sign in and return the opener that now holds the session cookie."""
    op, _ = session()
    st, _, body = get(op, "/masuk")
    if st != 200:
        raise SystemExit(f"cannot load /masuk (status {st}) - is the server running at {BASE}?")
    st, h, _ = post(op, "/masuk", {
        "csrf_token": csrf(body),
        "username": username,
        "password": password,
        "next": next_path,
    })
    return op, st, h


def admin_login():
    """Sign in as the seeded superadmin. Password comes from the environment."""
    return login(
        os.environ.get("KCD_ADMIN_USER", "admin"),
        os.environ.get("KCD_ADMIN_PASSWORD", "Admin123!"),
        "/admin",
    )
