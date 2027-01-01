use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("telemetry_spans", |table| {
            table.id();
            table.foreign_id("project_id").constrained().cascade_on_delete();
            table.foreign_id("claude_session_id").constrained().cascade_on_delete();
            table.string("trace_id").length(32);
            table.string("span_id").length(16);
            table.string("parent_span_id").length(16).nullable();
            table.string("name");
            table.text("summary").nullable();
            table.boolean("failed");
            table.timestamp("started_at");
            table.big_integer("duration_us");
            table.json("attributes");
            table.json("events");
            table.timestamps();

            table.unique(["trace_id", "span_id"]);
            table.index(["claude_session_id", "started_at"]);
        })
        .await
}
