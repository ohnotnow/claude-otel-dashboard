# Claude OTEL Dashboard

A live, LCARS-flavoured view of what Claude Code is doing on your machine: prompts, tool calls, API requests, cost, and a timeline of every turn. It takes OpenTelemetry straight from Claude Code, for as many projects at once as you like.

![The dashboard in a browser. Coloured tiles total up spend, prompts, API calls, tool calls, cache hits and failures. Below them are charts of spend and output tokens, a list of sessions with their latest prompts, and the tools used most.](screenshot.png)

It's one program with nothing else to run. Everything is kept in a SQLite file.

**It stores everything it is sent, unmasked, including any secret on a command line.** It has no login, so it only listens on `127.0.0.1`. To see it from another device, use `tailscale serve`.

## Installing it

Releases are for Mac and Linux. This puts the one for an Apple silicon Mac in `~/.local/bin`:

```shell
mkdir -p ~/.local/bin
cd ~/.local/bin
curl -fL -o claude-otel-dashboard https://github.com/ohnotnow/claude-otel-dashboard/releases/latest/download/claude-otel-dashboard-darwin-arm64
chmod +x claude-otel-dashboard
```

For anything else, change `darwin-arm64` at the end of the address:

| System | Use |
| --- | --- |
| Intel Mac | `darwin-amd64` |
| Linux on Intel or AMD | `linux-amd64` |
| Linux on ARM | `linux-arm64` |

The Mac programs aren't signed. Downloading with `curl` normally avoids macOS blocking them, but a browser download may be refused.

See [Updating](#updating) for later on.

### Building from source

You need Go 1.26 or later and Node 22.18 or later:

```shell
git clone https://github.com/ohnotnow/claude-otel-dashboard.git
cd claude-otel-dashboard
make install
```

That also puts it in `~/.local/bin`. Use `make` on its own to leave it in the folder you cloned.

## Running it

```shell
claude-otel-dashboard
```

Then open http://127.0.0.1:1701. If the command isn't found, add `~/.local/bin` to your `PATH`.

It runs in your terminal until you press Ctrl+C, which is fine for trying it out. To leave it running, see [Keeping it running](#keeping-it-running).

If something else has port 1701, pick another. `--port` wins if you set both:

```shell
claude-otel-dashboard --port 1864
CLAUDE_DASHBOARD_PORT=1864 claude-otel-dashboard
```

The database is `claude-otel-dashboard/telemetry.db` in your user config folder: `~/Library/Application Support` on a Mac, `~/.config` on Linux. `--db` puts it somewhere else.

### Keeping it running

There's an example for each system that starts the dashboard when you log in and restarts it if it crashes. Both run it from `~/.local/bin`. Stop any copy in your terminal first, as they'd both want the same port.

On a Mac, with launchd:

```shell
cp examples/com.ohnotnow.claude-otel-dashboard.plist ~/Library/LaunchAgents/
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.ohnotnow.claude-otel-dashboard.plist
```

On Linux, with systemd:

```shell
mkdir -p ~/.config/systemd/user
cp examples/claude-otel-dashboard.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now claude-otel-dashboard
```

The commands use the files in [`examples`](examples), so run them from a clone of this repository, or download the one you need.

To change the port or other options, edit your copy. The comments at the top of [the launchd file](examples/com.ohnotnow.claude-otel-dashboard.plist) and [the systemd file](examples/claude-otel-dashboard.service) say how to check on it, restart it and stop it.

### Updating

It's worth keeping up to date, as it holds unmasked secrets and a release may fix a security problem. It won't update itself, but the page says when there's a newer release and when that came out, in case you'd rather let it settle first.

```shell
claude-otel-dashboard self-update
```

If you built it from source, run `git pull` and then `make install` instead.

A copy that's already running stays on the old version until you restart it. In a terminal, press Ctrl+C and start it again. In the background, on a Mac:

```shell
launchctl kickstart -k gui/$(id -u)/com.ohnotnow.claude-otel-dashboard
```

And on Linux:

```shell
systemctl --user restart claude-otel-dashboard
```

To know about releases, the program asks GitHub for the latest version once a week. It sends nothing about you or your data, though GitHub sees your IP address. `--update-check-days 30` checks less often, and `--update-check-days 0` never does. The first check is a week after you first run it. Nothing else leaves your machine, and the pages work offline.

### How much it keeps

It keeps 7 days of history, up to 500 MB, and deletes the oldest when it reaches either. It checks when it starts and every hour after that. To change the limits:

```shell
claude-otel-dashboard --keep-days 30 --max-mb 2000
```

"Clear all data" empties it straight away. Each project and session has its own clear button too.

## Pointing Claude Code at it

Use one of these, not both: the settings file overrides the script.

### For one session

Start Claude Code with [`run_claude.sh`](run_claude.sh) from your project's folder:

```shell
/path/to/run_claude.sh
```

It names the project after the folder, and passes any arguments on to `claude`. It reads `CLAUDE_DASHBOARD_PORT` too.

### For every session

Add these to the `env` block of `~/.claude/settings.json`, then restart Claude Code. They don't work from a project's own settings: Claude Code ignores them there.

```json
{
    "env": {
        "CLAUDE_CODE_ENABLE_TELEMETRY": "1",
        "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA": "1",
        "OTEL_LOGS_EXPORTER": "otlp",
        "OTEL_TRACES_EXPORTER": "otlp",
        "OTEL_EXPORTER_OTLP_PROTOCOL": "http/json",
        "OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:1701",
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

Claude Code carries on as normal if the dashboard isn't running, but it doesn't keep what it would have sent. Anything that happens while the dashboard is stopped won't be recorded.

Each project is named after its git `origin` remote. Folders without one appear together as "Unlabelled".

The protocol must be `http/json`. The dashboard doesn't read protobuf or gRPC.

## Sessions

A session is one run of Claude Code. Its page has a line for each prompt, with how long it took, what it cost and whether anything failed. Open one to see what was said and where the time went.

## Failures

Click the Failures total, or a tool's "failed" count, to list what went wrong in the period shown. Opening a prompt on a session's page lists its failures too. Click one for everything recorded about it.

Most tools say why they failed. For shell commands, Claude Code only sends the command itself, not what it printed or its exit code.

## Red alert

"Red alert" appears at the top when Claude Code's calls to the API have failed in the last two minutes. Otherwise there's nothing there.

## Routine events

The activity list hides events that only say nothing went wrong: hooks, approved tool calls (the result is still listed) and plugins loading. "Show routine events" brings them back. A hook that failed or blocked something, or a tool call that was rejected, is always listed.

## Streamer mode

The Streamer button covers prompts, commands and output, so you can share your screen. "Reveal" uncovers one field at a time, with anything that looks like a secret still masked. It only changes what the browser shows: the database keeps the original. Project names stay visible.

## How it fits together

- `POST /v1/logs` and `/v1/traces` take OTLP JSON. `internal/dashboard/otlp.go` parses it and `record.go` stores it.
- `GET /api/live` is a server-sent event stream of new events. A hidden tab disconnects, then catches up when you return to it.
- `web/src` is the React front end. `npm run build` puts it in `web/dist`, and Go builds that into the program.
- Metrics aren't collected. The charts come from events, which carry the same cost and token figures.

## Working on it

```shell
make test
```

For the pages, leave the dashboard running on port 1701 and run `npm run dev`, which reloads as you edit.

## Licence

[MIT](LICENSE). The fonts built into it, Barlow, Barlow Condensed and JetBrains Mono, are under the [SIL Open Font License](web/public/assets/font-licences.txt).
