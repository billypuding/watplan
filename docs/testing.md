# Testing

```bash
go test ./...
node --test e2e/*.test.mjs
```

## Go tests

`go test ./...` runs the unit and integration tests. Some notable ones:

- `go test ./cmd/watplan` starts the real server binary offline and checks that it serves
  pages, shuts down cleanly on SIGTERM, refuses to start with a broken `plans.json` or bad
  `PLANWAT_*` values, and turns push off (with an alert) when the VAPID keys are invalid.
- `go test ./internal/config` validates the committed `plans.json` and `sources.json`.
- `TestSizeBudget` (`internal/server`) limits the gzip size of each frontend file and of the
  critical path.
- Parser tests in `internal/wat` run against saved pages in `internal/wat/testdata`.

## End-to-end tests

The e2e tests build the server, run it offline on the plans in `e2e/fixtures`, and drive a
headless Chrome over the DevTools protocol with the clock frozen at 19 November 2026. They need
Node 22+ and Chrome; set `CHROME_PATH` if Chrome is not in the default location. No npm
packages are used.

`E2E_CHROME_FLAGS` passes extra Chrome flags, e.g.
`E2E_CHROME_FLAGS="--disable-features=WebBluetooth"` to mimic Chrome on the Linux CI runner.
CSP violations fail the tests; "Unrecognized feature" messages about `Permissions-Policy`
depend on the Chrome build and are only reported.

## Screenshots

Refresh the README screenshots in `docs/img/` with `node e2e/screenshots.mjs` (needs Chrome, like the e2e tests).

## Database tests (Turso)

The database tests (`internal/durable`, `internal/store`) run against a real libsql server when
`PLANWAT_TEST_DB_URL` is set and are skipped otherwise:

```bash
docker run -d --rm -p 18080:8080 ghcr.io/tursodatabase/libsql-server:v0.24.33
PLANWAT_TEST_DB_URL=http://127.0.0.1:18080 go test ./internal/durable ./internal/store
```

## S3 / R2 tests

The R2 client (`internal/cdn`) is tested against an S3-compatible gateway that checks
signatures (`PLANWAT_TEST_S3_URL`, `PLANWAT_TEST_S3_KEY`, `PLANWAT_TEST_S3_SECRET`):

```bash
docker run -d --rm -p 19000:7070 -e ROOT_ACCESS_KEY=testkey -e ROOT_SECRET_KEY=testsecret123 versity/versitygw:v1.11.0 posix /tmp
PLANWAT_TEST_S3_URL=http://127.0.0.1:19000 PLANWAT_TEST_S3_KEY=testkey PLANWAT_TEST_S3_SECRET=testsecret123 go test ./internal/cdn
```

## CI

`.github/workflows/ci.yml` runs `go vet`, `govulncheck`, all Go tests (with the libsql server
and the S3 gateway as containers, so nothing is skipped) and the e2e tests on every push. It
also runs every Monday morning, so a new vulnerability reported by `govulncheck` shows up even
when nothing was pushed.

Dependabot opens weekly pull requests for Go modules and GitHub Actions. It does not raise the
`go` line in `go.mod`: when `govulncheck` reports a fixed standard-library issue, bump it to the
latest patch release (`go mod edit -go=1.27.x`), which also makes the hosted build use that
version.
