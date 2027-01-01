# Social Media Integration Strategy (Sprint C.17)

> **Status:** strategy only — nothing implemented yet. Written 2026-11-12.
> **Facts verified 2026-11-12** against Meta's developer docs (see §2, §3).
> **Applies to:** Facebook, Instagram (and, by extension, X/TikTok/news links).

The premise behind this sprint is right: most incident reports in Kutai Kartanegara
surface on Facebook groups and Instagram first, and on this website second. The
question is how to get them in. This document answers that honestly, including the
parts where the answer is "you can't, and here is what to do instead".

---

## 1. TL;DR

| Channel | Can we read it? | How | Effort | Risk |
|---|---|---|---|---|
| A citizen forwards a FB/IG **link** to our Telegram bot | **Yes** | already-shipped bot, ~30 lines | ½ day | none |
| Operator pastes links into `/admin/social` | **Yes** | new inbox page | 1–2 days | none |
| Show the **original post** next to a report | **Yes** | client-side `embed.js` | ½ day | none (view-only) |
| Our **own** Facebook Page (comments, mentions) | **Yes** | Graph webhooks | 1 day | none |
| **Other people's** public Pages | Only with App Review + business verification | Page Public Content Access | weeks–months | low |
| **Facebook Groups** (where the reports actually are) | **No** | — | — | — |
| Instagram hashtag feed | Only 30 hashtags / 7 days, business account | `ig_hashtag_search` | 1 day | low |
| Bulk scraping of public FB/IG | Technically yes | third-party scrapers | 1 day | **ToS violation + legal exposure** |

**Recommendation:** build the **link-first** path (rows 1–3). It is the only approach that
works today, carries no legal risk, and reuses code already in the repo. Treat API-based
reading as a later upgrade that needs institutional paperwork, not engineering.

---

## 2. Why "just pull the feed" does not exist any more

Every door to programmatic reading of third-party public content has been closed, in
sequence:

| When | What closed |
|---|---|
| 2015 | Graph API **v2.0** removed public post search (`/search?type=post`) |
| 2020 | Graph API **v8.0** required an app to be *installed inside* a group to read its feed, plus App Review |
| 2024-04-22 | **Groups API removed entirely** — `publish_to_groups` and `groups_access_member_info` are gone. No third-party app can read or post to a group. |
| 2024-08-14 | The old public social-data feed API shut down |
| 2024-12-04 | **Instagram Basic Display API shut down** — no more reading a personal IG account's media |
| 2026 | Only **Meta Content Library** remains for broad public-content access, and it is restricted to vetted academic / public-interest researchers |

The practical consequence: the Facebook groups where Kukar incidents get posted
("Info Seputar Kukar", "Lintas Tenggarong", the various kecamatan groups) are
**unreachable by any API**. Anything claiming otherwise is scraping.

---

## 3. What *is* officially allowed (verified 2026-11-12)

### 3.1 Our own Page — webhooks

If KCD operates a Facebook Page, we can subscribe to `feed`, `mention` and `comments`
events on **that Page only**. Free, official, no App Review for the Page's own admins.

This is higher-signal than it sounds: citizens *tag* or *comment on* the agency's posts
to report incidents. That traffic is ours and is fully readable.

### 3.2 Page Public Content Access (PPCA)

The one legitimate way to read **other** Pages' public posts.

> "The **Page Public Content Access** feature allows an app access to the Pages Search API
> and to read public data for Pages … Readable data includes business metadata, public
> comments and posts. The allowed usage for this feature is to analyze and/or display posts
> and engagement on Pages."
> — Meta, Page Public Content Access reference

Endpoints: `/page/feed`, `/page-post`, `/page-post/comments`.

Requirements, in Meta's own words: "requires successful completion of the **App Review**
process", "only available with **business verification**", and "you may also need to sign
additional contracts". Realistically weeks to months, and it is granted per-use-case.

Worth pursuing **only if** the agency wants to systematically watch a fixed list of Pages
(BPBD Kukar, Dishub, local news Pages). Not worth it for a pilot.

### 3.3 Instagram Graph API

Requires an Instagram **Business or Creator** account linked to a Facebook Page. Then:

