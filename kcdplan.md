# Komodos (KCD) — Continuity Plan

> **Purpose:** Resume work after context-window reset. Read this first.
> **Updated:** 2026-11-13 (rev 22 — dedicated thematic maps, hero/auth refresh, complete admin dark mode. **Still Windows dev — no Linux deploy yet.**)
> **Repo:** `<repo-root>`
> **Legacy PHP (interim):** `<legacy-php-dir>`
> **Environment:** Windows dev box only. Deployment/Linux is **deliberately deferred** (see §7 Sprint B).

---

## 1. What this project is

LiveuMap-style emergency map for **Kutai Kartanegara** (Indonesian UI).

- Public map (Leaflet) with reports + facilities
- Admin CRUD (reports, facilities, users, CMS pages, contacts, zones)
- Target VPS: **2 CPU / 2GB RAM / 22GB SSD**
- Stack: **Go + Chi + SQLite (`modernc.org/sqlite`) + Bootstrap 5 + Leaflet**
- **Philosophy:** ship solid **backend + workable admin UX first**; **design pass later** (icons, beranda, map layout polish), run with **Gemini 4 Argon**. Do not block features on pretty UI.

---

## 2. Decisions already locked

| Topic | Decision |
|-------|----------|
| Stack | Go + HTML templates + Leaflet + SQLite |
| Repo path | `<repo-root>` |
| Interim PHP | Patched; keep until Go cutover |
| **Realtime** | **SSE (Server-Sent Events)** — push when data changes. **60s blind poll is unacceptable** as the product model. Short JSON poll only as temporary fallback while SSE lands. |
| Map tiles (now) | **OSM streets + Esri WorldImagery satellite** (no API key). Mapbox/Google BYOK = later optional. |
| Report authorship | **Superseded by C.15 + C.20.** Was admin-only. Now: citizens submit via `/lapor`, **login required**; every submission lands as `belum_diverifikasi` and needs admin approval. Telegram ingest follows the same gate. |
| Self-expire | **TTL per category** (e.g. mati air/lampu) → auto `selesai`. Override per report later if needed. |
| Zones | **Ops overlays** — GeoJSON polygons (inti / wabah / safe / custom). Click-draw + holes + overlap; **smallest area wins** for auto-assign. Separate from wilayah. |
| **Wilayah (regions)** | **Admin boundaries** (Tenggarong, Loa Kulu, …) upgrade from string list → **GeoJSON polygons**, same click-draw UX as zones. Report/facility get `region` via point-in-polygon (manual override still OK). Map “lihat daerah” = fitBounds to wilayah polygon. **Separate layer from Zona.** |
| **Special areas** | **GANG / Risk / ECO** — typed polygons + dedicated public pages (`/gang`, `/risk`, `/eco`). Click area → info detail (title, body, photo, linked stats). Admin CRUD with same draw tool. |
| **Special area labels** | Locked 2026-11-12: **Geng** (`gang`) · **Risiko** (`risk`) · **Ekonomi** (`eco`). DB key stays `eco`, public URL `/eco` (+ `/ekonomi` → 301 → `/eco`). “Eko” was a mislabel for *ekonomi*. |
| **Dedicated maps** | Admin-managed **filter presets** over existing reports/facilities (`dedicated_maps`, migration 011). Public `/peta` + `/peta/{slug}`; admin `/admin/dedicated-maps`. No duplicated data, no separate feed. Curated polygons/locations deferred. |
| Design | Taste-adapted UI/UX pass is **complete** through Part 9 (see `plan.md`); `DESIGN-ARGON.md` remains the earlier direction brief. Visual only except verified front-end bug fixes; no build step. |
| Default map window | `1y` so historical/sim data shows (revisit after live ops) |
| Bootstrap admin | `admin` / `Admin123!` (change on real deploy) |
| Next sprint shape | **Sprint A.5 geography** then Sprint B hardening (see §7) |

---

## 3. Current status (DONE — MVP scaffold)

### A) Interim PHP patches (legacy PHP) — DONE
- Secrets → `includes/config.local.php`, constants shared, login rate limit, seed password, indexes, etc.
- **Human still:** rotate old legacy hosting DB password (was plaintext).

### B) Go app scaffold + features — DONE (functional MVP)
- Module `civil-defense`, migrate + seed, Chi + scs
- Public: home, map, report/facility detail, facilities, emergency, about
- API: `GET /api/map` (+ filters)
- Map JS: Leaflet, filters, layer toggles, locate-me, **OSM + Esri satellite already on public map**, 60s poll (to be replaced)
- Admin: login/logout, dashboard, reports CRUD (+ photo), facilities CRUD (no photo yet), users add/delete (superadmin), settings = profile/password only
- Legacy photos `/legacy/*`, importer, simulator

### C) Data in SQLite (`data/kukar.db`) — verified 2026-11-12
- **28 reports** / **17 facilities** (mix import + `SIMULASI`)
- `/api/map` returns **21 reports** by default — 7 are `selesai` and hidden unless `show_completed=1`. **28 is the DB truth; 21 is the default view.** Don't panic if the map count is lower.
- Admin bootstrap after import

### D) Server last verified (Sprint A.7, 2026-11-13)
- `http://127.0.0.1:8080/healthz` → ok (`realtime: sse`)
- `/api/map` → reports + facilities + zones (4) + regions (7) + **special_areas (1)**
- Public `/gang` `/risk` `/eco` + detail → 200 with custom sprite icons; `/peta` + `/peta/{slug}` → 200
- `/admin/stats` + `/admin/security` + `/admin/dedicated-maps` → 200; dark mode verified on 9 admin pages
- `/profil` (avatar+bio) → 200; `/daftar` gate controlled by `settings.registration_open`
- Binary: `./komodos.exe` (build: `go build -o komodos.exe ./cmd/server`)
- Migrations `002`–`011` applied
- `go build ./...` clean · `go vet ./...` clean · `python tests\run_all.py` ALL SUITES PASS
- Backups stored outside the repository

### E) Sprint A gap audit (after implementation)

| Feature | Status |
|---------|--------|
| SSE realtime (no blind 60s product poll) | **DONE** — EventSource + map_changed; long fallback only if SSE dead |
| Status `berlangsung` | **DONE** |
| Category TTL → auto selesai | **DONE** — settings TTL editor + 2‑min ticker |
| Locate + satellite on report/facility edit | **DONE** |
| Facilities pagination + type filter + photo | **DONE** |
| Users pagination / suspend / edit / hapus | **DONE** |
| About + Donasi CMS | **DONE** — `/admin/pages`, public `/about` `/donasi` |
| Contacts CRUD + alamat + PIC (bos) | **DONE** |
| Zones GeoJSON polygons + map filter + auto-assign | **DONE** — click-draw perimeter, **overlap + enclave** (smallest area wins), **holes** on a zone, map filter |
| Better SVG / beranda / map chrome | **PLANNED** — `DESIGN-ARGON.md`, next session |
| Special areas Geng/Risiko/Ekonomi | **DONE 2026-11-12** — public `/gang` `/risk` `/eco` + detail, admin CRUD + drawer, map layers |
| Public citizen report form + moderation | **DONE 2026-11-12** — `/lapor`, pending hidden from public until approved, admin queue + badge |
| Marker clustering + live map polish | **DONE 2026-11-12** — status-coloured clusters, toast, pulse, debounced/aborted refetch |
| Telegram ingest | **DONE 2026-11-12** — webhook-only, moderation gate |
| Mapbox/GMaps BYOK | **open** — needs an API key from the user |
| TinyFish / news / FB / IG | **strategy only** — `SOCIAL-STRATEGY.md`, awaits §11 answers |

---

## 4. How to run (Windows — local)

```powershell
$env:Path = [System.Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [System.Environment]::GetEnvironmentVariable('Path','User')
# optional: refresh demo data
go build -o simulate.exe ./cmd/simulate
.\simulate.exe

# build + run
go build -o komodos.exe ./cmd/server
.\komodos.exe
```

Open:
- Home: http://127.0.0.1:8080/
- Map: http://127.0.0.1:8080/map
- Admin: http://127.0.0.1:8080/admin/login → `admin` / `Admin123!`

Re-import MySQL dump:
```powershell
go build -o import-dump.exe ./cmd/import-mysql-dump
.\import-dump.exe -dump "path/to/legacy_dump.sql" -reset
```

