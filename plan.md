# Komodos UI/UX Improvement Plan

> **For Hermes:** Execute task-by-task. Keep each part small, testable, and visually reviewed before continuing.

**Goal:** Fix verified front-end defects first, then turn KCD into a clear, trustworthy, mobile-first public-service interface without changing its Go/Leaflet architecture or moderation behavior.

**Architecture:** Keep Go templates, Bootstrap 5, plain CSS, and ES5 JavaScript. Centralize visual tokens and shared UI rules in `web/static/css/app.css`, reuse the public navigation, and adapt only the useful Taste Skill workflow—copy-first planning, one design system, real-product content, browser checks, copy/performance checks, and a finish gate. Do not import Taste's landing-page kit or add a build system.

**Tech Stack:** Go `html/template`, Bootstrap 5.3, Bootstrap Icons, Leaflet, plain CSS/JS, existing Go/Python/Node tests, headless Chrome, selected Taste Skill scripts.

**Progress:** Parts 0–4, modern public/admin pages, public-map reliability, Part 7 special areas, Part 9 final accessibility/performance/keyboard QA, and Sprint A.6 dedicated thematic maps are complete. `/lapor` remains postponed by user request. Full build, vet, Go, JS, HTTP, accessibility, and browser suites pass. Dedicated maps currently configure lightweight views over existing reports/facilities; manually curated polygon/location layers remain a later extension.

---

## 1. Current context and locked decisions

- Repository: `<repo-root>`.
- Read `kcdplan.md` and `DESIGN-ARGON.md` before implementation.
- Product type: **operational civic web application**, not a marketing landing page.
- Direction: **calm civic utility**—legible, restrained, fast, trustworthy.
- Primary citizen actions: **Lihat Peta**, **Lapor Kejadian**, **Kontak Darurat**.
- Primary staff actions: moderate pending reports, maintain operational data, inspect map geometry.
- Mobile 390px is the primary public target; also check 320px overflow.
- No Tailwind, React, npm project, SCSS, new backend framework, schema work, deployment, Mapbox, or feature expansion.
- Preserve `RequireStaff`, CSRF, pending-report privacy, Telegram behavior, SSE, clustering fallback, and all existing routes/JSON shapes.
- HTML is embedded: rebuild after template edits. Static CSS/JS needs only a browser refresh.
- Never inline unquoted Go strings into JavaScript; continue using `jsVal` and `geoJSONJS`.
- Do not perform Git mutations unless the user explicitly approves them.

## 2. Taste Skill: adapt selectively, not wholesale

Source reviewed: `Leonxlnx/taste-skill`, `design-taste-frontend` v2.5.1.

| Adopt | How KCD uses it |
|---|---|
| Brief before styling | Lock audience, top tasks, facts, copy, and real data before CSS. |
| Copy first | Rewrite citizen copy in plain Indonesian before page decoration. |
| One system | One token layer, button family, card family, radius scale, typography scale, and status palette. |
| Real product UI | Use real report cards, map, facility data, and moderation screens—no generic dashboard mockups or stock disaster photos. |
| Equal content edges | Shared container/grid rules and no unexplained offsets. |
| Quiet interaction | Visible hover/focus/pressed states; no decorative motion. |
| Real-browser finish gate | Check served pages at 1440, 1024, 820/768, 390, and 320px. |
| Copy lint, consistency, screenshots, performance | Run relevant scripts where they work on Go-rendered pages; record false positives rather than weakening checks. |
| Three focused fix rounds | Fix blockers, rerun, then stop when functional and visual gates pass. |

**Explicitly reject as unsuitable:** one-section-per-screen landing pages, mandatory hero entrance on every page, “dealt moments,” shaders/WebGL, stock-photo quotas, random palette/layout dealing, animated marketing cards, and the prohibition on useful captions. KCD should be compact and operational, not an award-site concept.

During execution, keep Taste tooling and generated audit artifacts isolated under `.taste-skill/` (or an approved temp directory). Do not copy its `assets/starter.html` into this application.

---

## 3. Verified issue inventory and priority

### P0 — fix before visual work

1. **Citizen report coordinates are outside the submitted form.**
   - `internal/web/templates/page_lapor.html:37-108,127-130`
   - The form closes before `latitude` and `longitude`; normal browser submission can lose the selected pin.
2. **Editing a report silently erases saved reference/image links.**
   - `internal/web/templates/admin/page_admin_report_form.html:58-60`
   - `internal/handlers/admin_crud.go:159-170,234-238`
   - Inputs are always empty and saving rebuilds both JSON arrays from them.

