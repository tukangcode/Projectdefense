# Design pass — brief for Gemini 4 Argon

**Status: COMPLETE 2026-11-12. Modern public/admin UI and Part 9 final QA are done. `/lapor` remains postponed by user request. This document remains the earlier visual-direction and technical-constraints brief.**
**Direction: calm civic utility (decided 2026-11-12 — see §4.0).**
**Scope: visual only. No feature, schema, or handler changes.**

---

## 1. What "Argon" is — and a correction

Earlier revisions of `kcdplan.md` said "Argon/Gemini design pass", and this file's first
draft guessed that meant the *Argon Design System* (a Bootstrap 5 theme). That was wrong.

**Argon is a model: `gemini-4-argon`.** Google's flagship reasoning model, announced
2026-09-30, which is what will *do* the design work — not a visual style to install.

Verified facts that actually matter for this pass (Gemini API docs, updated 2026-10-30):

| Property | Value | Why it matters here |
|---|---|---|
| Model code | `gemini-4-argon` | |
| Context window | **1,048,576** unified (input + output) | The entire UI fits in one prompt: 28 templates + `app.css` + `map.js` ≈ 60 KB. Consistency across all pages can be judged at once instead of page by page |
| Max output | 65,536 default, up to 1,048,576 with long decode | A full restyled page fits in one response |
| Thinking | low / medium / high | Use **high** for the token layer and the map chrome; low is fine for mechanical page conversions |
| Inputs | text, image, video, audio, PDF | Screenshots can go in — before/after review is a real workflow |
| Outputs | **text only** | |
| **Image generation** | **Not supported** | Argon cannot produce mockup PNGs. It produces HTML/CSS; we render it with headless Chrome (§7). Plan around that, don't ask it for pictures |
| Computer use | Supported | Could drive Chrome for visual QA later; not needed for D0–D11 |
| Structured outputs | Supported | Useful for emitting a token table as JSON if we ever generate the CSS |

**What this changes about the plan:** almost nothing in the work itself. The inventory (§2),
constraints (§3), token layer (§4), order of work (§6) and verification (§7) are all
model-agnostic — they describe *this repo*, which is the part that actually bites. What
changes is §9: a model needs a target direction, so the one open question that must be
answered first is **what should it look like**, not what "Argon" means.

---

## 2. Current state (verified 2026-11-12)

### Styling surface

| File | Size | Role |
|---|---|---|
| `web/static/css/app.css` | **42 lines** | The only custom stylesheet. Two CSS variables and a few admin/sidebar rules |
| `web/static/js/map.js` | 19.6 KB | Map, markers, clusters, SSE, toast |
| `web/static/js/polygon-draw.js` | 16.5 KB | Shared polygon editor |
| `web/static/js/main.js` | 2.3 KB | Small shared helpers |

Everything else is Bootstrap 5.3.2 defaults from CDN. There is no design system — the app is
"Bootstrap with a dark navbar".

### Design tokens as they exist today

```css
--primary-color: #1a1a2e;   /* dark navy — sidebar, hero, login gradient */
--accent-color:  #e94560;   /* pink-red — sidebar active, borders */
```

Plus Bootstrap semantics, unchanged: `#dc3545` danger, `#ffc107` warning, `#0d6efd` primary,
`#198754` success, `#6c757d` secondary.

### The real problems (not just "not pretty")

1. **Two different reds.** The brand accent is `#e94560`, but status badges and map markers
   use Bootstrap's `#dc3545`. They sit next to each other on the same screen and look like a
   mistake. Either unify or assign them clearly different jobs.
2. **Type is `'Segoe UI', system-ui`** — on the Windows dev box it looks fine; on Android
   (where most citizens will actually open this) it falls back to Roboto and the whole page
   shifts. No webfont, so the design is not reproducible across devices.
3. **No spacing or radius scale.** Radii in use: `8px` (maps), `14px` (lapor hero), `16px`
   (login card), Bootstrap default `0.375rem` for cards/buttons. Shadows: four ad-hoc values.
4. **Icons are 100% Bootstrap Icons**, chosen ad-hoc. No size or colour convention.
5. **`/map` has its own navbar** (inline in `map.html`, compact for the full-height map) that
   duplicates `nav_public`. This already caused a real bug during C.20 — the map navbar kept
   showing "Admin" to citizens after the role split (fixed 2026-11-12). Any design pass must
   handle both navbars or unify them.
6. **Markers are CSS circles** (`.custom-marker`, 36px white disc with a 3px status border).
   They read as "dots", not as the category. A citizen cannot tell a flood from a fire without
   opening the popup.
