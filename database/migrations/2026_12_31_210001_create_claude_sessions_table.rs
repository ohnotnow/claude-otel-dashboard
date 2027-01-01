use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("claude_sessions", |table| {
            table.id();
            table.foreign_id("project_id").constrained().cascade_on_delete();
            table.string("session_uuid").unique();
            table.string("model").nullable();
            table.timestamp("last_seen_at").index();
            table.timestamps();
        })
        .await
}
