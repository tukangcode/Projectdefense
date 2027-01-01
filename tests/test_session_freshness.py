"""Sprint C.20: the session must follow the database.

The session cookie is signed but it is still a snapshot. If authorization were
decided by the cookie alone, suspending or deleting an account would have no
effect until the 2 hour session expired, and a stolen cookie would keep working
after the account was locked. refreshSession re-reads the row on every protected
request, and these checks prove it.

Run:  python tests/run_all.py
      python tests/test_session_freshness.py
"""

import sys

from _common import (admin_login, check, connect, csrf, get, login, post,
                    session, summary)

FIXTURE = "sesites01"
PASSWORD = "rahasia123"

db = connect()
db.execute("DELETE FROM users WHERE username LIKE 'sesi%'")
db.commit()

print("== setup ==")
# Registration is closed; the fixture citizen is created from the dashboard.
adm, st, _ = admin_login()
st, _, body = get(adm, "/admin/users")
st, _, _ = post(adm, "/admin/users", {
    "csrf_token": csrf(body), "username": FIXTURE,
    "email": f"{FIXTURE}@uji.test", "full_name": FIXTURE,
    "password": PASSWORD, "role": "warga", "is_active": "1"})
check("citizen created from dashboard", st == 303, f"got {st}")
op, st, _ = login(FIXTURE, PASSWORD)
check("citizen signed in", st == 303, f"got {st}")
st, _, _ = get(op, "/lapor")
check("citizen can report", st == 200, f"got {st}")

print("\n== suspension takes effect immediately ==")
db.execute("UPDATE users SET is_active = 0 WHERE username = ?", (FIXTURE,))
db.commit()
st, h, _ = get(op, "/lapor")
check("suspended citizen is gated on the next request", st == 303, f"got {st}")
check("suspended citizen sent to login", "/masuk" in h.get("Location", ""),
      h.get("Location", ""))

print("\n== reactivation requires a fresh login ==")
db.execute("UPDATE users SET is_active = 1 WHERE username = ?", (FIXTURE,))
db.commit()
st, _, _ = get(op, "/lapor")
check("the suspended session stays dead", st == 303, f"got {st}")

op2, st, h = login(FIXTURE, PASSWORD)
check("can sign in again after reactivation", st == 303, f"got {st}")
check("and lands on /lapor", h.get("Location", "") == "/lapor", h.get("Location", ""))
st, _, _ = get(op2, "/lapor")
check("reporting works again", st == 200, f"got {st}")

print("\n== role change takes effect immediately ==")
db.execute("UPDATE users SET role = 'admin' WHERE username = ?", (FIXTURE,))
db.commit()
st, _, _ = get(op2, "/admin")
check("promoted account reaches /admin on the next request", st == 200, f"got {st}")

db.execute("UPDATE users SET role = 'warga' WHERE username = ?", (FIXTURE,))
db.commit()
st, h, _ = get(op2, "/admin")
check("demoted account loses /admin immediately", st == 303, f"got {st}")
check("demoted account bounced to /", h.get("Location", "") == "/",
      h.get("Location", ""))

print("\n== deletion takes effect immediately ==")
db.execute("UPDATE users SET role = 'admin' WHERE username = ?", (FIXTURE,))
db.commit()
st, _, _ = get(op2, "/admin")
check("admin again", st == 200, f"got {st}")

db.execute("DELETE FROM users WHERE username = ?", (FIXTURE,))
db.commit()
st, _, _ = get(op2, "/admin")
check("deleted account loses access", st == 303, f"got {st}")

left = db.execute("SELECT id, username, role FROM users").fetchall()
db.close()
print("\n   users left:", left)

sys.exit(summary())
