package dashboard

import (
	"context"
	"log"
	"time"
)

const trimEvery = time.Hour

// Limits says how much history to keep. Whichever is reached first applies.
type Limits struct {
	Days  int
	Bytes int64
}

// KeepTrimmed deletes the oldest data now and every hour, until ctx ends.
func (s *Store) KeepTrimmed(ctx context.Context, limits Limits) {
	ticker := time.NewTicker(trimEvery)
	defer ticker.Stop()

	for {
		removed, err := s.Trim(ctx, limits, time.Now())
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("removing old data: %v", err)
		}
		if removed > 0 {
			log.Printf("removed %d old events and timings to stay within %d days and %d MB", removed, limits.Days, limits.Bytes>>20)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Trim deletes whatever is over the limits, oldest first, and returns how many rows went.
func (s *Store) Trim(ctx context.Context, limits Limits, now time.Time) (removed int64, err error) {
	removed, err = s.deleteUpTo(ctx, now.AddDate(0, 0, -limits.Days).UnixNano())
	if err != nil {
		return removed, err
	}

	size, err := s.size(ctx)
	if err != nil {
		return removed, err
	}
	if size > limits.Bytes {
		// Go a little under, so the next few events don't put it straight back over...
		for target := limits.Bytes / 10 * 9; size > target; {
			count, err := s.deleteOldestTenth(ctx)
			if err != nil {
				return removed, err
			}
			if count == 0 {
				break // only an empty database is left
			}
			removed += count

			if size, err = s.size(ctx); err != nil {
				return removed, err
			}
		}
	}

	if removed > 0 {
		err = s.shrink(ctx)
	}

	return removed, err
}

func (s *Store) deleteOldestTenth(ctx context.Context) (int64, error) {
	cutoffs, err := query(ctx, s.db, func(at *int64) []any { return []any{at} }, `
		WITH times AS (SELECT occurred_at AS at FROM events UNION ALL SELECT started_at FROM spans)
		SELECT at FROM times ORDER BY at LIMIT 1 OFFSET (SELECT COUNT(*) / 10 FROM times)`)
	if err != nil || len(cutoffs) == 0 {
		return 0, err
	}

	return s.deleteUpTo(ctx, cutoffs[0])
}

// deleteUpTo deletes events and spans from that moment or before, and any session or project left empty.
func (s *Store) deleteUpTo(ctx context.Context, cutoff int64) (removed int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	for _, statement := range []string{
		`DELETE FROM events WHERE occurred_at <= ?`,
		`DELETE FROM spans WHERE started_at <= ?`,
	} {
		result, err := tx.ExecContext(ctx, statement, cutoff)
		if err != nil {
			return 0, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		removed += count
	}
	if removed == 0 {
		return 0, nil
	}

	for _, statement := range []string{
		`DELETE FROM sessions WHERE NOT EXISTS (SELECT 1 FROM events WHERE session_id = sessions.id)
			AND NOT EXISTS (SELECT 1 FROM spans WHERE session_id = sessions.id)`,
		`DELETE FROM projects WHERE NOT EXISTS (SELECT 1 FROM sessions WHERE project_id = projects.id)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return 0, err
		}
	}

	return removed, tx.Commit()
}

// size is how much of the file holds data, leaving out the space deleted rows left behind.
func (s *Store) size(ctx context.Context) (bytes int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT (page_count - freelist_count) * page_size
		FROM pragma_page_count, pragma_freelist_count, pragma_page_size`).Scan(&bytes)

	return bytes, err
}

// shrink gives the space deleted rows left behind back to the disk.
func (s *Store) shrink(ctx context.Context) error {
	// It frees a page for each row read, so read them all...
	if _, err := query(ctx, s.db, func(*struct{}) []any { return nil }, `PRAGMA incremental_vacuum`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)

	return err
}

// allowShrinking turns on incremental vacuuming, which shrink needs. SQLite only applies it to
// an existing file by rewriting it, so this does nothing after the first time.
func (s *Store) allowShrinking() error {
	const incremental = 2

	var mode int
	if err := s.db.QueryRow(`PRAGMA auto_vacuum`).Scan(&mode); err != nil || mode == incremental {
		return err
	}
	_, err := s.db.Exec(`PRAGMA auto_vacuum = INCREMENTAL; VACUUM`)

	return err
}
