package storage

import (
	"context"
	"database/sql"
	"errors"
)

var ErrReceiptNotFound = errors.New("receipt not found")

// SubmissionReceipt contains only the non-sensitive acceptance metadata that a
// bearer-capability lookup may disclose.
type SubmissionReceipt struct {
	SubmissionID string
	WeekStart    string
}

// Receipt returns accepted receipt metadata without selecting text, HMAC,
// region, or processing state. Retention therefore naturally makes the receipt
// unavailable once the source row reaches its deletion boundary.
func (s *SubmissionStore) Receipt(ctx context.Context, id string) (SubmissionReceipt, error) {
	if s.db == nil {
		return SubmissionReceipt{}, ErrSubmissionUnavailable
	}
	var receipt SubmissionReceipt
	err := s.db.QueryRowContext(ctx, `
		SELECT id::text, week_start::text
		FROM self.submissions WHERE id = $1`, id).Scan(&receipt.SubmissionID, &receipt.WeekStart)
	if errors.Is(err, sql.ErrNoRows) {
		return SubmissionReceipt{}, ErrReceiptNotFound
	}
	if err != nil {
		return SubmissionReceipt{}, ErrSubmissionUnavailable
	}
	return receipt, nil
}
