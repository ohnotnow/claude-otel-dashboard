use laravel::http::sse::EventStream;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::actions::telemetry;
use crate::models::TelemetryEvent;

#[laravel::query]
pub struct Since {
    #[default]
    pub after: u64,
}

/// Events as they arrive, starting with any stored since the page last heard from us.
pub async fn index(Query(since): Query<Since>) -> EventStream {
    let mut live = telemetry::subscribe();

    EventStream::channel(async move |sender| {
        let missed = TelemetryEvent::query()
            .filter(TelemetryEvent::id.gt(since.after))
            .order_by(TelemetryEvent::id.desc())
            .limit(500)
            .get()
            .await?;

        for event in missed.into_iter().rev() {
            sender.send(Json(event)).await?;
        }

        // Falling too far behind ends the stream, and the page reconnects to catch up...
        while let Ok(event) = live.recv().await {
            sender.send(Json(event)).await?;
        }

        Ok(())
    })
    .without_end_event()
}

pub async fn show(telemetry_event: TelemetryEvent) -> Json<Value> {
    Json(json!({ "attributes": telemetry_event.attributes }))
}
