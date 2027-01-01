# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]
### Added
- The Sessions panel can show every session in the history. It used to stop at the newest 12.

### Changed
- Times from before today include the date.

### Fixed
- Durations that round up to a whole minute no longer appear as "1m 60s".

## [0.2.1] - 2027-01-01
### Changed
- The programs are about 1 MB bigger, as they keep the function names that let a vulnerability scanner tell what's really used.

### Security
- Updated the tools that build and test the pages, as `vite-plus` and `ws` had published vulnerabilities. Neither is part of the program.
- Security problems can be reported privately from the repository's Security tab.
- The latest release is checked for published vulnerabilities every week.

## [0.2.0] - 2027-01-01
### Added
- A note on the page when there's a newer release, with its date and how to install it. The program asks GitHub once a week, starting a week after you first run it. `--update-check-days` changes how often, and 0 turns it off.
- The README explains how to update, including when it's running in the background with launchd or systemd.

### Changed
- The fonts are built into the program. Opening a page used to fetch them from fonts.bunny.net.

### Security
- Browsers are told not to let the pages load from, or send to, anywhere but the dashboard.

## [0.1.0] - 2027-01-01
### Added
- A live dashboard of what Claude Code is doing, for every project at once or just one: spend, prompts, API calls, tool calls, cache hits and failures, over the last hour to 7 days.
- A page for each session with a line per prompt, showing its time, cost, tool calls and failures. Opening one shows what was said and a timeline of where the time went.
- Lists of what failed, and why where Claude Code says, from the Failures total, a tool's "failed" count or an opened prompt.
- An activity list that hides routine events such as hooks and approved tool calls until asked for them.
- Streamer mode, which covers prompts, commands and output on screen.
- A "Red alert" when Claude Code's calls to the API have been failing.
- Limits on history: 7 days or 500 MB, whichever comes first. `--keep-days` and `--max-mb` change them.
- Buttons to clear a session, a project or everything.
- `--port` and `CLAUDE_DASHBOARD_PORT` to use a port other than 1701, and `--db` to keep the database somewhere else.
- `run_claude.sh`, which starts Claude Code with its telemetry pointed at the dashboard.
- Example launchd and systemd files for leaving it running in the background.
- `version`, which says when a newer release is out, and `self-update`, which installs it.
- Programs for Mac and Linux, on Intel and ARM.

[Unreleased]: https://github.com/ohnotnow/claude-otel-dashboard/compare/v0.2.1...HEAD
[0.2.1]: https://github.com/ohnotnow/claude-otel-dashboard/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/ohnotnow/claude-otel-dashboard/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/ohnotnow/claude-otel-dashboard/releases/tag/v0.1.0