Env (`.env` from `.env.example`):
- `MAP_POLL_SECONDS=60` — **used by the frontend.** `map.js` reads `window.MAP_POLL_SECONDS`, applies a 30s minimum/60s safe fallback, and polls only while `sseConnected` is false and no fetch is updating.
- `DB_PATH=data/kukar.db`
- `BOOTSTRAP_ADMIN_PASSWORD=Admin123!`

---

## 5. Linux VPS — **DEFERRED, do not work on this now**

Current target is the **Windows dev machine** (`http://127.0.0.1:8080`). Deployment is a
separate, explicitly-later task. When it does start, the shape is:

Cross-compile (no CGO):
```powershell
$env:GOOS="linux"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -o komodos-linux ./cmd/server
```

Ship: binary + `.env` + `migrations/` + `web/static/` + `data/` (+ systemd + Caddy/Nginx).
Prefer **no Docker** on this VPS unless needed.

A draft of the pack (cross-compile script, systemd unit, Caddyfile, `install.sh`) was written
2026-11-12 and **parked outside the repo** at `%TEMP%\opencode\parked-linux-deploy`. It was
removed from the repo on purpose — don't re-add it until the deploy sprint is actually chosen.

---

## 6. Repo map (important paths)

```
<repo-root>/
  kcdplan.md                 ← THIS FILE
  README.md                  ← status table updated 2026-11-12
  .env / .env.example
  go.mod / go.sum
  cmd\server | cmd\import-mysql-dump | cmd\simulate
  internal\
    auth\                    ← session (SameSite=Strict), login, rate limit
    config\  db\  models\  store\  upload\
    geo\                     ← polygon.go + polygon_test.go (point-in-polygon, smallest-wins)
    realtime\                ← hub.go (SSE broker)
    handlers\                ← app, public, admin_auth, admin_crud, admin_cms, admin_regions, special_areas
    web\                     ← templates.go (go:embed templates/*.html templates/admin/*.html)
      templates\             ← public pages + map.html + partials.html + page_special_{list,detail}.html
      templates\admin\       ← admin pages (zones + regions + special-areas use shared drawer)
  web\static\{css,js}        ← NOT embedded (restart enough, no rebuild)
    js\polygon-draw.js       ← shared click-dot polygon editor (A.5.0)
  tests\polygon-draw.test.js ← node regression test, no deps
  tests\run_all.py           ← runs go test + JS + all HTTP suites on an isolated DB
  tests\_common.py           ← shared HTTP/db helpers for the suites
  tests\smoke.py             ← every page renders
  tests\test_*.py            ← Sprint C.20 auth suites (gate, escalation, session)
  backups\                   ← local db snapshots (gitignored)
  migrations\001_init.sql
  migrations\002_ops_features.sql   ← applied
  migrations\003_geography.sql      ← applied (regions)
  migrations\004_special_areas.sql  ← applied (Geng/Risiko/Ekonomi)
  data\kukar.db
```

Note: **HTML templates are embedded** → editing `.html` requires `go build`. `web/static/*` is served from disk → restart or just refresh.

Full earlier architecture plan: archived locally outside the repository.

---

## 7. What’s NEXT

### ✅ Part 9 final QA — COMPLETE

Modern public/admin UI and all requested reliability/accessibility work are complete. `/lapor` remains postponed.
See `.taste-skill/audit/part9-result.md` for the full finish report and retained external-tool limitations.

A user-requested modern Taste redesign of **Beranda + `/map`** is complete. **Part 5 `/lapor` is postponed** and was not redesigned. The redesign uses the dealt teal-on-paper palette, Host Grotesk/JetBrains Mono, real map/product UI, mobile-first filters, and real-browser QA. See `.taste-skill/audit/modern-redesign-result.md`.

Active plan: **`plan.md`**. The design workflow now adapts selected Taste Skill practices
(copy-first, one system, real product UI, browser consistency/performance checks, screenshots,
and a finish gate), not the earlier Argon-only execution idea. `DESIGN-ARGON.md` remains useful
for the locked **calm civic utility** direction and technical watchouts.

Completed 2026-11-12:
- **Part 0:** 29 baseline screenshots, Taste consistency/copy/performance audit, all baseline tests green.
- **Part 1:** fixed `/lapor` coordinate form ownership, report media-link data loss, hidden GeoJSON
  validation, raw GeoJSON state mismatch, unfinished optional polygons, and silent short-password updates.
- **Part 2:** token/design foundation, shared semantic status palette, contrast-safe category badges,
  reduced motion, calm auth surfaces, and route-scoped Leaflet assets.
- **Part 3:** one shared public navbar (including `/map`), active nav + `aria-current`, skip links,
  main landmarks + one H1, compact footer, persistent accessible alerts, and duplicate-flash cleanup.

- **Part 4:** task-focused homepage, compact real-data summary, recent-report/category presentation,
  structured report/facility details and directories, callable emergency/facility links, CMS prose/empty
  states, and calm citizen login/registration pages. Added OSM attribution, meaningful image alt text,
  and citizen-facing donation copy.

- **Modern redesign:** Beranda now uses a real Leaflet hero preview, modern report/moderation sections,
  and the dealt teal-on-paper/Host Grotesk system. `/map` is map-first on mobile with an accessible
  filter sheet, dedicated desktop sidebar, improved markers/controls, finite-coordinate validation,
  `response.ok` handling, and accurate rendered counts. Part 5 `/lapor` is postponed by user request.

- **Public information + admin redesign:** Darurat/Fasilitas/Tentang/Donasi refreshed; all information
  links returned to the top navbar without a dropdown. All 14 admin pages now share a modern responsive
  shell (sticky desktop sidebar + mobile offcanvas), dashboard/report filters/pagination/moderation
  inspection were rebuilt, and pending reports have Periksa plus explicit safe rejection confirmation.

- **Map reliability:** SSE connection state is separate from fetch state; fallback uses `MAP_POLL_SECONDS`;
  request generations block stale responses; HTTP errors preserve good data and expose Coba lagi;
  completed-status dependency, hidden-layer/empty states, invalid coordinates, GPS timeout/reuse,
  and polite live announcements are covered by 10 focused browser scenarios.

- **Part 7 special areas:** shared Geng/Risiko/Ekonomi list/detail design, mobile Daftar/Peta switch,
  API retry/error states, readable CMS-safe detail content, and `/map?area={slug}` deep links that
  enable/focus/open the selected polygon. Covered by 16 focused browser scenarios.

- **Part 9 final QA:** 122/122 browser checks clean across six widths; 8/8 core keyboard journeys pass;
  labels/headings/contrast/44px targets/skip links/reduced motion fixed. Raw GeoJSON is covered by
  26 polygon tests; its separate browser harness hang is documented, not counted as a journey.

Regression coverage: `tests/test_ui_regressions.py` (102 checks) plus 26 polygon checks.
All build/vet/Go/JS/HTTP suites pass. Before/after screenshots and result notes are under the
gitignored `.taste-skill/` directory. Browser checks at 1440/1024/768/390/320px found no horizontal overflow
or console errors on the redesigned routes. Map reliability has 10 additional focused browser scenarios;
Part 7 has 16. **Next: Part 9 final accessibility, performance, and finish gate.**

### Sprint A — DONE (2026-11-11)
SSE, `berlangsung`, category TTL auto-expire, locate+sat pickers, zones GeoJSON (draw + holes + overlap/enclave), facilities page/filter/photo, users suspend/page/edit, about+donasi CMS, contacts CRUD+PIC.

### Sprint A.5 — Geography (COMPLETE 2026-11-12)

### Sprint A.6 — Dedicated thematic maps (IMPLEMENTED 2026-11-13)

Admin-managed public map pages are now available as lightweight filter configurations over existing reports and facilities. They do not duplicate operational data.

- Migration `011_dedicated_maps.sql` creates `dedicated_maps` with name, slug, description, icon, color, region/category/facility filters, event window, sort order, and active state.
- Admin CRUD: `/admin/dedicated-maps` — create, edit, activate/deactivate, and delete maps.
- Public routes: `/peta` list and `/peta/{slug}` dedicated Leaflet map.
- Initial examples supported by configuration: area belanja/ekonomi, jukir/patroli, taman publik, or any future filtered theme.
- Public pages reuse `/api/map` and load only one map script; markers are generated from existing published data, so no duplicate records or custom backend feed is introduced.
- The first version intentionally uses existing region/category/facility filters. Dedicated polygons and manually curated locations remain a later extension.
- Security boundary: public routes only load `is_active=1`; admin routes remain inside `RequireStaff`; all writes use the existing CSRF middleware and plain-text descriptions.
- Follow-up hardening `25eafec`: marker `color`/`icon` are validated server-side and rendered through a sanitised path in `map.js`/`home-preview.js`, closing a stored-XSS vector found by an independent audit. Dedicated-map colour input is validated the same way.

