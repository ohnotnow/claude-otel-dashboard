export interface Project {
    id: number;
    name: string;
}

export interface ClaudeSession {
    id: number;
    project_id: number;
    session_uuid: string;
    model: string | null;
    last_seen_at: string;
    last_prompt: string | null;
}

export interface Turn {
    trace_id: string;
    prompt: string | null;
    started_at: string;
    last_seen_at: string;
    finished: boolean;
    requests: number;
    tool_calls: number;
    failures: number;
    cost_micros: number;
}

export interface TelemetryEvent {
    id: number;
    project_id: number;
    claude_session_id: number;
    name: string;
    occurred_at: string;
    summary: string | null;
    trace_id: string | null;
    agent_id: string | null;
    model: string | null;
    tool_name: string | null;
    failed: boolean;
    duration_ms: number | null;
    cost_micros: number | null;
    input_tokens: number | null;
    output_tokens: number | null;
    cache_read_tokens: number | null;
    routine: boolean;
}

export interface Failure extends TelemetryEvent {
    /** Why, if Claude Code said. */
    error: string | null;
}

export interface TelemetrySpan {
    id: number;
    trace_id: string;
    span_id: string;
    parent_span_id: string | null;
    name: string;
    summary: string | null;
    failed: boolean;
    started_at: string;
    duration_us: number;
}

export interface Totals {
    prompts: number;
    requests: number;
    tool_calls: number;
    failures: number;
    cost_micros: number;
    input_tokens: number;
    output_tokens: number;
    cache_read_tokens: number;
    cache_creation_tokens: number;
}

export interface Bucket extends Totals {
    starts_at: string;
}

export interface Usage {
    bucket_seconds: number;
    totals: Totals;
    buckets: Bucket[];
    tools: { name: string; calls: number; failures: number; duration_ms: number }[];
}

export interface UpdateNotice {
    version: string;
    released_at: string;
    notes: string;
    update: string;
    restart: string;
}

export interface BridgePage {
    project: Project | null;
    projects: Project[];
    hours: number;
    usage: Usage;
    sessions: ClaudeSession[];
    events: TelemetryEvent[];
}

export interface SessionPage {
    session: ClaudeSession;
    project: Project;
    projects: Project[];
    turns: Turn[];
    /** Model calls Claude Code made for itself, outside any prompt. */
    background: Turn;
    /** Only the newest. */
    events: TelemetryEvent[];
}
