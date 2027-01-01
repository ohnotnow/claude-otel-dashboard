# Claude OTEL Dashboard

A local Go program that receives Claude Code's OpenTelemetry, stores it in SQLite and shows it live in a React front end. `README.md` covers setup and how the parts fit together.

## Layout

- `main.go`: flags, the port, and starting and stopping the server.
- `internal/dashboard/`: `otlp.go` (parsing), `record.go` (storing), `store.go` (reading), `usage.go` (chart totals), `live.go` (the live feed), `server.go` (routes) and `migrate.go` (the schema).
- `web/src/`: the React pages. `web/web.go` builds `web/dist` into the program.
- `run_claude.sh`: starts Claude Code with its telemetry pointed here.

## Commands

- Build: `make` (the pages, then the program). `go build` alone uses whatever is in `web/dist`.
- All the checks: `make test`
- Go tests: `go test ./...`
- Front-end tests, lint and format: `npm run test`, `npm run check`, `npm run check:fix`

## Good to know

- Captured telemetry holds real secrets. The server listens on `127.0.0.1` only, refuses unknown `Host` headers, and refuses posts from other websites.
- Never edit a released migration. Append a new one.
- Claude Code puts the repository's name on events but not on spans, so a session can move out of "Unlabelled" when its first event arrives.