### Sprint A.7 — Landing/auth refresh + complete admin dark mode (DONE 2026-11-13)

Minimal-change visual pass, per user instruction: keep the existing home layout, change only the hero image and heading, and keep light/dark toggle intact.

**Home `/`**
- Heading is now **“Jaga yang penting bersama.”**; layout, sections, stats and CTAs unchanged.
- Hero image shipped as `web/static/img/hero-duty.jpg` (~150KB) inside the existing `.modern-hero-figure` frame.
- Random Latin duty/honor/truth phrase + Indonesian translation rendered via `PassLatin`/`PassTranslation` (`models.Passphrases`). `putPassphrase` reuses the phrase stored in session so it does not reshuffle on every page load.
- `.modern-hero-frame` aspect ratio changed `3/4` → `4/3` and trust-panel padding reduced, so the image does not push the layout down.

**Login `/masuk` and register `/daftar`**
- Both use a new `.auth-shell` two-column layout: form panel + `auth_hero` partial (same image, lazy-loaded, no Leaflet/tiles).
- Login explains that registration is closed instead of silently hiding the link when `registration_open=0`.
- **Registration closed now renders a real page** (`RegistrationClosed` → `page_register.html`) with “Pendaftaran sedang ditutup”, an explanation, and a “Masuk ke akun” button. The old silent `303 → /masuk` flash redirect is gone.
- `nav_public` is included on both auth pages so the theme toggle and navigation stay consistent.

**Admin dark mode (rewritten, not patched)**
- The earlier partial override left light-mode colours winning on several components. The dark block was replaced with a complete theme: stat cards (including the featured teal card), panels/cards, table head+body+links+`admin-title-cell`, pending rows, filter bars, sidebar/account block/logout, mobile header, forms/selects/input-group/placeholders, alerts (incl. flash alerts outside `.admin-content`), tabs/pills/pagination/badges, dropdowns, list groups, outline buttons, charts, and the top navbar.
- `color-scheme: dark` added to the dark root so native controls (date/number/scrollbars) match.
- Light mode untouched. Verified by headless-Chrome screenshots of `/admin`, `/admin/reports`, `/admin/users`, `/admin/stats`, `/admin/settings`, `/admin/telegram`, `/admin/security`, `/admin/categories`, `/admin/dedicated-maps`.
- Dark-mode gotcha for future work: admin CSS sets colours with plain class selectors, so a dark override must match or exceed the light rule's specificity — adding `html[data-theme="dark"] .admin-content …` is usually enough, but `!important` light rules (`admin-title-cell`, `.admin-empty`) need `!important` too.

Locked decisions (2026-11-11):
- **Wilayah ≠ Zona** — separate layers.
- **GANG / Risk / ECO** = special area types + dedicated info pages (not CMS-only, not map-popup-only).
- **Order (rev 5):** A.5.0 → A.5.1 → A.5.2. The shared drawer is **step 1**, not cleanup.

#### A.5.0 Shared draw component — **DONE 2026-11-12**

`web/static/js/polygon-draw.js` — plain ES5, no build step, global `KCDPolygonDraw`. `page_admin_zones.html` now calls it and its inline `<script>` is gone.

```js
var drawer = KCDPolygonDraw.create({
  mapId: 'zoneDrawMap', map: null,        // pass one or the other
  center: [-0.45, 117.0], zoom: 11,
  color: '#dc3545',                       // string or function() -> string
  colorEl: '#zoneColor',                  // optional: live recolour on input
  geoField: '#geojsonField',              // required: hidden textarea (form value)
  geoVisible: '#geojsonVisible',          // optional raw-GeoJSON editor
  hint: '#drawHint',                      // optional status text
  form: '#zoneForm',                      // optional submit validation
  buttons: { close, hole, undo, clear, sat },
  allowHoles: true, minPoints: 3,
  props: function () { return { name: '...' }; },   // GeoJSON properties
  context: { url: '/api/map?...', key: 'zones', excludeId: 3, color: '#999' },
  labels: { /* override Indonesian copy */ }
});
// methods: loadFromGeoJSON(gj|string) · getGeoJSON() · fitToContent()
//          clear() · redraw() · isReady() · rings()
```

| Piece | State |
|-------|-------|
| Component file | `web/static/js/polygon-draw.js` |
| CSS | `.kcd-vertex` / `.kcd-draw-map` / `.kcd-hint` / `.kcd-context` in `web/static/css/app.css` |
| Zones page refactored | yes — identical behaviour (draw, drag vertex, close, hole, undo, clear, satellite, raw GeoJSON, save) |
| Regression test | `node tests/polygon-draw.test.js` → 20 assertions, no deps |
| Verified E2E | POST `/admin/zones` with drawn GeoJSON persists + renders in `/api/map`, then deleted cleanly |

**Note:** `.zone-vertex` was renamed `.kcd-vertex`. Any future page must use the new class (or add an alias).

#### A.5.1 Wilayah as polygons — **DONE 2026-11-12**

`migrations/003_geography.sql` creates `regions` and seeds the 7 wilayah names with `geojson = NULL`.

| Piece | State |
|-------|-------|
| Table | `regions (id, name, slug UNIQUE, color, geojson NULL, is_active, sort_order, created_at, updated_at)` |
| Seed | 7 names, polygons empty until drawn |
| Admin | `/admin/regions` — list (badge *poligon* / *belum digambar*) + drawer editor (`allowHoles:false`, `requireGeometry:false`) |
| Store | `internal/store/regions.go` — CRUD + `ResolveRegionID` (smallest area wins) + `ResolveRegionName` + `CountReportsInRegionPolygon` |
| Auto-assign | Report/facility save: `auto_region=1` → resolve from pin; empty region also falls back to resolve. Dropdown = manual override. |
| Helper | `GET /admin/api/resolve-region?lat=&lng=` → `{ok, region, region_id}` (drives the **Deteksi** button on both forms) |
| Rename | Renaming a wilayah rewrites `reports.region` + `facilities.region` in a tx |
| Delete | Refused while reports still reference that wilayah name |
| Map | New **Wilayah** layer (off by default, dashed outline); click → `fitBounds`; popup → “Lihat wilayah ini” sets the region filter |
| API | `/api/map` now returns `regions` (with geojson) alongside `zones` |
| Filter safety | Works while `geojson` is NULL — filter is still the TEXT column |

**Validation change:** `models.ValidRegion` (hardcoded 7) is replaced in handlers by `validRegionName(name, store.ListRegionNames(ctx))`, so regions added in admin are immediately valid. `base()` now serves `Regions` from the DB (fallback: hardcoded list).

**Not merging with zones.** Zona stays ops overlay (wabah/safe/inti). Wilayah stays administrative boundary.

#### A.5.2 Special areas: GANG / Risk / Ekonomi — **DONE 2026-11-12**

| Piece | State |
|-------|-------|
| Migration | `004_special_areas.sql` applied (`special_areas` + 3 indexes) |
| Store | `internal/store/special_areas.go` — CRUD, `GetSpecialAreaBySlug`, `CountSpecialAreaTypes`, `CountReportsInSpecialArea` (point-in-polygon via `internal/geo`) |
| Handlers | `internal/handlers/special_areas.go` — `SpecialAreaList`, `SpecialAreaDetail`, `AdminSpecialAreas`, `AdminSpecialAreaSave` (photo upload/replace/remove), `AdminSpecialAreaDelete` |
| Public routes | `/gang` `/risk` `/eco` (list + mini-map, auto fitBounds) · `/gang/{slug}` etc. (body HTML, photo, “N laporan di area ini”) · `/ekonomi` → 301 → `/eco` |
| Nav | Public navbar: **Geng · Risiko · Ekonomi** (active state via `ActiveNav`) |
| Admin | `/admin/special-areas?type=…` — tabs + counts, CRUD, shared `polygon-draw.js` drawer (`allowHoles:true`, context overlay filtered by type), photo, active toggle, audit log |
| Map | Three toggle layers (Geng / Risiko / Ekonomi), popup → detail page, `fitBounds` on click |
| SSE | `notifyMap("special_area" / "special_area_delete")` bumps map_version |
| `/api/map` | now returns `special_areas` alongside zones/regions |
| E2E verified | create via admin POST → shows in `/api/map` → detail 200 → delete → gone |

