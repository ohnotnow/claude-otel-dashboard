use laravel::inertia::{self, Page, props};

use crate::models::{ClaudeSession, Project, TelemetryEvent, TelemetrySpan};

pub async fn show(claude_session: ClaudeSession) -> laravel::Result<Page> {
    let project = Project::find_or_fail(claude_session.project_id).await?;

    let spans = TelemetrySpan::query()
        .filter(TelemetrySpan::claude_session_id.eq(claude_session.id))
        .order_by(TelemetrySpan::started_at.desc())
        .order_by(TelemetrySpan::id.desc())
        .limit(1500)
        .get()
        .await?;

    let events = TelemetryEvent::query()
        .filter(TelemetryEvent::claude_session_id.eq(claude_session.id))
        .order_by(TelemetryEvent::id.desc())
        .limit(300)
        .get()
        .await?;

    let projects = Project::query().order_by(Project::name).get().await?;

    Ok(inertia::render(
        "Session",
        props! { session => claude_session, project, projects, spans, events },
    ))
}
