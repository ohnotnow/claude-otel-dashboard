use laravel::prelude::*;
use laravel::time::Timestamp;
use serde::de::DeserializeOwned;
use serde::{Deserialize, Deserializer};
use serde_json::{Map, Value};

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct LogsExport {
    pub resource_logs: Vec<ResourceLogs>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct ResourceLogs {
    pub resource: Resource,
    pub scope_logs: Vec<ScopeLogs>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct ScopeLogs {
    pub log_records: Vec<LogRecord>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct LogRecord {
    #[serde(deserialize_with = "nanoseconds")]
    pub time_unix_nano: i128,
    #[serde(deserialize_with = "plain_value")]
    pub body: Value,
    pub event_name: Option<String>,
    pub attributes: Attributes,
    pub trace_id: Option<String>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct TracesExport {
    pub resource_spans: Vec<ResourceSpans>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct ResourceSpans {
    pub resource: Resource,
    pub scope_spans: Vec<ScopeSpans>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct ScopeSpans {
    pub spans: Vec<Span>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct Span {
    pub trace_id: String,
    pub span_id: String,
    pub parent_span_id: Option<String>,
    pub name: String,
    #[serde(deserialize_with = "nanoseconds")]
    pub start_time_unix_nano: i128,
    #[serde(deserialize_with = "nanoseconds")]
    pub end_time_unix_nano: i128,
    pub attributes: Attributes,
    pub events: Vec<SpanEvent>,
    pub status: Status,
}

#[derive(Debug, Default, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct SpanEvent {
    pub name: String,
    pub attributes: Attributes,
}

#[derive(Debug, Default, Deserialize)]
#[serde(default)]
pub struct Status {
    pub code: Value,
}

impl Status {
    pub fn is_error(&self) -> bool {
        self.code == 2 || self.code == "STATUS_CODE_ERROR"
    }
}

#[derive(Debug, Default, Deserialize)]
#[serde(default)]
pub struct Resource {
    pub attributes: Attributes,
}

/// OTLP's list of typed key-value pairs, flattened into a plain JSON object.
#[derive(Clone, Debug, Default)]
pub struct Attributes(Map<String, Value>);

impl Attributes {
    /// These attributes on top of the resource's, which describe the whole process.
    pub fn with_resource(&self, resource: &Resource) -> Self {
        let mut merged = resource.attributes.0.clone();
        merged.extend(self.0.clone());

        Self(merged)
    }

    pub fn text(&self, key: &str) -> Option<String> {
        match self.0.get(key)? {
            Value::String(text) => Some(text.clone()).filter(|text| !text.is_empty()),
            Value::Null => None,
            other => Some(other.to_string()),
        }
    }

    pub fn integer(&self, key: &str) -> Option<i64> {
        match self.0.get(key)? {
            Value::Number(number) => number
                .as_i64()
                .or_else(|| number.as_f64().map(|float| float.round() as i64)),
            Value::String(text) => text
                .parse()
                .ok()
                .or_else(|| text.parse::<f64>().ok().map(|float| float.round() as i64)),
            _ => None,
        }
    }

    pub fn float(&self, key: &str) -> Option<f64> {
        match self.0.get(key)? {
            Value::Number(number) => number.as_f64(),
            Value::String(text) => text.parse().ok(),
            _ => None,
        }
    }

    pub fn is_false(&self, key: &str) -> bool {
        self.text(key).as_deref() == Some("false")
    }

    /// An attribute whose text is itself a JSON object, as tool inputs are.
    pub fn nested(&self, key: &str) -> Option<Map<String, Value>> {
        serde_json::from_str(&self.text(key)?).ok()
    }

    pub fn into_json(self) -> Value {
        Value::Object(self.0)
    }
}

impl<'de> Deserialize<'de> for Attributes {
    fn deserialize<D: Deserializer<'de>>(deserializer: D) -> Result<Self, D::Error> {
        let pairs = Option::<Vec<Value>>::deserialize(deserializer)?.unwrap_or_default();

        Ok(Self(pairs.into_iter().filter_map(key_value).collect()))
    }
}

pub fn read<T: DeserializeOwned>(request: &Request) -> laravel::Result<T> {
    let body = request.content().or_abort(400)?;

    serde_json::from_slice(body)
        .inspect_err(|error| tracing::warn!(%error, "Rejected a telemetry export that isn't OTLP JSON"))
        .ok()
        .or_abort(400)
}

pub fn timestamp(nanoseconds: i128) -> Timestamp {
    Timestamp::from_nanosecond(nanoseconds).unwrap_or_else(|_| laravel::now().timestamp())
}

fn key_value(mut pair: Value) -> Option<(String, Value)> {
    let key = pair.get("key")?.as_str()?.to_owned();

    Some((key, unwrap_any_value(pair["value"].take())))
}

fn unwrap_any_value(value: Value) -> Value {
    let Value::Object(object) = value else {
        return value;
    };

    let Some((kind, mut value)) = object.into_iter().next() else {
        return Value::Null;
    };

    match kind.as_str() {
        // 64-bit integers travel as strings, because JSON numbers can't hold them all...
        "intValue" => match value.as_str().and_then(|text| text.parse::<i64>().ok()) {
            Some(integer) => integer.into(),
            None => value,
        },
        "arrayValue" => match value["values"].take() {
            Value::Array(values) => values.into_iter().map(unwrap_any_value).collect(),
            _ => Value::Array(Vec::new()),
        },
        "kvlistValue" => match value["values"].take() {
            Value::Array(pairs) => Value::Object(pairs.into_iter().filter_map(key_value).collect()),
            _ => Value::Object(Map::new()),
        },
        _ => value,
    }
}

fn plain_value<'de, D: Deserializer<'de>>(deserializer: D) -> Result<Value, D::Error> {
    Value::deserialize(deserializer).map(unwrap_any_value)
}

fn nanoseconds<'de, D: Deserializer<'de>>(deserializer: D) -> Result<i128, D::Error> {
    Ok(match Value::deserialize(deserializer)? {
        Value::String(text) => text.parse().unwrap_or_default(),
        Value::Number(number) => number.as_u64().unwrap_or_default().into(),
        _ => 0,
    })
}
