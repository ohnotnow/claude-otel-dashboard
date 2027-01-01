use app::actions::telemetry;
use app::models::{ClaudeSession, Project, TelemetryEvent, TelemetrySpan};
use laravel::testing::prelude::*;
use serde_json::Value;

fn attributes(pairs: Value) -> Value {
    pairs
        .as_object()
        .unwrap()
        .iter()
        .map(|(key, value)| match value {
            Value::Number(number) => json!({ "key": key, "value": { "intValue": number.to_string() } }),
            other => json!({ "key": key, "value": { "stringValue": other } }),
        })
        .collect()
}

fn log_export(project: &str, record: Value) -> Value {
    json!({ "resourceLogs": [{
        "resource": { "attributes": attributes(json!({ "project.name": project })) },
        "scopeLogs": [{ "logRecords": [{
            "timeUnixNano": "1798750000123456789",
            "body": { "stringValue": "claude_code.event" },
            "attributes": attributes(record),
            "traceId": "0af7651916cd43dd8448eb211c80319c",
        }] }],
    }] })
}

fn span_export(name: &str, extra: Value) -> Value {
    json!({ "resourceSpans": [{
        "resource": { "attributes": attributes(json!({ "project.name": "alpha" })) },
        "scopeSpans": [{ "spans": [{
            "traceId": "0af7651916cd43dd8448eb211c80319c",
            "spanId": "b7ad6b7169203331",
            "parentSpanId": "00f067aa0ba902b7",
            "name": name,
            "startTimeUnixNano": "1798750000000000000",
            "endTimeUnixNano": "1798750001500000000",
            "attributes": attributes(extra),
            "events": [{
                "name": "tool.output",
                "timeUnixNano": "1798750001000000000",
                "attributes": attributes(json!({ "output": "hello from the shell" })),
            }],
            "status": { "code": 0 },
        }] }],
    }] })
}

#[laravel::test]
async fn an_api_request_is_stored_with_its_cost_and_tokens(app: Application) -> laravel::Result<()> {
    let export = log_export(
        "alpha",
        json!({
            "event.name": "api_request",
            "event.sequence": 7,
            "session.id": "session-one",
            "model": "claude-test",
            "cost_usd": "0.0125",
            "input_tokens": 120,
            "output_tokens": "45",
            "cache_read_tokens": 9000,
        }),
    );

    app.post("/api/v1/logs").json(export).await.assert_ok();

    let event = TelemetryEvent::query().first_or_fail().await?;
    let project = Project::find_or_fail(event.project_id).await?;

    assert_eq!(event.name, "api_request");
    assert_eq!(event.cost_micros, Some(12_500));
    assert_eq!(event.input_tokens, Some(120));
    assert_eq!(event.output_tokens, Some(45));
    assert_eq!(event.cache_read_tokens, Some(9000));
    assert_eq!(event.trace_id.as_deref(), Some("0af7651916cd43dd8448eb211c80319c"));
    assert_eq!(project.name, "alpha");

    Ok(())
}

#[laravel::test]
async fn a_tool_call_keeps_its_full_command_unmasked(app: Application) -> laravel::Result<()> {
    let command = "curl -H 'X-Api-Key: 1234abcd' http://127.0.0.1/orders";

    app.post("/api/v1/logs")
        .json(log_export(
            "alpha",
            json!({
                "event.name": "tool_result",
                "session.id": "session-one",
                "tool_name": "Bash",
                "success": "false",
                "tool_parameters": json!({ "bash_command": "curl", "full_command": command }).to_string(),
            }),
        ))
        .await
        .assert_ok();

    let event = TelemetryEvent::query().first_or_fail().await?;

    assert_eq!(event.summary.as_deref(), Some(command));
    assert!(event.failed);

    Ok(())
}

#[laravel::test]
async fn a_resent_batch_is_stored_once(app: Application) {
    let logs = log_export(
        "alpha",
        json!({ "event.name": "user_prompt", "session.id": "one", "prompt": "Hi" }),
    );
    let traces = span_export("claude_code.tool", json!({ "session.id": "one" }));

    for _ in 0..2 {
        app.post("/api/v1/logs").json(logs.clone()).await.assert_ok();
        app.post("/api/v1/traces").json(traces.clone()).await.assert_ok();
    }

    app.assert_database_count("telemetry_events", 1).await;
    app.assert_database_count("telemetry_spans", 1).await;
}

#[laravel::test]
async fn a_span_is_stored_with_its_timing_and_tool_output(app: Application) -> laravel::Result<()> {
    app.post("/api/v1/traces")
        .json(span_export(
            "claude_code.tool",
            json!({
                "session.id": "session-one",
                "tool_name": "Bash",
                "full_command": "echo hello",
            }),
        ))
        .await
        .assert_ok();

    let span = TelemetrySpan::query().first_or_fail().await?;

    assert_eq!(span.name, "tool");
    assert_eq!(span.duration_us, 1_500_000);
    assert_eq!(span.parent_span_id.as_deref(), Some("00f067aa0ba902b7"));
    assert_eq!(span.summary.as_deref(), Some("Bash: echo hello"));

    app.get(format!("/spans/{}", span.id))
        .await
        .assert_ok()
        .assert_see("hello from the shell");

    Ok(())
}