**Naming:** type key stays `eco` (DB CHECK + route), label = **Ekonomi** (“Eko” was wrong).

#### A.5.2a Bug found + fixed 2026-11-12: no basemap on special pages

Symptom: OSM tiles (and the whole map) missing on `/gang` `/risk` `/eco`, detail pages, **and** the admin draw editor.

Cause: the `safeJS` template func emitted the Go string **unquoted** into `<script>`
(`var AREA_TYPE = gang;`, `var AREA_COLOR = #dc3545;`) → JS `ReferenceError`/syntax error → the
whole IIFE died before `L.map()` ran. Nothing to do with OSM or the network.

Fix: replaced `safeJS` with two safe helpers in `internal/web/templates.go`:
- `jsVal` — `json.Marshal` any value (`var AREA_TYPE = "gang";`)
- `geoJSONJS` — compact raw GeoJSON as a JS object, or `null` when empty/invalid

**Rule: never inline a Go string into `<script>` — always use `jsVal` / `geoJSONJS`.**
Also added the missing `attribution` on the OSM layer in the special-area pages.

#### A.5.3 Done in A.5.0
`polygon-draw.js` is built in A.5.0 and consumed by zones, regions, special_areas. Nothing to do here unless a new shape type needs a different mode.

### Sprint B — hardening

**Scope note (2026-11-12):** this is still a **Windows dev build**. Linux/VPS deployment is
**out of scope until explicitly requested** — do not build cross-compile packs, systemd units,
or Caddy configs yet. Focus on app-level hardening + dev-server correctness.

| # | Item | Status |
|---|------|--------|
| 10 | CSRF on all admin POSTs | **DONE** — `internal/auth/csrf.go`, per-session token, middleware on the whole router, 21 forms carry `csrf_token`, 403 page + `CSRF_REJECTED` audit row |
| 11 | Login rate limit by IP | **DONE** — `internal/auth/ratelimit.go`, 10 fails / 15 min → 15 min block, `429` + `LOGIN_BLOCKED_IP` audit, complements the 5-fail per-account lock |
| 12 | Upload compress / re-encode | **DONE** — `internal/upload/upload.go` now decodes, downscales to 1600px, re-encodes (JPEG q85, PNG only when transparent), strips EXIF |
| 13 | Categories admin UI | **DONE** — `/admin/categories`: list + report counts, create/edit/delete, slug uniqueness, TTL hours, colour + icon, refuses delete while reports reference it |
| 14 | Linux deploy pack | **DEFERRED** — not wanted yet (user: "linux is fucking later"). A draft (cross-compile ps1 + systemd + Caddyfile + install.sh) was written and parked **outside the repo** in `%TEMP%\opencode\parked-linux-deploy`. Rebuild when the VPS work actually starts. |
| 15 | Dev-server niceties | **DONE** — `MAP_POLL_SECONDS` drives SSE-disconnected fallback; map reliability pass complete |

### Sprint C — integrations (design pass deferred)

User decision (2026-11-12): **do Sprint C features now, design pass later.** The pass is to be
run with **Gemini 4 Argon** — see `DESIGN-ARGON.md`.

| # | Item | Status |
|---|------|--------|
| 15 | Public moderated citizen report form | **DONE** — `GET/POST /lapor`, migration `005_citizen_reports.sql` |
| 16 | Telegram bot ingest | **DONE** — webhook + moderation-only ingest, migration `006_telegram_ingest.sql` |
| 17 | TinyFish / news / FB / IG monitors | **STRATEGY DONE** — see `SOCIAL-STRATEGY.md`; implementation deferred |
| 18 | Mapbox or Google Maps **BYOK** | open |
| 19 | Marker clustering, SSE niceties | **DONE** — Leaflet.markercluster + live-update polish (see below) |
| 20 | **Argon design pass** — SVG markers, beranda, map chrome, Geng/Risiko/Ekonomi visual system | **PLANNED — `DESIGN-ARGON.md`** (execute next session) |
| 21 | Closed self-registration + dashboard roles (mod/intel/responder/media) | **DONE 2026-11-12** — migration `008_roles.sql`, superadmin-only user management |
| 22 | Slate/ink theme + hero figure, Latin passphrase signup ceremony, guided tour | **DONE 2026-11-12** |
| 23 | Registration toggle, `/profil` (avatar+bio), custom SVG icon sprite, `/admin/stats` + `/admin/security`, night-toggle visibility fix | **DONE 2026-11-12/13** — migrations `009_profiles.sql`, `010_category_icons.sql` |
| 24 | `/lapor` redesign (Part 5) + Part 6 map polish | **DONE 2026-11-13** — note: custom sprite icons inside Leaflet `divIcon` via `<use>` rendered blank and were reverted (`d622984`); retry only with inline SVG |

#### C.15 Citizen report form — DONE 2026-11-12

Flow: citizen opens `/lapor` → picks category, pins the location on a small map, optionally
attaches a photo and leaves contact details → submit → report is stored as
`belum_diverifikasi` → admin approves (→ `diverifikasi`, appears on the map, SSE bump) or
rejects (row + photo deleted).

| Piece | Where |
|---|---|
| Public form + handler | `internal/web/templates/page_lapor.html`, `internal/handlers/public_report.go` |
| Schema | `migrations/005_citizen_reports.sql` — adds `reporter_name`, `reporter_contact`, `moderation_note`, `idx_reports_pending` |
| Moderation | `POST /admin/reports/{id}/approve` and `/reject`, queue banner + yellow rows + reporter details on `/admin/reports` |
| Sidebar badge | `base()` now passes `PendingCount`; sidebar shows a red badge on **Laporan** |
| Anti-spam | honeypot field `website` (silent accept + `LAPOR_HONEYPOT` audit), per-IP limiter 5 stored submissions / hour → `429` friendly page, CSRF required |
| Privacy gate | `MapReports` excludes `belum_diverifikasi` unless `ShowPending`; `HomeStats`, `RecentReports`, `CategoryStats` also exclude pending |

**Important:** pending reports are invisible everywhere public — map, home stats, recent list,
category counts. Only the admin queue sees them. Approval is the publish action.

**Simulator change:** `cmd/simulate` used to seed 7 reports as `belum_diverifikasi` (harmless
before, because pending was public). All seeded rows are now `diverifikasi` so demo data stays
on the map; existing SIMULASI pending rows were backfilled.

#### C.19 Marker clustering + live polish — DONE 2026-11-12

`web/static/js/map.js` + `internal/web/templates/map.html`.

| Piece | Behaviour |
|---|---|
| Report clusters | `L.markerClusterGroup` on the report layer; bubble size grows with count (36/46/56px), colour = status of the most urgent member (`berlangsung` red > `diverifikasi` blue > `belum_diverifikasi` grey > `selesai` green) |
| Facility clusters | Separate cluster group, always blue, tighter radius |
| Unclustering | Reports uncluster at zoom ≥ 15, facilities at ≥ 16 |
| Graceful degradation | `makeCluster()` falls back to `L.layerGroup` if the CDN plugin fails — a CDN hiccup means "no clustering", never "no map" |
| New-report pulse | Markers that arrive via SSE pulse twice (`kcd-new`, class auto-removed after 3.8s) when individually visible |
| Toast | "+N laporan baru" bottom-right of the map, auto-hides after 4s; fires even when the new markers are inside a cluster |
| Debounced reload | SSE bursts coalesce into one refetch (400ms); `hello`/`ping` version bumps use 150ms |
| Abort in-flight | A newer refetch aborts the previous `fetch` via `AbortController`, so stale responses can't overwrite fresh data |
| Live indicator | Dot + text states: `live`, `memperbarui…`, `diperbarui`, `menyambung ulang…`, `offline`, `tanpa live` |
| Last updated | "Diperbarui N detik/menit lalu" under the legend, ticking every 15s |
| SSE backoff | Reconnect delay grows 3s → 30s instead of a fixed 3s hammer |
| Favicon | Inline SVG shield in `head_common` + `map.html` — kills the `/favicon.ico` 404 |

