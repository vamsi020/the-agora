// Package storage contains PostgreSQL adapters for privacy-sensitive API state.
package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
)

var ErrSessionNotFound = auth.ErrSessionNotFound

// SessionStore executes only the session SQL granted to agora_api.
type SessionStore struct {
	db *sql.DB
}

func NewSessionStore(db *sql.DB) *SessionStore { return &SessionStore{db: db} }

func (s *SessionStore) InsertSession(ctx context.Context, session auth.Session) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO self.sessions (token_hash, created_at, expires_at)
		VALUES ($1, $2, $3)`,
		session.TokenHash[:], session.CreatedAt, session.ExpiresAt)
	return err
}

// SelectActiveSession deliberately includes expiry in SQL so an expired row is
// indistinguishable from an unknown credential to callers.
func (s *SessionStore) SelectActiveSession(ctx context.Context, tokenHash [32]byte, now time.Time) (auth.Session, error) {
	var storedHash []byte
	var session auth.Session
	err := s.db.QueryRowContext(ctx, `
		SELECT token_hash, created_at, expires_at
		FROM self.sessions
		WHERE token_hash = $1 AND expires_at > $2`,
		tokenHash[:], now).Scan(&storedHash, &session.CreatedAt, &session.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Session{}, ErrSessionNotFound
	}
	if err != nil {
		return auth.Session{}, err
	}
	if len(storedHash) != len(session.TokenHash) {
		return auth.Session{}, errors.New("stored session hash length invalid")
	}
	copy(session.TokenHash[:], storedHash)
	clear(storedHash)
	return session, nil
}