### P1 — high-impact UX and correctness

- Hidden required GeoJSON control blocks special-area validation: `page_admin_special_areas.html:81`.
- `status=selesai` conflicts with unchecked `show_completed`: `map.html:83-102`.
- Pending reports have no **Periksa/Edit** action before approval: `page_admin_reports.html:45-62`.
- Most form labels are not associated with controls across public/admin templates.
- Public map filters push the actual map below the mobile viewport: `map.html:15-17,66-129`.
- Admin sidebar becomes a full menu wall before content on mobile: `partials.html:43-75`, `app.css:40-42`.
- Duplicate map navbar omits Lapor/Darurat and can overflow: `map.html:44-64`.
- Errors auto-dismiss after five seconds: `main.js:1-7`.
- Manual coordinate edits do not move the picker pin; valid zero is treated as missing: `main.js:10-26`.
- SSE state can be overwritten by a successful fetch, disabling fallback polling: `map.js:346-371,427-473`.
- Invalid marker coordinates can abort the entire map render: `map.js:263-313`.
- Raw GeoJSON can leave the drawing and submitted value inconsistent: `polygon-draw.js:340-409`.
- Polygon vertex visuals are double-offset and too small for touch: `polygon-draw.js:188-219`, `app.css:29-36`.
- Short replacement passwords are silently ignored while success is shown: `admin_crud.go:559-588`, `page_admin_users.html:66`.
- Admin validation redirects discard submitted form work: `admin_crud.go:142-179` and similar save handlers.

### P2 — design, consistency, and polish

- Only 42 lines of custom CSS; ad-hoc inline styles and several competing reds/radii/shadows.
- Public pages lack consistent `<main>`, one `<h1>`, skip links, `aria-current`, and active navigation states.
- Arbitrary category colors can make badge text unreadable.
- Incident photo uses empty alt text: `page_report.html:11`.
- Map toast overlaps controls; mobile map height is fixed at 620px.
- Geolocation creates repeated markers and has no pending/error state.
- Map error handling is only a small status label; special-area map errors are swallowed.
- OSM attribution is missing in `main.js`, `polygon-draw.js`, report/facility maps.
- Leaflet loads on pages that do not use maps: `partials.html:84,90`.
- Facility list phone numbers are not `tel:` links.
- Homepage buttons lack wrapping gaps.
- Donation empty state exposes admin wording.
- Reporting warning is unnecessarily punitive.
- Special-area “Lihat di peta” does not focus the selected area.
- Pagination is unbounded, not URL-encoded, and lacks current-page semantics.
- Telegram displays duplicate flash output.
- Region detection logic is duplicated in report/facility forms and hides fetch failures.

---

## Part 0 — Baseline, brief, and regression safety

**Objective:** Establish a reproducible before-state and prevent visual work from hiding functional regressions.

**Files:**
- Create during execution: `.taste-skill/brief.md`, `.taste-skill/screenshots/before/*`, `.taste-skill/audit/*`.
- Modify only if needed: `tests/smoke.py`, `tests/README.md`.

**Steps:**
1. Run `go build ./...`, `go vet ./...`, and `python tests\run_all.py`; save results.
2. Record the brief: civic emergency map, Indonesian audience, three citizen tasks, staff moderation tasks, real current data, no invented statistics or contacts.
3. Capture desktop 1440×900 and mobile 390×844 screenshots for `/`, `/map`, `/masuk`, `/daftar`, `/lapor`, `/facilities`, `/emergency`, `/gang`, a report detail, `/admin`, `/admin/reports`, and `/admin/users`.
4. Add 1024/768 screenshots for map and admin; add a 320px overflow check.
5. Record console errors, failed requests, horizontal overflow, controls below 44px, and inaccessible form names.
6. Run Taste `consistency.mjs`, `copy-lint.mjs`, and `perf.mjs` only where applicable to served dynamic pages. Store raw output; classify landing-page-only findings as not applicable with reasons.

**Acceptance:** baseline tests and screenshots exist, and every later part can compare against the same routes.

---

## Part 1 — Fix blockers and data-loss bugs first

### Task 1.1: Make `/lapor` submit the selected pin

**Files:** `page_lapor.html`, `tests/test_citizen_auth.py` or a focused new HTTP/browser regression test.

