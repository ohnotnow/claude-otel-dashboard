use std::collections::HashMap;
use std::sync::LazyLock;

use laravel::db;
use laravel::model::{FoundOrCreated, create, update};
use laravel::time::Timestamp;
use serde_json::{Map, Value, json};
use tokio::sync::broadcast;

use crate::models::{ClaudeSession, Project, TelemetryEvent, TelemetrySpan};
use crate::support::otlp::{Attributes, LogRecord, LogsExport, Span, TracesExport, timestamp};

const SUMMARY_LENGTH: usize = 600;

/// What a tool was asked to do, most telling argument first.
const TELLING_ARGUMENTS: [&str; 12] = [
    "full_command",
    "bash_command",
    "command",
    "file_path",
    "notebook_path",
    "pattern",
    "url",
    "query",
    "skill_name",
    "subagent_type",
    "mcp_tool_name",
    "description",
];

static LIVE_EVENTS: LazyLock<broadcast::Sender<TelemetryEvent>> = LazyLock::new(|| broadcast::channel(2048).0);

/// Every event stored from now on, as soon as its batch commits.
pub fn subscribe() -> broadcast::Receiver<TelemetryEvent> {
    LIVE_EVENTS.subscribe()
}

pub async fn record_logs(export: LogsExport) -> laravel::Result<()> {
    let events = db::transaction(async |_| {
        let mut sessions = Sessions::default();
        let mut events = Vec::new();

        for resource_logs in &export.resource_logs {
            let records = resource_logs.scope_logs.iter().flat_map(|scope| &scope.log_records);

            for record in records {
                let attributes = record.attributes.with_resource(&resource_logs.resource);

                events.extend(store_event(record, attributes, &mut sessions).await?);
            }
        }

        Ok(events)
    })
    .await?;

    for event in events {
        // Sending only fails when nobody is watching...
        let _ = LIVE_EVENTS.send(event);
    }

    Ok(())
}

pub async fn record_traces(export: TracesExport) -> laravel::Result<()> {
    db::transaction(async |_| {
        let mut sessions = Sessions::default();

        for resource_spans in &export.resource_spans {
            for span in resource_spans.scope_spans.iter().flat_map(|scope| &scope.spans) {
                let attributes = span.attributes.with_resource(&resource_spans.resource);

                store_span(span, attributes, &mut sessions).await?;
            }
        }

        Ok(())
    })
    .await
}

async fn store_event(
    record: &LogRecord,
    attributes: Attributes,
    sessions: &mut Sessions,
) -> laravel::Result<Option<TelemetryEvent>> {
    let occurred_at = timestamp(record.time_unix_nano);
    let model = attributes.text("model");
    let session = sessions.seen(&attributes, model.clone(), occurred_at).await?;

    let name = event_name(record, &attributes);
    let failed = attributes.is_false("success")
        || attributes.text("decision").as_deref() == Some("reject")
        || matches!(
            name.as_str(),
            "api_error" | "api_refusal" | "api_retries_exhausted" | "internal_error"
        );

    let event = TelemetryEvent::first_or_create(
        TelemetryEvent::claude_session_id.eq(session.id)
            & TelemetryEvent::occurred_at.eq(occurred_at)
            & TelemetryEvent::sequence.eq(attributes.integer("event.sequence").unwrap_or_default())
            & TelemetryEvent::name.eq(&name),
        create!(TelemetryEvent {
            project_id: session.project_id,
            summary: summary(&attributes),
            prompt_id: attributes.text("prompt.id"),
            trace_id: record.trace_id.clone().filter(|id| !id.is_empty()),
            agent_id: attributes.text("agent_id"),
            model,
            tool_name: attributes.text("tool_name"),
            tool_use_id: attributes.text("tool_use_id"),
            failed,
            duration_ms: attributes.integer("duration_ms"),
            cost_micros: cost_micros(&attributes),
            input_tokens: attributes.integer("input_tokens"),
            output_tokens: attributes.integer("output_tokens"),
            cache_read_tokens: attributes.integer("cache_read_tokens"),
            cache_creation_tokens: attributes.integer("cache_creation_tokens"),
            attributes: attributes.into_json(),
            ..
        }),
    )
    .found_or_created()
    .await?;

    // An exporter resends a batch when it misses our reply, so a repeat isn't news...
    Ok(match event {
        FoundOrCreated::Created(event) => Some(event),
        FoundOrCreated::Found(_) => None,
    })
}