**Debug handle:** `window.kcdMap` exposes the Leaflet map instance for console/automated checks.

**Verified 2026-11-12 (headless Chrome via CDP, real DOM):** 21 reports → 5 report clusters
covering 16 + 5 individual; 17 facilities → 3 clusters + 4 individual; zoom 16 → 0 clusters;
SSE create → counter 21→22, toast `+1 laporan baru`, pulsing marker, `lastUpdated` resets;
0 console errors/exceptions.

#### C.16 Telegram bot ingest — DONE 2026-11-12

Citizens message a Telegram bot instead of opening the web form. **The bot cannot publish.**
Every report it creates is `belum_diverifikasi` and waits in the same moderation queue as
`/lapor`. A leaked bot token can therefore create pending rows, not visible content.

| Piece | Where |
|---|---|
| Bot API client (getMe / setWebhook / getWebhookInfo / sendMessage / getFile / download) | `internal/telegram/telegram.go` |
| Webhook + ingest + admin handlers | `internal/handlers/telegram.go` |
| Store (settings, update log, per-chat pin memory) | `internal/store/telegram.go` |
| Schema | `migrations/006_telegram_ingest.sql` — `settings`, `telegram_updates`, `telegram_sessions`, `reports.telegram_chat_id/message_id` |
| Admin console | `/admin/telegram` (`page_admin_telegram.html`), sidebar link |
| Router | `POST /telegram/webhook`; the **only** CSRF-exempt path in the app |

**Security model (in evaluation order):**

| Control | Detail |
|---|---|
| Fail closed | No `TELEGRAM_WEBHOOK_SECRET` → the endpoint 403s everything. `config.Load` **refuses to boot** if a bot token is set without a 16+ char secret |
| Secret header | `X-Telegram-Bot-Api-Secret-Token` compared with `subtle.ConstantTimeCompare` |
| Method + type | POST only (405), `application/json` only (415) |
| Body cap | `http.MaxBytesReader` at 256KB; oversize is acked with 200 so Telegram stops retrying |
| Replay guard | `telegram_updates.update_id` primary key — first `INSERT OR IGNORE` wins, retries are no-ops |
| Chat allowlist | Deny-by-default; empty list = ingest off. There is no "accept everyone" mode |
| Rate limit | 10 stored reports/hour/chat, 1h block; commands exempt so `/start` always answers |
| Always pending | `status = belum_diverifikasi`, `created_by = NULL`, excluded from map/home/stats until approved |
| Media | Only `photo`/image `document`; size checked before download, `io.LimitReader` during, then `upload.SaveImageBytes` re-encodes (sniffs type, strips EXIF) |
| Token hygiene | Token + secret are **env only** — never in the DB, never rendered, masked as `••••••••abcd` in the UI, never in audit rows or error strings |
| Audit | `TELEGRAM_REJECTED`, `TELEGRAM_INGEST`, `TELEGRAM_SETTINGS`, `TELEGRAM_WEBHOOK_SET/DELETE` |

**Message format:** share a location pin first (remembered 24h per chat), then send one message —
first line is the title, the rest is the description. `#kebakaran` / `#banjir` picks a category,
otherwise the configured default. Photos may carry a caption. `/start`, `/help`, `/status`.

**Ops:** token and secret live in `.env`; enable/allowlist/default-category live in the DB and are
editable at `/admin/telegram` (superadmin for mutations). `TELEGRAM_API_BASE` exists for a
self-hosted Bot API server or the test stub.

**Verified 2026-11-12** with a local Bot API stub (`%TEMP%\opencode\tg_stub.py`), 47 + 13 checks:
403 without/with wrong secret, 405 on GET, 415 on wrong content type, no report while disabled,
allowlist rejection logged, pending-not-on-map, replay creates no duplicate, `/start` reply,
location memory, photo downloaded + re-encoded + on disk, PDF document kept without a photo,
quota at exactly 10, admin page renders with the raw token and secret absent from the HTML,
`setWebhook` carries the secret + https + `allowed_updates=[message]`, CSRF still enforced on
`/admin/telegram` and `/lapor`, and the server refuses to start with a token but no secret.

#### C.17 Facebook / Instagram — STRATEGY ONLY (implementation deferred)

Full document: **`SOCIAL-STRATEGY.md`** (read it before writing any code here).

Short version — Meta has closed every door to programmatic reading of third-party public
content, and the closures are recent and total:

| When | What closed |
|---|---|
| 2015 | Graph API v2.0 removed public post search |
| 2024-04-22 | **Groups API removed** — no app can read a Facebook group feed any more |
| 2024-12-04 | **Instagram Basic Display API shut down** |
| 2026 | Only Meta Content Library remains, and it is researchers-only |

Since 2026-06-15 the oEmbed endpoints are tokenless — but their terms allow **front-end
view only** and explicitly prohibit "consuming, manipulating, extracting, or persisting"
the metadata. Page Public Content Access (the one legitimate way to read other Pages)
needs App Review + business verification + possibly contracts.

**So the strategy is link-first, not feed-first:**

1. **S1 — Telegram accepts a URL** (½ day). Volunteer forwards an FB/IG post to the
   existing bot → pending report with `reference_links` set, `source` derived from the
   host. **No migration needed** — `reports.reference_links` already exists and is
   currently never rendered.
2. **S2 — `/admin/social` paste inbox** (1–2 days). Bulk triage + `008_social_links.sql`
   with a normalised `url_key` for dedupe. (`007` was taken by citizen accounts — see C.20.)
3. **S3 — embed the original post** on `/report/{id}` (½ day). Client-side `embed.js`,
   nothing persisted — which is exactly what the oEmbed terms permit.
4. **S4 — owned-Page webhooks** (1 day, only if KCD has a Facebook Page).
5. **S5 — optional external monitor** → `POST /api/social/ingest`, best-effort, flagged.

Every path still ends at `belum_diverifikasi`. **No social source may ever auto-publish.**

Open questions blocking the later steps: does KCD own a Page/IG Business account; which
groups/Pages matter; who the volunteers are. See §11 of `SOCIAL-STRATEGY.md`.

#### C.20 Citizen accounts — `/lapor` is login-gated — DONE 2026-11-12

Anonymous reporting is gone. To send a report you must be signed in, and citizens can
register themselves with **username + password only** (no email, no verification loop).

**Role model** (single `users` table, three roles):

| Role | Can | Cannot |
|---|---|---|
| `warga` | `/lapor` (GET + POST) | any `/admin` route |
| `admin` | moderation, CRUD | user management, Telegram policy |
| `superadmin` | everything | — |

**Routes:** `GET/POST /masuk` (shared login), `GET/POST /daftar` (registration),
`POST /keluar` (logout, CSRF). `/admin/login` 301s to `/masuk?next=%2Fadmin`;
`/admin/logout` still destroys the session so old bookmarks work.

**Middleware** (`internal/auth/auth.go`) — the split that actually matters:

- `RequireUser` — any account. Wraps `/lapor` only.
- `RequireStaff` — `admin` or `superadmin`. Replaced `RequireLogin` on the whole
  `/admin` group. **This is the fix that stops a citizen reading the admin panel**;
  before C.20 "logged in" was the only check.
- `RequireSuperadmin` — unchanged scope.

All three call `refreshSession`, which re-reads the account on every protected request.
Suspending, deleting, promoting or demoting an account now takes effect on the next
request instead of whenever the 2-hour cookie expires.

**Registration rules:** username 3–32 chars `[a-z0-9][a-z0-9._-]{2,31}` (lowercased),
password 8–72 **bytes** (bcrypt truncates silently past 72), confirm must match,
password may not equal username, honeypot field, 5 signups/hour/IP, and the role is
hardcoded to `warga` in `store.CreateCitizen` — posting `role=superadmin` is ignored
(tested).

**Attribution:** `reports.created_by` is the submitting account, so moderation can see
who filed it and `/admin/users` can be filtered by role. `reporter_name` is prefilled
from the username but stays editable.

**Migration `007_citizen_accounts.sql` — read this before touching `users`.**
SQLite can't ALTER a CHECK constraint, so the table had to be rebuilt, and a naive
rebuild silently destroys provenance:

