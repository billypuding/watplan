# Self-hosting

WATplan runs as a single Go binary. Locally it needs nothing else: plans are kept in `data/`.
A hosted instance usually adds a database (so data survives deploys), a CDN for plan files and
push notifications. All settings are environment variables, listed in
[the table below](#environment-variables). No credentials belong in the repository.

## Fetching from WAT

WAT protects its schedule servers, and too many requests can get an IP blocked. WATplan is
built to stay well below that: it caches every plan, serves the cached copy to users, and asks
WAT only occasionally (see [architecture](architecture.md#checking-for-changes)). If WAT
refuses requests, the server stops fetching from that host for a while and keeps serving the
cached plans. Do not restart the server in a loop while that happens.

To run entirely from the cache, with no requests to WAT at all:

```bash
go run ./cmd/watplan -offline
# or: PLANWAT_OFFLINE=1 go run ./cmd/watplan
```

A plan saved as an HTML file can be imported into the cache (the ID must exist in
`plans.json`; `-import` can be repeated):

```bash
go run ./cmd/watplan -offline -import WEL24EX1S0=~/Downloads/WEL24EX1S0.htm
```

## Render

Use the native Go runtime. For a hosted instance, use on-demand mode: it serves the plans
restored from the database and fetches only the plans users actually open.

```bash
PLANWAT_ON_DEMAND=1 PLANWAT_WORKERS=1 PLANWAT_FETCH_INTERVAL=2s go run ./cmd/watplan
```

In on-demand mode a slow background loop also runs. Once a day it reads each faculty's group
list from `sources.json`, adds new groups and reports a moved list (404) in `/api/status`.
Every 30 minutes it fetches plans that have no data yet, one every 90 seconds, skipping hosts
that are blocked. Set `PLANWAT_NO_BACKGROUND=1` to turn the loop off.

Render's filesystem is ephemeral: plans fetched at runtime disappear on the next deploy or
restart, so use the database below.

Go gets a soft memory limit of 400 MiB unless `GOMEMLIMIT` is set, which suits a 512 MB
instance. On a larger instance set `GOMEMLIMIT` to about 80% of its memory.

## Canonical host

With `PLANWAT_CANONICAL_HOST=watplan.me`, every other host name (for example `www.watplan.me`
or `*.onrender.com`) gets a `301` to `https://watplan.me` with the same path and query. See
[architecture](architecture.md#security-headers) for the exceptions.

A CDN or proxy can sit in front of the server; the `Cache-Control` headers are set so that this
is safe (see [architecture](architecture.md#cache-headers)). The client IP for rate limits is
taken from `CF-Connecting-IP` only when the request really came from Cloudflare: either the
peer is in Cloudflare's IP ranges, or the peer is a private address and
`PLANWAT_TRUST_PROXY=1`. Otherwise the TCP peer address is used.

## Database (Turso)

To keep plans, change history and push subscriptions across deploys, create a Turso database
and set `PLANWAT_DB_URL` and `PLANWAT_DB_TOKEN`.

On start the server restores everything from the database (newer plans win), uploads local
plans the database does not have yet, and from then on mirrors every write in the background.
`data/` is only a local cache and is not committed. To get the plans locally, run once with
the database variables set: the server restores them into `data/`.

If the database does not answer at startup, the server retries after 5, 10, 20 and 40 seconds.
Until the plans are restored it runs **cache-only**: it serves what is on disk and refreshes
those plans, but does not fetch missing plans from scratch; a missing plan answers `503` with a
short explanation. After the last attempt it sends one alert and keeps retrying every 5 minutes;
when the database is back it restores the plans and leaves cache-only mode.

A machine that is allowed to fetch from WAT can share the same database: plans it fetches land
in the database and the hosted server picks them up on its next start.

## Plans on a CDN (Cloudflare R2, optional)

With R2 configured, every saved plan is also uploaded as `plans/<ID>.json` (the same JSON as
`/api/plan/<ID>`, `Cache-Control: public, max-age=60`). On a first visit the page fetches the
plan from the CDN and from the server at the same time, so a new visitor still sees the plan
when the server does not answer. On start the server lists the bucket once and uploads only
missing or changed plans. Upload errors are retried and reported as the `cdn` alert.

Setup:

1. Create an R2 bucket for the plans and connect a custom domain to it (e.g. `cdn.example.com`).
2. Allow `GET` from your site's origin in the bucket's CORS policy.
3. Create an R2 API token with *Object Read & Write* on that bucket only.
4. Set `PLANWAT_R2_ENDPOINT`, `PLANWAT_R2_BUCKET`, `PLANWAT_R2_ACCESS_KEY_ID`,
   `PLANWAT_R2_SECRET_ACCESS_KEY` and `PLANWAT_CDN_URL`.

Without these variables nothing changes. An incomplete or invalid setup turns only the CDN off,
with a log line and an alert. For daily database backups to R2 see
[operations](operations.md#backups).

## Push notifications

When the server notices a change in a plan (moved, cancelled or new classes, a new room), it
saves it to the plan's history (shown in the app under "Zmiany w planie") and sends a Web Push
notification to everyone who turned notifications on for that group. Plans with subscribers
are rechecked in the background loop.

Generate the VAPID keys once and set them as environment variables:

```bash
go run ./cmd/watplan -vapid-keys
```

Without `PLANWAT_VAPID_PUBLIC` and `PLANWAT_VAPID_PRIVATE` notifications are off and the switch
is hidden in the app. `PLANWAT_VAPID_SUBJECT` is the contact for push services. The app re-sends
its subscription every time it opens, so lost subscriptions heal themselves; with the database
configured they also survive deploys.

## Environment variables

Durations use Go syntax (`90s`, `30m`, `4h`). For limits, `0` turns a budget off and `-1` turns
a per-IP limit off.

| Variable | Default | Description |
|---|---|---|
| `PLANWAT_ADDR` | `127.0.0.1:8080` | Address the server listens on |
| `PLANWAT_CONFIG` | `plans.json` | List of groups |
| `PLANWAT_SOURCES` | `sources.json` | Faculty group lists used to discover groups |
| `PLANWAT_DATA` | `data` | Local plan cache |
| `PLANWAT_OFFLINE` | off | Never contact WAT, serve the cache only (same as `-offline`) |
| `PLANWAT_ON_DEMAND` | off | Fetch only plans that users open (same as `-on-demand`) |
| `PLANWAT_NO_BACKGROUND` | off | Turn off the background loop in on-demand mode |
| `PLANWAT_WORKERS` | `2` | Parallel plan fetches during bulk refreshes |
| `PLANWAT_FETCH_INTERVAL` | `1s` | Minimum gap between requests to WAT |
| `PLANWAT_BLOCK_BACKOFF` | `1h` | Pause for a WAT host after it refuses requests |
| `PLANWAT_INDEX_CHECK_EVERY` | `30m` | How often a faculty index may be read |
| `PLANWAT_CANONICAL_HOST` | none | Redirect all other host names here |
| `PLANWAT_TRUST_PROXY` | off | Trust `CF-Connecting-IP` from private peer addresses |
| `PLANWAT_DB_URL` | none | Turso database URL |
| `PLANWAT_DB_TOKEN` | none | Turso database token |
| `PLANWAT_R2_ENDPOINT` | none | R2 endpoint, `https://<account id>.r2.cloudflarestorage.com` |
| `PLANWAT_R2_BUCKET` | none | R2 bucket for plan files |
| `PLANWAT_R2_ACCESS_KEY_ID` | none | R2 access key |
| `PLANWAT_R2_SECRET_ACCESS_KEY` | none | R2 secret key |
| `PLANWAT_R2_REGION` | `auto` | R2 signing region |
| `PLANWAT_CDN_URL` | none | Public `https://` address of the plan bucket |
| `PLANWAT_BACKUP_BUCKET` | none | Private R2 bucket for daily database backups |
| `PLANWAT_VAPID_PUBLIC` | none | VAPID public key for push |
| `PLANWAT_VAPID_PRIVATE` | none | VAPID private key for push |
| `PLANWAT_VAPID_SUBJECT` | `https://watplan.me` | Contact for push services (`https://` URL or e-mail address) |
| `PLANWAT_PUSH_FILE` | `data/push.json` | Local file for push subscriptions |
| `PLANWAT_ALERT_WEBHOOK` | none | Discord webhook for alerts |
| `PLANWAT_STATUS_TOKEN` | none | Bearer token for the detailed `/api/status` and `/api/backup` |
| `PLANWAT_HEALTH_FETCH_MAX_AGE` | `3h` | How long fetching may fail before `/healthz` reports it |
| `PLANWAT_LIMIT_REFRESH_PER_HOUR` | `10` | Manual refreshes per IP per hour |
| `PLANWAT_LIMIT_CHECKS_PER_HOUR` | `30` | Checks started by opening plans, per IP per hour |
| `PLANWAT_LIMIT_PUSH_PER_HOUR` | `20` | New push subscriptions per IP per hour |
| `PLANWAT_BUDGET_SCRAPER_DAILY` | `400` | Requests per rolling 24 hours through the fetch provider |
| `PLANWAT_BUDGET_PROXY_DAILY` | `300` | Requests per rolling 24 hours through the proxy |
| `PLANWAT_SCRAPER_PROVIDER` | none | Optional fetch provider: `scrapingant`, `scrapingbee` or `scraperapi` |
| `PLANWAT_SCRAPER_KEY` | none | API key for the fetch provider |
| `PLANWAT_SCRAPER_PROXY_TYPE` | `datacenter` | Fetch provider option |
| `PLANWAT_SCRAPER_COUNTRY` | none | Fetch provider option |
| `PLANWAT_SCRAPER_BROWSER` | `false` | Fetch provider option |
| `PLANWAT_SCRAPER_API_URL` | provider's | Override the fetch provider endpoint (tests) |
| `PLANWAT_SCRAPER_USAGE_URL` | provider's | Override the credits endpoint (tests) |
| `PLANWAT_CREDITS_CHECK_EVERY` | `4h` | How often to read remaining provider credits |
| `PLANWAT_CREDITS_ALERT` | `30,10` | Credit thresholds (percent) that raise an alert |
| `PLANWAT_PROXY` | none | Optional HTTP proxy for fetching |
| `PLANWAT_PROXY_BACKUP` | none | Optional second HTTP proxy |
| `PLANWAT_PROXY_BLOCK_BACKOFF` | `30m` | Pause for a proxy after it is rejected |
| `PLANWAT_PROXY_HOST` | none | Optional fetch provider for manual refreshes |
| `PLANWAT_PROXY_USER` | none | User for `PLANWAT_PROXY_HOST` |
| `PLANWAT_PROXY_PASS` | none | Password for `PLANWAT_PROXY_HOST` |
| `PLANWAT_TEST_NOW` | none | Fixed "now" (RFC3339) for tests |
| `GOMEMLIMIT` | `400MiB` | Go soft memory limit |
