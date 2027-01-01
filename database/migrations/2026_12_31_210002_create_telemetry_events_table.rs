use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("telemetry_events", |table| {
            table.id();
            table.foreign_id("project_id").constrained().cascade_on_delete();
            table.foreign_id("claude_session_id").constrained().cascade_on_delete();
            table.string("name");
            table.big_integer("sequence");
            table.timestamp("occurred_at");
            table.text("summary").nullable();
            table.string("prompt_id").nullable();
            table.string("trace_id").nullable();
            table.string("agent_id").nullable();
            table.string("model").nullable();
            table.string("tool_name").nullable();
            table.string("tool_use_id").nullable();
            table.boolean("failed");
            table.big_integer("duration_ms").nullable();
            table.big_integer("cost_micros").nullable();
            table.big_integer("input_tokens").nullable();
            table.big_integer("output_tokens").nullable();
            table.big_integer("cache_read_tokens").nullable();
            table.big_integer("cache_creation_tokens").nullable();
            table.json("attributes");
            table.timestamps();

            table
                .unique(["claude_session_id", "occurred_at", "sequence", "name"])
                .name("telemetry_events_delivery_unique");
            table.index(["project_id", "occurred_at"]);
            table.index("occurred_at");
        })
        .await
}
