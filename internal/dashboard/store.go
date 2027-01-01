// Package dashboard stores Claude Code's telemetry and serves it to the browser.
package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

// Store is the SQLite database.
type Store struct{ db *sql.DB }

// Project is a folder or repository that Claude Code ran in.
type Project struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Session is one run of Claude Code.
type Session struct {
	ID         int64       `json:"id"`
	ProjectID  int64       `json:"project_id"`
	UUID       string      `json:"session_uuid"`
	Model      *string     `json:"model"`
	LastSeenAt nanoseconds `json:"last_seen_at"`
	LastPrompt *string     `json:"last_prompt"`
}

// Turn is one prompt and everything Claude Code did about it.
type Turn struct {
	TraceID    string      `json:"trace_id"`
	Prompt     *string     `json:"prompt"`
	StartedAt  nanoseconds `json:"started_at"`
	LastSeenAt nanoseconds `json:"last_seen_at"`
	Finished   bool        `json:"finished"`
	Requests   int64       `json:"requests"`
	ToolCalls  int64       `json:"tool_calls"`
	Failures   int64       `json:"failures"`
	CostMicros int64       `json:"cost_micros"`
}

// Event is something that happened in a session, such as a prompt or a tool call. Its
// attributes can hold whole files, so they are fetched separately.
type Event struct {
	ID              int64       `json:"id"`
	ProjectID       int64       `json:"project_id"`
	SessionID       int64       `json:"claude_session_id"`
	Name            string      `json:"name"`
	OccurredAt      nanoseconds `json:"occurred_at"`
	Summary         *string     `json:"summary"`
	TraceID         *string     `json:"trace_id"`
	AgentID         *string     `json:"agent_id"`
	Model           *string     `json:"model"`
	ToolName        *string     `json:"tool_name"`
	Failed          bool        `json:"failed"`
	DurationMS      *int64      `json:"duration_ms"`
	CostMicros      *int64      `json:"cost_micros"`
	InputTokens     *int64      `json:"input_tokens"`
	OutputTokens    *int64      `json:"output_tokens"`
	CacheReadTokens *int64      `json:"cache_read_tokens"`
	Routine         bool        `json:"routine"`
}

// Span is a timed part of a turn. Its details are fetched separately, like an event's.
type Span struct {
	ID           int64       `json:"id"`
	TraceID      string      `json:"trace_id"`
	SpanID       string      `json:"span_id"`
	ParentSpanID *string     `json:"parent_span_id"`
	Name         string      `json:"name"`
	Summary      *string     `json:"summary"`
	Failed       bool        `json:"failed"`
	StartedAt    nanoseconds `json:"started_at"`
	DurationUS   int64       `json:"duration_us"`
}

// Details is everything Claude Code sent about one event or span.
type Details struct {
	Attributes json.RawMessage `json:"attributes"`
	Events     json.RawMessage `json:"events,omitempty"`
}

// Open opens the database at path, creating or upgrading it as needed.
func Open(path string) (*Store, error) {
	// Captured sessions can hold secrets, so keep other users of this machine out...
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	file.Close()

	// In the address, these apply to every connection in the pool. An immediate transaction
	// queues for the write lock at the start, where busy_timeout applies.
	settings := url.Values{
		// Secure delete overwrites what it deletes, as captured sessions can hold secrets.
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "foreign_keys(1)", "secure_delete(1)"},
		"_txlock": {"immediate"},
	}
	address := "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + settings.Encode()

	db, err := sql.Open("sqlite", address)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}

	store := &Store{db: db}
	if err := store.allowShrinking(); err != nil {
		db.Close()
		return nil, fmt.Errorf("preparing %s: %w", path, err)
	}

	return store, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Resuming a session first starts a new one, which reports that it has started and then stops.
// Leaving out sessions with no prompts hides those.
const hasPrompt = `EXISTS (SELECT 1 FROM events WHERE session_id = sessions.id AND name = 'user_prompt')`

// Projects lists every project with a session worth showing.
func (s *Store) Projects(ctx context.Context) ([]Project, error) {
	return query(ctx, s.db, func(p *Project) []any { return []any{&p.ID, &p.Name} },
		`SELECT id, name FROM projects
		WHERE id IN (SELECT project_id FROM sessions WHERE `+hasPrompt+`) ORDER BY name, id`)
}

// Project finds one project.
func (s *Store) Project(ctx context.Context, id int64) (Project, error) {
	var p Project
	err := s.db.QueryRowContext(ctx, `SELECT id, name FROM projects WHERE id = ?`, id).Scan(&p.ID, &p.Name)

	return p, err
}

const selectSessions = `SELECT id, project_id, session_uuid, model, last_seen_at,
	(SELECT summary FROM events WHERE session_id = sessions.id AND name = 'user_prompt' ORDER BY id DESC LIMIT 1)
	FROM sessions `

func (s *Session) columns() []any {
	return []any{&s.ID, &s.ProjectID, &s.UUID, &s.Model, &s.LastSeenAt, &s.LastPrompt}
}