- `reports.created_by` and `audit_logs.user_id` are `FOREIGN KEY ... ON DELETE SET NULL`.
  `DROP TABLE users` performs an implicit DELETE and **nulls every reference** — it wiped
  all 26 report creators in testing. The migration copies both reference sets into temp
  tables first and restores them after the rename.
- The runner wraps a migration in one transaction, so `PRAGMA foreign_keys` cannot be
  toggled. `PRAGMA defer_foreign_keys = ON` can be, and defers the check to COMMIT, by
  which point `users` exists again with the same ids.
- `email` is now nullable. `UNIQUE` allows many NULLs, so citizens share "no email".
  Never write `''` — the second citizen would collide. `nullEmpty()` in the store
  handles it.
- The runner splits on **every** semicolon and only strips lines starting with `--`.
  A trailing comment containing `;` corrupts the statement list.

Verified: 26/26 creator references preserved, 135 audit references kept (3 pre-existing
orphans repaired), `PRAGMA foreign_key_check` clean.

**Tests — all in the repo, see `tests/README.md`:**

| Layer | Where | What it locks down |
|---|---|---|
| Go unit | `internal/handlers/public_auth_test.go` | `safeNext` open-redirect table, `homeFor`, username regex, `itoa` |
| Go integration | `internal/auth/auth_test.go` | `RequireUser` / `RequireStaff` / `RequireSuperadmin` against a real in-memory DB + real sessions; forged session role overridden by the DB; suspend / delete / demote take effect immediately |
| HTTP | `tests/test_citizen_auth.py` (48) | the `/lapor` gate end to end |
| HTTP | `tests/test_citizen_escalation.py` (14) | `POST /daftar` cannot mint privilege; 5/hour throttle |
| HTTP | `tests/test_session_freshness.py` (13) | session follows the database |
| HTTP | `tests/smoke.py` (45) | every page renders, `/api/map` returns data |

Run them with `python tests\run_all.py`. It runs `go test`, the JS polygon test, then
the Python suites **against a throwaway copy of `data/kukar.db` on port 8099**, so the
dev server and the real data are never touched. Restarting the server between suites
matters: the signup throttle is in-memory, so a suite that registers accounts would
otherwise starve the next one and produce phantom `429`s.

Both new test files were mutation-checked: breaking `RequireStaff` (accept everyone) or
`safeNext` (drop the `//` check) makes the suite fail, so the tests have teeth rather
than just passing.

### Deploy (explicitly last — not now)

21. Linux/VPS pack (cross-compile, systemd, Caddy/Nginx with SSE buffering off) — **do not start until asked**
22. Cutover: freeze PHP writes → final import → domain → archive legacy PHP directory

---

## 8. Schema

### Done — `002_ops_features.sql`
```text
categories.default_ttl_hours, reports.status+berlangsung, expires_at, zone_id
facilities.photo_path, emergency_contacts.pic_name/notes
zones, site_pages, app_meta, schema_migrations
```

### Done — `003_geography.sql` (Sprint A.5.1)
```text
regions (
  id, name, slug UNIQUE, color, geojson NULL,  -- NULL until admin draws
  is_active, sort_order, created_at, updated_at
)
CREATE INDEX idx_regions_active ON regions(is_active, sort_order);
CREATE INDEX idx_regions_slug ON regions(slug);
-- seeded 7 wilayah names, geojson NULL
```

### Done — `004_special_areas.sql` (Sprint A.5.2, applied)
```text
special_areas (
  id,
  type TEXT NOT NULL CHECK(type IN ('gang','risk','eco')),
  name, slug UNIQUE, color, geojson NOT NULL,
  title, body_html, photo_path,
  is_active, sort_order, created_at, updated_at
)
CREATE INDEX idx_special_areas_type / idx_special_areas_active / idx_special_areas_slug;
```

### Done — `005_citizen_reports.sql` (Sprint C.15, applied)
```text
ALTER TABLE reports ADD COLUMN reporter_name TEXT;
ALTER TABLE reports ADD COLUMN reporter_contact TEXT;
ALTER TABLE reports ADD COLUMN moderation_note TEXT;
CREATE INDEX idx_reports_pending ON reports(status, created_at);
```
No table rebuild — `ALTER TABLE ADD COLUMN` only. `reporter_*` are never rendered publicly;
they exist so admins can follow up on a citizen submission.

### Done — `006_telegram_ingest.sql` (Sprint C.16, applied)
```text
settings          (key PRIMARY KEY, value, updated_at)        -- non-secret runtime policy
telegram_updates  (update_id PRIMARY KEY, chat_id, kind, outcome, report_id, created_at)
telegram_sessions (chat_id PRIMARY KEY, latitude, longitude, updated_at)
ALTER TABLE reports ADD COLUMN telegram_chat_id INTEGER;
ALTER TABLE reports ADD COLUMN telegram_message_id INTEGER;
CREATE INDEX idx_tg_updates_created / idx_reports_telegram_chat;
```
`telegram_updates` is the idempotency key — Telegram retries any update it thinks failed, and a
replay must never create a second report. Pruned to 30 days on boot. `settings` holds **policy
only** (enabled flag, chat allowlist, default category); the bot token and webhook secret are
environment-only and never touch the DB.

Importer + simulate: create region rows from strings; ignore special_areas.

### Done — `007_citizen_accounts.sql` (Sprint C.20, applied 2026-11-12)
```text
users  REBUILT:
  email        TEXT UNIQUE            -- was NOT NULL
  role         CHECK IN ('warga','admin','superadmin')   -- was ('admin','superadmin')
  full_name    TEXT NOT NULL DEFAULT ''
CREATE INDEX idx_users_role ON users(role, is_active);
```
Rebuild, not ALTER: SQLite cannot change a CHECK constraint. Two traps are handled inside
the migration and documented in C.20 — `ON DELETE SET NULL` would null every
`reports.created_by` on `DROP TABLE`, and the single-transaction runner forbids
`PRAGMA foreign_keys` (use `defer_foreign_keys`). Do not "simplify" it.

**Decision kept:** `reports.region` / `facilities.region` stay `TEXT`. Auto-assign writes the `regions.name`; renaming a wilayah rewrites those TEXT columns in a tx. No FK — avoids a table rebuild of `reports` and keeps old imports valid.

### Done — `008_roles.sql` (Sprint C.21, applied 2026-11-12), `009_profiles.sql` + `010_category_icons.sql` (Sprint C.23, applied 2026-11-12/13)
```text
008: users.role CHECK extended to ('warga','mod','intel','responder','media','admin','superadmin')
     (dashboard-created trusted roles; citizens still hardcoded warga at signup)
009: users.bio TEXT NOT NULL DEFAULT ''
     users.avatar_path TEXT NOT NULL DEFAULT ''   -- path relative to uploads dir
010: data migration — report categories moved to custom sprite icon names
     (power/water/fire/crash/riot/police/aparat/road/alert/theft/question)
```
`settings` key `registration_open` (absent = open) gates `/daftar`; superadmins flip it from
Kelola Pengguna. tests/run_all.py resets it in the temp DB copy so suites always test the
open state regardless of live admin toggles.

### Done — `011_dedicated_maps.sql` (Sprint A.6, applied 2026-11-13)
```text
dedicated_maps: id, name, slug UNIQUE, description DEFAULT '', icon DEFAULT 'map',
                color DEFAULT '#06525c', region DEFAULT '', category_id DEFAULT 0,
                facility_type DEFAULT '', event_window DEFAULT '1y',
                is_active DEFAULT 1, sort_order DEFAULT 0, created_at, updated_at
index: idx_dedicated_maps_public (is_active, sort_order, name)
```
Public pages read only `is_active=1`. `category_id=0` / empty `region` / empty
`facility_type` mean "no filter" rather than "match nothing". There is no separate
data feed: `/peta/{slug}` reuses `/api/map` with the stored filters.

---

## 9. Known quirks / watchouts

