package retention

import (
	"context"
	"database/sql"
	"time"
)

// PurgeExpiredSubmissions deletes only self.submissions at or beyond the 30-day retention boundary.
// The statement is idempotent and leaves Town and unrelated Self rows untouched.
func PurgeExpiredSubmissions(ctx context.Context, db *sql.DB) (int64, error) {
	return PurgeExpiredSubmissionsAt(ctx, db, time.Now().UTC())
}

// PurgeExpiredSubmissionsAt applies the fixed 30-day cutoff to deterministic jobs and tests.
func PurgeExpiredSubmissionsAt(ctx context.Context, db *sql.DB, now time.Time) (int64, error) {
	result, err := db.ExecContext(ctx, `DELETE FROM self.submissions WHERE created_at <= $1::timestamptz`, now.UTC().Add(-30*24*time.Hour))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