- `ig_hashtag_search` — **max 30 unique hashtags per rolling 7 days** per account.
  That is the whole budget. Enough for `#kukarku`, `#tenggarong`, `#banjirkukar` and
  little else.
- `recent_media` / `top_media` per hashtag.
- Comments and mentions on **our own** media.

Not a firehose. Useful as a supplement, never as the primary source.

### 3.4 oEmbed — view-only, and that is legally load-bearing

Since **2026-06-15** the Meta oEmbed endpoints work **without an access token and without
App Review**:

```
GET https://graph.facebook.com/v25.0/instagram_oembed?url={post-url}
GET https://graph.facebook.com/v25.0/oembed_post?url={post-url}     # Facebook
GET https://graph.facebook.com/v25.0/oembed_page?url={page-url}
```

What it returns is deliberately thin: `version`, `provider_name`, `provider_url`,
`html` (the embed code), `width`, `type`. **No caption, no author, no timestamp.**

And the terms are explicit:

> "The Instagram oEmbed endpoint is **only** meant to be used for embedding Instagram
> content in websites and apps. It is not to be used for any other purpose. **Using
> metadata and page, post, or video content (or their derivations) from the endpoint for
> any purpose other than providing a front-end view … is strictly prohibited.** This
> prohibition encompasses consuming, manipulating, extracting, or persisting the metadata
> and content…"
> — Meta, Instagram oEmbed reference

So: **render the embed, never harvest from it.** This is why §4.3 renders client-side with
`embed.js` and stores nothing.

### 3.5 Meta Content Library

Broad public-content search exists, but access is limited to "vetted academic and
public-interest researchers". A regional disaster agency does not qualify. Ignore it.

---

## 4. The strategy: link-first, human-in-the-loop

Four layers, in build order. Each one stands alone; skipping a layer breaks nothing.

```
   volunteer sees a post  ──forward──►  Telegram bot  ──►  pending report + link   (S1)
   operator browses       ──paste────►  /admin/social ──►  pending report + link   (S2)
   anyone opens report    ──────────►  embedded original post (view only)          (S3)
   our Page gets comment  ──webhook──►  pending report + link                      (S4)
```

All four end in the same place: **`belum_diverifikasi`**. Nothing a social source produces
is ever published automatically. That rule is the entire safety model, and it is the same
rule the Telegram ingest already enforces.

### 4.1 S1 — Forward a link to the Telegram bot (build this first)

The bot already exists, is already hardened, and is already in front of volunteers.
Teaching it to recognise a URL is a ~30-line change and needs **no schema change**:
`reports.reference_links` already exists and is currently never rendered.

**Flow**

1. Volunteer sees "Kebakaran di Jl. Wolter Monginsidi" in a FB group.
2. Shares the post → Telegram → our bot.
3. Bot stores a pending report: `title` = first line of the forwarded caption,
   `description` = the rest, `reference_links` = the URL,
   `source` = `Facebook` / `Instagram` / `X` / `TikTok` derived from the host.
4. Admin opens the queue, sees the link, clicks through, verifies, approves.

**Code touchpoints**

| File | Change |
|---|---|
| `internal/handlers/telegram.go` → `telegramIngest` | scan text for `http(s)://` tokens; set `rep.ReferenceLinks`; derive `rep.Source` from the host; strip the URL out of the title line |
| `internal/web/templates/page_report.html` | render a "Sumber" block with the link (currently `Source` is shown, `ReferenceLinks` is not) |
| `internal/web/templates/admin/page_admin_report_form.html` | show/edit the link during moderation |

**Why this beats an API integration**

- Works today, for every group, including private ones (a human is already inside).
- No token, no App Review, no scraping, no ToS problem.
- The human is the filter — which is exactly the trust boundary we want.
- Scales with volunteers, not with API quotas.

The bottleneck in this domain is **human attention**, not data access. Optimise the
forward-to-map time, not the API coverage.

### 4.2 S2 — `/admin/social` paste inbox

For an operator doing a sweep ("nothing came in overnight, let me check the groups").

