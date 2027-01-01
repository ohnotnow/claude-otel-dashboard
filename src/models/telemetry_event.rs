use laravel::model::model;
use laravel::time::Timestamp;
use serde_json::Value;

#[model]
pub struct TelemetryEvent {
    pub id: u64,
    pub project_id: u64,
    pub claude_session_id: u64,
    pub name: String,
    pub sequence: i64,
    pub occurred_at: Timestamp,
    pub summary: Option<String>,
    pub prompt_id: Option<String>,
    pub trace_id: Option<String>,
    pub agent_id: Option<String>,
    pub model: Option<String>,
    pub tool_name: Option<String>,
    pub tool_use_id: Option<String>,
    pub failed: bool,
    pub duration_ms: Option<i64>,
    pub cost_micros: Option<i64>,
    pub input_tokens: Option<i64>,
    pub output_tokens: Option<i64>,
    pub cache_read_tokens: Option<i64>,
    pub cache_creation_tokens: Option<i64>,
    // Can hold whole prompts and files, so pages fetch it one event at a time...
    #[serde(skip)]
    pub attributes: Value,
    #[serde(skip)]
    pub created_at: Timestamp,
    #[serde(skip)]
    pub updated_at: Timestamp,
}
