# Komodos (Go rewrite)

Emergency map for Kutai Kartanegara — LiveuMap-style.

- **Stack:** Go + Chi + SQLite (`modernc.org/sqlite`) + Leaflet + Bootstrap 5
- **Realtime:** SSE (`/api/events`) — map refetches when data changes
- **Tiles:** OSM + Esri satellite (no API key)
- **Legacy PHP interim:** legacy web root (patched; keep until cutover)
- **VPS target:** 2 CPU / 2GB RAM / 22GB SSD
- **Design pass:** **complete** — Modern public/admin UI, map reliability, special areas, and Part 9 final QA done; `/lapor` postponed

## Quick start (Windows)

```powershell
copy .env.example .env   # edit secrets/passwords before first start
go build -o komodos.exe ./cmd/server
.\komodos.exe
```

- Home: http://127.0.0.1:8080/
- Map: http://127.0.0.1:8080/map
- Login (staff + citizens): http://127.0.0.1:8080/masuk → `admin` / `Admin123!`
- Register a citizen account: http://127.0.0.1:8080/daftar
- Report an incident (login required): http://127.0.0.1:8080/lapor
- Telegram ops: http://127.0.0.1:8080/admin/telegram (needs `TELEGRAM_BOT_TOKEN` +
  `TELEGRAM_WEBHOOK_SECRET` in `.env`, and a public HTTPS URL)

## Status

| Phase | State |
|-------|--------|
| Interim PHP critical patches | Done |
| Go MVP (map, admin CRUD, import, simulate) | Done |
| Sprint A (SSE, Ongoing, TTL expire, zones, CMS, contacts, facilities/users upgrades) | Done |
| Sprint A.5.0 shared `polygon-draw.js` (zones refactored onto it) | Done 2026-11-12 |
| Sprint A.5.1 wilayah polygons (draw, auto-region from pin, map layer) | Done 2026-11-12 |
| Sprint A.5.2 Geng · Risiko · Ekonomi special areas | Done 2026-11-12 |
| Sprint A.5.2a OSM basemap fix on special pages (`jsVal`) | Done 2026-11-12 |
| Sprint B: CSRF, IP login rate limit, upload re-encode, categories CRUD | Done 2026-11-12 |
| Sprint C.15: public `/lapor` form + admin moderation gate | Done 2026-11-12 |
| Sprint C.19: marker clustering + live map polish | Done 2026-11-12 |
| Sprint C.16: Telegram bot ingest (allowlisted direct publishing) | Done 2026-11-12 |
| Sprint C.17: FB/IG integration **strategy** (`SOCIAL-STRATEGY.md`) | Done 2026-11-12 (impl. later) |
| Sprint C.20: citizen accounts — `/lapor` login-gated, self-registration | Done 2026-11-12 |
| Sprint C.21: registration closed + dashboard roles (mod/intel/responder/media) | Done 2026-11-12 |
| Sprint C.22: slate/ink theme + hero figure (home/about), Latin passphrase signup ceremony, guided tour | Done 2026-11-12 |
| Sprint C.22b: hero crop+vignette, night mode toggle (localStorage) | Done 2026-11-12 |
| Sprint C.23: registration toggle (Kelola Pengguna), user profiles (`/profil`), custom SVG icon set, admin Statistik + Keamanan pages, night-mode toggle visibility fix | Done 2026-11-12 |
| Sprint C.24: `/lapor` redesign — numbered sections, emergency-first notice, GPS pending/error states, manual↔pin coordinate sync, friendly moderation copy | Done 2026-11-13 |
| Sprint C: Mapbox BYOK | Open — needs an API key |
| Taste-adapted UI/UX: Parts 0–4 (baseline, blockers, tokens, public shell, public pages) | Done 2026-11-12 — `plan.md` |
| Modern Taste redesign: Beranda + `/map` | Done 2026-11-12 — `/lapor` postponed |
| Public information pages + responsive admin | Done 2026-11-12 — direct navbar links, modern desktop/mobile admin |
| Public-map reliability | Done 2026-11-12 — SSE fallback, stale-response guard, retry, empty/GPS states |
| Part 7 special areas | Done 2026-11-12 — shared list/detail design, mobile view switch, selected-area deep links |
| Part 9 final QA | Done 2026-11-12 — 122 browser checks, 8 keyboard journeys, accessibility/performance gate |
| Linux/VPS deploy | Deferred (Windows dev for now) |

## Continuity plan

See **`kcdplan.md`** in this repo (read first after context reset).
Active UI/UX implementation plan: **`plan.md`** (Taste-adapted workflow; Parts 0–4 done).
`DESIGN-ARGON.md` remains the earlier visual-direction brief; implementation now follows `plan.md`.
Social/FB/IG ingestion design: **`SOCIAL-STRATEGY.md`**.

