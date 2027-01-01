use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::TelemetrySpan;

pub async fn show(telemetry_span: TelemetrySpan) -> Json<Value> {
    Json(json!({ "attributes": telemetry_span.attributes, "events": telemetry_span.events }))
}
