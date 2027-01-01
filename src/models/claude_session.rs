use laravel::model::{BelongsTo, model};
use laravel::time::Timestamp;

use crate::models::Project;

#[model]
pub struct ClaudeSession {
    pub id: u64,
    pub project_id: u64,
    pub session_uuid: String,
    pub model: Option<String>,
    pub last_seen_at: Timestamp,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub project: BelongsTo<Project>,
}