async fn store_span(span: &Span, attributes: Attributes, sessions: &mut Sessions) -> laravel::Result<()> {
    let started_at = timestamp(span.start_time_unix_nano);
    let session = sessions.seen(&attributes, None, started_at).await?;

    let events: Value = span
        .events
        .iter()
        .map(|event| json!({ "name": event.name, "attributes": event.attributes.clone().into_json() }))
        .collect();

    TelemetrySpan::first_or_create(
        TelemetrySpan::trace_id.eq(&span.trace_id) & TelemetrySpan::span_id.eq(&span.span_id),
        create!(TelemetrySpan {
            project_id: session.project_id,
            claude_session_id: session.id,
            parent_span_id: span.parent_span_id.clone().filter(|id| !id.is_empty()),
            name: span.name.trim_start_matches("claude_code."),
            summary: span_summary(span, &attributes),
            failed: span.status.is_error() || attributes.is_false("success"),
            started_at,
            duration_us: duration_us(span),
            attributes: attributes.into_json(),
            events,
            ..
        }),
    )
    .await?;

    Ok(())
}

/// The sessions one export mentions, so each is looked up once.
#[derive(Default)]
struct Sessions(HashMap<String, ClaudeSession>);

impl Sessions {
    async fn seen(
        &mut self,
        attributes: &Attributes,
        model: Option<String>,
        at: Timestamp,
    ) -> laravel::Result<&ClaudeSession> {
        let uuid = attributes.text("session.id").unwrap_or_else(|| "unknown".to_owned());

        if !self.0.contains_key(&uuid) {
            let project = Project::reporting(attributes).await?;

            let session = ClaudeSession::first_or_create(
                ClaudeSession::session_uuid.eq(&uuid),
                create!(ClaudeSession {
                    project_id: project.id,
                    model: model.clone(),
                    last_seen_at: at,
                    ..
                }),
            )
            .await?;

            self.0.insert(uuid.clone(), session);
        }

        let session = self.0.get_mut(&uuid).expect("the session was just inserted");

        if at > session.last_seen_at {
            let model = model.or_else(|| session.model.clone());

            update!(session {
                last_seen_at: at,
                model
            })
            .await?;
        }

        Ok(session)
    }
}

fn event_name(record: &LogRecord, attributes: &Attributes) -> String {
    let name = attributes
        .text("event.name")
        .or_else(|| record.event_name.clone())
        .or_else(|| record.body.as_str().map(str::to_owned))
        .unwrap_or_else(|| "unknown".to_owned());

    shorten(name.trim_start_matches("claude_code."), 200)
}

fn cost_micros(attributes: &Attributes) -> Option<i64> {
    attributes.integer("cost_usd_micros").or_else(|| {
        attributes
            .float("cost_usd")
            .map(|dollars| (dollars * 1_000_000.0).round() as i64)
    })
}

fn duration_us(span: &Span) -> i64 {
    let nanoseconds = (span.end_time_unix_nano - span.start_time_unix_nano).max(0);

    i64::try_from(nanoseconds / 1_000).unwrap_or(i64::MAX)
}

fn summary(attributes: &Attributes) -> Option<String> {
    let text = attributes
        .text("prompt")
        .or_else(|| attributes.text("response"))
        .or_else(|| {
            attributes
                .nested("tool_parameters")
                .and_then(|input| telling_argument(&input))
        })
        .or_else(|| {
            attributes
                .nested("tool_input")
                .and_then(|input| telling_argument(&input))
        })
        .or_else(|| attributes.text("error"))?;

    Some(shorten(&text, SUMMARY_LENGTH))
}

fn span_summary(span: &Span, attributes: &Attributes) -> Option<String> {
    let text = match span.name.as_str() {
        "claude_code.interaction" => attributes.text("user_prompt"),
        "claude_code.llm_request" => attributes.text("model"),
        _ => [
            "full_command",
            "file_path",
            "skill_name",
            "subagent_type",
            "error",
            "decision",
        ]
        .iter()
        .find_map(|key| attributes.text(key)),
    }?;

    Some(match attributes.text("tool_name") {
        Some(tool) => shorten(&format!("{tool}: {text}"), SUMMARY_LENGTH),
        None => shorten(&text, SUMMARY_LENGTH),
    })
}

fn telling_argument(input: &Map<String, Value>) -> Option<String> {
    TELLING_ARGUMENTS
        .iter()
        .find_map(|key| input.get(*key)?.as_str())
        .map(str::to_owned)
}

fn shorten(text: &str, length: usize) -> String {
    match text.char_indices().nth(length) {
        Some((end, _)) => format!("{}…", &text[..end]),
        None => text.to_owned(),
    }
}