- Map default `event_window=1y`
- **Map counts:** 28 reports in DB, 21 on the map by default (7 `selesai` hidden) — use `show_completed=1` to see all
- SSE is primary; fallback uses `MAP_POLL_SECONDS` and only runs while SSE is disconnected. Connection state is boolean, never derived from localized DOM text.
- Simulate deletes prior `source=SIMULASI` reports and `description LIKE 'SIM:%'` facilities
- Import `-reset` wipes tables; resets admin to bootstrap password
- Legacy photos need `LEGACY_UPLOAD_DIR` pointing at the legacy PHP uploads folder
- Templates **embed** → HTML change = rebuild; `web/static` = restart enough
- Session `Secure` only when `APP_ENV=production`
- CSRF **is now** enforced on every POST via `authSvc.RequireCSRF` (router-wide) — new forms must include `<input type="hidden" name="csrf_token" value="{{$.CSRFToken}}">`. Use `{{$.CSRFToken}}`, **not** `{{.CSRFToken}}`, inside `{{range}}` blocks (the dot is the loop item there).
- **`/telegram/webhook` is the only CSRF-exempt path** (`csrfExemptPaths` in `internal/auth/csrf.go`). It authenticates itself with `X-Telegram-Bot-Api-Secret-Token`. Anything added to that map becomes reachable by a cross-site POST — keep it empty unless the endpoint really is machine-to-machine.
- SQLite CHECK alterations are painful — prefer table rebuild in migration
- Git repo exists (`master`); `backups/` holds db snapshots. Always back up `data\kukar.db` before a migration.
- `SESSION_SECRET` still `change-me-to-a-long-random-string` — set before any real deploy (dev fallback in `config.Load` keeps local runs working)
- **`store.Slugify("")` returns `zone-<unix>`** (legacy zones fallback) — never call it on an empty string when deriving a slug from a name; pass the name instead, or you get a random slug and duplicate checks silently pass
- Zones: overlap + holes supported; assign = **smallest area wins**
- `internal/geo/polygon.go` already implements point-in-polygon + smallest-wins and **has tests** — reuse it for `ResolveRegionID`, don't rewrite
- Wilayah polygons may temporarily be empty (string-only) until admin draws — filter must not break (**verified: filters on TEXT column, works with NULL geojson**)
- Wilayah delete is refused while reports reference the name; rename instead
- `models.ValidRegion` is legacy — handlers now validate against `store.ListRegionNames(ctx)`. Don't reintroduce the hardcoded check.
- Special area pages need clear Indonesian labels (confirm copy before ship)
- **Never inline a Go string into `<script>`** — `safeJS` (removed) produced `var x = gang;` and silently killed the map on `/gang` `/risk` `/eco` + the admin drawer. Use `jsVal` (JSON-quoted) or `geoJSONJS` (raw GeoJSON object / null).
- Special area type key is `eco` but the label is **Ekonomi** — don't rename the key (DB CHECK + routes); `/ekonomi` 301s to `/eco`.
- **`belum_diverifikasi` = not published.** It is excluded from `/api/map` (unless `ShowPending`), home stats, recent reports and category counts. If you add a new public query over `reports`, exclude pending too — otherwise unmoderated citizen submissions leak.
- `cmd/simulate` seeds only `diverifikasi`/`selesai` now. If you add a pending demo row, remember it will be invisible on the public map — that is intended.
- The `/lapor` limiter (`App.Submit`) counts **stored** submissions only (5/hour/IP); validation errors don't count, so users can fix typos without being throttled. It is in-memory — a restart clears it.
- `map.js` needs **leaflet.markercluster** (CDN, loaded in `map.html` only). If you add a second map page, load the plugin there too or call `makeCluster()` so it degrades to a plain layer group.
- `map.js` keeps cluster state in module scope — a refetch rebuilds all layers. Don't mutate `reportLayer`/`facilityLayer` from outside without calling `loadMap`.
- `window.kcdMap` is the live Leaflet map (debug/automation handle). Keep it — the headless-Chrome checks rely on it.
- SSE behind reverse proxy: disable buffering (Caddy/`flush_interval`, Nginx `proxy_buffering off`)
- **Night mode:** `data-theme="dark"` on `<html>`, persisted in `localStorage['kcd-theme']`, applied before paint by the inline script in `head_common`. `main.js` only syncs the button state. Dark tokens live in `html[data-theme="dark"]`; admin has its own block that redefines the `--kcd-*` variables **and** overrides component colours.
- Admin dark overrides must out-specify the light rule. Rules with `!important` in light mode (`.admin-title-cell`, `.admin-empty`) need `!important` in the dark block too, otherwise the dark text stays invisible.
- **Auth pages do not load Leaflet.** Keep it that way — the login/register hero is a single lazy-loaded local image (~150KB), and adding map assets there would make the first paint noticeably slower.
- `hero-duty.jpg` is the served copy of the source hero image. If the source image is replaced, re-copy it to `web/static/img/hero-duty.jpg`; templates reference `/static/img/hero-duty.jpg`.
- `/daftar` while `registration_open=0` returns **200 with a closed notice**, not a redirect. Any test or link expecting a `303` must be updated.
- Dedicated maps (`/peta`, `/peta/{slug}`) are **filter presets over existing data**, not separate records. Editing a map never duplicates reports/facilities; deleting one only removes the page configuration.
- Do not commit `.env`; rotate legacy DB password

---

## 10. Quick verification checklist

```powershell
go build -o komodos.exe ./cmd/server
.\komodos.exe
```

**Sprint A (done):**
- [x] `/healthz` ok · SSE · Ongoing · TTL · zones draw · facilities/users · CMS · contacts

**Sprint A.5 (in order):**
- [x] **A.5.0** `web/static/js/polygon-draw.js` exists; `page_admin_zones.html` uses it and behaves identically (draw/drag/close/hole/undo/clear/sat/raw-GeoJSON/save) — verified 2026-11-12
- [x] **A.5.1** Admin draw/edit **wilayah** polygon; map fitBounds + filter by wilayah — verified 2026-11-12
- [x] **A.5.1** Report/facility save auto-fills wilayah from pin (override OK); filter works while geojson is NULL
- [x] **A.5.2** `/gang` `/risk` `/eco` list+map; detail on click — verified 2026-11-12
- [x] **A.5.2** Admin special-areas CRUD + draw; appears on public map layer — verified 2026-11-12
- [x] **A.5.2a** OSM basemap renders on special pages + admin drawer (`jsVal`/`geoJSONJS` fix) — verified 2026-11-12

**Sprint A.6 (dedicated thematic maps) — verified 2026-11-13:**
- [x] `/peta` lists only `is_active=1` maps; inactive maps 404 on `/peta/{slug}`
- [x] `/admin/dedicated-maps` create / edit / activate / delete (CSRF + `RequireStaff`)
- [x] Dedicated page loads one map script and reuses `/api/map` filters
- [x] Marker colour/icon validated server-side (stored-XSS fix in `25eafec`)
- [x] `smoke.py` covers `/peta` and `/admin/dedicated-maps`

**Sprint A.7 (hero/auth refresh + admin dark mode) — verified 2026-11-13:**
- [x] `/` keeps its original layout; only hero image + heading changed
- [x] `/masuk` and `/daftar` share the auth shell + hero, no Leaflet assets
- [x] `/daftar` with `registration_open=0` → 200 closed notice + login button (no redirect)
- [x] Latin phrase + translation present on `/`, `/masuk`, `/daftar`; stable within a session
- [x] Theme toggle works on home and auth pages; choice persists
- [x] Admin dark mode legible on dashboard, reports, users, stats, settings, telegram, security, categories, dedicated maps

**Sprint B (hardening) — verified 2026-11-12:**
- [x] **B.10 CSRF** — POST without token → `403`; with token → `303`; all 21 admin forms carry it
- [x] **B.11 IP rate limit** — 10 failed logins → `429` even with the correct password
- [x] **B.12 Upload re-encode** — 3000×2000 JPEG in → 1600×1066 JPEG out, EXIF stripped
- [x] **B.13 Categories UI** — `/admin/categories` create / edit / delete; duplicate slug refused; delete blocked while reports reference it
- [ ] **Deploy** — deferred on purpose (Windows dev)

**Sprint C.15 (citizen report form) — verified 2026-11-12:**
- [x] `/lapor` renders with map picker, honeypot, CSRF token
- [x] Valid submit → `303` → stored as `belum_diverifikasi`, **not** on `/api/map`
- [x] Admin queue shows reporter name/contact + Setujui/Tolak; sidebar badge counts pending
- [x] Approve → `diverifikasi` → appears on `/api/map` (+SSE bump); Reject → row + photo deleted
- [x] Honeypot fill → silent accept, no row written, `LAPOR_HONEYPOT` audit
- [x] 5 stored submissions/hour/IP → 6th returns `429` with a friendly page
- [x] Invalid submit → `400` with per-field errors and values preserved
- [x] Pending excluded from home stats, recent reports, category counts