- Textarea, one URL per line, optional note per line.
- Normalise + dedupe (§6), insert into `social_links` (§5).
- Triage list: `new` → create report (`triaged`) or `ignored`.
- Bulk actions; keyboard-first.
- Optional: a bookmarklet (`javascript:location.href='http://kcd.local/admin/social?add='+encodeURIComponent(location.href)`) so a sweep is two clicks per post.

### 4.3 S3 — Embed the original post (view-only)

On `/report/{id}` and in the moderation drawer, if `reference_links` points at a
supported platform, render the official embed:

```html
<div id="kcd-embed" data-url="https://www.facebook.com/..."></div>
<script async src="https://www.instagram.com/embed.js"></script>
```

Instagram/Facebook `embed.js` scans the DOM and replaces the blockquote. No server-side
call, no extracted metadata, nothing persisted — which is precisely what §3.4 permits.
If the post is deleted or private, the embed renders an error card; the link stays as the
citation of record.

### 4.4 S4 — Owned Page webhooks (only if KCD has a Page)

Standard Meta webhook contract, same hardening pattern as the Telegram webhook:

| Concern | Handling |
|---|---|
| Verification | `GET /webhooks/facebook` → echo `hub.challenge` when `hub.verify_token` matches env |
| Authenticity | `X-Hub-Signature-256: sha256=<hex>` — HMAC-SHA256 of the **raw** body with `FB_APP_SECRET`, constant-time compare |
| Replay | dedupe on `entry[].id` + `changes[].value.post_id` |
| Scope | `feed`, `mention` fields on our Page only |
| Body cap | 1MB, same as Telegram |
| Output | `belum_diverifikasi` + link |

### 4.5 S5 — Third-party monitor (optional, best-effort)

If the agency wants automated coverage of specific public Pages, a TinyFish monitor or an
Apify actor can watch them and POST candidates to us. This is where the ToS risk lives, so
it must be explicitly opt-in and clearly labelled.

```
POST /api/social/ingest
X-KCD-Social-Token: <SOCIAL_INGEST_TOKEN>

{ "platform":"facebook", "url":"https://facebook.com/...",
  "author":"...", "posted_at":"2026-11-12T08:00:00+08:00",
  "text":"...", "external_id":"123_456" }
```

Same rules as Telegram: constant-time token, body cap, dedupe, per-source quota,
**always `belum_diverifikasi`**, and `source = "FB Monitor"` so a moderator can weight it.

---

## 5. Data model (migration `007_social_links.sql`, when S2 starts)

S1 needs **no migration**. S2 needs one table:

```sql
CREATE TABLE IF NOT EXISTS social_links (
    id          INTEGER PRIMARY KEY,
    platform    TEXT NOT NULL CHECK (platform IN ('facebook','instagram','x','tiktok','news','other')),
    url         TEXT NOT NULL,          -- as pasted, for display
    url_key     TEXT NOT NULL UNIQUE,   -- normalised, for dedupe (§6)
    external_id TEXT,                   -- post id parsed from the URL, when possible
    note        TEXT,                   -- operator caption / why it was flagged
    status      TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new','triaged','ignored')),
    report_id   INTEGER REFERENCES reports(id) ON DELETE SET NULL,
    added_by    INTEGER,
    created_at  TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_social_links_status ON social_links(status, created_at);
CREATE INDEX IF NOT EXISTS idx_social_links_platform ON social_links(platform, created_at);
```

No `og_*` columns on purpose: fetching Open Graph data from Facebook/Instagram is
unreliable (login walls) and, for oEmbed, contractually off-limits (§3.4). Store what a
human typed and the link itself.

---

## 6. URL normalisation (the dedupe key)

Same post arrives as five different URLs. Normalise before hashing:

| Rule | Example |
|---|---|
| Lowercase scheme + host | `HTTPS://WWW.Facebook.com/…` → `https://www.facebook.com/…` |
| Collapse mobile hosts | `m.` / `mbasic.` / `web.` / `mobile.` → `www.` |
| Drop tracking params | `utm_*`, `fbclid`, `igshid`, `mibextid`, `ref`, `refsrc`, `__tn__` |
| Drop trailing slash | `…/posts/123/` → `…/posts/123` |
| Unify short forms | `fb.com/…`, `fb.me/…` → resolve once, store the resolved URL |
| IG media shortcodes | `/p/{code}`, `/reel/{code}`, `/tv/{code}` are distinct namespaces — keep the segment |
| FB post ids | `/permalink.php?story_fbid={id}&id={page}` → `/posts/{id}`; `/share/p/{code}` stays as-is |

