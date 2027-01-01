use laravel::prelude::*;

use crate::http::handlers::{claude_sessions, projects, telemetry_events, telemetry_spans};

pub fn routes(route: &mut Router) {
    route.get("/", projects::index);
    route.get("/projects/{project}", projects::show);
    route.get("/sessions/{claude_session}", claude_sessions::show);
    route.get("/events", telemetry_events::index);
    route.get("/events/{telemetry_event}", telemetry_events::show);
    route.get("/spans/{telemetry_span}", telemetry_spans::show);

    route.fallback(async || laravel::abort(404));
}