// Session finds one session.
func (s *Store) Session(ctx context.Context, id int64) (Session, error) {
	var session Session
	err := s.db.QueryRowContext(ctx, selectSessions+`WHERE id = ?`, id).Scan(session.columns()...)

	return session, err
}

// RecentSessions lists the sessions heard from last. A project of 0 means all of them.
func (s *Store) RecentSessions(ctx context.Context, project int64, limit int) ([]Session, error) {
	return query(ctx, s.db, (*Session).columns,
		selectSessions+`WHERE ?1 IN (0, project_id) AND `+hasPrompt+` ORDER BY last_seen_at DESC, id DESC LIMIT ?2`, project, limit)
}

const eventColumns = `e.id, s.project_id, e.session_id, e.name, e.occurred_at, e.summary, e.trace_id,
	e.agent_id, e.model, e.tool_name, e.failed, e.duration_ms, e.cost_micros,
	e.input_tokens, e.output_tokens, e.cache_read_tokens, e.routine`

const fromEvents = ` FROM events e JOIN sessions s ON s.id = e.session_id `

const selectEvents = `SELECT ` + eventColumns + fromEvents

func (e *Event) columns() []any {
	return []any{
		&e.ID, &e.ProjectID, &e.SessionID, &e.Name, &e.OccurredAt, &e.Summary, &e.TraceID,
		&e.AgentID, &e.Model, &e.ToolName, &e.Failed, &e.DurationMS, &e.CostMicros,
		&e.InputTokens, &e.OutputTokens, &e.CacheReadTokens, &e.Routine,
	}
}

// RecentEvents lists the newest events first. A project of 0 means all of them.
func (s *Store) RecentEvents(ctx context.Context, project int64, limit int) ([]Event, error) {
	return s.newestEvents(ctx, "?1 IN (0, s.project_id)", project, limit)
}

// SessionEvents lists one session's newest events first.
func (s *Store) SessionEvents(ctx context.Context, session int64, limit int) ([]Event, error) {
	return s.newestEvents(ctx, "e.session_id = ?1", session, limit)
}

// newestEvents goes back far enough to find limit events that aren't routine, and returns the
// routine ones among them too. A page can then show or hide those without asking again.
func (s *Store) newestEvents(ctx context.Context, condition string, id int64, limit int) ([]Event, error) {
	return query(ctx, s.db, (*Event).columns,
		selectEvents+`WHERE `+condition+` AND e.id >= COALESCE((
			SELECT e.id FROM events e JOIN sessions s ON s.id = e.session_id
			WHERE `+condition+` AND NOT e.routine ORDER BY e.id DESC LIMIT 1 OFFSET ?2 - 1), 0)
		ORDER BY e.id DESC LIMIT ?2 * 8`, id, limit)
}

// Failure is an event that went wrong, and why if Claude Code said so.
type Failure struct {
	Event
	Error *string `json:"error"`
}

const maxFailures = 500

// Failures lists what went wrong since a moment, newest first. A project of 0 means all of them,
// and a tool of "" means anything and not only tools.
func (s *Store) Failures(ctx context.Context, since time.Time, project int64, tool string) ([]Failure, error) {
	return s.failures(ctx, `e.occurred_at >= ?1 AND ?2 IN (0, s.project_id)
		AND (?3 = '' OR (e.name = 'tool_result' AND COALESCE(e.tool_name, 'Unknown') = ?3))`, since.UnixNano(), project, tool)
}

// TurnFailures lists what went wrong in one turn, newest first.
func (s *Store) TurnFailures(ctx context.Context, session int64, trace string) ([]Failure, error) {
	return s.failures(ctx, `e.session_id = ? AND e.trace_id = ?`, session, trace)
}

func (s *Store) failures(ctx context.Context, condition string, args ...any) ([]Failure, error) {
	return query(ctx, s.db, func(f *Failure) []any { return append(f.Event.columns(), &f.Error) },
		`SELECT `+eventColumns+`, e.attributes ->> 'error'`+fromEvents+`WHERE e.failed AND `+condition+
			` ORDER BY e.occurred_at DESC, e.id DESC LIMIT `+strconv.Itoa(maxFailures), args...)
}

// EventsAfter lists the newest events stored since the one with the given id, newest first.
func (s *Store) EventsAfter(ctx context.Context, id int64, limit int) ([]Event, error) {
	return query(ctx, s.db, (*Event).columns,
		selectEvents+`WHERE e.id > ? ORDER BY e.id DESC LIMIT ?`, id, limit)
}

// ClearProject deletes a project and everything recorded for it. A project of 0 means all of them.
func (s *Store) ClearProject(ctx context.Context, id int64) error {
	return s.clear(ctx, `?1 IN (0, project_id)`, id)
}

// ClearSession deletes a session and everything recorded for it.
func (s *Store) ClearSession(ctx context.Context, id int64) error {
	return s.clear(ctx, `id = ?1`, id)
}

