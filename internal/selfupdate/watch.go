package selfupdate

import (
	"context"
	"log"
	"runtime"
	"time"
)

// Check is what was found the last time a newer release was looked for.
type Check struct {
	At time.Time
	// Version is the latest release, or "" before the first look.
	Version    string
	ReleasedAt time.Time
}

// Checks remembers the last check, so that restarting doesn't cause another.
type Checks interface {
	LastCheck(ctx context.Context) (Check, error)
	SaveCheck(ctx context.Context, check Check) error
}

// Notice tells someone about a newer release.
type Notice struct {
	Version    string    `json:"version"`
	ReleasedAt time.Time `json:"released_at"`
	Notes      string    `json:"notes"`
	// Update and Restart are commands. Restart is for a copy running in the background.
	Update  string `json:"update"`
	Restart string `json:"restart"`
}

// Watch looks for a newer release every so often, until ctx ends.
func (u *Updater) Watch(ctx context.Context, checks Checks, every time.Duration) {
	// Waking hourly copes with a computer that sleeps, and retries when it was offline...
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		if err := u.checkIfDue(ctx, checks, every, time.Now()); err != nil && ctx.Err() == nil {
			log.Printf("checking for a new release: %v", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (u *Updater) checkIfDue(ctx context.Context, checks Checks, every time.Duration, now time.Time) error {
	// There'd be nothing to compare it with...
	if !versionStart.MatchString(u.Version) {
		return nil
	}

	last, err := checks.LastCheck(ctx)
	if err != nil {
		return err
	}
	if last.At.IsZero() {
		// It's only just been installed, so start the clock without contacting anyone.
		return checks.SaveCheck(ctx, Check{At: now})
	}
	if now.Sub(last.At) < every {
		return nil
	}

	latest, err := fetchRelease(u.ReleaseURL)
	if err != nil {
		return err
	}

	return checks.SaveCheck(ctx, Check{At: now, Version: latest.TagName, ReleasedAt: latest.PublishedAt})
}

// Notice returns nil unless the last check found something newer than this.
func (u *Updater) Notice(ctx context.Context, checks Checks) (*Notice, error) {
	last, err := checks.LastCheck(ctx)
	if err != nil || !isNewer(last.Version, u.Version) {
		return nil, err
	}

	update := name + " self-update"
	if u.Built != "" {
		update = "git pull && make install"
	}

	return &Notice{
		Version: last.Version, ReleasedAt: last.ReleasedAt, Notes: repoURL + "/releases/tag/" + last.Version,
		Update: update, Restart: restartCommand(runtime.GOOS),
	}, nil
}
