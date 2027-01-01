use laravel::model::model;
use laravel::time::Timestamp;
use serde_json::Value;

#[model]
pub struct TelemetrySpan {
    pub id: u64,
    pub project_id: u64,
    pub claude_session_id: u64,
    pub trace_id: String,
    pub span_id: String,
    pub parent_span_id: Option<String>,
    pub name: String,
    pub summary: Option<String>,
    pub failed: bool,
    pub started_at: Timestamp,
    pub duration_us: i64,
    // Can hold whole prompts and files, so pages fetch these one span at a time...
    #[serde(skip)]
    pub attributes: Value,
    #[serde(skip)]
    pub events: Value,
    #[serde(skip)]
    pub created_at: Timestamp,
    #[serde(skip)]
    pub updated_at: Timestamp,
}
