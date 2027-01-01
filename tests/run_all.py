"""Run every KCD test suite against an isolated copy of the database.

Why a copy: the HTTP suites create and delete accounts, submit a report, and
deliberately trip the signup throttle. Pointed at data/komodos.db that would leave
junk behind, and the throttle (5 signups/hour/IP, held in memory) would leak
between suites and produce phantom failures.

So each run:
  1. copies data/komodos.db to a temp file
  2. starts the server on its own port, pointed at the copy
  3. runs each suite, restarting the server between them to reset in-memory
     rate limiters
  4. deletes the copy

Your dev server on :8080 is never touched.

Usage:
    python tests/run_all.py
    python tests/run_all.py --no-go        # skip the Go unit tests
    python tests/run_all.py --keep         # keep the temp DB for debugging
"""

import os
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

# Line-buffered output: this script mixes its own prints with child processes,
# and block buffering makes the interleaving unreadable when piped.
try:
    sys.stdout.reconfigure(line_buffering=True)
except AttributeError:
    pass

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(HERE)
EXE = os.path.join(REPO, "komodos.exe")
SRC_DB = os.environ.get("KCD_DB", os.path.join(REPO, "data", "komodos.db"))

TEST_PORT = os.environ.get("KCD_TEST_PORT", "8099")
BASE = f"http://127.0.0.1:{TEST_PORT}"

SUITES = [
    "test_citizen_auth.py",
    "test_citizen_escalation.py",
    "test_session_freshness.py",
    "test_ui_regressions.py",
    "smoke.py",
]

_proc = None


def banner(text):
    print(f"\n{'=' * 66}\n{text}\n{'=' * 66}")


def stop_server():
    global _proc
    if _proc is not None and _proc.poll() is None:
        _proc.terminate()
        try:
            _proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            _proc.kill()
    _proc = None


def start_server(db_path):
    global _proc
    env = dict(os.environ)
    env["DB_PATH"] = db_path
    env["HTTP_ADDR"] = f":{TEST_PORT}"
    env["APP_ENV"] = "development"
    env["KCD_BASE"] = BASE

    out = open(os.path.join(tempfile.gettempdir(), "kcd-test-out.log"), "w")
    err = open(os.path.join(tempfile.gettempdir(), "kcd-test-err.log"), "w")
    _proc = subprocess.Popen([EXE], cwd=REPO, env=env, stdout=out, stderr=err)

    for _ in range(60):
        time.sleep(0.25)
        if _proc.poll() is not None:
            raise SystemExit(
                f"server exited immediately; see {err.name}")
        try:
            with urllib.request.urlopen(BASE + "/healthz", timeout=2) as r:
                if r.status == 200:
                    return
        except (urllib.error.URLError, OSError):
            continue
    raise SystemExit(f"server did not become healthy on {BASE}")


def run_suite(name, db_path):
    env = dict(os.environ)
    env["KCD_BASE"] = BASE
    env["KCD_DB"] = db_path
    env["PYTHONUNBUFFERED"] = "1"
    return subprocess.call([sys.executable, os.path.join(HERE, name)],
                           cwd=HERE, env=env)


def run_go_tests():
    banner("go test ./...")
    return subprocess.call(["go", "test", "-count=1", "./..."], cwd=REPO)


def run_polygon_test():
    path = os.path.join(HERE, "polygon-draw.test.js")
    if not os.path.exists(path) or shutil.which("node") is None:
        print("skip: polygon-draw.test.js (node not installed)")
        return 0
    banner("node tests/polygon-draw.test.js")
    return subprocess.call(["node", path], cwd=REPO)


def main():
    keep = "--keep" in sys.argv
    failed = []

    if "--no-go" not in sys.argv:
        if run_go_tests() != 0:
            failed.append("go test ./...")
        if run_polygon_test() != 0:
            failed.append("polygon-draw.test.js")

    if not os.path.exists(EXE):
        raise SystemExit(f"missing {EXE} - run: go build -o komodos.exe ./cmd/server")
    if not os.path.exists(SRC_DB):
        raise SystemExit(f"missing {SRC_DB} - start the dev server once to create it")

    workdir = tempfile.mkdtemp(prefix="kcd-test-")
    db_path = os.path.join(workdir, "komodos-test.db")
    shutil.copyfile(SRC_DB, db_path)
    # sqlite sidecars must travel with the copy or the WAL is lost
    for suffix in ("-wal", "-shm"):
        sidecar = SRC_DB + suffix
        if os.path.exists(sidecar):
            shutil.copyfile(sidecar, db_path + suffix)

    # The suites test /daftar in its open state. If a superadmin closed
    # registration in the real DB, reset the flag in the copy only — the
    # real DB (and the dev server) keep whatever was chosen in the UI.
    import sqlite3
    conn = sqlite3.connect(db_path)
    try:
        conn.execute("DELETE FROM settings WHERE key = 'registration_open'")
        conn.commit()
    finally:
        conn.close()

    print(f"test database: {db_path}")
    print(f"test server:   {BASE}")

    try:
        for suite in SUITES:
            banner(suite)
            stop_server()
            time.sleep(0.6)
            start_server(db_path)
            if run_suite(suite, db_path) != 0:
                failed.append(suite)
    finally:
        stop_server()
        if keep:
            print(f"\nkept: {workdir}")
        else:
            shutil.rmtree(workdir, ignore_errors=True)

    banner("result")
    if failed:
        print("FAILED:")
        for name in failed:
            print(f"  - {name}")
        return 1
    print("ALL SUITES PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())