**Steps:**
1. Add `id="laporForm"` to the form and `form="laporForm"` to both coordinate inputs, or move the inputs into the form without changing layout.
2. Give both inputs labels and appropriate numeric attributes (`type="number"`, `step="any"`, valid ranges).
3. Test a real rendered form submission after changing the coordinate inputs, not only a handcrafted POST.
4. Verify the stored report has the submitted coordinates and remains pending/invisible publicly.

**Expected:** no more “Tandai lokasi kejadian” after a valid pin selection.

### Task 1.2: Preserve report reference/image links on edit

**Files:** `internal/handlers/admin_crud.go`, `page_admin_report_form.html`, handler tests.

**Steps:**
1. Decode existing `ReferenceLinks` and `ImageLinks` into template data on GET.
2. Populate existing values into their respective URL inputs; add the missing image-link inputs if the model supports them.
3. On save, preserve existing entries when the corresponding fields are absent; allow intentional clearing through explicit empty submitted fields.
4. Add a regression test with multiple existing URLs, edit only the title, and assert both arrays remain unchanged.
5. Verify invalid edit submissions do not erase the arrays.

### Task 1.3: Fix hidden GeoJSON validation

**Files:** `page_admin_special_areas.html`, `web/static/js/polygon-draw.js`, `tests/polygon-draw.test.js`.

**Steps:**
1. Remove native `required` from the `d-none` textarea.
2. Keep `KCDPolygonDraw` as the geometry validator and replace alert-only feedback with an inline, focusable error associated with the map/raw editor.
3. Test empty geometry, incomplete outer ring, incomplete hole, valid polygon, and raw invalid JSON.

### Task 1.4: Reject invalid replacement passwords honestly

**Files:** `internal/handlers/admin_crud.go`, `page_admin_users.html`, relevant HTTP tests.

**Steps:**
1. Treat nonempty passwords shorter than 8 or longer than 72 bytes as validation errors.
2. Add `minlength="8"`, `maxlength="72"`, `autocomplete="new-password"`, associated label, and help text.
3. Assert no success flash or account update occurs for an invalid nonempty password.

**Gate:** all P0/P1 data-loss/form tests pass before any restyling.

---

## Part 2 — One design foundation

**Objective:** Replace ad-hoc Bootstrap styling with a small, maintainable KCD system while keeping the current layout recognizable.

**Files:** `web/static/css/app.css`, `internal/web/templates/partials.html`, `internal/web/templates/map.html`, `internal/web/templates.go`, `web/static/js/map.js`.

**Steps:**
1. Add role-based tokens for ink, muted text, background, surface, border, accent, focus, four statuses, spacing, radii, shadows, container width, and navbar height.
2. Use system font stack initially (`system-ui`, `Segoe UI`, Roboto, sans-serif). Do not add a render-blocking webfont unless measurements show a clear benefit; self-host if a branded font is later required.
3. Body text 16px minimum on public pages; line-height 1.55–1.6; small text only for genuinely secondary metadata.
4. Use cool off-white page background, white surfaces, navy for authority/navigation, and one red accent for primary actions—not decoration.
5. Make `berlangsung` orange, `diverifikasi` blue, `selesai` green, `belum_diverifikasi` neutral; define CSS classes consumed by badges, markers, and clusters.
6. Limit radii to inputs/buttons 10px, cards 14px, pills round; two shadows only.
7. Define shared button, form, card, alert, badge, table, empty-state, focus-visible, and reduced-motion rules.
8. Replace arbitrary colored badge backgrounds with neutral badges plus a colored dot/icon, or calculate contrast-safe foregrounds. Prefer the simple neutral-badge approach.
9. Move map inline CSS into `app.css`; remove page-level gradient rules from login/register/lapor as those pages are converted.
10. Split Leaflet assets from `head_common`/`foot_common` into `head_map`/`foot_map`; load them only on map pages.

**Acceptance:** no visual regression at baseline widths; no hard-coded status hex values remain in JS/templates; keyboard focus is clearly visible; reduced-motion disables pulse/toast transitions.

---

## Part 3 — Shared public shell and feedback

**Files:** `partials.html`, `map.html`, `web/static/js/main.js`, `app.css`, public templates.

