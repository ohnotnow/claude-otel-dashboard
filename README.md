# Claude OTEL Dashboard

A live, LCARS-flavoured view of what Claude Code is doing on your machine: prompts, tool calls, API requests, cost, and a timeline of every turn. It takes OpenTelemetry straight from Claude Code, for as many projects at once as you like. Built with Laravel for Rust, Inertia and React.

**It stores everything it is sent, unmasked, including any secret on a command line.** It has no login. Keep it on `127.0.0.1`, and use `tailscale serve` to see it from another device.

## Running it

It runs under bothy, which provides MariaDB:

```shell
npm install
bothy assets
bothy start
bothy artisan migrate
```

The dashboard is at https://claude-otel-dashboard.bothy.localhost. `bothy info` shows the port the app listens on, normally 8000.

## Pointing Claude Code at it

Add these to the `env` block of `~/.claude/settings.json`, then restart Claude Code. They don't work from a project's own settings: Claude Code ignores them there.

```json
{
    "env": {
        "CLAUDE_CODE_ENABLE_TELEMETRY": "1",
        "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
        "OTEL_LOGS_EXPORTER": "otlp",
        "OTEL_TRACES_EXPORTER": "otlp",
        "OTEL_EXPORTER_OTLP_PROTOCOL": "http/json",
        "OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:8000/api",
        "OTEL_LOGS_EXPORT_INTERVAL": "1000",
        "OTEL_TRACES_EXPORT_INTERVAL": "1000",
        "OTEL_METRICS_INCLUDE_REPOSITORY": "true",
        "OTEL_LOG_USER_PROMPTS": "1",
        "OTEL_LOG_ASSISTANT_RESPONSES": "1",
        "OTEL_LOG_TOOL_DETAILS": "1",
        "OTEL_LOG_TOOL_CONTENT": "1"
    }
}
```

The protocol must be `http/json`. The app doesn't read protobuf or gRPC.

### Project names

A project is named after its git `origin` remote. For folders without one, this shell function uses the folder's name instead. It works for names without spaces or commas:

```shell
claude() { OTEL_RESOURCE_ATTRIBUTES="project.name=${PWD##*/}" command claude "$@"; }
```

Sessions with neither appear as "Unlabelled".

## Streamer mode

The Streamer button covers prompts, commands and output, so you can share your screen. "Reveal" uncovers one field at a time, with anything that looks like a secret still masked. It only changes what the browser shows: the database keeps the original. Project names stay visible.

## How it fits together

- `POST /api/v1/logs` and `/api/v1/traces` take OTLP JSON. `src/support/otlp.rs` parses it and `src/actions/telemetry.rs` stores it.
- `GET /events` is a server-sent event stream of new events, which the pages use to update live. It works within one app process only.
- Metrics aren't collected. The charts come from events, which carry the same cost and token figures.
- Nothing is deleted automatically.

## Checks

```shell
bothy test
bothy cargo clippy --all-targets
npm run check
npm run test
```
