# Tests

Two layers, because they catch different things.

| Layer | Where | Covers |
|---|---|---|
| Go unit / integration | `internal/**/*_test.go` | Pure functions and the authorization middleware, with a real in-memory database and real sessions |
| HTTP integration | `tests/*.py` | The actual running server: redirects, cookies, CSRF, form validation, role gates, rendered pages |

## Run everything

```powershell
go build -o komodos.exe ./cmd/server
python tests\run_all.py
```

`run_all.py` runs `go test ./...`, then the JavaScript polygon test, then the
Python suites. It **copies `data/komodos.db` to a temp file and starts the server
on port 8099** against that copy, so:

- your dev server on `:8080` is never touched
- your real data is never modified
- the in-memory rate limiters start fresh for each suite (otherwise the signup
  throttle leaks between suites and produces phantom `429` failures)

Options: `--no-go` (skip Go tests), `--keep` (keep the temp database).

## Run one suite

Needs a server already running, and `KCD_DB` pointing at the database that
server is using:

```powershell
$env:KCD_BASE = "http://127.0.0.1:8080"
$env:KCD_DB   = ".\data\komodos.db"
python tests\test_citizen_auth.py
```

## What each suite is for

| File | Purpose |
|---|---|
| `test_citizen_auth.py` | The `/lapor` login gate: anonymous redirects, the `/daftar` Latin passphrase ceremony, dashboard account creation per role (warga/mod/intel), citizen vs staff, submission attribution, logout, open-redirect payloads |
| `test_citizen_escalation.py` | `POST /daftar` cannot mint a privileged account even with a correct ceremony phrase and a crafted role; an unknown role on dashboard creation falls back to admin; the admin user list renders and filters the new roles |
| `test_session_freshness.py` | Suspending, deleting, promoting or demoting an account takes effect on the next request, not when the cookie expires |
| `test_ui_regressions.py` | Rendered `/lapor` form ownership and pin persistence, report media-link preservation, hidden GeoJSON validation, and replacement-password validation |
| `smoke.py` | Every public and admin page renders; `/api/map` returns data |
| `_common.py` | Shared HTTP/database helpers (not a suite) |

## Visual/accessibility QA (isolated server + headless Chrome)

The final audit scripts live under the gitignored `.taste-skill/` directory and copy the real database to an isolated file. They start/stop their own server and Chrome:

```powershell
node .taste-skill\final-qa.mjs          # 122 responsive/accessibility checks
node .taste-skill\final-keyboard.mjs   # 8 core keyboard journeys
node .taste-skill\check-map-reliability.mjs
node .taste-skill\check-part7.mjs
```

Results and screenshots are under `.taste-skill/audit/` and `.taste-skill/screenshots/`.
Do not point these scripts at production. Raw GeoJSON behavior is covered by
`node tests/polygon-draw.test.js`; its separate browser harness limitation is recorded in
`.taste-skill/audit/part9-result.md`.

## Warnings

- These suites **write to the database** (create accounts, submit a report,
  delete them again). They clean up after themselves, but never point them at
  production.
- `python` must be 3.8+; no third-party packages are used.
- `sqlite3` connections must go through `_common.connect()`. Python defaults to
  `PRAGMA foreign_keys = OFF`, which is how an earlier version of these tests
  left orphaned audit rows behind.

## v0.6 checks

Run `python3 tests/activity_sql.py` against an in-memory database to check migration,
ownership, category, region and priority selection, deduplication, withdrawal and daily scheduling.
Run `go test ./...` for the server and mock Web Push transport. After preparing local assets and
building `komodos.exe`, run `python3 tests/clean_install.py` for an isolated server with two test
accounts. It exercises private replies, concurrent submissions, public corrections, status history,
rejection receipts, device registration and read state.

For a device test use a staging site over HTTPS. Subscribe on one browser and select live delivery.
In another account approve a matching pending report. The first browser should receive a generic
notification, and its inbox should show one matching report. Repeat after turning off the device.
The inbox should continue to receive updates without a device alert.