**Sprint C.19 (clustering + live polish) — verified 2026-11-12 (headless Chrome):**
- [x] Reports cluster; bubble colour follows the most urgent member; sizes grow with count
- [x] Facilities cluster separately (blue)
- [x] Zoom ≥ 15 → reports uncluster, zoom ≥ 16 → facilities uncluster
- [x] SSE create → counter +1, toast `+N laporan baru`, pulse on visible marker, `lastUpdated` resets
- [x] Live indicator states + reconnect backoff; no console errors
- [x] Cluster plugin missing → falls back to plain markers (no map breakage)

**Sprint C.20 (citizen accounts) — verified 2026-11-12:**
- [x] Anonymous `/lapor` and `/admin` → `303` to `/masuk?next=...`
- [x] `/daftar` creates a `warga`; posting `role=superadmin` is ignored
- [x] Citizen can report; citizen on `/admin` → `303` to `/`
- [x] Staff login lands on `/admin`; citizen login lands on `/lapor`
- [x] `next=//evil`, `/\evil`, `https://evil` ignored; citizen `next=/admin` → `/lapor`
- [x] Suspend / delete / demote take effect on the next request
- [x] Submission records `created_by` and prefills `reporter_name`
- [x] Logout is POST + CSRF; legacy `GET /admin/logout` still works

Extra checks that must pass:
```powershell
python tests\run_all.py             # go test + JS polygon + all HTTP suites
go vet ./...
```

`run_all.py` copies `data/kukar.db` to a temp file and serves it on port 8099, so it
never touches the dev server or the real data.

---

## 11. Prompt to paste in a new chat

```
Continue Komodos Go rewrite.
Read kcdplan.md first (rev 22), then plan.md.
Repo: <repo-root> | Legacy PHP: <legacy-php-dir>
Stack: Go + Chi + SQLite + Leaflet. Realtime: SSE. Tiles: OSM+Esri.
Admin: admin / Admin123!
ENV: Windows dev box, http://127.0.0.1:8080. NO Linux/VPS work — deployment is
     explicitly deferred until the user asks for it.
DONE: Sprint A · A.5.0 drawer · A.5.1 wilayah polygons · A.5.2 special areas
      (/gang Geng, /risk Risiko, /eco Ekonomi — key stays "eco", /ekonomi 301s)
      Sprint B: CSRF (router-wide), IP login rate limit, upload re-encode,
      categories admin CRUD (/admin/categories).
      Sprint C.15: public /lapor form, moderated (pending hidden from public),
      admin approve/reject queue + sidebar badge.
      Sprint C.19: marker clustering (status-coloured), new-report toast + pulse,
      debounced/aborted refetch, live indicator + reconnect backoff.
      Sprint C.16: Telegram bot ingest — webhook-only, secret header (constant-time),
      chat allowlist, update_id replay guard, per-chat quota, photo re-encode.
      The bot CANNOT publish: everything lands as belum_diverifikasi and needs
      admin approval. Token+secret are env-only; policy lives in /admin/telegram.
      Sprint C.20: citizen accounts. /lapor requires a login; /daftar self-registers
      username+password; roles warga/admin/superadmin; RequireStaff (not "logged in")
      guards /admin; sessions re-read the DB every request. Migration 007 rebuilt
      the users table — read the C.20 notes before touching it.
      Sprint C.21: self-registration closed; dashboard roles mod/intel/responder/media
      (migration 008); superadmin user management with role tabs/badges.
      Sprint C.22/C.22b: slate/ink theme, hero figure home/about, /daftar Latin
      passphrase ceremony (models.Passphrases, phrase rotates on failed POST —
      always re-GET before retry), tour.js, night mode (localStorage kcd-theme).
      Sprint C.23: /daftar gate via settings.registration_open (absent=open,
      superadmin toggles in Kelola Pengguna); /profil avatar+bio (migration 009);
      custom SVG sprite web/static/img/kcd-icons.svg (22 icons) via kcdIcon
      template func — marker-icon attempt in Leaflet divIcon with <use> rendered
      BLANK and was reverted (d622984); /admin/stats CSS bar charts; /admin/security
      audit log (CreatedAt is time.Time — format inline, formatDT takes a string);
      categories migrated to sprite (migration 010); run_all resets
      registration_open in the test DB copy.
      Sprint C.24: /lapor redesign — 4 numbered sections, emergency-first notice,
      GPS pending/error/timeout states (kcd-locating), manual↔pin coordinate sync
      (zero-safe), friendly moderation copy; Part 6 map polish verified complete.
      Sprint A.6: dedicated thematic maps — migration 011, admin CRUD at
      /admin/dedicated-maps, public /peta + /peta/{slug}. They are FILTER PRESETS
      over existing reports/facilities, not duplicated records. Marker colour/icon
      are server-validated (25eafec) after an audit found stored XSS.
      Sprint A.7: minimal-change visual pass. Home keeps its layout — only the hero
      image (web/static/img/hero-duty.jpg) and heading "Jaga yang penting bersama."
      changed. /masuk + /daftar share an auth shell with the same hero (no Leaflet,
      lazy image). /daftar with registration_open=0 now renders a closed notice
      (200), NOT a redirect. Latin phrase comes from models.Passphrases and is
      reused from the session so it does not reshuffle per request.
      Admin dark mode was rewritten (not patched): stat cards, tables, filter bars,
      sidebar, navbar, forms, alerts, badges, charts all covered; color-scheme dark.
NEXT: user chooses Mapbox BYOK (C.18, needs an API key), FB/IG implementation
      (strategy in SOCIAL-STRATEGY.md), Argon design pass, or deployment.
      Part 5 /lapor and Part 6 map polish are DONE. Part 7 special areas,
      Part 9 final QA, Sprint A.6 and Sprint A.7 are DONE.
      Parts 0–4 are DONE: baseline/audit, blockers, tokens, public shell, public pages.
      Redesign: slate/ink on off-white, Host Grotesk, live home map preview,
      map-first mobile filters, desktop sidebar, modern markers, real-browser QA.
      All 14+ admin pages use a responsive modern shell with Statistik + Keamanan,
      and a complete dark theme (do not reintroduce partial overrides).
      `DESIGN-ARGON.md` is the earlier direction brief.
Rules: never inline a Go string into <script> (use jsVal / geoJSONJS).
       CSRF field must be {{$.CSRFToken}} inside {{range}} blocks.
       store.Slugify("") returns "zone-<unix>" — pass the name, not "".
       "belum_diverifikasi" is unpublished: exclude it from every public query.
       /telegram/webhook is the only CSRF-exempt path; it authenticates by secret.
       Social sources NEVER auto-publish — moderation gate applies to every one.
       A citizen is authenticated but NOT staff: use RequireStaff for /admin.
       Never DROP TABLE users casually — reports.created_by is ON DELETE SET NULL.
       Admin dark overrides must out-specify the light rule; !important needs !important.
       /daftar with registration_open=0 is a 200 page, not a redirect.
       Auth pages must not load Leaflet; hero image is lazy and ~150KB.
Tests: python tests\run_all.py (isolated DB copy on :8099; also runs go test).
Back up data\kukar.db before migrations.
```

---

## 12. One-liner summary

**Sprint A + A.5 + A.6 + A.7 complete; Sprint B hardening done; Sprint C.15–C.24 complete. Modern public/admin UI (incl. Statistik + Keamanan), map reliability, Part 5 `/lapor` redesign, Part 6 map polish, Part 7, Part 9 final QA, admin-managed dedicated thematic maps (`/peta`), the hero/auth refresh, and a complete admin dark theme are all DONE — Go/vet/tests + HTTP suites + 26 polygon tests pass. `/` keeps its original layout with only the new hero image and “Jaga yang penting bersama.” heading; `/masuk` + `/daftar` share a lightweight auth hero; closed registration renders a notice instead of redirecting. Custom SVG icon sprite covers categories and special areas; categories live in migration 010, dedicated maps in 011. Remaining open: Mapbox BYOK (needs an API key), FB/IG implementation, Argon design pass, Linux deploy (deferred). Gotcha learned: `<use>` sprite icons render blank inside Leaflet divIcon — use inline SVG if retrying; and dark-mode overrides must out-specify light rules (including `!important`). Still Windows dev — deployment deferred.**