#[laravel::test]
async fn sessions_without_a_label_are_named_after_their_repository(app: Application) -> laravel::Result<()> {
    let mut export = log_export(
        "",
        json!({
            "event.name": "user_prompt",
            "session.id": "session-one",
            "vcs.repository.url.full": "https://git.test/crew/holodeck",
            "vcs.repository.name": "holodeck",
        }),
    );
    export["resourceLogs"][0]["resource"] = json!({});

    app.post("/api/v1/logs").json(export).await.assert_ok();

    let project = Project::query().first_or_fail().await?;

    assert_eq!(project.name, "holodeck");
    assert_eq!(project.identifier, "https://git.test/crew/holodeck");

    Ok(())
}

#[laravel::test]
async fn a_body_that_is_not_otlp_json_is_refused(app: Application) {
    app.post("/api/v1/logs")
        .json(json!({ "resourceLogs": "nonsense" }))
        .await
        .assert_bad_request();
    app.assert_database_count("telemetry_events", 0).await;
}

#[laravel::test]
async fn the_bridge_shows_every_project_and_a_project_page_shows_only_its_own(app: Application) -> laravel::Result<()> {
    for name in ["alpha", "beta"] {
        let mut export = log_export(
            name,
            json!({
                "event.name": "api_request",
                "session.id": format!("session-{name}"),
                "cost_usd_micros": 500,
            }),
        );
        let now = laravel::now().timestamp().as_nanosecond().to_string();
        export["resourceLogs"][0]["scopeLogs"][0]["logRecords"][0]["timeUnixNano"] = json!(now);

        app.post("/api/v1/logs").json(export).await.assert_ok();
    }

    let alpha = Project::query()
        .filter(Project::name.eq("alpha"))
        .first_or_fail()
        .await?;

    let response = app.get("/").await;
    response
        .assert_inertia()
        .component("Bridge")
        .has_count("projects", 2)
        .has_count("events", 2)
        .has_count("sessions", 2)
        .equals("usage.totals.cost_micros", 1000);

    let response = app.get(format!("/projects/{}", alpha.id)).await;
    response
        .assert_inertia()
        .component("Bridge")
        .has_count("projects", 2)
        .has_count("events", 1)
        .has_count("sessions", 1)
        .equals("usage.totals.cost_micros", 500);

    Ok(())
}

#[laravel::test]
async fn a_session_page_leaves_out_other_sessions(app: Application) -> laravel::Result<()> {
    for id in ["mine", "other"] {
        app.post("/api/v1/logs")
            .json(log_export(
                "alpha",
                json!({ "event.name": "user_prompt", "session.id": id }),
            ))
            .await
            .assert_ok();
    }

    app.post("/api/v1/traces")
        .json(span_export("claude_code.interaction", json!({ "session.id": "mine" })))
        .await
        .assert_ok();

    let session = ClaudeSession::query()
        .filter(ClaudeSession::session_uuid.eq("mine"))
        .first_or_fail()
        .await?;

    let response = app.get(format!("/sessions/{}", session.id)).await;
    response
        .assert_inertia()
        .component("Session")
        .equals("session.session_uuid", "mine")
        .has_count("events", 1)
        .has_count("spans", 1);

    Ok(())
}

#[laravel::test]
async fn watchers_hear_about_an_event_once_it_is_stored(app: Application) -> laravel::Result<()> {
    let mut live = telemetry::subscribe();
    let prompt = "watchers_hear_about_an_event";

    app.post("/api/v1/logs")
        .json(log_export(
            "alpha",
            json!({ "event.name": "user_prompt", "session.id": "one", "prompt": prompt }),
        ))
        .await
        .assert_ok();

    // Other tests share this process's channel...
    let event = loop {
        let event = live.recv().await.expect("the channel stays open");

        if event.summary.as_deref() == Some(prompt) {
            break event;
        }
    };

    assert_eq!(event.name, "user_prompt");

    Ok(())
}

#[laravel::test]
async fn only_this_machines_own_addresses_are_answered(app: Application) {
    for host in [
        "127.0.0.1:8000",
        "claude-otel-dashboard.bothy.localhost",
        "bridge.tail1234.ts.net",
    ] {
        app.get("/").header("host", host).await.assert_ok();
    }

    for host in ["evil.example", "localhost.evil.example"] {
        app.get("/").header("host", host).await.assert_forbidden();
        app.get("/")
            .header("host", host)
            .header("x-forwarded-host", "localhost")
            .await
            .assert_forbidden();
    }
}
