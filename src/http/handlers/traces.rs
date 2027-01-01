use laravel::prelude::*;
use serde_json::{Value, json};

use crate::actions::telemetry;
use crate::support::otlp;

pub async fn store(request: Request) -> laravel::Result<Json<Value>> {
    telemetry::record_traces(otlp::read(&request)?).await?;

    Ok(Json(json!({})))
}
