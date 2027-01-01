# Komodos (Go rewrite)

Community emergency map with incident reports, public facilities and live updates.

- **Stack:** Go + Chi + SQLite (`modernc.org/sqlite`) + Leaflet + Bootstrap 5
- **Realtime:** SSE (`/api/events`) — map refetches when data changes
- **Tiles:** OSM + Esri satellite (no API key)
- **Legacy PHP interim:** legacy web root (patched; keep until cutover)
- **VPS target:** 2 CPU / 2GB RAM / 22GB SSD
- **Design pass:** **complete** — Modern public/admin UI, map reliability, special areas, and Part 9 final QA done

## Existing installations

Keep the existing `.env` and `DB_PATH` when upgrading. Fresh installs default to
`data/komodos.db`. Back up the database and its adjacent Web Push key before upgrading.
If an older installation has no `.env`, explicitly set `DB_PATH` to its existing database.
Migration 021 updates stock labels and keeps edited CMS pages and submitted reports.
The Linux service is now `komodos.service`. See [deployment notes](deploy/README.md) for upgrades.

## Komodos v0.6 · Riwayat, Laporan Saya dan notifikasi

- Setelah mengirim lewat **Lapor**, buka **Laporan Saya** di `/laporan-saya`. Nomor tiket memakai ID laporan, misalnya `KCD-000042`. Filter berdasarkan status, baca jawaban petugas atau buka detail untuk membalas permintaan informasi. Tiket hanya bisa dibuka oleh pemiliknya.
- Di **Admin → Laporan → Riwayat**, petugas dapat mengajukan pertanyaan pribadi sebelum menyetujui laporan. Penolakan menghapus laporan tertunda beserta foto dan percakapannya. Pemilik tetap memperoleh tanda terima berisi nomor, judul, waktu, dan alasan penolakan.
- Pada laporan terbit, petugas dapat menambahkan **Perkembangan** atau **Koreksi** yang terlihat di halaman publik. Simpan perubahan formulir sebelum menulis pembaruan. Setiap tindakan memeriksa revisi. Pesan pribadi dan catatan moderasi tidak pernah disalin ke riwayat publik.
- Telegram dari chat yang diizinkan tetap terbit langsung setelah konfirmasi. Tidak ada pemetaan otomatis dari akun Telegram ke akun warga.
- Buka **Notifikasi** di `/notifikasi` untuk memilih satu wilayah dan satu kategori atau semuanya, prioritas minimum, dan apakah perubahan selanjutnya perlu diikuti. Pilihan awal hanya laporan sendiri. Langganan publik dapat dikirim langsung atau dikumpulkan untuk pukul **07.00 WITA** berikutnya. Pesan pribadi tidak perlu menunggu ringkasan.
- Kotak masuk menyimpan status baca per akun. Lonceng memeriksa jumlah yang belum dibaca setiap 30 detik selama tab terlihat. Laporan yang ditarik untuk peninjauan tidak lagi muncul di kotak masuk pelanggan lain.

### Upgrade and optional Web Push

Back up SQLite before starting the new binary. Ship `migrations/` and `web/static/` together.
019 creates a single baseline entry per existing report without sending old alerts. 020 installs the
SQLite triggers that keep the event log and inbox in the same transaction as each report change.
Run one delivery worker per database.

The in-app inbox works without push configuration. To enable device alerts, serve the app over
HTTPS, set `WEB_PUSH_CONTACT` to a real contact (for example `mailto:ops@example.org`) and restart.
The first start creates the private signing key beside the database at `<DB_PATH>.vapid`.
Keep it outside served directories, back it up privately and reuse it on upgrades.
On a supported browser open **Notifikasi → Aktifkan di perangkat ini** and grant permission.
The server supports FCM, Mozilla and Apple endpoints. Signing out detaches the device registered in that session.

Every 20 seconds the worker batches due unread items into an empty Web Push signal per device.
The service worker shows a generic message. Opening it brings the user to the authenticated inbox.
The worker removes expired subscriptions and backs off after transient errors. Delivery depends on
browser and provider availability. CI uses a mock transport and never contacts a live push service.

## Stability and data integrity (v0.5)

- The public map and home preview default to 24 hours. Use the time filter for older incidents. Thematic presets keep their chosen window. Facility pins respect the selected region.
- Trusted Telegram submissions publish immediately on confirmation. The web form requires approval. A region is never guessed from a missing boundary. Add authoritative polygons in `/admin/regions`. A citizen's optional region is used only when the pin has no match.
- Reload open admin forms after upgrading. Each edit, approval, rejection and delete now requires the displayed `revision`. Only the first matching write succeeds. A conflict leaves the saved report and photo intact.
- Category expiry is measured from the incident time. Approval keeps any manual expiry. Incidents already past expiry move to the archive on approval without sending a live alert. Auto-expiry only touches verified or ongoing reports. Review previously archived entries manually because their past moderation decisions cannot be inferred.
- `/api/hazards` reports the state of each feed in `meta.feeds`. Pending, disabled, failed and overdue updates are distinct from an empty result. Weather observations at least one hour old are marked stale. Observation times are in WITA.
- Back up the database before upgrading. Migration 017 adds report revisions. Migration 018 corrects matching legacy contacts and deactivates the old unconfirmed BPBD and PDAM entries for review in `/admin/contacts`. Custom numbers are preserved. Verify contacts before public launch.

Confirm regional phone numbers with the relevant fire department and hospital before launch.
National contact references include [Polri](https://eppid.polri.go.id/news/detail/4812), [PLN](https://cos.pln.co.id/wbs/laporan_non_wbs).

## Quick start (Windows)

For local UI assets, use Python 3 and Node.js with npm to run `python scripts/vendor_assets.py`
once before starting the server. Alternatively extract the `komodos-ui` artifact from
GitHub Actions into `web/static/vendor/` so `versions.json` sits directly inside it.
Restart the server after staging. Source checkouts without the bundle retain the CDN fallback.
The Linux packager includes the local bundle. Basemap tiles and external feeds still need internet.


```powershell
copy .env.example .env   # edit secrets/passwords before first start
go build -o komodos.exe ./cmd/server
.\komodos.exe
```

- Home: http://127.0.0.1:8080/
- Map: http://127.0.0.1:8080/map
- Login (staff + citizens): http://127.0.0.1:8080/masuk → use the bootstrap credentials from your local `.env`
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

CI runs Go tests, checks every browser script, runs the polygon suite, builds the server,
prepares the UI and runs `python tests/clean_install.py` against a temporary database.
The clean-install smoke test needs the local UI bundle and a binary named `komodos.exe`.
The older fixture-dependent suites below require a populated development database.

```powershell
go build -o komodos.exe ./cmd/server
python tests\run_all.py
```

Runs `go test ./...`, the JS polygon regression test, then the HTTP suites. It copies
`data/komodos.db` to a temp file and serves it on port **8099**, so your dev server and real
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
