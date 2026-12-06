# Operations

How a running instance reports problems and protects its limits. Variables are described in
[self-hosting](self-hosting.md#environment-variables).

## Refresh intervals

- Opening a plan checks it in the background when the last check is older than 10 minutes
  (changed in the last day), 1 hour (unchanged 1–7 days) or 4 hours (unchanged longer).
- Faculty indexes are read at most every `PLANWAT_INDEX_CHECK_EVERY` (default 30 minutes), and
  every plan is fetched at least once a day.
- A manual refresh does nothing if the plan was checked in the last 15 minutes, and at most
  once a minute per plan.
- In on-demand mode the background loop reads faculty group lists once a day and fetches plans
  without data every 30 minutes, one every 90 seconds.
- Plans with push subscribers are rechecked in the background loop.

Details are in [architecture](architecture.md#checking-for-changes).

## Budgets and limits

Daily budgets cap outgoing requests over a rolling 24 hours: `PLANWAT_BUDGET_SCRAPER_DAILY`
(default 400) and `PLANWAT_BUDGET_PROXY_DAILY` (default 300). When a budget is used up the
server stops fetching that way, keeps serving cached plans and sends one alert;
`/api/refresh` answers `X-Plan-Refresh: budget`. Checks started by visits stop at 70% of the
budget and background repairs at 50%, so manual refreshes always have some room.

Per-IP limits (per hour) protect the budgets: `PLANWAT_LIMIT_REFRESH_PER_HOUR` (default 10)
for `/api/refresh`, `PLANWAT_LIMIT_CHECKS_PER_HOUR` (default 30) for checks started by opening
a plan, and `PLANWAT_LIMIT_PUSH_PER_HOUR` (default 20) for new push subscriptions (re-syncing an
existing device is not counted). Over the limit, refresh answers `X-Plan-Refresh: limited` and
opening a plan just shows the cached copy. Requests from crawlers and monitors never start a
fetch.

With ScrapingAnt as the fetch provider, the server reads the remaining credits from its free
usage endpoint every `PLANWAT_CREDITS_CHECK_EVERY` (default `4h`) and sends one alert per
threshold from `PLANWAT_CREDITS_ALERT` (default `30,10` percent). After a top-up the alerts are
resolved and the thresholds work again.

Every outgoing request is logged (`zużycie: ...`) and counted per provider. The counts for the
last 24 hours and 30 days (requests, credits, bytes) are stored in the database and shown in
the detailed `/api/status`.

## Alerts

Set `PLANWAT_ALERT_WEBHOOK` to a Discord channel webhook URL (Server settings → Integrations →
Webhooks → New Webhook → Copy URL). All alerts share one mechanism: one message per problem key,
repeated at most every 6 hours even if the details change, and a "resolved" message when it is
over. Keys:

- `fetch:<host>`: 5 failed fetches in a row from a WAT host, including the host being
  unreachable (404s, budget and firewall blocks are not counted; credentials in error texts are
  masked),
- `budget:<provider>`: daily fetch budget used up,
- `credits:<percent>`: provider credits below a threshold (one message per threshold),
- `parser`: a plan read with no classes or with a sudden drop in the number of classes (one
  message for all affected plans, resolved when every one of them reads correctly again),
- `index-assumption`: a plan changed although its faculty index said nothing changed,
- `db-start`: the server started without the database and runs cache-only,
- `db`: writes to the database failing,
- `cdn`, `cdn-backfill`: uploading plans to the CDN failing,
- `backup`: the daily backup failing,
- `push-keys`: invalid VAPID keys, push turned off.

Alerts are also sent when a faculty's group list fails or disappears; summer lists that are not
published yet do not alert.

## Health check

`GET /healthz` returns `{"ok": ..., "degraded": ..., "checks": {"data", "db", "fetch", "budget"}}`
and nothing sensitive:

- `data`: plans restored from the database and present on disk,
- `db`: database reachable (no pending write error; required when `PLANWAT_DB_URL` is set),
- `fetch`: fetching from WAT is not failing; it only turns false when fetches keep failing and
  the last success is older than `PLANWAT_HEALTH_FETCH_MAX_AGE` (default `3h`), so a quiet night
  without fetches is still healthy,
- `budget`: the daily fetch budget is not used up.

The status is `503` only when `data` or `db` fails, because then the site cannot serve plans.
When only `fetch` or `budget` fails, the status stays `200` with `"degraded": true`: users still
get the cached plans, and the problem is reported through alerts instead.

## Status endpoint

`/api/status` returns only `mode`, `now` and `version` unless the request carries
`Authorization: Bearer <PLANWAT_STATUS_TOKEN>`; without the variable nobody gets the details.
The detailed view adds blocked hosts, database state, usage, budgets, credits, faculty index
dates and saved checks, CDN state and the number of push subscriptions:

```bash
curl -s -H "Authorization: Bearer $PLANWAT_STATUS_TOKEN" https://watplan.me/api/status
```

## Backups

With `PLANWAT_BACKUP_BUCKET` set (and R2 plus the database configured), the server writes the
whole database (plans, history, push subscriptions, index state) to
`backups/YYYY-MM-DD.json.gz`, 15 minutes after start and then every 24 hours. Use a **separate
private bucket** without a custom domain, because the backup contains push subscriptions, and
give the R2 token access to both buckets. A lifecycle rule
(`wrangler r2 bucket lifecycle add <bucket> --prefix backups/ --expire-days 30`) removes old
copies. A failed backup raises the `backup` alert.

To make a copy right away (e.g. before a risky change):

```bash
curl -X POST -H "Authorization: Bearer $PLANWAT_STATUS_TOKEN" https://watplan.me/api/backup
```

The file is gzipped JSON: `{"created": ..., "keys": n, "data": {"<key>": "<base64 value>"}}`,
with the same keys as in the database.

## External monitoring

`.github/workflows/monitor.yml` checks every 15 minutes, from outside, that `/healthz`, a group
page, `/api/plan` and the CDN answer (three tries each). On failure it posts to the Discord
webhook stored in the repository secret `ALERT_WEBHOOK` (the same URL as
`PLANWAT_ALERT_WEBHOOK`), so an outage is reported even when the server cannot send alerts
itself. Its user agent contains `bot`, so these checks never start a fetch from WAT.
