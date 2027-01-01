"""Sprint C.20/C.21: privilege escalation guards.

/daftar is open again as a trusted-user ceremony (type the shown Latin phrase
back), but the role is hardcoded: no matter what the form posts, the account
that comes out is a warga. Dashboard creation is superadmin-only and an
unknown role there falls back to admin - never stored raw.

Run:  python tests/run_all.py
      python tests/test_citizen_escalation.py
"""

import re
import sys

from _common import (check, connect, csrf, get, login, post, session, summary)

db = connect()
db.execute("DELETE FROM users WHERE username LIKE 'escalate%'")
db.commit()

print("== /daftar cannot mint a privileged account ==")
op, _ = session()
st, _, body = get(op, "/daftar")
m = re.search(r'lang="la">&ldquo;(.+?)&rdquo;</p>', body)
check("ceremony phrase shown", m is not None, "")
latin = m.group(1) if m else ""
st, h, _ = post(op, "/daftar", {
    "csrf_token": csrf(body),
    "username": "escalate01",
    "password": "rahasia123",
    "password_confirm": "rahasia123",
    "passphrase": latin,
    # the attacker's payload: pretend to be an administrator
    "role": "superadmin",
    "is_active": "1",
    "website": "",
})
check("ceremony signup accepted as a normal signup (303)", st == 303, f"got {st}")

row = db.execute(
    "SELECT role, email FROM users WHERE username='escalate01'").fetchone()
check("account exists", row is not None)
if row:
    check("role is warga, not superadmin", row[0] == "warga", row[0])
    check("email is NULL", row[1] is None, str(row[1]))

st, _, _ = post(op, "/daftar", {
    "csrf_token": csrf(body), "username": "escalate03",
    "password": "rahasia123", "password_confirm": "rahasia123",
    "passphrase": "totally wrong phrase", "website": ""})
check("wrong ceremony phrase rejected (400)", st == 400, f"got {st}")

print("\n== dashboard creation rejects unknown roles gracefully ==")
adm, st, _ = login("admin", "Admin123!", "/admin")
check("superadmin login", st == 303, f"got {st}")

st, _, body = get(adm, "/admin/users")
tok = csrf(body)
st, _, _ = post(adm, "/admin/users", {
    "csrf_token": tok,
    "username": "escalate02",
    "email": "escalate02@uji.test",
    "full_name": "Escalate Uji",
    "password": "rahasia123",
    "role": "overlord",  # not a known role
    "is_active": "1",
})
check("unknown role still accepted as an account (303)", st == 303, f"got {st}")
row = db.execute(
    "SELECT role FROM users WHERE username='escalate02'").fetchone()
check("unknown role stored as admin fallback",
      row is not None and row[0] == "admin", str(row))

print("\n== admin user list renders the new roles ==")
st, _, body = get(adm, "/admin/users?role=warga")
check("filtered user list -> 200", st == 200, f"got {st}")
check("role tabs rendered", "Superadmin" in body, "")
for label in ("Moderator", "Intel Provider", "Emergency Responder",
              "Journalist / Media"):
    check(f"tab for {label}", label in body, "")

st, _, body = get(adm, "/admin/users?role=intel")
check("intel filter -> 200", st == 200, f"got {st}")
check("intel filter excludes citizens", "escalate01" not in body)
check("intel filter excludes the admin-fallback account",
      "escalate02" not in body)

print("\n== cleanup ==")
db.execute("DELETE FROM users WHERE username LIKE 'escalate%'")
db.commit()
db.close()

sys.exit(summary())
