package retention

import (
	"context"
	"database/sql"
	"time"
)

// PurgeExpiredSessions deletes only self.sessions at or before their inclusive
// expiry boundary. The API runtime owns this operation and its DELETE privilege.
func PurgeExpiredSessions(ctx context.Context, db *sql.DB) (int64, error) {
	return PurgeExpiredSessionsAt(ctx, db, time.Now().UTC())
}

// PurgeExpiredSessionsAt applies a fixed clock for deterministic janitor tests.
func PurgeExpiredSessionsAt(ctx context.Context, db *sql.DB, now time.Time) (int64, error) {
	result, err := db.ExecContext(ctx, `DELETE FROM self.sessions WHERE expires_at <= $1::timestamptz`, now.UTC())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
