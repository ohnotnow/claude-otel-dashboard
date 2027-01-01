package dashboard

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/ohnotnow/claude-otel-dashboard/internal/selfupdate"
)

// LastCheck is the last time a newer release was looked for. It's empty if that's never happened.
func (s *Store) LastCheck(ctx context.Context) (selfupdate.Check, error) {
	var check selfupdate.Check
	var at, releasedAt int64

	err := s.db.QueryRowContext(ctx, `SELECT checked_at, version, released_at FROM update_check`).
		Scan(&at, &check.Version, &releasedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return check, nil
	}
	check.At, check.ReleasedAt = time.Unix(at, 0), time.Unix(releasedAt, 0)

	return check, err
}

// SaveCheck replaces the last check.
func (s *Store) SaveCheck(ctx context.Context, check selfupdate.Check) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO update_check (id, checked_at, version, released_at)
		VALUES (1, ?, ?, ?)`, check.At.Unix(), check.Version, check.ReleasedAt.Unix())

	return err
}