**Steps:**
1. Reuse `nav_public` on `/map`; remove the duplicate map navbar and keep map height driven by the actual shell.
2. Keep primary navigation lean: Beranda, Peta, Lapor, Darurat, Fasilitas; place Geng/Risiko/Ekonomi/Tentang/Donasi under a labelled “Informasi” menu if needed.
3. Preserve visible Lapor and Darurat actions on mobile; ensure the toggler has a name, `aria-controls`, and `aria-expanded`.
4. Add consistent `.active` and `aria-current="page"` for all destinations.
5. Add a skip link and `<main id="konten">` to every public page; one descriptive `<h1>` per page.
6. Keep error alerts until dismissed. Success alerts may remain visible or dismiss only after a long pause that stops on hover/focus.
7. Use `role="alert"` for errors and restrained `role="status"` for success; label close buttons.
8. Add a compact shared footer with links to emergency, about, donation, and reporting—not a marketing footer.
9. Remove the duplicate Telegram-local flash and use the shared alert component.

**Acceptance:** identical auth state on all pages, no mobile nav overflow at 320/390px, all routes reachable by keyboard, errors never vanish automatically.

---

## Part 4 — Public pages, page by page

### 4.1 Beranda

**File:** `page_home.html`.

- Hero: one clear H1, one sentence explaining live monitored conditions in Kutai Kartanegara, maximum two primary actions (**Lihat Peta**, **Lapor Kejadian**); emergency remains a visible text/secondary action.
- Use real product content: recent incidents and category summary; no stock hero image or fake dashboard.
- Reduce four equal-weight statistic cards to a compact summary strip; prioritize active/today counts over total lifetime count.
- Make recent cards show category, plain status, location, time, title, and a clear detail link with consistent metadata alignment.
- Rename category count display if it currently exposes `SortOrder` as a count; verify data semantics before presentation.
- Add `d-flex flex-wrap gap-2` for actions and full-width primary actions at 390px.
- Design useful empty states with next actions rather than large blank cards.

### 4.2 Report and facility details/directories

**Files:** `page_report.html`, `page_facility.html`, `page_facilities.html`, `page_emergency.html`.

- Establish clear detail hierarchy: title → status/category/region → time/location → description → evidence → map.
- Use contextual incident photo alt text.
- Make phone numbers `tel:` links in list, detail, and map popup where safe.
- Use definition-list-style metadata rather than scattered badges.
- Add OSM attribution to every mini-map.
- Emergency page: prioritize callable numbers and clear service names; ensure 44px targets.

### 4.3 About and Donasi

**Files:** `page_about.html`, `page_donasi.html`.

- Constrain prose measure to about 72 characters.
- Replace “Admin dapat mengedit...” with citizen-facing empty copy: “Informasi donasi belum tersedia.”
- Keep CMS-safe HTML behavior unchanged.

### 4.4 Login and registration

**Files:** `page_login.html`, `page_register.html`.

- Replace full-screen gradient with calm page background and a simple authority header/card.
- Add proper H1s and explain account purpose without admin jargon.
- Preserve `next`, autocomplete, throttling, and validation behavior.
- Keep forms compact, labels/errors visible, and return links easy to find.

**Acceptance:** every public page has one H1/main landmark, no orphaned wrapped buttons, readable 390px layout, and no public-facing internal administration copy.

---

## Part 5 — `/lapor`: highest-value citizen workflow

**Files:** `page_lapor.html`, `web/static/js/main.js`, `app.css`.

**Steps:**
1. Organize into short sections: **Kejadian**, **Lokasi**, **Kontak opsional**, **Tinjau dan kirim**; do not add a fragile multi-step wizard.
2. On desktop use a two-column form/map layout; on mobile place essential incident fields first and keep the map picker usable without excessive scrolling.
3. Associate every label/error/help element using `for`, `aria-describedby`, and `aria-invalid` where appropriate.
4. Replace placeholder-only reporter fields and lat/lng with visible labels.
5. Synchronize manual coordinate edits back to marker/map; validate finite ranges and do not use truthiness for zero.
6. Add one reusable geolocation pending state, timeout, permission/unavailable/timeout messages, and restore button state in all callbacks.
7. Expose satellite state with `aria-pressed`; add OSM attribution.
8. Lead the notice with emergency guidance; replace punitive spam wording with “Kirim informasi yang sebenarnya. Laporan diperiksa sebelum dipublikasikan.”
9. Preserve input values and photo error messaging after server validation; never attempt to repopulate file inputs.
10. After success, clearly state moderation status and provide safe next actions.

**Acceptance:** complete keyboard submission, selected/manual/GPS coordinates always agree, 390px form works without horizontal scrolling, and moderation expectations are clear.

---

## Part 6 — Public map: function first, then chrome and markers

**Files:** `map.html`, `web/static/js/map.js`, `app.css`, focused JS tests if added.

