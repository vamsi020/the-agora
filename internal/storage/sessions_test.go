package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/vamsi020/the-agora/internal/auth"
)

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("AGORA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AGORA_TEST_DATABASE_URL is required for PostgreSQL integration tests")
	}
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	if err := database.Ping(); err != nil {
		_ = database.Close()
		t.Fatalf("connect PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func TestSessionStoreHashOnlyLifecycle(t *testing.T) {
	database := integrationDB(t)
	store := NewSessionStore(database)
	now := time.Now().UTC().Truncate(time.Microsecond)
	hash := sha256.Sum256([]byte("synthetic session token"))
	session := auth.Session{TokenHash: hash, CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute)}
	if err := store.InsertSession(context.Background(), session); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = database.Exec(`DELETE FROM self.sessions WHERE token_hash = $1`, hash[:])
	})

	got, err := store.SelectActiveSession(context.Background(), hash, now)
	if err != nil || got.TokenHash != hash || !got.CreatedAt.Equal(session.CreatedAt) || !got.ExpiresAt.Equal(session.ExpiresAt) {
		t.Fatalf("active session = %+v, %v", got, err)
	}
	if _, err := store.SelectActiveSession(context.Background(), hash, session.ExpiresAt); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expiry boundary error = %v", err)
	}

	var columns int
	if err := database.QueryRow(`
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'self' AND table_name = 'sessions'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != 3 {
		t.Fatalf("sessions has %d columns, want token_hash/created_at/expires_at only", columns)
	}
	if _, err := database.Exec(`DELETE FROM self.sessions WHERE token_hash = $1`, hash[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SelectActiveSession(context.Background(), hash, now); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("deleted session error = %v", err)
	}
}
