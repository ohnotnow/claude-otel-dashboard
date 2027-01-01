use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::models::{ClaudeSession, Project, TelemetryEvent};
use crate::support::usage::Usage;

const FEED_LENGTH: u64 = 150;

#[laravel::query]
pub struct Period {
    #[default = 3]
    #[validate(min_value(1), max_value(168))]
    pub hours: i64,
}

pub async fn index(Query(period): Query<Period>) -> laravel::Result<Page> {
    bridge(None, period.hours).await
}

pub async fn show(project: Project, Query(period): Query<Period>) -> laravel::Result<Page> {
    bridge(Some(project), period.hours).await
}

async fn bridge(project: Option<Project>, hours: i64) -> laravel::Result<Page> {
    let mut events = TelemetryEvent::query();
    let mut sessions = ClaudeSession::query();

    if let Some(project) = &project {
        events = events.filter(TelemetryEvent::project_id.eq(project.id));
        sessions = sessions.filter(ClaudeSession::project_id.eq(project.id));
    }

    let usage = Usage::over(hours, project.as_ref()).await?;
    let projects = Project::query().order_by(Project::name).get().await?;
    let events = events
        .order_by(TelemetryEvent::id.desc())
        .limit(FEED_LENGTH)
        .get()
        .await?;
    let sessions = sessions
        .order_by(ClaudeSession::last_seen_at.desc())
        .order_by(ClaudeSession::id.desc())
        .limit(12)
        .get()
        .await?;

    Ok(inertia::render(
        "Bridge",
        props! { project, projects, hours, usage, sessions, events },
    ))
}