7. **Login/register still look like an admin panel** — dark gradient, "Panel Administrator"
   copy was only just removed. They are now the front door for citizens.

### Pages to cover (28 templates)

**Public (13):** `page_home`, `map`, `page_report`, `page_facilities`, `page_facility`,
`page_emergency`, `page_about`, `page_donasi`, `page_special_list`, `page_special_detail`,
`page_lapor`, `page_login`, `page_register`
**Admin (14):** dash, reports, report_form, facilities, facility_form, categories, contacts,
regions, zones, special_areas, pages, users, settings, telegram
**Shared (1):** `partials.html` (nav_public, admin_sidebar, head_common, foot_common)

---

## 3. Non-negotiable rules for this pass

These exist because earlier work broke on them. Do not relearn them the hard way.

| Rule | Why |
|---|---|
| **Never inline a Go string into `<script>`** | Use `jsVal` / `geoJSONJS`. A bare Go string produced `var x = gang;` and killed the whole map IIFE |
| **HTML templates are embedded** → any `.html` edit needs `go build` | `web/static/*` is served from disk → CSS/JS changes need only a refresh |
| **CSRF field is `{{$.CSRFToken}}` inside `{{range}}`** | `.` is rebound inside a range; plain `.CSRFToken` renders empty and every form 403s |
| **Never break the cluster fallback** | If the markercluster CDN is missing, `makeCluster()` degrades to `L.layerGroup`. Design must never turn "no plugin" into "no map" |
| **Marker HTML lives in `map.js`, not in a template** | Sizing depends on `L.divIcon` `iconSize`; restyling means editing both markup and size together |
| **No build step, no npm** | Plain CSS + ES5. Keep it that way unless the user explicitly asks for a toolchain. This also means no SCSS, no Tailwind, no compiled theme |
| **`belum_diverifikasi` stays invisible** | Not a design concern, but a tempting one: never "preview" pending reports on the public map to make the map look fuller |

---

## 4. Token layer (the actual first commit)

### 4.0 Direction: calm civic utility (decided 2026-11-12)

One sentence: **KCD should read as a public service that has its act together** — calm,
legible, trustworthy. Not a startup dashboard, not a war room.

That sentence is the tie-breaker for every judgement call below. Concretely:

**Colour — restraint is the whole point**
- Navy `#1a1a2e` stays as the authority colour: sidebar, one hero anchor per page.
- Red `#e94560` is demoted to **actions only** — primary buttons, active nav, focus rings.
  Never decoration, never a status, never a second accent on the same screen.
- **One accent per screen.** If two things are shouting, one of them is wrong.
- Status colours stay distinct from the brand accent (that is the two-reds problem in §2.1)
  but get muted one step so they inform rather than alarm.
- Background: cool off-white, not pure white; surfaces are white cards on it.

**Type — built for a cheap Android phone on 3G**
- One webfont, one family, no pairing.
- Body **16px minimum**, line-height 1.55–1.6. Never 14px for body copy.
- No all-caps headings. Uppercase + letter-spacing only for table headers and stat labels.
- Max ~72 characters per line on public pages.

**Density — comfortable on public, compact on admin**
- Public pages: generous whitespace, one idea per card.
- Admin tables may be denser, but keep the same type scale — staff read this all day.
- Touch targets ≥ 44px. 390px is the *primary* target, not the fallback.

**Shape and elevation — two shadows, one radius family**
- Cards 14px, buttons and inputs 10px, pills fully round. No 4th radius.
- Two shadows only (`--kcd-shadow-sm`, `--kcd-shadow`). No glow, no coloured shadows.

**Motion — functional only**
- Allowed: the new-report pulse and the toast. They carry information.
- Banned: hover bounce, entrance animations, parallax.
- Wrap everything in `prefers-reduced-motion`.

**Copy — plain Indonesian, sentence case**
- No exclamation marks, no "Silakan ..." filler, no jargon from the admin panel leaking
  into citizen-facing text.

**Iconography**
- Bootstrap Icons only, one weight. `1rem` inline, `1.5rem` in stat tiles.
- In navigation, an icon always has a text label next to it.

**What this direction explicitly rejects** (the things a model will otherwise add because
they look "modern"):
- gradients behind content
- dark hero cards with light text on *every* page (one per page, maximum)
- red used as decoration
- walls of statistics
- two competing accent colours
- tiny grey text for anything a citizen actually needs to read

### 4.1 Tokens

One block at the top of `app.css`, then everything else references it. These are reasonable
defaults to start from — the design pass may replace the values, but it must keep the *shape*:
one variable per role, nothing hard-coded further down.

