package dashboard

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ohnotnow/claude-otel-dashboard/internal/selfupdate"
)

type object = map[string]any

const traceID = "0af7651916cd43dd8448eb211c80319c"

type app struct {
	*testing.T
	store   *Store
	handler http.Handler
}

func newApp(t *testing.T) app {
	t.Helper()

	// A space, because the default folder on a Mac is "Application Support"...
	store, err := Open(filepath.Join(t.TempDir(), "Application Support", "telemetry.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	pages := fstest.MapFS{"index.html": {Data: []byte("<title>Dashboard</title>")}}

	return app{t, store, NewServer(store, pages, nil)}
}

func (a app) send(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.Helper()

	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Host = "127.0.0.1:1701"
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response := httptest.NewRecorder()
	a.handler.ServeHTTP(response, request)

	return response
}

func (a app) post(path string, export object) {
	a.Helper()

	body, err := json.Marshal(export)
	if err != nil {
		a.Fatal(err)
	}
	if response := a.send("POST", path, string(body)); response.Code != 200 {
		a.Fatalf("POST %s: %d %s", path, response.Code, response.Body)
	}
}

// get decodes a page's JSON into the given value.
func (a app) get(path string, into any) {
	a.Helper()

	response := a.send("GET", path, "")
	if response.Code != 200 {
		a.Fatalf("GET %s: %d %s", path, response.Code, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), into); err != nil {
		a.Fatal(err)
	}
}

func (a app) events() []Event {
	a.Helper()

	events, err := a.store.RecentEvents(a.Context(), 0, 1000)
	if err != nil {
		a.Fatal(err)
	}

	return events
}

func (a app) count(table string) (count int) {
	a.Helper()

	if err := a.store.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		a.Fatal(err)
	}

	return count
}

func pairs(values object) []object {
	list := []object{}
	for key, value := range values {
		if number, ok := value.(int); ok {
			list = append(list, object{"key": key, "value": object{"intValue": fmt.Sprint(number)}})
			continue
		}
		list = append(list, object{"key": key, "value": object{"stringValue": value}})
	}

	return list
}

func logExport(project string, at int64, record object) object {
	return object{"resourceLogs": []object{{
		"resource": object{"attributes": pairs(object{"project.name": project})},
		"scopeLogs": []object{{"logRecords": []object{{
			"timeUnixNano": fmt.Sprint(at),
			"body":         object{"stringValue": "claude_code.event"},
			"attributes":   pairs(record),
			"traceId":      traceID,
		}}}},
	}}}
}

func spanExport(project, name string, record object) object {
	return object{"resourceSpans": []object{{
		"resource": object{"attributes": pairs(object{"project.name": project})},
		"scopeSpans": []object{{"spans": []object{{
			"traceId":           traceID,
			"spanId":            "b7ad6b7169203331",
			"parentSpanId":      "00f067aa0ba902b7",
			"name":              name,
			"startTimeUnixNano": "1798750000000000000",
			"endTimeUnixNano":   "1798750001500000000",
			"attributes":        pairs(record),
			"events": []object{{
				"name":         "tool.output",
				"timeUnixNano": "1798750001000000000",
				"attributes":   pairs(object{"output": "hello from the shell"}),
			}},
			"status": object{"code": 0},
		}}}},
	}}}
}

const someTime = 1798750000123456789

func value[T any](pointer *T) any {
	if pointer == nil {
		return nil
	}

	return *pointer
}

func expect(t testing.TB, what string, got, want any) {
	t.Helper()

	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestAnAPIRequestIsStoredWithItsCostAndTokens(t *testing.T) {
	app := newApp(t)

	app.post("/v1/logs", logExport("alpha", someTime, object{
		"event.name": "api_request", "event.sequence": 7, "session.id": "session-one", "model": "claude-test",
		"cost_usd": "0.0125", "input_tokens": 120, "output_tokens": "45", "cache_read_tokens": 9000,
	}))

	event := app.events()[0]
	project, err := app.store.Project(t.Context(), event.ProjectID)
	if err != nil {
		t.Fatal(err)
	}

	expect(t, "name", event.Name, "api_request")
	expect(t, "cost", value(event.CostMicros), int64(12_500))
	expect(t, "input tokens", value(event.InputTokens), int64(120))
	expect(t, "output tokens", value(event.OutputTokens), int64(45))
	expect(t, "cache reads", value(event.CacheReadTokens), int64(9000))
	expect(t, "trace", value(event.TraceID), traceID)
	expect(t, "project", project.Name, "alpha")
}

func TestAToolCallKeepsItsFullCommandUnmasked(t *testing.T) {
	app := newApp(t)
	command := "curl -H 'X-Api-Key: 1234abcd' http://127.0.0.1/orders"
	parameters, _ := json.Marshal(object{"bash_command": "curl", "full_command": command})

	app.post("/v1/logs", logExport("alpha", someTime, object{
		"event.name": "tool_result", "session.id": "one", "tool_name": "Bash", "success": "false",
		"tool_parameters": string(parameters),
	}))

	event := app.events()[0]
	expect(t, "summary", value(event.Summary), command)
	expect(t, "failed", event.Failed, true)

	var details struct{ Attributes map[string]string }
	app.get(fmt.Sprintf("/api/events/%d", event.ID), &details)
	expect(t, "tool_parameters", details.Attributes["tool_parameters"], string(parameters))
}

func TestAResentBatchIsStoredOnce(t *testing.T) {
	app := newApp(t)

	for range 2 {
		app.post("/v1/logs", logExport("alpha", someTime, object{"event.name": "user_prompt", "session.id": "one", "prompt": "Hi"}))
		app.post("/v1/traces", spanExport("alpha", "claude_code.tool", object{"session.id": "one"}))
	}

	expect(t, "events", app.count("events"), 1)
	expect(t, "spans", app.count("spans"), 1)
	expect(t, "sessions", app.count("sessions"), 1)
	expect(t, "projects", app.count("projects"), 1)
}

func TestASpanIsStoredWithItsTimingAndToolOutput(t *testing.T) {
	app := newApp(t)

	app.post("/v1/traces", spanExport("alpha", "claude_code.tool", object{
		"session.id": "one", "tool_name": "Bash", "full_command": "echo hello",
	}))

	spans, err := app.store.TurnSpans(t.Context(), 1, traceID)
	if err != nil || len(spans) != 1 {
		t.Fatalf("got %v, %v", spans, err)
	}
	expect(t, "name", spans[0].Name, "tool")
	expect(t, "duration", spans[0].DurationUS, int64(1_500_000))
	expect(t, "parent", value(spans[0].ParentSpanID), "00f067aa0ba902b7")
	expect(t, "summary", value(spans[0].Summary), "Bash: echo hello")
	expect(t, "failed", spans[0].Failed, false)

	var details struct {
		Events []struct {
			Name       string
			Attributes map[string]string
		}
	}
	app.get(fmt.Sprintf("/api/spans/%d", spans[0].ID), &details)
	expect(t, "output", details.Events[0].Attributes["output"], "hello from the shell")
}

func TestAToolThatSaysNothingElseIsNamed(t *testing.T) {
	app := newApp(t)

	app.post("/v1/traces", spanExport("alpha", "claude_code.tool", object{"session.id": "one", "tool_name": "Poll"}))

	spans, err := app.store.TurnSpans(t.Context(), 1, traceID)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "summary", value(spans[0].Summary), "Poll")
}

func TestASessionWithoutALabelIsNamedAfterItsRepository(t *testing.T) {
	app := newApp(t)

	app.post("/v1/logs", logExport("", someTime, object{
		"event.name": "user_prompt", "session.id": "one",
		"vcs.repository.url.full": "https://git.test/crew/holodeck", "vcs.repository.name": "holodeck",
	}))

	projects, err := app.store.Projects(t.Context())
	if err != nil || len(projects) != 1 {
		t.Fatalf("got %v, %v", projects, err)
	}
	expect(t, "name", projects[0].Name, "holodeck")
}

func TestASessionResumedAfterItsProjectGainsARemoteMovesToIt(t *testing.T) {
	app := newApp(t)
	repository := object{
		"event.name": "user_prompt", "session.id": "one",
		"vcs.repository.url.full": "https://git.test/crew/holodeck", "vcs.repository.name": "holodeck",
	}

	app.post("/v1/traces", spanExport("", "claude_code.hook", object{"session.id": "one"}))
	app.post("/v1/traces", spanExport("", "claude_code.hook", object{"session.id": "nameless"}))
	app.post("/v1/logs", logExport("", someTime, object{"event.name": "user_prompt", "session.id": "nameless"}))
	app.post("/v1/logs", logExport("", someTime, repository))
	app.post("/v1/traces", spanExport("", "claude_code.tool", object{"session.id": "one"}))

	names := map[string]string{}
	projects, _ := app.store.Projects(t.Context())
	sessions, _ := app.store.Sessions(t.Context(), 0)
	for _, session := range sessions {
		for _, project := range projects {
			if project.ID == session.ProjectID {
				names[session.UUID] = project.Name
			}
		}
	}
	expect(t, "the session with a repository", names["one"], "holodeck")
	expect(t, "the other session", names["nameless"], "Unlabelled")
}

func TestABodyThatIsNotOTLPJSONIsRefused(t *testing.T) {
	app := newApp(t)

	for _, body := range []string{`{"resourceLogs": "nonsense"}`, "\x0a\x02protobuf", ""} {
		expect(t, body, app.send("POST", "/v1/logs", body).Code, http.StatusBadRequest)
	}
	expect(t, "events", app.count("events"), 0)
}

func TestEveryKindOfAttributeIsUnwrapped(t *testing.T) {
	var attrs attributes
	err := json.Unmarshal([]byte(`[
		{"key": "big", "value": {"intValue": "9007199254740993"}},
		{"key": "number", "value": {"intValue": 42}},
		{"key": "ratio", "value": {"doubleValue": 0.5}},
		{"key": "yes", "value": {"boolValue": true}},
		{"key": "list", "value": {"arrayValue": {"values": [{"stringValue": "a"}, {"intValue": "2"}]}}},
		{"key": "map", "value": {"kvlistValue": {"values": [{"key": "inner", "value": {"stringValue": "b"}}]}}},
		{"key": "empty", "value": {}},
		{"value": {"stringValue": "no key"}},
		"nonsense"
	]`), &attrs)
	if err != nil {
		t.Fatal(err)
	}

	encoded, _ := json.Marshal(attrs)
	expect(t, "attributes", string(encoded),
		`{"big":9007199254740993,"empty":null,"list":["a",2],"map":{"inner":"b"},"number":42,"ratio":0.5,"yes":true}`)
}

type bridgePage struct {
	Project  *Project
	Projects []Project
	Events   []struct{ ID int64 }
	Sessions []struct{ ID int64 }
	Usage    struct {
		Totals  Totals
		Buckets []Totals
		Tools   []ToolUsage
	}
}

func TestTheBridgeShowsEveryProjectAndAProjectPageShowsOnlyItsOwn(t *testing.T) {
	app := newApp(t)
	now := time.Now().UnixNano()
	for _, name := range []string{"alpha", "beta"} {
		app.post("/v1/logs", logExport(name, now, object{"event.name": "user_prompt", "session.id": "session-" + name}))
		app.post("/v1/logs", logExport(name, now, object{
			"event.name": "api_request", "session.id": "session-" + name, "cost_usd_micros": 500,
		}))
		app.post("/v1/logs", logExport(name, now, object{
			"event.name": "tool_result", "session.id": "session-" + name, "tool_name": "Bash", "success": "false", "duration_ms": 20,
		}))
	}

	var all, one bridgePage
	app.get("/api/projects", &all)
	app.get("/api/projects/1?hours=24", &one)

	expect(t, "all: projects", len(all.Projects), 2)
	expect(t, "all: events", len(all.Events), 6)
	expect(t, "all: sessions", len(all.Sessions), 2)
	expect(t, "all: cost", all.Usage.Totals.CostMicros, int64(1000))
	expect(t, "all: tools", all.Usage.Tools[0], ToolUsage{"Bash", 2, 2, 40})
	expect(t, "all: latest bucket", all.Usage.Buckets[len(all.Usage.Buckets)-1].CostMicros, int64(1000))

	expect(t, "one: project", one.Project.Name, "alpha")
	expect(t, "one: projects", len(one.Projects), 2)
	expect(t, "one: events", len(one.Events), 3)
	expect(t, "one: sessions", len(one.Sessions), 1)
	expect(t, "one: cost", one.Usage.Totals.CostMicros, int64(500))
	expect(t, "one: tools", one.Usage.Tools[0], ToolUsage{"Bash", 1, 1, 20})
}

func TestFailuresAreListedWithTheirReasons(t *testing.T) {
	app := newApp(t)
	now := time.Now()
	record := func(project string, age time.Duration, values object) {
		values["session.id"] = project
		app.post("/v1/logs", logExport(project, now.Add(-age).UnixNano(), values))
	}
	record("alpha", time.Minute, object{"event.name": "tool_result", "tool_name": "Read", "success": "false", "error": "No such file"})
	record("alpha", 2*time.Minute, object{"event.name": "tool_result", "tool_name": "Bash", "success": "false"})
	record("alpha", 3*time.Minute, object{"event.name": "tool_result", "tool_name": "Bash", "success": "true"})
	record("alpha", 4*time.Minute, object{"event.name": "tool_decision", "tool_name": "Bash", "decision": "reject"})
	record("beta", 5*time.Minute, object{"event.name": "api_error", "error": "Overloaded"})
	record("beta", 2*time.Hour, object{"event.name": "api_error"})

	since := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	for path, want := range map[string]string{
		"/api/failures?since=" + since:                          "tool_result tool_result tool_decision api_error",
		"/api/failures?since=" + since + "&project=2":           "api_error",
		"/api/failures?since=" + since + "&tool=Bash":           "tool_result",
		"/api/failures?since=" + since + "&tool=Bash&project=2": "",
	} {
		var failures []struct{ Name string }
		app.get(path, &failures)
		names := []string{}
		for _, failure := range failures {
			names = append(names, failure.Name)
		}
		expect(t, path, strings.Join(names, " "), want)
	}

	var failures []Failure
	app.get("/api/failures?since="+since, &failures)
	expect(t, "reason", value(failures[0].Error), "No such file")
	expect(t, "no reason", value(failures[1].Error), nil)

	var turn struct{ Failures []Failure }
	app.get("/api/sessions/2/turns/"+traceID, &turn)
	expect(t, "the turn's failures", len(turn.Failures), 2)

	expect(t, "no time", app.send("GET", "/api/failures", "").Code, 400)
}

func TestUsageLeavesOutAnythingBeforeThePeriod(t *testing.T) {
	app := newApp(t)
	now := time.Now()
	for _, age := range []time.Duration{0, 30 * time.Minute, 2 * time.Hour} {
		app.post("/v1/logs", logExport("alpha", now.Add(-age).UnixNano(), object{"event.name": "user_prompt", "session.id": "one"}))
	}

	usage, err := app.store.Usage(t.Context(), 1, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	var charted int64
	for _, bucket := range usage.Buckets {
		charted += bucket.Prompts
	}
	expect(t, "total", usage.Totals.Prompts, int64(2))
	expect(t, "charted", charted, int64(2))
}

func TestABadPeriodOrAMissingPageIsRefused(t *testing.T) {
	app := newApp(t)

	for path, status := range map[string]int{
		"/api/projects?hours=0":   400,
		"/api/projects?hours=169": 400,
		"/api/projects?hours=abc": 400,
		"/api/projects/99":        404,
		"/api/sessions/99":        404,
		"/api/sessions/abc":       404,
		"/api/events/99":          404,
		"/api/spans/99":           404,
		"/nowhere":                404,
		"/":                       200,
		"/projects/1":             200,
		"/sessions/1":             200,
	} {
		expect(t, path, app.send("GET", path, "").Code, status)
	}
}

func TestRoutineEventsAreToldFromOnesWorthSeeing(t *testing.T) {
	app := newApp(t)
	for i, counts := range []object{{}, {"num_blocking": 1}, {"num_blocking": "0", "num_non_blocking_error": "2"}} {
		counts["event.name"] = "hook_execution_complete"
		counts["session.id"] = "one"
		counts["event.sequence"] = i
		counts["hook_name"] = "PreToolUse:Bash"
		app.post("/v1/logs", logExport("alpha", someTime, counts))
	}
	for _, record := range []object{
		{"event.name": "tool_decision", "decision": "accept"},
		{"event.name": "tool_decision", "decision": "reject", "event.sequence": 1},
		{"event.name": "plugin_loaded"},
		{"event.name": "at_mention", "success": "false"},
		{"event.name": "tool_result", "success": "false"},
	} {
		record["session.id"] = "one"
		app.post("/v1/logs", logExport("alpha", someTime, record))
	}

	check := func(when string) {
		t.Helper()
		events := app.events()
		for i, want := range []struct {
			summary         any
			routine, failed bool
		}{
			{nil, false, true},
			{nil, false, false},
			{nil, true, false},
			{nil, false, true},
			{nil, true, false},
			{"PreToolUse:Bash, 2 failed", false, true},
			{"PreToolUse:Bash, 1 blocked", false, false},
			{"PreToolUse:Bash", true, false},
		} {
			expect(t, when+": summary", value(events[i].Summary), want.summary)
			expect(t, when+": routine", events[i].Routine, want.routine)
			expect(t, when+": failed", events[i].Failed, want.failed)
		}
	}
	check("as stored")

	// Events from before version 2 should end up the same. Version 1 already had the right
	// failures, apart from hooks and mentions...
	if _, err := app.store.db.Exec(`ALTER TABLE events DROP COLUMN routine;
		UPDATE events SET failed = 0, summary = NULL WHERE name GLOB 'hook_*';
		UPDATE events SET failed = 1 WHERE name = 'at_mention'`); err != nil {
		t.Fatal(err)
	}
	if _, err := app.store.db.Exec(migrations[2] + migrations[3]); err != nil {
		t.Fatal(err)
	}
	check("after migrating")
}

func TestRoutineEventsDoNotCrowdOutTheRest(t *testing.T) {
	app := newApp(t)
	for i := range 12 {
		name := "hook_execution_start"
		if i%4 == 0 {
			name = "user_prompt"
		}
		app.post("/v1/logs", logExport("alpha", someTime, object{"event.name": name, "session.id": "one", "event.sequence": i}))
	}
	app.post("/v1/logs", logExport("beta", someTime, object{"event.name": "user_prompt", "session.id": "two"}))

	for what, get := range map[string]func() ([]Event, error){
		"project": func() ([]Event, error) { return app.store.RecentEvents(t.Context(), 1, 2) },
		"session": func() ([]Event, error) { return app.store.SessionEvents(t.Context(), 1, 2) },
	} {
		events, err := get()
		if err != nil {
			t.Fatal(err)
		}
		prompts := 0
		for _, event := range events {
			if !event.Routine {
				prompts++
			}
		}
		expect(t, what+": prompts", prompts, 2)
		expect(t, what+": events", len(events), 8)
	}
}

func TestAnEmptyDatabaseSendsListsRatherThanNulls(t *testing.T) {
	app := newApp(t)

	body := app.send("GET", "/api/projects", "").Body.String()
	for _, list := range []string{"projects", "sessions", "events", "tools"} {
		if !strings.Contains(body, fmt.Sprintf("%q:[]", list)) {
			t.Errorf("%s isn't an empty list in %s", list, body)
		}
	}
}

type sessionPage struct {
	Session    Session
	Turns      []Turn
	Background Turn
}

func TestASessionIsHiddenUntilItsFirstPrompt(t *testing.T) {
	app := newApp(t)
	app.post("/v1/logs", logExport("alpha", someTime, object{"event.name": "plugin_loaded", "session.id": "one"}))
	app.post("/v1/logs", logExport("beta", someTime, object{"event.name": "user_prompt", "session.id": "two"}))

	check := func(when string, want int) {
		t.Helper()
		var page bridgePage
		app.get("/api/projects", &page)
		expect(t, when+": projects", len(page.Projects), want)
		expect(t, when+": sessions", len(page.Sessions), want)
	}
	check("before", 1)

	app.post("/v1/logs", logExport("alpha", someTime, object{"event.name": "user_prompt", "session.id": "one"}))
	check("after", 2)
}

func TestEverySessionIsListedNewestFirst(t *testing.T) {
	app := newApp(t)
	const sessions = 30
	for i := range sessions {
		app.post("/v1/logs", logExport("alpha", someTime+int64(i)*1000, object{"event.name": "user_prompt", "session.id": fmt.Sprint(i)}))
	}

	var page bridgePage
	app.get("/api/projects", &page)
	if len(page.Sessions) != sessions {
		t.Fatalf("got %d sessions, want %d", len(page.Sessions), sessions)
	}
	expect(t, "first", page.Sessions[0].ID, int64(sessions))
	expect(t, "last", page.Sessions[sessions-1].ID, int64(1))
}

func TestASessionsModelIsTheOneAnsweringTheUser(t *testing.T) {
	app := newApp(t)
	for i, record := range []object{
		{"model": "main", "query_source": "repl_main_thread:outputStyle:Concise"},
		{"model": "small", "query_source": "quota_check"},
		{"model": "small", "query_source": "generate_session_title"},
		{"model": "helper", "query_source": "repl_main_thread", "agent_id": "a1"},
	} {
		record["event.name"] = "api_request"
		record["session.id"] = "one"
		app.post("/v1/logs", logExport("alpha", someTime+int64(i)*1000, record))
	}

	check := func(when string) {
		t.Helper()
		session, err := app.store.Session(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		expect(t, when, value(session.Model), "main")
	}
	check("as stored")

	if _, err := app.store.db.Exec("UPDATE sessions SET model = 'small';" + migrations[6]); err != nil {
		t.Fatal(err)
	}
	check("after migrating")
}

func TestClearingASessionLeavesTheOthers(t *testing.T) {
	app := newApp(t)
	for i, session := range []string{"alpha-one", "alpha-two", "beta-one"} {
		project, _, _ := strings.Cut(session, "-")
		app.post("/v1/logs", logExport(project, someTime, object{"event.name": "user_prompt", "session.id": session, "prompt": session}))
		span := spanExport(project, "claude_code.tool", object{"session.id": session})
		span["resourceSpans"].([]object)[0]["scopeSpans"].([]object)[0]["spans"].([]object)[0]["spanId"] = fmt.Sprint(i)
		app.post("/v1/traces", span)
	}

	expect(t, "a session that isn't there", app.send("DELETE", "/api/sessions/99", "").Code, 404)
	expect(t, "another website", app.send("DELETE", "/api/sessions/1", "", "Origin", "https://evil.example").Code, 403)
	expect(t, "events after those", app.count("events"), 3)

	expect(t, "clearing one of alpha's", app.send("DELETE", "/api/sessions/1", "").Code, 204)
	expect(t, "events", app.count("events"), 2)
	expect(t, "spans", app.count("spans"), 2)
	expect(t, "projects", app.count("projects"), 2)
	expect(t, "the one cleared", app.send("GET", "/api/sessions/1", "").Code, 404)
	expect(t, "the one kept", app.send("GET", "/api/sessions/2", "").Code, 200)

	expect(t, "clearing beta's only session", app.send("DELETE", "/api/sessions/3", "").Code, 204)
	expect(t, "projects once beta is empty", app.count("projects"), 1)
}

func TestClearingAProjectLeavesTheOthers(t *testing.T) {
	app := newApp(t)
	for _, name := range []string{"alpha", "beta"} {
		app.post("/v1/logs", logExport(name, someTime, object{"event.name": "user_prompt", "session.id": name, "prompt": "secret-" + name}))
		span := spanExport(name, "claude_code.tool", object{"session.id": name})
		span["resourceSpans"].([]object)[0]["scopeSpans"].([]object)[0]["spans"].([]object)[0]["spanId"] = name
		app.post("/v1/traces", span)
	}
	counts := func(what string, want int) {
		t.Helper()
		for _, table := range []string{"projects", "sessions", "events", "spans"} {
			expect(t, what+": "+table, app.count(table), want)
		}
	}

	expect(t, "a project that isn't there", app.send("DELETE", "/api/projects/99", "").Code, 404)
	expect(t, "a malformed project", app.send("DELETE", "/api/projects/abc", "").Code, 404)
	expect(t, "another website", app.send("DELETE", "/api/projects", "", "Origin", "https://evil.example").Code, 403)
	counts("after those", 2)

	expect(t, "clearing beta", app.send("DELETE", "/api/projects/2", "").Code, 204)
	counts("without beta", 1)
	expect(t, "what's left", value(app.events()[0].Summary), "secret-alpha")

	expect(t, "clearing everything", app.send("DELETE", "/api/projects", "").Code, 204)
	counts("with nothing", 0)

	var path string
	if err := app.store.db.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&path); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, path + "-wal"} {
		contents, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		expect(t, "secrets left in "+filepath.Base(file), strings.Contains(string(contents), "secret-"), false)
	}

	app.post("/v1/logs", logExport("alpha", someTime, object{"event.name": "user_prompt", "session.id": "alpha"}))
	expect(t, "the next event's id", app.events()[0].ID, int64(3))
}

func TestASessionPageAddsUpEachPrompt(t *testing.T) {
	app := newApp(t)
	record := func(session, trace string, at int64, values object) {
		values["session.id"] = session
		export := logExport("alpha", at, values)
		export["resourceLogs"].([]object)[0]["scopeLogs"].([]object)[0]["logRecords"].([]object)[0]["traceId"] = trace
		app.post("/v1/logs", export)
	}

	record("mine", "first", 1000, object{"event.name": "user_prompt", "prompt": "Engage"})
	record("mine", "first", 2000, object{"event.name": "api_request", "cost_usd_micros": 30})
	record("mine", "first", 3000, object{"event.name": "tool_result", "success": "false"})
	record("mine", "first", 4000, object{"event.name": "assistant_response", "response": "Engaged"})
	record("mine", "first", 4500, object{
		"event.name": "assistant_response", "query_source": "generate_session_title", "response": "A title",
	})
	record("mine", "", 5000, object{"event.name": "api_request", "cost_usd_micros": 7})
	record("mine", "second", 6000, object{"event.name": "user_prompt", "prompt": "Make it so"})
	record("other", "third", 7000, object{"event.name": "user_prompt", "prompt": "Tea"})

	span := spanExport("alpha", "claude_code.interaction", object{"session.id": "mine"})
	span["resourceSpans"].([]object)[0]["scopeSpans"].([]object)[0]["spans"].([]object)[0]["traceId"] = "first"
	app.post("/v1/traces", span)

	var page sessionPage
	app.get("/api/sessions/1", &page)

	expect(t, "last prompt", value(page.Session.LastPrompt), "Make it so")
	expect(t, "turns", len(page.Turns), 2)
	expect(t, "newest first", value(page.Turns[0].Prompt), "Make it so")
	expect(t, "newest finished", page.Turns[0].Finished, false)

	first := page.Turns[1]
	expect(t, "prompt", value(first.Prompt), "Engage")
	expect(t, "finished", first.Finished, true)
	expect(t, "requests", first.Requests, int64(1))
	expect(t, "tool calls", first.ToolCalls, int64(1))
	expect(t, "failures", first.Failures, int64(1))
	expect(t, "cost", first.CostMicros, int64(30))
	expect(t, "background requests", page.Background.Requests, int64(1))
	expect(t, "background cost", page.Background.CostMicros, int64(7))

	var turn struct {
		Messages []Event
		Spans    []Span
	}
	app.get("/api/sessions/1/turns/first", &turn)
	expect(t, "messages", len(turn.Messages), 2)
	expect(t, "reply", value(turn.Messages[1].Summary), "Engaged")
	expect(t, "spans", len(turn.Spans), 1)

	app.get("/api/sessions/2/turns/first", &turn)
	expect(t, "another session's messages", len(turn.Messages), 0)
	expect(t, "another session's spans", len(turn.Spans), 0)
}

func TestAQuietStreamStillSaysSomethingAtOnce(t *testing.T) {
	app := newApp(t)
	server := httptest.NewServer(app.handler)
	defer server.Close()

	response, err := http.Get(server.URL + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	line, err := bufio.NewReader(response.Body).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "first line", line, ": connected\n")
}

func TestAnOpenPageCatchesUpAndThenHearsNewEvents(t *testing.T) {
	app := newApp(t)
	server := httptest.NewServer(app.handler)
	defer server.Close()

	for _, prompt := range []string{"seen", "missed"} {
		app.post("/v1/logs", logExport("alpha", someTime, object{
			"event.name": "user_prompt", "session.id": prompt, "prompt": prompt,
		}))
	}

	response, err := http.Get(server.URL + "/api/live?after=1")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	expect(t, "content type", response.Header.Get("Content-Type"), "text/event-stream")

	app.post("/v1/logs", logExport("alpha", someTime, object{
		"event.name": "user_prompt", "session.id": "new", "prompt": "new",
	}))

	lines := bufio.NewScanner(response.Body)
	for _, want := range []string{"missed", "new"} {
		var event struct{ Summary string }
		for lines.Scan() {
			if data, found := strings.CutPrefix(lines.Text(), "data: "); found {
				if err := json.Unmarshal([]byte(data), &event); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
		expect(t, "next event", event.Summary, want)
	}
}

func TestAPageThatFallsBehindIsDisconnected(t *testing.T) {
	var feed liveFeed
	slow, _ := feed.watch()
	feed.publish(make([]Event, cap(slow)+1))

	heard := 0
	for range slow {
		heard++
	}
	expect(t, "events before the channel closed", heard, cap(slow))

	quick, stop := feed.watch()
	feed.publish([]Event{{ID: 1}})
	expect(t, "the next page still hears events", (<-quick).ID, int64(1))
	stop()
}

func TestSeveralSessionsCanReportAtOnce(t *testing.T) {
	app := newApp(t)

	var wait sync.WaitGroup
	for session := range 8 {
		wait.Go(func() {
			for sequence := range 25 {
				export, _ := json.Marshal(logExport("alpha", someTime, object{
					"event.name": "user_prompt", "session.id": fmt.Sprint(session), "event.sequence": sequence,
				}))
				if response := app.send("POST", "/v1/logs", string(export)); response.Code != 200 {
					t.Errorf("session %d: %d %s", session, response.Code, response.Body)
				}
				if response := app.send("GET", "/api/projects", ""); response.Code != 200 {
					t.Errorf("reading: %d %s", response.Code, response.Body)
				}
			}
		})
	}
	wait.Wait()

	expect(t, "events", app.count("events"), 200)
	expect(t, "sessions", app.count("sessions"), 8)
}

func TestOnlyThisMachinesOwnAddressesAreAnswered(t *testing.T) {
	app := newApp(t)

	for host, status := range map[string]int{
		"127.0.0.1:1701":         200,
		"localhost:1701":         200,
		"[::1]:1701":             200,
		"bridge.tail1234.ts.net": 200,
		"evil.example":           403,
		"localhost.evil.example": 403,
		"evil.example:1701":      403,
	} {
		request := httptest.NewRequest("GET", "/api/projects", nil)
		request.Host = host
		request.Header.Set("X-Forwarded-Host", "localhost")
		response := httptest.NewRecorder()
		app.handler.ServeHTTP(response, request)
		expect(t, host, response.Code, status)
	}
}

func TestAnotherWebsiteCannotPostTelemetry(t *testing.T) {
	app := newApp(t)

	expect(t, "another site", app.send("POST", "/v1/logs", "{}", "Origin", "https://evil.example").Code, 403)
	expect(t, "another site, by fetch metadata", app.send("POST", "/v1/logs", "{}", "Sec-Fetch-Site", "cross-site").Code, 403)
	expect(t, "Claude Code", app.send("POST", "/v1/logs", "{}").Code, 200)
}

func TestPagesMayOnlyContactTheDashboard(t *testing.T) {
	policy := newApp(t).send("GET", "/", "").Header().Get("Content-Security-Policy")
	expect(t, "policy", policy, "default-src 'self'; frame-ancestors 'none'")
}

func TestANewerReleaseIsMentioned(t *testing.T) {
	app := newApp(t)
	expect(t, "when not checking", app.send("GET", "/api/update", "").Body.String(), "null\n")

	updater := &selfupdate.Updater{Version: "v0.1.0"}
	app.handler = NewServer(app.store, nil, func(ctx context.Context) (*selfupdate.Notice, error) {
		return updater.Notice(ctx, app.store)
	})
	expect(t, "before the first check", app.send("GET", "/api/update", "").Body.String(), "null\n")

	for _, version := range []string{"v0.1.0", "v0.2.0"} {
		check := selfupdate.Check{At: time.Now(), Version: version, ReleasedAt: time.Unix(someTime/1_000_000_000, 0)}
		if err := app.store.SaveCheck(t.Context(), check); err != nil {
			t.Fatal(err)
		}
	}
	var notice selfupdate.Notice
	app.get("/api/update", &notice)
	expect(t, "version", notice.Version, "v0.2.0")
	expect(t, "released", notice.ReleasedAt.Unix(), int64(someTime/1_000_000_000))
}

func TestReopeningADatabaseKeepsItsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	for range 2 {
		store, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.RecordLogs(t.Context(), logsExport{}); err != nil {
			t.Fatal(err)
		}
		store.Close()
	}

	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	store.db.Exec("INSERT INTO schema_version (version) VALUES (999)")
	store.Close()

	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "newer release") {
		t.Errorf("a newer database should be refused, got %v", err)
	}
}
