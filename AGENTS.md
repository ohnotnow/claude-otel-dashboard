# Claude OTEL Dashboard

A local Go program that receives Claude Code's OpenTelemetry, stores it in SQLite and shows it live in a React front end. `README.md` covers setup and how the parts fit together.

## Layout

- `main.go`: flags, the port, and starting and stopping the server.
- `internal/dashboard/`: `otlp.go` (parsing), `record.go` (storing), `store.go` (reading), `usage.go` (chart totals), `live.go` (the live feed), `trim.go` (deleting old data), `server.go` (routes) and `migrate.go` (the schema).
- `internal/selfupdate/`: the `version` and `self-update` commands. File names have to match `.github/workflows/release.yml`.
- `web/src/`: the React pages. `web/web.go` builds `web/dist` into the program.
- `run_claude.sh`: starts Claude Code with its telemetry pointed here.
- `examples/`: launchd and systemd files for keeping it running.

## Commands

- Build: `make` (the pages, then the program). `go build` alone uses whatever is in `web/dist`.
- All the checks: `make test`
- Go tests: `go test ./...`
- Front-end tests, lint and format: `npm run test`, `npm run check`, `npm run check:fix`

## Releasing

Give the version a section in `CHANGELOG.md`, then push a tag such as `v0.1.0`. `.github/workflows/release.yml` runs the checks, builds for Mac and Linux, and publishes the release with that section as its notes. It stops if there isn't one.

`.github/workflows/check-release.yml` scans the latest release for vulnerabilities every Monday. If it fails, a new release usually fixes it. Dependabot only watches GitHub Actions, on purpose.

## Good to know

- Captured telemetry holds real secrets. The server listens on `127.0.0.1` only, refuses unknown `Host` headers, and refuses posts from other websites.
- Never edit a released migration. Append a new one.
- A session moves out of "Unlabelled" if it's resumed after its project gains a git remote.