```css
:root{
  /* brand */
  --kcd-ink:        #1a1a2e;   /* keep: sidebar, hero */
  --kcd-ink-soft:   #16213e;   /* keep: gradient partner */
  --kcd-accent:     #e94560;   /* brand accent: actions, active nav */
  --kcd-accent-ink: #b8263c;   /* hover/pressed */

  /* status — deliberate, distinct from brand accent */
  --kcd-status-pending:  #6c757d;  /* belum_diverifikasi */
  --kcd-status-verified: #0d6efd;  /* diverifikasi */
  --kcd-status-ongoing:  #fd7e14;  /* berlangsung */
  --kcd-status-done:     #198754;  /* selesai */

  /* surfaces */
  --kcd-bg:       #f4f6fb;   /* page background, cooler than #f8f9fa */
  --kcd-surface:  #ffffff;
  --kcd-border:   #e6e9f0;

  /* type */
  --kcd-font: "Plus Jakarta Sans", "Segoe UI", system-ui, sans-serif;
  --kcd-fs-xs: .75rem;  --kcd-fs-sm: .875rem;  --kcd-fs-md: 1rem;
  --kcd-fs-lg: 1.125rem; --kcd-fs-xl: 1.375rem; --kcd-fs-2xl: 1.75rem;

  /* geometry */
  --kcd-radius-sm: 8px;  --kcd-radius: 14px;  --kcd-radius-lg: 20px;
  --kcd-shadow-sm: 0 1px 2px rgba(16,24,40,.06);
  --kcd-shadow:    0 4px 16px rgba(16,24,40,.08);
  --kcd-shadow-lg: 0 12px 32px rgba(16,24,40,.12);
  --kcd-space: 8px;   /* multiples of this everywhere */
}
```

**Decision needed:** `--kcd-status-ongoing: #fd7e14` replaces Bootstrap warning `#ffc107`
for "berlangsung". Yellow-on-white fails contrast for text; orange does not. Markers and
badges must both follow.

**Decision needed:** webfont. `Plus Jakarta Sans` (Indonesian-designed, fits the audience) via
Google Fonts is one extra CDN request. Alternative: ship a subset in
`web/static/fonts/` and drop the CDN — slower to set up, no third-party dependency, no FOIT.

---

## 5. Status colour must be defined once

Today the same four statuses are coloured in **four** places with values that can drift:

1. `internal/web/templates.go` → `statusBadge` maps status → Bootstrap colour name
2. `map.html` `<style>` → cluster colour vars
3. `map.js` → marker border colour
4. `page_home.html` → category colours from the database (different axis entirely)

The pass should end with **one** source of truth. Cleanest option that needs no rebuild:
emit the four colours as CSS variables in `head_common` from Go, and have `statusBadge` return
a class name (`kcd-status--ongoing`) instead of `warning`. Then CSS owns the colour.

---

## 6. Order of work

Each step ends with `python tests\run_all.py` green and one commit. Do not batch them — a
design pass that lands as one 2000-line commit cannot be reviewed or reverted.

| # | Step | Files | Risk |
|---|---|---|---|
| D0 | Token layer only, no visual change yet | `app.css` | none — verify nothing shifts |
| D1 | Type + surfaces + cards + buttons | `app.css`, `head_common` | low |
| D2 | Navbar (both) + footer + flash alerts | `partials.html`, `map.html` | medium — two navbars |
| D3 | Login + register (the citizen front door) | `page_login`, `page_register` | low |
| D4 | Beranda: hero, stat tiles, recent cards, category list | `page_home.html` | low |
| D5 | Map chrome: filter panel, legend, popup, toast, live dot | `map.html`, `map.js` | **high** |
| D6 | SVG category markers | `map.js`, `app.css` | **high** |
| D7 | Geng / Risiko / Ekonomi visual system | `page_special_list`, `page_special_detail` | low |
| D8 | Report + facility + emergency + about + donasi | 5 templates | low |
| D9 | Lapor form (multi-step feel, map picker) | `page_lapor.html` | medium |
| D10 | Admin: dashboard, tables, sidebar, forms | 14 templates + `app.css` | medium |
| D11 | A11y + mobile + print | all | low |

### Why D5/D6 are the risky ones

`map.js` builds marker and cluster DOM by hand and the whole live-update path (SSE, toast,
pulse, debounced refetch) hangs off those elements. Touching marker markup without keeping
`iconSize` in sync makes clusters drift from their anchor points. Change one thing, look at
the map, change the next.

**D6 approach:** keep `L.divIcon`, replace the CSS disc with an inline SVG per category, size
`36×36` (report) / `30×30` (facility) to match current `iconSize`. Cluster sizes stay
36/46/56. Verify: zoom 15/16 unclustering still works, pulse animation still fires on the
correct element, and removing the cluster CDN still yields a working map.

