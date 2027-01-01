use laravel::http::middleware::LimitBody;
use laravel::prelude::*;
use serde_json::json;

use crate::http::handlers::{logs, traces};

pub fn routes(route: &mut Router) {
    route.get("/version", async || Json(json!({ "laravel": laravel::VERSION })));

    route.post("/v1/logs", logs::store).middleware(LimitBody::megabytes(64));
    route
        .post("/v1/traces", traces::store)
        .middleware(LimitBody::megabytes(64));
}
