package dashboard

import (
	"database/sql"
	"fmt"
)

// migrations is a forward-only list: migrations[v] takes the database from version v-1 to v.
// Never edit one that has been released. Append another instead.
var migrations = []string{
	"",
	// v1. Times are nanoseconds since 1970, and attributes hold everything Claude Code sent.
	`CREATE TABLE projects (
		id         INTEGER PRIMARY KEY,
		identifier TEXT NOT NULL UNIQUE,
		name       TEXT NOT NULL
	);
	CREATE TABLE sessions (
		id           INTEGER PRIMARY KEY,
		project_id   INTEGER NOT NULL REFERENCES projects(id),
		session_uuid TEXT    NOT NULL UNIQUE,
		model        TEXT,
		last_seen_at INTEGER NOT NULL
	);
	CREATE INDEX idx_sessions_project   ON sessions(project_id);
	CREATE INDEX idx_sessions_last_seen ON sessions(last_seen_at);
	CREATE TABLE events (
		id                    INTEGER PRIMARY KEY,
		session_id            INTEGER NOT NULL REFERENCES sessions(id),
		name                  TEXT    NOT NULL,
		sequence              INTEGER NOT NULL,
		occurred_at           INTEGER NOT NULL,
		summary               TEXT,
		trace_id              TEXT,
		agent_id              TEXT,
		model                 TEXT,
		tool_name             TEXT,
		failed                INTEGER NOT NULL,
		duration_ms           INTEGER,
		cost_micros           INTEGER,
		input_tokens          INTEGER,
		output_tokens         INTEGER,
		cache_read_tokens     INTEGER,
		cache_creation_tokens INTEGER,
		attributes            TEXT    NOT NULL,
		UNIQUE (session_id, occurred_at, sequence, name)
	);
	CREATE INDEX idx_events_occurred ON events(occurred_at);
	CREATE TABLE spans (
		id             INTEGER PRIMARY KEY,
		session_id     INTEGER NOT NULL REFERENCES sessions(id),
		trace_id       TEXT    NOT NULL,
		span_id        TEXT    NOT NULL,
		parent_span_id TEXT,
		name           TEXT    NOT NULL,
		summary        TEXT,
		failed         INTEGER NOT NULL,
		started_at     INTEGER NOT NULL,
		duration_us    INTEGER NOT NULL,
		attributes     TEXT    NOT NULL,
		events         TEXT    NOT NULL,
		UNIQUE (trace_id, span_id)
	);
	CREATE INDEX idx_spans_session ON spans(session_id, started_at);`,
	// v2: tell hooks that just ran from hooks that failed or blocked something (see judgeHook).
	`ALTER TABLE events ADD COLUMN routine_hook INTEGER NOT NULL DEFAULT 0;
	UPDATE events SET
		routine_hook = COALESCE(attributes ->> 'num_blocking', 0) + COALESCE(attributes ->> 'num_non_blocking_error', 0) = 0,
		failed       = COALESCE(attributes ->> 'num_non_blocking_error', 0) + 0 > 0,
		summary      = COALESCE(attributes ->> 'hook_name', attributes ->> 'hook_event')
			|| IIF(COALESCE(attributes ->> 'num_blocking', 0) + 0 > 0, ', ' || (attributes ->> 'num_blocking') || ' blocked', '')
			|| IIF(COALESCE(attributes ->> 'num_non_blocking_error', 0) + 0 > 0, ', ' || (attributes ->> 'num_non_blocking_error') || ' failed', '')
	WHERE name GLOB 'hook_*';`,
	// v3: more than hooks can be routine, and an @ that matches nothing isn't a failure (see judge).
	`ALTER TABLE events RENAME COLUMN routine_hook TO routine;
	UPDATE events SET routine = 1 WHERE name = 'plugin_loaded' OR (name = 'tool_decision' AND attributes ->> 'decision' = 'accept');
	UPDATE events SET failed = 0 WHERE name = 'at_mention';`,
	// v4: find a session's prompts, and everything that followed each, without reading every event.
	// Also name the tools that gave no other summary.
	`CREATE INDEX idx_events_turn ON events(session_id, name, trace_id);
	UPDATE spans SET summary = attributes ->> 'tool_name' WHERE name = 'tool' AND summary IS NULL;`,
	// v5: AUTOINCREMENT, so clearing the data never reuses an event's id. Open pages tell new
	// events from old by id. SQLite can only add it by copying the table.
	`CREATE TABLE new_events (
		id                    INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id            INTEGER NOT NULL REFERENCES sessions(id),
		name                  TEXT    NOT NULL,
		sequence              INTEGER NOT NULL,
		occurred_at           INTEGER NOT NULL,
		summary               TEXT,
		trace_id              TEXT,
		agent_id              TEXT,
		model                 TEXT,
		tool_name             TEXT,
		failed                INTEGER NOT NULL,
		duration_ms           INTEGER,
		cost_micros           INTEGER,
		input_tokens          INTEGER,
		output_tokens         INTEGER,
		cache_read_tokens     INTEGER,
		cache_creation_tokens INTEGER,
		attributes            TEXT    NOT NULL,
		routine               INTEGER NOT NULL DEFAULT 0,
		UNIQUE (session_id, occurred_at, sequence, name)
	);
	INSERT INTO new_events (id, session_id, name, sequence, occurred_at, summary, trace_id, agent_id, model, tool_name, failed, duration_ms,
			cost_micros, input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, attributes, routine)
		SELECT id, session_id, name, sequence, occurred_at, summary, trace_id, agent_id, model, tool_name, failed, duration_ms,
			cost_micros, input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, attributes, routine
		FROM events;
	DROP TABLE events;
	ALTER TABLE new_events RENAME TO events;
	CREATE INDEX idx_events_occurred ON events(occurred_at);
	CREATE INDEX idx_events_turn ON events(session_id, name, trace_id);`,
	// v6: a session's model is the one answering the user (see mainModel).
	`UPDATE sessions SET model = (SELECT model FROM events WHERE session_id = sessions.id AND name = 'api_request'
		AND attributes ->> 'query_source' LIKE 'repl\_main\_thread%' ESCAPE '\' AND agent_id IS NULL ORDER BY id DESC LIMIT 1);
	UPDATE events SET routine = 1 WHERE name = 'managed_settings_resolved';`,
	// v7: the last look for a newer release, so restarting doesn't cause another.
	`CREATE TABLE update_check (
		id          INTEGER PRIMARY KEY CHECK (id = 1),
		checked_at  INTEGER NOT NULL,
		version     TEXT    NOT NULL,
		released_at INTEGER NOT NULL
	);`,
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}

	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return err
	}
	if current >= len(migrations) {
		return fmt.Errorf("the database is from a newer release (version %d, this one knows up to %d)", current, len(migrations)-1)
	}

	for version := current + 1; version < len(migrations); version++ {
		if err := applyMigration(db, version); err != nil {
			return fmt.Errorf("migration %d: %w", version, err)
		}
	}

	return nil
}

func applyMigration(db *sql.DB, version int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(migrations[version]); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_version (version) VALUES (?)`, version); err != nil {
		return err
	}

	return tx.Commit()
}
