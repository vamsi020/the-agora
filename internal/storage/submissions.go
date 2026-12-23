package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"

	"github.com/lib/pq"
)

var (
	// ErrSubmissionConflict means the UUID already has a different canonical payload.
	ErrSubmissionConflict = errors.New("submission conflict")
	// ErrSubmissionUnavailable means transaction/session storage is unavailable.
	ErrSubmissionUnavailable = errors.New("submission storage unavailable")
)

// Submission identifies exactly the values persisted for an accepted reflection.
// Normalized raw text is deliberately excluded; ScrubbedText is the only text field.
type Submission struct {
	ID             string
	WeekStart      string
	RegionCode     string
	CatalogVersion int
	ScrubbedText   string
	PayloadHMAC    [32]byte
}

// SubmissionResult is the idempotent transaction outcome exposed to the API.
type SubmissionResult struct {
	SubmissionID string
	WeekStart    string
	Created      bool
}

// SubmissionStore persists submissions with PostgreSQL transaction-local
// advisory locking and one retry for a primary-key race.
type SubmissionStore struct {
	db *sql.DB
	// test-only race controls remain unexported and nil/false in production.
	testSkipAdvisoryLock bool
	testBeforeInsert     func()
}

func NewSubmissionStore(database *sql.DB) *SubmissionStore {
	return &SubmissionStore{db: database}
}

// InsertOrReplay commits a new submission or returns the original receipt. The
// caller must normalize/scrub and construct the current-week HMAC before entering
// this transaction. A replay HMAC uses its stored week so retries across Monday
// remain valid while changed payloads conflict.
func (s *SubmissionStore) InsertOrReplay(ctx context.Context, input Submission, compare func(storedWeek string, stored []byte) bool) (SubmissionResult, error) {
	if s.db == nil {
		return SubmissionResult{}, ErrSubmissionUnavailable
	}
	result, err := s.insertOrReplay(ctx, input, compare)
	if err == nil || !isUniqueViolation(err) {
		return result, err
	}
	// The UUID advisory lock serializes normal races. This whole-transaction retry
	// also handles any driver/process path where uniqueness wins first.
	return s.insertOrReplay(ctx, input, compare)
}

func (s *SubmissionStore) insertOrReplay(ctx context.Context, input Submission, compare func(storedWeek string, stored []byte) bool) (SubmissionResult, error) {
	var result SubmissionResult
	err := withTransactionContext(ctx, s.db, func(tx *sql.Tx) error {
		if !s.testSkipAdvisoryLock {
			key := submissionLockKey(input.ID)
			if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, key); err != nil {
				return err
			}
		}
		var storedID, storedWeek string
		var storedHMAC []byte
		err := tx.QueryRowContext(ctx, `
			SELECT id::text, week_start::text, payload_hmac
			FROM self.submissions WHERE id = $1`, input.ID).Scan(&storedID, &storedWeek, &storedHMAC)
		if err == nil {
			if !compare(storedWeek, storedHMAC) {
				return ErrSubmissionConflict
			}
			result = SubmissionResult{SubmissionID: storedID, WeekStart: storedWeek}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if s.testBeforeInsert != nil {
			s.testBeforeInsert()
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO self.submissions
				(id, week_start, region_code, region_catalog_version, scrubbed_text, payload_hmac, processing_state)
			VALUES ($1, $2, $3, $4, $5, $6, 'accepted')`,
			input.ID, input.WeekStart, input.RegionCode, input.CatalogVersion, input.ScrubbedText, input.PayloadHMAC[:])
		if err != nil {
			return err
		}
		result = SubmissionResult{SubmissionID: input.ID, WeekStart: input.WeekStart, Created: true}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrSubmissionConflict) || isUniqueViolation(err) {
			return SubmissionResult{}, err
		}
		return SubmissionResult{}, fmt.Errorf("%w: transaction", ErrSubmissionUnavailable)
	}
	return result, nil
}

// submissionLockKey is deterministic within PostgreSQL's signed bigint domain.
func submissionLockKey(id string) int64 {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte("agora-submission-v1:"))
	_, _ = hash.Write([]byte(id))
	return int64(hash.Sum64())
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

func withTransactionContext(ctx context.Context, database *sql.DB, fn func(*sql.Tx) error) (err error) {
	tx, err := database.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = tx.Rollback()
			panic(recovered)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
