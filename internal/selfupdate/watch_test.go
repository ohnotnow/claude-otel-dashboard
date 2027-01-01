package selfupdate

import (
	"context"
	"strings"
	"testing"
	"time"
)

type memory struct{ Check }

func (m *memory) LastCheck(context.Context) (Check, error) { return m.Check, nil }

func (m *memory) SaveCheck(_ context.Context, check Check) error {
	m.Check = check
	return nil
}

func TestWatching(t *testing.T) {
	const week = 7 * 24 * time.Hour
	start := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	f := newFixture(t, "v0.1.0")
	checks := &memory{}
	check := func(after time.Duration) {
		t.Helper()
		if err := f.checkIfDue(t.Context(), checks, week, start.Add(after)); err != nil {
			t.Fatal(err)
		}
	}
	notice := func() *Notice {
		t.Helper()
		found, err := f.Notice(t.Context(), checks)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}

	check(0)
	check(week - time.Hour)
	if f.lookups != 0 || notice() != nil {
		t.Errorf("looked %d times in the first week, and said %v", f.lookups, notice())
	}

	check(week)
	check(week + time.Hour)
	if f.lookups != 1 {
		t.Errorf("looked %d times once a week was up, want 1", f.lookups)
	}
	if found := notice(); found == nil || found.Version != "v0.2.0" || found.ReleasedAt.IsZero() ||
		!strings.Contains(found.Update, "self-update") {
		t.Errorf("got %+v", found)
	}

	f.Built = "2027-01-01"
	if found := notice(); !strings.Contains(found.Update, "make install") {
		t.Errorf("a source build is told to run %q", found.Update)
	}

	f.Version = "v0.2.0"
	if found := notice(); found != nil {
		t.Errorf("still says %v after updating", found)
	}
}

func TestAFailedCheckIsTriedAgain(t *testing.T) {
	f := newFixture(t, "v0.1.0")
	longAgo := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	checks := &memory{Check{At: longAgo}}

	working := f.ReleaseURL
	f.ReleaseURL = "http://127.0.0.1:1/nothing-here"
	if err := f.checkIfDue(t.Context(), checks, time.Hour, time.Now()); err == nil || checks.At != longAgo {
		t.Errorf("got error %v, and noted a check at %v", err, checks.At)
	}

	f.ReleaseURL = working
	if err := f.checkIfDue(t.Context(), checks, time.Hour, time.Now()); err != nil || checks.Version != "v0.2.0" {
		t.Errorf("got error %v and version %q", err, checks.Version)
	}
}

func TestADevelopmentBuildNeverLooks(t *testing.T) {
	for _, version := range []string{"dev", "abc1234"} {
		f := newFixture(t, version)
		err := f.checkIfDue(t.Context(), &memory{Check{At: time.Unix(0, 0)}}, time.Hour, time.Now())
		if err != nil || f.lookups != 0 {
			t.Errorf("%s: looked %d times, error %v", version, f.lookups, err)
		}
	}
}