### 6.1 Reliability

1. Track `sseConnected` separately from fetch state; do not derive polling from localized DOM text.
2. Use `window.MAP_POLL_SECONDS` for fallback or remove the unused setting deliberately.
3. Add request generation checks so stale responses cannot overwrite newer filters even without `AbortController`.
4. Check `response.ok`; preserve last good data on failure and show a visible **Coba lagi** action.
5. Validate finite lat/lng before creating every report/facility marker; skip bad records and count rendered reports accurately.
6. Resolve `status=selesai` versus `show_completed` automatically and explain the dependency.
7. Add empty-result copy that distinguishes no matches from hidden layers.

### 6.2 Mobile layout and controls

1. Put map inside a dedicated map-stage container; use `100dvh` with `100vh` fallback and avoid a universal fixed 620px height.
2. On mobile show the map in the initial viewport with a 44px **Filter peta** button opening a collapse/offcanvas panel.
3. Keep result count and active-filter summary visible; provide Reset.
4. Associate all select/date labels and name the map region and locate button.
5. Move toast to bottom-safe space away from Leaflet controls and filter UI.
6. Rename “Satelit Live” to “Satelit.”

### 6.3 Markers, popups, and geolocation

1. Replace generic discs with consistent inline SVG category symbols while keeping `L.divIcon` sizes/anchors synchronized.
2. Report marker target 36–44px; facilities visually distinct; cluster sizes remain 36/46/56.
3. Keep cluster fallback and zoom 15/16 behavior unchanged.
4. Add marker `title`/`alt` using report/facility names.
5. Simplify popups: title, status/category, location/time, short description, one detail action; use safe contrast.
6. Reuse one user-location marker and add pending/error/timeout states.
7. Announce connection/result changes politely; do not make the ticking timestamp live.

**Acceptance:** SSE reconnect/fallback works, invalid API records cannot blank the map, clustering/pulse still work, mobile map is immediately visible, no console errors, and controls remain usable at 320/390px.

---

## Part 7 — Geng, Risiko, Ekonomi pages

**Files:** `page_special_list.html`, `page_special_detail.html`, optionally `map.js` for selected-area deep links.

**Steps:**
1. Create one shared visual pattern with type-specific color/icon only; do not invent three unrelated themes.
2. List: clear H1/tagline, map first on desktop, concise linked area cards, useful empty state.
3. On mobile let users choose cards/map without an oversized map blocking all content.
4. Check `response.ok` and show map load failure with retry instead of swallowing errors.
5. Detail: readable body measure, meaningful photo alt, report count, updated date, and map.
6. Make **Lihat di peta** enable the relevant layer and fit the selected area through a query parameter; if not implemented, rename it **Buka peta umum**.
7. Add `aria-current` to breadcrumbs and preserve safe `jsVal`/`geoJSONJS` usage.

---

## Part 8 — Admin workflow and responsive UI

**Files:** `partials.html`, all `internal/web/templates/admin/*.html`, `admin_crud.go` only where form preservation/validation is required, `main.js`, `app.css`.

### 8.1 Shell and navigation

- Desktop: sticky sidebar with explicit top offset, bounded height, independent scrolling, clear active section, and pending badge.
- Mobile: compact top bar with labelled menu button and offcanvas sidebar; do not render 13 links before every page’s content.
- Keep role-based menu visibility and authentication unchanged.

### 8.2 Moderation queue

- Add **Periksa** to pending rows, opening full report details/photo/pin before approval.
- Keep Setujui/Tolak actions but prevent accidental rejection through confirmation.
- Show pending as a clear queue, not only yellow table rows.
- Add result totals, active-filter summary, and clear-filter action.

### 8.3 Forms

- Add stable IDs and associated labels to every control; remove placeholder-only forms.
- Preserve submitted values and selected options on validation errors; show field-level messages.
- Extract duplicated region detection into `main.js`; handle non-2xx/network failures and restore button labels consistently.
- Keep map pickers and coordinate values synchronized through the shared helper.
- Use `type="url"`, `type="tel"`, password autocomplete, upload constraints, and explicit help text where appropriate.

### 8.4 Tables, filters, and pagination

- Tables remain dense on desktop; on mobile use deliberate horizontal scrolling or stacked cards, not accidental page overflow.
- Make scroll regions keyboard-focusable and named; action labels include the item name.
- URL-encode filter values through `querySet`; bound page links and add Previous/Next, `aria-label`, and `aria-current`.
- Allow rows/actions to wrap on narrow screens; use `min-width:0` and safe overflow wrapping.