`external_id` extraction, when cheap:

```
facebook.com/{page}/posts/{id}          → id
facebook.com/permalink.php?story_fbid=… → story_fbid
facebook.com/reel/{id}                  → id
instagram.com/(p|reel|tv)/{code}        → code
```

Never fetch the URL server-side to resolve shorteners. That is an SSRF surface and buys
nothing; unresolved links simply stay distinct.

---

## 7. Legal & compliance

Not legal advice — but these are the three things that will actually bite.

1. **Meta Platform Terms.** Automated scraping of Facebook/Instagram is prohibited.
   oEmbed is view-only (§3.4). Anything beyond that needs PPCA (§3.2).
   Consequence is app/page restriction, not usually a lawsuit — but it is a real risk to
   the *agency's* Page, which is worse than losing a scraper.
2. **UU 27/2022 (PDP).** A poster's name, handle and photo are personal data. Minimise:
   store the **URL** and the operator's note, not copies of profiles or images. If an
   image must be kept as evidence, give it a retention period and a stated basis
   (public interest / disaster response), and never render the poster's identity on the
   public site.
3. **Defamation / misinformation.** Republishing an unverified citizen claim as if it were
   agency fact is the real liability. The moderation gate plus visible
   "Sumber: <link>" attribution is what makes this defensible. Do not add an
   auto-approve path for social sources, ever.

---

## 8. What NOT to do

| Anti-pattern | Why |
|---|---|
| Scrape FB/IG from the Go server | Datacenter IPs get blocked within hours; ToS-violating at any volume |
| Log in with a burner account and scrape | Account bans, and it is the clearest ToS breach |
| Auto-publish anything from social | One defamatory post becomes the agency's statement |
| Persist oEmbed metadata | Explicitly prohibited (§3.4) |
| Store copies of profile photos | PDP exposure with no operational value |
| Build a "sentiment / trending" dashboard on scraped data | Same ToS problem, and nobody asked for it |
| Chase PPCA before the link path works | Months of paperwork for data a volunteer can forward in 20 seconds |

---

## 9. Rollout order

| Step | Scope | Est. | Depends on |
|---|---|---|---|
| 1 | S1 — Telegram accepts a URL; `page_report.html` shows the source link | ½ day | — |
| 2 | S2 — `/admin/social` paste inbox + `007_social_links.sql` | 1–2 days | 1 |
| 3 | S3 — embed the original post on the detail page | ½ day | 1 |
| 4 | S5 — `/api/social/ingest` for an external monitor (optional) | 1 day | 2 |
| 5 | S4 — owned-Page webhooks | 1 day | a Page existing |
| 6 | PPCA / IG hashtag search | weeks | business verification |

Steps 1–3 are the whole useful product. Everything after is diminishing returns until
there is a volunteer workflow that needs more throughput.

---

## 10. How to know it worked

Not "API coverage". These:

- **Time-to-map** — minutes from a post existing on Facebook to a dot on `/map`.
- **Forward rate** — links forwarded to the bot per week (is the workflow being used?).
- **Yield** — reports approved ÷ links submitted. Low yield = wrong groups, not wrong code.
- **Duplicate rate** — the same incident arriving via FB + IG + Telegram. High = normal,
  the merge happens at moderation; if it is very high, add `url_key` fuzzy matching.

---

## 11. Open questions for the user

1. Does KCD operate a **Facebook Page** and/or an **Instagram Business** account today?
   (Determines whether S4 is available at all.)
2. Which groups/Pages actually matter — a fixed list of 10, or "wherever it appears"?
   (A fixed list is what makes an external monitor viable.)
3. Who are the volunteers who would forward links, and do they already use the Telegram bot?
4. Is there institutional appetite for **business verification + App Review** (needed for
   PPCA), or is this a purely local effort?
5. Retention: how long may a social link + its note stay in the database?

Answers to 1–3 decide whether step 4 and 5 in §9 are ever worth building.
