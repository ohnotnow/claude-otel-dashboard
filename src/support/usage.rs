use std::collections::BTreeMap;

use laravel::db::{self, col};
use laravel::time::{Timestamp, ToSpan};
use serde::Serialize;

use crate::models::Project;

const BUCKETS: i64 = 48;

/// Spend, tokens and tool use over the last few hours, for one project or all of them.
#[derive(Debug, Serialize)]
pub struct Usage {
    pub bucket_seconds: i64,
    pub totals: Bucket,
    pub buckets: Vec<Bucket>,
    pub tools: Vec<ToolUsage>,
    pub models: Vec<ModelUsage>,
}

#[derive(Clone, Debug, Default, Serialize)]
pub struct Bucket {
    pub starts_at: Option<Timestamp>,
    pub prompts: i64,
    pub requests: i64,
    pub tool_calls: i64,
    pub failures: i64,
    pub cost_micros: i64,
    pub input_tokens: i64,
    pub output_tokens: i64,
    pub cache_read_tokens: i64,
    pub cache_creation_tokens: i64,
}

#[derive(Debug, Default, Serialize)]
pub struct ToolUsage {
    pub name: String,
    pub calls: i64,
    pub failures: i64,
    pub duration_ms: i64,
}

#[derive(Debug, Default, Serialize)]
pub struct ModelUsage {
    pub name: String,
    pub requests: i64,
    pub cost_micros: i64,
}

#[derive(db::FromRow)]
struct Row {
    name: String,
    occurred_at: Timestamp,
    failed: bool,
    model: Option<String>,
    tool_name: Option<String>,
    duration_ms: Option<i64>,
    cost_micros: Option<i64>,
    input_tokens: Option<i64>,
    output_tokens: Option<i64>,
    cache_read_tokens: Option<i64>,
    cache_creation_tokens: Option<i64>,
}

impl Usage {
    pub async fn over(hours: i64, project: Option<&Project>) -> laravel::Result<Self> {
        let bucket_seconds = hours * 3600 / BUCKETS;
        let now = laravel::now().timestamp().as_second();
        let first_bucket = now / bucket_seconds - BUCKETS + 1;
        let since = Timestamp::from_second(first_bucket * bucket_seconds)?;

        let mut query = db::table("telemetry_events")
            .select([
                "name",
                "occurred_at",
                "failed",
                "model",
                "tool_name",
                "duration_ms",
                "cost_micros",
                "input_tokens",
                "output_tokens",
                "cache_read_tokens",
                "cache_creation_tokens",
            ])
            .filter(col("occurred_at").ge(since));

        if let Some(project) = project {
            query = query.filter(col("project_id").eq(project.id));
        }

        let rows: Vec<Row> = query.get().await?;

        let mut totals = Bucket::default();
        let mut tools = BTreeMap::<String, ToolUsage>::new();
        let mut models = BTreeMap::<String, ModelUsage>::new();
        let mut buckets = (0..BUCKETS)
            .map(|index| {
                Ok(Bucket {
                    starts_at: Some(since.checked_add((index * bucket_seconds).seconds())?),
                    ..Bucket::default()
                })
            })
            .collect::<laravel::Result<Vec<_>>>()?;

        for row in &rows {
            let index = row.occurred_at.as_second() / bucket_seconds - first_bucket;

            totals.add(row);

            // A clock that runs ahead can date an event after the last bucket...
            if let Some(bucket) = usize::try_from(index).ok().and_then(|index| buckets.get_mut(index)) {
                bucket.add(row);
            }

            if row.name == "tool_result" {
                let name = row.tool_name.clone().unwrap_or_else(|| "Unknown".to_owned());
                let tool = tools.entry(name).or_default();

                tool.calls += 1;
                tool.failures += i64::from(row.failed);
                tool.duration_ms += row.duration_ms.unwrap_or_default();
            }

            if row.name == "api_request" {
                let name = row.model.clone().unwrap_or_else(|| "Unknown".to_owned());
                let model = models.entry(name).or_default();

                model.requests += 1;
                model.cost_micros += row.cost_micros.unwrap_or_default();
            }
        }

        let mut tools: Vec<_> = tools
            .into_iter()
            .map(|(name, tool)| ToolUsage { name, ..tool })
            .collect();
        tools.sort_by_key(|tool| -tool.calls);

        let mut models: Vec<_> = models
            .into_iter()
            .map(|(name, model)| ModelUsage { name, ..model })
            .collect();
        models.sort_by_key(|model| -model.cost_micros);

        Ok(Self {
            bucket_seconds,
            totals,
            buckets,
            tools,
            models,
        })
    }
}

impl Bucket {
    fn add(&mut self, row: &Row) {
        self.failures += i64::from(row.failed);

        match row.name.as_str() {
            "user_prompt" => self.prompts += 1,
            "tool_result" => self.tool_calls += 1,
            "api_request" => {
                self.requests += 1;
                self.cost_micros += row.cost_micros.unwrap_or_default();
                self.input_tokens += row.input_tokens.unwrap_or_default();
                self.output_tokens += row.output_tokens.unwrap_or_default();
                self.cache_read_tokens += row.cache_read_tokens.unwrap_or_default();
                self.cache_creation_tokens += row.cache_creation_tokens.unwrap_or_default();
            }
            _ => {}
        }
    }
}
