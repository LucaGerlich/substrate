package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// DeleteExpired removes all sessions that have passed their expiry time.
// Returns the number of sessions removed.
func (s *SessionStore) DeleteExpired(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expiry < CURRENT_TIMESTAMP")
	if err != nil {
		return 0, fmt.Errorf("auth: delete expired sessions: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("auth: rows affected: %w", err)
	}
	return n, nil
}

// StartSessionCleanup runs a background goroutine that periodically removes
// expired sessions from the database. It stops when ctx is cancelled.
func StartSessionCleanup(ctx context.Context, store *SessionStore, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				n, err := store.DeleteExpired(ctx)
				if err != nil {
					slog.Error("session cleanup failed", "err", err)
					continue
				}
				if n > 0 {
					slog.Debug("expired sessions cleaned", "count", n)
				}
			}
		}
	}()
}