### 8.5 Polygon editor

- Fix double-offset vertices and enlarge transparent hit areas to 32–44px while keeping visible dots small.
- Add `aria-live` drawing hints and `aria-pressed` satellite state.
- Validate raw GeoJSON before changing either drawing or hidden field; serialize only canonical accepted geometry.
- Reject unfinished outer rings even when geometry is optional; preserve previous valid state after invalid imports.
- Confirm destructive Clear or provide one-step undo.
- Show context-load failure rather than implying no overlaps.
- Keep raw GeoJSON available as the keyboard-accessible alternative and explain it plainly.

### 8.6 Settings, categories, users, Telegram

- Unify TTL semantics (`0`/empty) between category and settings forms.
- Add color/icon previews and contrast-safe category presentation.
- Fix password behavior from Part 1 and preserve user edits after validation errors.
- Remove duplicate Telegram flash and make filters/search consistent.

**Acceptance:** moderators can inspect before deciding, admin forms do not silently discard work, mobile navigation is compact, all controls have names, and polygon behavior matches submitted data.

---

## Part 9 — Final accessibility, performance, and Taste gate

**Steps:**
1. Run keyboard-only journeys: register, login, report, filter map, open detail, call facility, moderate report, edit geometry.
2. Verify skip link, heading order, landmarks, visible labels, alt text, focus visibility, `aria-current`, live regions, and dialog/offcanvas focus behavior.
3. Check text contrast ≥4.5:1 and large text/UI boundaries ≥3:1.
4. Check 44px touch targets and 320px horizontal overflow/collisions.
5. Verify `prefers-reduced-motion`; no content stays hidden when animation is disabled.
6. Confirm Leaflet/plugin assets load only where needed; review page weight with Taste `perf.mjs`.
7. Run Taste `copy-lint.mjs` on public copy and fix relevant warnings; do not remove necessary emergency terminology to satisfy a generic linter.
8. Run `consistency.mjs` and browser checks at 1440, 1024, 820/768, 390, and 320. Record landing-page-only false positives explicitly.
9. Capture after screenshots and compare against baseline. Perform at most three focused fix rounds, then report any remaining external-tool false positives.
10. Run the full project gates:

```powershell
go build ./...
go vet ./...
python tests\run_all.py
node tests\polygon-draw.test.js
```

**Final manual matrix:**

| Area | Desktop | 390px | Keyboard | Error/offline |
|---|---:|---:|---:|---:|
| Home/public content | ✓ | ✓ | ✓ | — |
| Login/register | ✓ | ✓ | ✓ | validation/throttle |
| Lapor | ✓ | ✓ | ✓ | invalid/GPS/upload |
| Public map | ✓ | ✓ | ✓ | API/SSE/plugin failure |
| Special areas | ✓ | ✓ | ✓ | API failure/empty |
| Admin moderation | ✓ | ✓ | ✓ | validation/reject |
| Polygon editor | ✓ | ✓ | raw editor | invalid/context failure |

---

## 10. Documentation and delivery

1. Update `kcdplan.md` revision/status with completed UI parts and any new watchouts.
2. Update `DESIGN-ARGON.md` status or mark it superseded by this Taste-adapted implementation, without rewriting historical decisions.
3. Update `README.md` only if asset loading, tests, or run instructions change.
4. Add reusable visual-check instructions to `tests/README.md` if new scripts/artifacts are retained.
5. Deliver a concise report: blocker fixes, page-by-page design changes, test results, browser matrix, remaining limitations, and paths to before/after screenshots.
6. Keep changes grouped into reviewable parts. Commit only with explicit user approval.

## Definition of done

- [ ] `/lapor` always submits the visible pin coordinates.
- [ ] Report links and other saved media metadata are not erased by unrelated edits.
- [ ] No invisible required control blocks form submission.
- [ ] Map SSE/fetch/filter/marker error paths are robust.
- [ ] One token system and one shared public navbar are used throughout.
- [ ] Public pages are readable and task-focused on 390px and 320px.
- [ ] Admin navigation, moderation, forms, tables, and polygon editor work on mobile.
- [ ] All visible controls have accessible names and visible focus; status is not color-only.
- [ ] No automatic error dismissal, generic stock visuals, decorative motion, or new build tooling.
- [ ] Go build/vet, full Python suites, and JS polygon tests pass.
- [ ] Before/after screenshots and relevant Taste checker/performance results are recorded.
