package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	summaryLength = 600
	nameLength    = 200
	unlabelled    = "unlabelled"
)

// tellingArguments say what a tool was asked to do, most telling first.
var tellingArguments = []string{
	"full_command", "bash_command", "command", "file_path", "notebook_path", "pattern",
	"url", "query", "skill_name", "subagent_type", "mcp_tool_name", "description",
}

// RecordLogs stores an export's events and returns the new ones. An exporter resends a batch
// when it misses our reply, so some may be stored already.
func (s *Store) RecordLogs(ctx context.Context, export logsExport) ([]Event, error) {
	var stored []Event

	err := s.record(ctx, func(r *recorder) error {
		for _, source := range export.ResourceLogs {
			for _, scope := range source.ScopeLogs {
				for _, record := range scope.LogRecords {
					event, err := r.event(record, record.Attributes.over(source.Resource))
					if err != nil {
						return err
					}
					if event != nil {
						stored = append(stored, *event)
					}
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return stored, nil
}

// RecordTraces stores an export's spans, skipping any already stored.
func (s *Store) RecordTraces(ctx context.Context, export tracesExport) error {
	return s.record(ctx, func(r *recorder) error {
		for _, source := range export.ResourceSpans {
			for _, scope := range source.ScopeSpans {
				for _, span := range scope.Spans {
					if err := r.span(span, span.Attributes.over(source.Resource)); err != nil {
						return err
					}
				}
			}
		}

		return nil
	})
}

// record stores a whole export in one transaction.
func (s *Store) record(ctx context.Context, store func(*recorder) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := store(&recorder{ctx: ctx, tx: tx}); err != nil {
		return err
	}

	return tx.Commit()
}

type recorder struct {
	ctx context.Context
	tx  *sql.Tx
}

// event stores one log record. It returns nil if it was stored before.
func (r *recorder) event(record logRecord, attrs attributes) (*Event, error) {
	session, err := r.session(attrs, mainModel(attrs), record.TimeUnixNano)
	if err != nil {
		return nil, err
	}

	event := Event{
		ProjectID:       session.ProjectID,
		SessionID:       session.ID,
		Name:            eventName(record, attrs),
		OccurredAt:      record.TimeUnixNano,
		Summary:         optional(shorten(eventSummary(attrs), summaryLength)),
		TraceID:         optional(record.TraceID),
		AgentID:         optional(attrs.text("agent_id")),
		Model:           optional(attrs.text("model")),
		ToolName:        optional(attrs.text("tool_name")),
		DurationMS:      attrs.integer("duration_ms"),
		CostMicros:      costMicros(attrs),
		InputTokens:     attrs.integer("input_tokens"),
		OutputTokens:    attrs.integer("output_tokens"),
		CacheReadTokens: attrs.integer("cache_read_tokens"),
	}
	judge(&event, attrs)

	var sequence int64
	if value := attrs.integer("event.sequence"); value != nil {
		sequence = *value
	}
	details, err := json.Marshal(attrs)
	if err != nil {
		return nil, err
	}

	err = r.tx.QueryRowContext(r.ctx, `INSERT INTO events (session_id, name, sequence, occurred_at, summary,
			trace_id, agent_id, model, tool_name, failed, duration_ms, cost_micros, input_tokens,
			output_tokens, cache_read_tokens, cache_creation_tokens, attributes, routine)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING RETURNING id`,
		event.SessionID, event.Name, sequence, event.OccurredAt, event.Summary,
		event.TraceID, event.AgentID, event.Model, event.ToolName, event.Failed, event.DurationMS, event.CostMicros,
		event.InputTokens, event.OutputTokens, event.CacheReadTokens, attrs.integer("cache_creation_tokens"),
		string(details), event.Routine,
	).Scan(&event.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &event, nil
}

func (r *recorder) span(span span, attrs attributes) error {
	session, err := r.session(attrs, nil, span.StartTimeUnixNano)
	if err != nil {
		return err
	}

	details, err := json.Marshal(attrs)
	if err != nil {
		return err
	}
	if span.Events == nil {
		span.Events = []spanEvent{}
	}
	events, err := json.Marshal(span.Events)
	if err != nil {
		return err
	}

	_, err = r.tx.ExecContext(r.ctx, `INSERT INTO spans (session_id, trace_id, span_id, parent_span_id, name,
			summary, failed, started_at, duration_us, attributes, events)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`,
		session.ID, span.TraceID, span.SpanID, optional(span.ParentSpanID), strings.TrimPrefix(span.Name, "claude_code."),
		optional(shorten(spanSummary(span, attrs), summaryLength)), span.isError() || attrs.text("success") == "false",
		span.StartTimeUnixNano, max(span.EndTimeUnixNano-span.StartTimeUnixNano, 0)/1000, string(details), string(events))

	return err
}

// session finds or creates the session these attributes belong to, and notes it was seen.
func (r *recorder) session(attrs attributes, model *string, at nanoseconds) (Session, error) {
	uuid := attrs.text("session.id")
	if uuid == "" {
		uuid = "unknown"
	}
	identifier, name := projectOf(attrs)

	var session Session
	var current string
	err := r.tx.QueryRowContext(r.ctx, `SELECT s.id, s.project_id, s.session_uuid, s.model, s.last_seen_at, p.identifier
		FROM sessions s JOIN projects p ON p.id = s.project_id WHERE s.session_uuid = ?`, uuid).
		Scan(&session.ID, &session.ProjectID, &session.UUID, &session.Model, &session.LastSeenAt, &current)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		session = Session{UUID: uuid, Model: model, LastSeenAt: at}
		if session.ProjectID, err = r.project(identifier, name); err != nil {
			return session, err
		}
		err = r.tx.QueryRowContext(r.ctx, `INSERT INTO sessions (project_id, session_uuid, model, last_seen_at)
			VALUES (?, ?, ?, ?) RETURNING id`, session.ProjectID, uuid, model, at).Scan(&session.ID)

		return session, err
	case err != nil:
		return session, err
	}

	// A project can gain a git remote between runs, and a resumed session keeps its id...
	if current == unlabelled && identifier != unlabelled {
		if session.ProjectID, err = r.project(identifier, name); err != nil {
			return session, err
		}
	}
	if at > session.LastSeenAt {
		session.LastSeenAt = at
		if model != nil {
			session.Model = model
		}
	}
	_, err = r.tx.ExecContext(r.ctx, `UPDATE sessions SET project_id = ?, model = ?, last_seen_at = ? WHERE id = ?`,
		session.ProjectID, session.Model, session.LastSeenAt, session.ID)

	return session, err
}

func (r *recorder) project(identifier, name string) (id int64, err error) {
	// Setting the identifier to itself changes nothing, but makes RETURNING give an existing row's id...
	err = r.tx.QueryRowContext(r.ctx, `INSERT INTO projects (identifier, name) VALUES (?, ?)
		ON CONFLICT (identifier) DO UPDATE SET identifier = excluded.identifier RETURNING id`, identifier, name).Scan(&id)

	return id, err
}

// projectOf names a project by its project.name attribute, or else by the session's git remote.
func projectOf(attrs attributes) (identifier, name string) {
	label := attrs.text("project.name")
	remote := attrs.text("vcs.repository.url.full")

	return firstOf(label, remote, unlabelled), firstOf(label, attrs.text("vcs.repository.name"), remote, "Unlabelled")
}

func eventName(record logRecord, attrs attributes) string {
	body, _ := record.Body.value.(string)
	name := firstOf(attrs.text("event.name"), record.EventName, body, "unknown")

	return shorten(strings.TrimPrefix(name, "claude_code."), nameLength)
}

// judge decides whether an event failed, and whether it's routine. Routine events say nothing
// went wrong, and far outnumber the rest, so the pages leave them out unless asked.
func judge(event *Event, attrs attributes) {
	event.Failed = attrs.text("success") == "false" || attrs.text("decision") == "reject" || isFailure(event.Name)

	switch {
	case strings.HasPrefix(event.Name, "hook_"):
		judgeHook(event, attrs)
	case event.Name == "tool_decision":
		// The tool's result follows, and says what was run...
		event.Routine = attrs.text("decision") == "accept"
	case event.Name == "plugin_loaded", event.Name == "managed_settings_resolved":
		event.Routine = true
	case event.Name == "at_mention":
		// Any @ in a prompt is tried as a mention, including ones never meant as a file...
		event.Failed = false
	}
}

// judgeHook also says which hook ran and how it went.
func judgeHook(event *Event, attrs attributes) {
	summary := firstOf(attrs.text("hook_name"), attrs.text("hook_event"))
	event.Routine = true

	if blocked := attrs.integer("num_blocking"); blocked != nil && *blocked > 0 {
		summary += fmt.Sprintf(", %d blocked", *blocked)
		event.Routine = false
	}
	if failed := attrs.integer("num_non_blocking_error"); failed != nil && *failed > 0 {
		summary += fmt.Sprintf(", %d failed", *failed)
		event.Routine = false
		event.Failed = true
	}

	event.Summary = optional(summary)
}

// mainModel is the model answering the user's prompts. Claude Code also uses smaller ones behind
// the scenes, such as to check the quota or name the session, and subagents can have their own.
func mainModel(attrs attributes) *string {
	source := attrs.text("query_source")
	if attrs.text("agent_id") != "" || (source != "" && !strings.HasPrefix(source, "repl_main_thread")) {
		return nil
	}

	return optional(attrs.text("model"))
}

func isFailure(name string) bool {
	switch name {
	case "api_error", "api_refusal", "api_retries_exhausted", "internal_error":
		return true
	}

	return false
}

func costMicros(attrs attributes) *int64 {
	if micros := attrs.integer("cost_usd_micros"); micros != nil {
		return micros
	}
	if cost := attrs.float("cost_usd"); cost != nil {
		micros := int64(math.Round(*cost * 1_000_000))
		return &micros
	}

	return nil
}

func eventSummary(attrs attributes) string {
	return firstOf(
		attrs.text("prompt"),
		attrs.text("response"),
		tellingArgument(attrs.nested("tool_parameters")),
		tellingArgument(attrs.nested("tool_input")),
		attrs.text("error"),
	)
}

func spanSummary(span span, attrs attributes) string {
	var text string
	switch span.Name {
	case "claude_code.interaction":
		text = attrs.text("user_prompt")
	case "claude_code.llm_request":
		text = attrs.text("model")
	default:
		text = firstOf(attrs.text("full_command"), attrs.text("file_path"), attrs.text("skill_name"),
			attrs.text("subagent_type"), attrs.text("error"), attrs.text("decision"))
	}

	tool := attrs.text("tool_name")
	if tool != "" && text != "" {
		return tool + ": " + text
	}

	return firstOf(text, tool)
}

func tellingArgument(input attributes) string {
	for _, key := range tellingArguments {
		if text, ok := input[key].(string); ok && text != "" {
			return text
		}
	}

	return ""
}

func firstOf(texts ...string) string {
	for _, text := range texts {
		if text != "" {
			return text
		}
	}

	return ""
}

// optional turns "" into a null, in the database and in JSON.
func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// shorten cuts text to a number of characters, not bytes.
func shorten(text string, length int) string {
	count := 0
	for index := range text {
		if count == length {
			return text[:index] + "…"
		}
		count++
	}

	return text
}