---

## 7. Verification method

No Playwright/Puppeteer is installed, and installing one for a visual pass is not worth it.
Use headless Chrome, already present:

```powershell
& "C:\Program Files\Google\Chrome\Application\chrome.exe" `
  --headless=new --disable-gpu --hide-scrollbars `
  --window-size=1440,900 `
  --screenshot="$env:TEMP\opencode\shot-home.png" `
  "http://127.0.0.1:8080/"
```

Screenshot set per step: `/`, `/map`, `/lapor`, `/masuk`, `/daftar`, `/report/{id}`,
`/facilities`, `/gang`, `/admin`, `/admin/reports`, `/admin/users` — desktop 1440 and mobile
390 wide. Keep the "before" set for the record.

Those PNGs are also the input format Argon accepts, so before/after review can be done by the
model rather than by eye — that is the main practical benefit of a multimodal model here.

Functional gates that must stay green after every step:

```powershell
go build ./... ; go vet ./... ; python tests\run_all.py
```

The HTTP suites assert marker/cluster markup indirectly through `/api/map` and the smoke test,
so a broken map will show up as a smoke failure, not just an ugly screenshot.

---

## 8. Explicitly out of scope

- No new pages, no new features, no schema changes.
- No framework migration (no Tailwind, no React, no build step).
- No change to `/api/map` JSON shape.
- No change to the moderation flow, the role model, or the Telegram console behaviour.
- Not Mapbox/Google basemap (that is C.18, needs an API key).
- Not deployment.

---

## 9. How to run the pass with Argon

Practical notes, so the session doesn't waste a turn rediscovering them.

**Pack the whole UI in one prompt.** 28 templates + `app.css` + `map.js` is roughly 60 KB,
which is nothing against 1M tokens. Judging consistency across all pages at once is the whole
point of using a model with that window — do not feed it one page at a time and hope the
results agree.

**Set thinking to high for D0 and D5/D6.** Those are the decisions that are expensive to
unwind. Low is fine for the mechanical template conversions in D8/D10.

**It cannot draw.** No image generation. Ask for CSS/SVG/HTML, then screenshot with headless
Chrome. Do not wait for a mockup that will never arrive.

**Feed it the constraints, not just the goal.** §3 is the part a model will otherwise violate
with total confidence — especially inlining Go strings into `<script>` and changing marker
markup without touching `iconSize`.

**Keep it on a short leash per step.** One step, one commit, one green test run. A frontier
model asked to "make the whole app look good" will produce a 2000-line diff nobody can review,
and the map is the one thing in this app that fails loudly and silently at the same time.

---

## 10. Open questions

**Answered:**

1. ~~**What should it look like?**~~ → **calm civic utility**, decided 2026-11-12. Full
   translation into rules in **§4.0**. This was the blocker; D0 is unblocked.
2. ~~**How is Argon run — API from this repo, or the user's own Gemini session?**~~ →
   **deferred.** Not needed until D0 actually starts; the plan does not depend on it.

**Still open (answerable during the pass, none of them block D0):**

3. **Keep the navy `#1a1a2e` + red `#e94560` brand**, or restyle the brand colours too?
   Proposed default per §4.0: keep both, demote red to actions only.
4. **Light default or dark default?** Current hero/sidebar are dark, content is light.
   Recommendation: light-first — and therefore **light map chrome too**. The filter panel is
   already a white card, so dark chrome would be extra work for no gain.
5. **Webfont: Google Fonts CDN, or self-hosted subset?** Affects offline use and the first
   paint on a slow connection — which matters, because the audience is mobile.
6. **Does the map get its own compact navbar, or reuse `nav_public`?** Unifying removes the
   duplication that caused the C.20 bug, but the map is full-height and a tall navbar eats
   vertical space on phones.
7. **Is the admin panel in scope, or public pages only?** 14 of 28 templates are admin. Public
   only halves the work and leaves staff on a plain UI.

---

## 11. Definition of done

- [ ] Every public page uses the token layer; no hard-coded hex outside `:root`
- [ ] Status colour defined once and consumed by badges, markers, and clusters
- [ ] One navbar component (or two that are provably in sync — including auth state)
- [ ] SVG markers per category, clustering and pulse still correct
- [ ] Mobile 390px checked on every public page
- [ ] Contrast ≥ 4.5:1 for body text, ≥ 3:1 for large text and UI borders
- [ ] `go build`, `go vet`, `python tests\run_all.py` all green
- [ ] Before/after screenshots stored for the record
- [ ] `kcdplan.md` rev bumped and this file marked DONE