## Tests

```powershell
go build -o komodos.exe ./cmd/server
python tests\run_all.py
```

Runs `go test ./...`, the JS polygon regression test, then the HTTP suites. It copies
`data/kukar.db` to a temp file and serves it on port **8099**, so your dev server and real
data are never touched. Details: **`tests/README.md`**.

## Security notes

- Never commit `.env`
- Rotate any legacy PHP database password that was previously hardcoded in the PHP config
- Change bootstrap admin password after first real deploy
- **Citizen accounts** (Sprint C.20/C.21/C.22): `/lapor` requires a login. `/daftar` is a
  trusted-user ceremony: the form shows a random Latin phrase with its Indonesian
  translation (hope, resilience, dignity, responsibility — `models.Passphrases`) and the
  phrase must be typed back exactly; it is compared against the server-side session value.
  The role is hardcoded to `warga` server-side, so a crafted form cannot mint an admin.
  Trusted roles (`mod`, `intel`, `responder`, `media`) are dashboard-created by superadmins.
  `RequireStaff` (not "is logged in") guards every `/admin` route — non-staff sessions
  must never pass it.
- **Guided tour** (`web/static/js/tour.js`): dependency-free coach-mark tour that auto-runs
  once per page type (home, map, lapor, admin dashboard), stored in localStorage, with
  "Tur halaman" buttons in the public footer and the admin sidebar to restart anytime.
  Honors `prefers-reduced-motion` (no auto-start).
- **Sprint C.23**: superadmins can close/open `/daftar` from Kelola Pengguna
  (setting `registration_open`, absent = open; the ceremony stays on either way).
  Every account gets `/profil` (display name, bio, avatar upload through the same
  re-encode pipeline as report photos) with the avatar shown in the navbar and
  admin sidebar. Categories and special areas can use the custom line-icon sprite
  (`web/static/img/kcd-icons.svg` — gang, risk, eco, fish, market, supermarket,
  tumpah, distributor, producer; unknown names fall back to Bootstrap Icons).
  New admin pages: `/admin/stats` (CSS/SVG bar charts: 14-day volume, status,
  category, source) and `/admin/security` (audit-log search/paging, locked
  accounts, registration state).
- **Sprint C.24 (`/lapor` redesign)**: form split into four numbered sections
  (Kejadian, Lokasi, Kontak opsional, Tinjau dan kirim) with visible labels,
  emergency guidance leading the notice, and the punitive spam wording replaced
  by "Kirim informasi yang sebenarnya". GPS button shows a pending state and
  specific permission/unavailable/timeout messages; manual coordinate edits
  move the pin (zero-safe parsing, finite range validation); success banner
  states the moderation status with safe next actions.
  All report categories now use the custom sprite (migration `010`): power,
  water, fire, crash, riot, police, aparat, road, alert, theft, question —
  plus the market/economy/gang/risk set — so future categories can pick from
  the datalist in the category form.
- Sessions re-read the account on every protected request, so suspending, deleting or demoting
  an account takes effect immediately rather than when the 2-hour cookie expires.
- `/daftar` is limited to 5 signups/hour/IP (in-memory, resets on restart) and has a honeypot.
- Public `/lapor` submissions land as `belum_diverifikasi` and are **invisible to the public**
  until an admin approves them. Do not add a public query that forgets to exclude that status.
- `/lapor` is protected by CSRF, a honeypot field, and a per-IP limit of 5 stored submissions
  per hour (in-memory, resets on restart)
- **Telegram ingest** (`/admin/telegram`, `POST /telegram/webhook`):
  - **Trusted direct publishing.** Confirmed reports from enabled, allowlisted chats
    immediately become `diverifikasi`, update the map and optionally trigger a channel broadcast.
    Grant access only to chats trusted to publish. Web submissions still require moderation.
  - `TELEGRAM_BOT_TOKEN` and `TELEGRAM_WEBHOOK_SECRET` are **environment-only** — never stored in
    the DB, never rendered (masked as `••••••••abcd`), never written to audit logs.
  - `config.Load` refuses to start if a token is set without a 16+ char secret; the webhook 403s
    everything when no secret is configured. There is no unauthenticated mode.
  - The webhook is the **only** CSRF-exempt path (`csrfExemptPaths`); it authenticates with
    `X-Telegram-Bot-Api-Secret-Token` in constant time, caps the body at 256KB, de-duplicates on
    `update_id`, enforces a chat allowlist (deny-by-default) and a 10/hour/chat quota.
  - Telegram media is size-checked, downloaded with a hard limit, and re-encoded through the same
    pipeline as an upload (type sniffed, EXIF stripped).
  - Chat ID allowlist + default category are the only DB-backed settings; manage them at
    `/admin/telegram` (superadmin for changes).