const deleteEmptyProjects = `DELETE FROM projects WHERE NOT EXISTS (SELECT 1 FROM sessions WHERE project_id = projects.id)`

// clear deletes the sessions that meet a condition, and any project that leaves empty.
func (s *Store) clear(ctx context.Context, condition string, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, statement := range []string{
		`DELETE FROM spans WHERE session_id IN (SELECT id FROM sessions WHERE ` + condition + `)`,
		`DELETE FROM events WHERE session_id IN (SELECT id FROM sessions WHERE ` + condition + `)`,
		`DELETE FROM sessions WHERE ` + condition,
	} {
		if _, err := tx.ExecContext(ctx, statement, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, deleteEmptyProjects); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	// SQLite leaves deleted rows readable in the file until it's rewritten, and they can hold secrets...
	_, err = s.db.ExecContext(ctx, `VACUUM; PRAGMA wal_checkpoint(TRUNCATE)`)

	return err
}

// Turns lists a session's prompts, newest first, and adds up each one. Claude Code also makes
// model calls of its own, such as for summaries, which come back separately.
func (s *Store) Turns(ctx context.Context, session int64) (turns []Turn, background Turn, err error) {
	type traced struct {
		trace *string
		Turn
	}
	found, err := query(ctx, s.db, func(t *traced) []any {
		return []any{
			&t.trace, &t.Prompt, &t.StartedAt, &t.LastSeenAt, &t.Finished,
			&t.Requests, &t.ToolCalls, &t.Failures, &t.CostMicros,
		}
	}, `SELECT e.trace_id,
			(SELECT summary FROM events WHERE session_id = ?1 AND name = 'user_prompt' AND trace_id = e.trace_id ORDER BY id LIMIT 1),
			MIN(e.occurred_at), MAX(e.occurred_at),
			EXISTS (SELECT 1 FROM spans WHERE trace_id = e.trace_id AND name = 'interaction'),
			COUNT(*) FILTER (WHERE e.name = 'api_request'),
			COUNT(*) FILTER (WHERE e.name = 'tool_result'),
			COUNT(*) FILTER (WHERE e.failed),
			COALESCE(SUM(e.cost_micros) FILTER (WHERE e.name = 'api_request'), 0)
		FROM events e WHERE e.session_id = ?1
		GROUP BY e.trace_id ORDER BY MIN(e.occurred_at) DESC`, session)

	turns = []Turn{}
	for _, turn := range found {
		if turn.trace == nil {
			background = turn.Turn
			continue
		}
		turn.TraceID = *turn.trace
		turns = append(turns, turn.Turn)
	}

	return turns, background, err
}

// TurnMessages lists what was said in one turn, oldest first.
func (s *Store) TurnMessages(ctx context.Context, session int64, trace string) ([]Event, error) {
	return query(ctx, s.db, (*Event).columns,
		selectEvents+`WHERE e.session_id = ? AND e.name IN ('user_prompt', 'assistant_response') AND e.trace_id = ?
		-- naming the session isn't part of the conversation
		AND COALESCE(e.attributes ->> 'query_source', '') <> 'generate_session_title'
		ORDER BY e.occurred_at, e.id`, session, trace)
}

// TurnSpans lists the timed steps of one turn.
func (s *Store) TurnSpans(ctx context.Context, session int64, trace string) ([]Span, error) {
	return query(ctx, s.db, func(p *Span) []any {
		return []any{
			&p.ID, &p.TraceID, &p.SpanID, &p.ParentSpanID, &p.Name, &p.Summary, &p.Failed, &p.StartedAt, &p.DurationUS,
		}
	}, `SELECT id, trace_id, span_id, parent_span_id, name, summary, failed, started_at, duration_us
		FROM spans WHERE session_id = ? AND trace_id = ? ORDER BY started_at, id`, session, trace)
}

// EventDetails is everything sent about one event.
func (s *Store) EventDetails(ctx context.Context, id int64) (Details, error) {
	var d Details
	err := s.db.QueryRowContext(ctx, `SELECT attributes FROM events WHERE id = ?`, id).
		Scan((*[]byte)(&d.Attributes))

	return d, err
}

// SpanDetails is everything sent about one span.
func (s *Store) SpanDetails(ctx context.Context, id int64) (Details, error) {
	var d Details
	err := s.db.QueryRowContext(ctx, `SELECT attributes, events FROM spans WHERE id = ?`, id).
		Scan((*[]byte)(&d.Attributes), (*[]byte)(&d.Events))

	return d, err
}

// query scans every row into a T. The result is never nil, so it reaches the browser as [].
func query[T any](ctx context.Context, db *sql.DB, columns func(*T) []any, statement string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := []T{}
	for rows.Next() {
		var row T
		if err := rows.Scan(columns(&row)...); err != nil {
			return nil, err
		}
		found = append(found, row)
	}

	return found, rows.Err()
}
