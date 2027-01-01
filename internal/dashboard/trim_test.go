package dashboard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrimmingByAgeRemovesOnlyWhatIsTooOld(t *testing.T) {
	app := newApp(t)
	now := time.Now()
	record := func(project, session string, age time.Duration) {
		app.post("/v1/logs", logExport(project, now.Add(-age).UnixNano(), object{"event.name": "user_prompt", "session.id": session, "prompt": session}))
	}
	day := 24 * time.Hour
	record("finished", "old", 8*day)
	record("current", "ongoing", 8*day)
	record("current", "ongoing", 6*day)
	record("current", "new", time.Minute)

	removed, err := app.store.Trim(t.Context(), Limits{Days: 7, Bytes: 1 << 30}, now)
	if err != nil {
		t.Fatal(err)
	}

	expect(t, "removed", removed, int64(2))
	expect(t, "events", app.count("events"), 2)
	expect(t, "sessions", app.count("sessions"), 2)
	expect(t, "projects", app.count("projects"), 1)
}

func TestTrimmingBySizeRemovesTheOldestAndShrinksTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := app{t, store, NewServer(store, nil, nil)}

	now := time.Now()
	const events = 200
	for i := range events {
		app.post("/v1/logs", logExport("alpha", now.Add(time.Duration(i-events)*time.Minute).UnixNano(), object{
			"event.name": "user_prompt", "session.id": "one", "prompt": fmt.Sprintf("prompt-%03d ", i) + strings.Repeat("x", 20_000),
		}))
	}

	const limit = 2 << 20
	if before, _ := store.size(t.Context()); before < limit {
		t.Fatalf("the test needs more than %d bytes, got %d", limit, before)
	}
	if _, err := store.Trim(t.Context(), Limits{Days: 7, Bytes: limit}, now); err != nil {
		t.Fatal(err)
	}

	file, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if file.Size() > limit {
		t.Errorf("the file is still %d bytes", file.Size())
	}
	if file.Size() < limit/2 {
		t.Errorf("only %d bytes are left: too much went", file.Size())
	}

	left := app.events()
	expect(t, "the newest is kept", strings.HasPrefix(*left[0].Summary, "prompt-199"), true)
	oldest := *left[len(left)-1].Summary
	expect(t, "what's left has no gaps", strings.HasPrefix(oldest, fmt.Sprintf("prompt-%03d", events-len(left))), true)

	removed, err := store.Trim(t.Context(), Limits{Days: 7, Bytes: limit}, now)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "removed the second time", removed, int64(0))
}

func TestTrimmingToNothingStops(t *testing.T) {
	app := newApp(t)
	app.post("/v1/logs", logExport("alpha", time.Now().UnixNano(), object{"event.name": "user_prompt", "session.id": "one"}))

	if _, err := app.store.Trim(t.Context(), Limits{Days: 7, Bytes: 1}, time.Now()); err != nil {
		t.Fatal(err)
	}
	expect(t, "events", app.count("events"), 0)
}
