package retention

import (
	"database/sql"
)

// PurgeExpiredSubmissions deletes only self.submissions older than 30 days.
// The statement is idempotent and leaves Town and unrelated Self rows untouched.
func PurgeExpiredSubmissions(db *sql.DB) (int64, error) {
	result, err := db.Exec(`DELETE FROM self.submissions WHERE created_at < now() - interval '30 days'`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
