# Architecture

WATplan is a single Go binary (`cmd/watplan`) with the web app embedded. It fetches group
schedules from WAT, parses them into JSON, stores them, and serves both the API and the
frontend.

1. A plan page is fetched from the faculty's schedule server.
2. The parser (`internal/wat`) turns the HTML (or PDF for WIG) into a list of classes.
3. The plan is saved locally, mirrored to the database and optionally to a CDN.
4. The server (`internal/server`) serves the app, `/api/plan/<ID>` and server-rendered group pages.
5. Background checks detect schedule changes and record them as history and push notifications.

## Parser

### Plansoft cells (WLO)

WLO publishes plans with a Plansoft layout where each cell is `Subject(type)` / group list /
teacher / room (plus optional `T1W`-style markers and a `50%` share line). The parser detects
this layout and maps the fields.

The legend at the right edge lists each subject followed by rows such as `w 10 | dr Nowak Jan`
(class type, hours, teacher), and sometimes rows that spell out an abbreviation directly
(`B-G | Barbara Gabriewicz`). Teacher abbreviations in cells (`ZCzajko`, `Hut.V`, `Bwp`, `D-SM`,
`Ku.A; Ze.And`) are expanded in this order:

1. an abbreviation row in the legend (an abbreviation that appears only as a teacher field in
   cells and has a person's name next to it is a teacher, not a subject);
2. people listed under the same subject and class type, then under the same subject;
3. the only person listed for that class type, if the abbreviation shares an initial;
4. all people in the plan's legend, matched by word prefixes in any order (`Ku.A`), by
   letters inside one word (`Czr`), or by consecutive word starts (`Bwp` = Bryczek-Wróbel
   Patrycja); an all-caps part is one piece (`M.KOCZ`);
5. names collected from all stored plans.

Matching ignores Polish diacritics (`D-SM` = Dąbrowska-Świder Małgorzata) and never guesses:
when two people match, the abbreviation stays. Several people in one cell, separated by `;`,
are expanded one by one. An abbreviation that stays unresolved is logged once, together with
the people listed under its subject.

### Parser versions and repair

Plans are stored with a parser version. When the parser improves, plans that still show the
old problem (misread rooms, unexpanded abbreviations, broken characters) are fetched again in
full and saved silently: no history entry and no push notification, and history entries that
came from a broken read are removed. On start the server repairs such plans in the background,
one every 90 seconds, using at most half of the daily fetch budget, and retries the rest later.

A new read that would replace a good plan with broken characters is rejected, and the old data
is kept.

### Character encoding

Some faculty pages are windows-1250 but are served as UTF-8. Pages are decoded from the
declared charset; when the bytes are not valid UTF-8 the `<meta>` charset is used, and
windows-1250 when there is none.

### Faculty indexes

Most faculties export all plans at once from Plansoft and write the faculty index last, with
its time: `<who lastupdatetext="Aktualizacja: 19.11.2026 14:07:56">` in `index.xml` (WML, WEL,
IOE, WTC) or `<div class="lastUpdate">Aktualizacja: ...</div>` in `index.html` (WLO, WIM).
When a plan of such a faculty is due for a check, the server first looks at the faculty index,
fetched at most once per `PLANWAT_INDEX_CHECK_EVERY` (default `30m`) and only when some plan of
that faculty needs a check anyway:

- the faculty date is not newer than the plan's last fetch (with a 15 minute margin): the plan
  is not fetched, only `checked_at` is updated,
- the date is newer: the plan is fetched; while the index is fresh this happens for every plan
  of the faculty as soon as it is opened or watched, without waiting for the interval,
- every plan is still fetched at least once a day,
- WCY and WIG have no date in their index, and an index that cannot be read or has no date
  falls back to the regular intervals (a failed index is not retried for one interval).

If a plan changes although its faculty date says nothing changed since the previous fetch, the
server logs it and sends an `index-assumption` alert.

### Teacher names across plans

Names that appear in full in any stored plan form a directory (rebuilt at most once an hour).
Abbreviations that the plan's own legend cannot expand are looked up there, before comparing
the new read with the old one, so a newly expanded name is never reported as a change.

## Checking for changes

Opening a plan always returns the stored copy right away. The server then checks it in the
background if the last check (`checked_at`, updated on `200` and `304`) is older than an
interval that depends on when the content last changed (`modified_at`):

- changed in the last 24 hours: every 10 minutes,
- unchanged for 1 to 7 days: every hour,
- unchanged for more than 7 days: every 4 hours.

Each plan is checked at most once per interval and never while another fetch of that plan is
running. Refreshes send `ETag` and `If-Modified-Since`, so an unchanged page costs a `304`.
Checks started by visits stop at 70% of the daily budget, leaving the rest for manual
refreshes and repairs. The response carries `X-Plan-Refresh: background` (otherwise `none`),
and the app polls quietly after 2, 5, 10 and 20 seconds, swapping the plan in place and showing
"Plan zaktualizowany" only if the classes changed.

A manual refresh also returns the stored plan immediately, with `X-Plan-Refresh`:

- `fresh`: checked in the last 15 minutes, nothing is fetched (`X-Plan-Checked-At` gives the time),
- `pending`: a fetch of this plan is already running,
- `cooldown`: refreshed less than a minute ago,
- `limited` / `budget`: per-IP limit or daily budget reached,
- `background`: the plan is being fetched.

While a manual refresh runs, `GET /api/refresh?plan=<ID>` answers `{"state": ...}` with
`pending`, `done`, `failed` or `none`, so the app can stop the spinner as soon as the refresh
ends.

The intervals are `CheckIntervals` in `internal/model/check.go` (also used for plans watched
through push notifications) and the 15 minute window is `manualFreshFor` in
`internal/server/server.go`.

## Static files and versioning

Static files are embedded in the binary. At startup the server replaces every `?v=...` in
links to local files (HTML, CSS, JS, `manifest.json`, `sw.js`) with a hash of that file's
content, and names the service worker cache after a hash of all files. Write new links as
`/file.js?v=0`; there is no version to bump by hand.

Plan responses are cached in memory with an `ETag` and pre-compressed (gzip and Brotli). The
strongest Brotli pass runs in the background, one plan at a time.

## Cache headers

Cache headers are set so that a CDN in front of the server only keeps what is safe to share:

- versioned files (`?v=`): `public, max-age=31536000, immutable`,
- HTML (`/`, `/app`, `/o-watplan`): `public, max-age=0, must-revalidate` with an `ETag`,
- group pages (`/plan/<ID>`, `/plany`): `max-age=0` with a short `s-maxage` for shared caches,
- `sw.js`: `no-cache`,
- everything under `/api/`: `private, no-store`, or `private, no-cache` with an `ETag` for
  `/api/plan` and `/api/plans`; compressed responses carry `Vary: Accept-Encoding`.

## Group pages and SEO

Every group has an indexable page, `/plan/<ID>` (e.g. `/plan/WMT26AX3S1`): the same app with
its own title, description, canonical URL, breadcrumbs (JSON-LD) and a short text about the
group for crawlers. `/app` stays `noindex`. The landing page and favourites link to
`/plan/<ID>`, `/plany` lists all groups by faculty, and `/sitemap.xml` lists every group that
has a plan, with the date of its last change.

Requests from crawlers and monitors (user agents with `bot`, `crawl`, `spider`, ...) never
start a fetch from WAT. `robots.txt` lets them read `/api/plan/` and `/api/plans`, which the
page needs to render.

When the group has a stored plan, `/plan/<ID>` is rendered on the server: the day view and the
week view (CSS shows the one that fits the screen) for today, using the same markup the app
draws, so nothing moves when the script takes over; a "Przedmioty grupy …" list with types and
lecturers; and the plan JSON in a `<script type="application/json">` block that the app uses
instead of waiting for `/api/plan`. The plan is visible without JavaScript and is in the first
response. `PLANWAT_TEST_NOW` (RFC3339) fixes "today" for this rendering; the e2e tests use it.

`/plan/<ID>/qr.svg` returns a QR code with the group's link (used by "Udostępnij plan").

## Link previews (OG images)

Link previews use generated 1200×630 PNG cards: `/plan/<ID>/og.png` with the group code and
faculty, and `/og.png` for the other pages. They are drawn in Go with Geist (SIL Open Font
License, `internal/ogimage/fonts/OFL.txt`) and cached in memory and by the CDN for a day.

## Campus map

"Pokaż na mapie" (class details), tapping a room, and "Mapa" (free rooms) open a 3D map of the
campus with the building highlighted, every building labelled and coloured by faculty, and a
"Prowadź" link to walking directions in Apple or Google Maps. The building is read from the
room name (`19 36`, `0.19/135`, `aula/ 135`, `233 K`, `032 S`, `AW 3/038`); `K` is the Klub
WAT / Studium Języków Obcych building and `S` the main building 100. Physical education classes
point to the Studium Wychowania Fizycznego.

- `web/campus.json`: 73 building codes with outline, centre and faculty, taken from
  OpenStreetMap (© OpenStreetMap contributors, ODbL 1.0) and matched to WAT building numbers.
  A code is included only when it appears on the official campus plan or is confirmed
  otherwise; annex codes without a known location (e.g. `54A`, `61A`) get no map button. The
  map is limited to the campus area.
- `web/vendor/`: MapLibre GL JS 6.19.0 (BSD-3-Clause, see `maplibre-gl-LICENSE.txt`), served
  from this server. Map tiles come from OpenFreeMap (`positron` / `dark` style by theme).
- `web/map.js` and `web/map.css` load only when a map is opened; `TestSizeBudget` fails if any
  of them reaches the critical path. Without WebGL2 or internet the dialog shows a message and
  the directions link instead of the map.

## Frontend

The frontend is plain scripts sharing one scope, loaded in order: `core.js` (dates, DOM
helpers, fetching), `groups.js` (group search), `app.js` (state, loading and the
day/week/month views). `tools.js` (exams, free rooms, comparing groups, PDF), `more.js` (own
classes, statistics, sharing, install help) and the map load only when opened. `plany.js`
powers the search on `/plany`. `TestSizeBudget` limits the gzip size of each file and of the
critical path. No inline styles are used, so the CSP needs no `'unsafe-inline'` for styles.

Recently opened plans are kept in the browser's storage, shown instantly and still visible when
the server cannot be reached. With a CDN configured, a first visit fetches the plan from the
CDN and from the server at the same time and shows whichever comes first; the server's answer
still decides freshness.

## Security headers

Every response carries `X-Content-Type-Options: nosniff`,
`Referrer-Policy: strict-origin-when-cross-origin`, a `Permissions-Policy` that turns off
unused features (camera, microphone, geolocation, payment and so on),
`Strict-Transport-Security: max-age=86400` and a `Content-Security-Policy` that allows only the
site itself, umami (`cloud.umami.is`, `gateway.umami.is`) and no framing
(`frame-ancestors 'none'`). Inline scripts are allowed by their `sha256` hashes, which
`assets.go` computes at startup from the served HTML, so there is no `'unsafe-inline'`.

With `PLANWAT_CANONICAL_HOST` set, every other host name gets a `301` to the canonical host
with the same path and query. `/api/` and `/sw.js` are left alone for older installs, and so
are `localhost` and bare IP addresses (health checks).
