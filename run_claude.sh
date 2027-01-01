#!/bin/sh
# Starts Claude Code with its telemetry going to the dashboard. Run it from your project's
# folder. Anything you add is passed on to claude, such as: run_claude.sh --continue
#
# An "env" block in ~/.claude/settings.json overrides these, so use one or the other.

port="${CLAUDE_DASHBOARD_PORT:-1701}"

# 1. Turn on telemetry, with traces for the timeline of each turn
export CLAUDE_CODE_ENABLE_TELEMETRY=1
export CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1
export OTEL_LOGS_EXPORTER=otlp
export OTEL_TRACES_EXPORTER=otlp

# 2. Send it to the dashboard, which only reads JSON
export OTEL_EXPORTER_OTLP_PROTOCOL=http/json
export OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:$port"
export OTEL_LOGS_EXPORT_INTERVAL=1000
export OTEL_TRACES_EXPORT_INTERVAL=1000

# 3. Include what was said and done. Take out any you'd rather not record
export OTEL_LOG_USER_PROMPTS=1
export OTEL_LOG_ASSISTANT_RESPONSES=1
export OTEL_LOG_TOOL_DETAILS=1
export OTEL_LOG_TOOL_CONTENT=1

# 4. Name the project after this folder. Some characters have to be escaped
project=$(basename "$PWD" | sed 's/%/%25/g; s/ /%20/g; s/,/%2C/g; s/;/%3B/g; s/=/%3D/g')
export OTEL_RESOURCE_ATTRIBUTES="project.name=$project"

exec claude "$@"
