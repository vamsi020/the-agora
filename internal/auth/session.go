// Package auth implements anonymous session credentials and bearer authentication.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	TokenBytes  = 32
	TokenLength = 43
)

var (
	ErrSessionInvalid  = errors.New("session invalid")
	ErrSessionNotFound = errors.New("session not found")
)

// Session is the non-secret persisted state for an anonymous bearer credential.
type Session struct {
	TokenHash [sha256.Size]byte
	CreatedAt time.Time
	ExpiresAt time.Time
}

// SessionStore is the storage boundary shared by session creation and bearer
// authentication. Implementations must compare validity at lookup time.
type SessionStore interface {
	InsertSession(context.Context, Session) error
	SelectActiveSession(context.Context, [sha256.Size]byte, time.Time) (Session, error)
}

// NewToken returns a 32-byte random credential encoded as unpadded base64url.
func NewToken(reader ...io.Reader) (string, [sha256.Size]byte, error) {
	source := rand.Reader
	if len(reader) > 0 && reader[0] != nil {
		source = reader[0]
	}
	raw := make([]byte, TokenBytes)
	if _, err := io.ReadFull(source, raw); err != nil {
		clear(raw)
		return "", [sha256.Size]byte{}, err
	}
	hash := sha256.Sum256(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	clear(raw)
	return token, hash, nil
}

// ParseToken validates the exact 43-character unpadded base64url format and
// returns the SHA-256 digest of the decoded credential bytes.
func ParseToken(token string) ([sha256.Size]byte, error) {
	if len(token) != TokenLength || strings.ContainsAny(token, "+/=") {
		return [sha256.Size]byte{}, ErrSessionInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != TokenBytes || base64.RawURLEncoding.EncodeToString(raw) != token {
		clear(raw)
		return [sha256.Size]byte{}, ErrSessionInvalid
	}
	hash := sha256.Sum256(raw)
	clear(raw)
	return hash, nil
}

// BearerHash extracts and validates an exact "Bearer <token>" credential.
func BearerHash(header string) ([sha256.Size]byte, error) {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) || len(header) != len(prefix)+TokenLength {
		return [sha256.Size]byte{}, ErrSessionInvalid
	}
	return ParseToken(header[len(prefix):])
}

// RequireSession authenticates a request. Missing, malformed, unknown, and
// expired credentials use invalid; unexpected storage failures use unavailable.
func RequireSession(store SessionStore, now func() time.Time, invalid, unavailable http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hash, err := BearerHash(r.Header.Get("Authorization"))
			if err != nil {
				invalid(w, r)
				return
			}
			if _, err := store.SelectActiveSession(r.Context(), hash, now()); err != nil {
				if errors.Is(err, ErrSessionNotFound) {
					invalid(w, r)
				} else {
					unavailable(w, r)
				}
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
