package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTokenFixtureRoundTrip(t *testing.T) {
	raw, err := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	if err != nil {
		t.Fatal(err)
	}
	token, gotHash, err := NewToken(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if token != "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8" || len(token) != TokenLength {
		t.Fatalf("unexpected token %q", token)
	}
	if got := hex.EncodeToString(gotHash[:]); got != "630dcd2966c4336691125448bbb25b4ff412a49c732db2c8abc1b8581bd710dd" {
		t.Fatalf("unexpected hash %s", got)
	}
	parsed, err := ParseToken(token)
	if err != nil || parsed != gotHash {
		t.Fatalf("parse fixture: %v %x", err, parsed)
	}
}

func TestTokenRejectsNoncanonicalForms(t *testing.T) {
	valid := "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	for _, token := range []string{"", valid[:42], valid + "=", "!" + valid[1:], "+" + valid[1:], "/" + valid[1:]} {
		if _, err := ParseToken(token); !errors.Is(err, ErrSessionInvalid) {
			t.Fatalf("ParseToken(%q) error = %v", token, err)
		}
	}
}

func TestCanonicalUUID(t *testing.T) {
	got, err := CanonicalUUID("AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA")
	if err != nil || got != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatalf("canonical = %q, %v", got, err)
	}
	for _, value := range []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "aaaaaaaa-aaaa-zzzz-8aaa-aaaaaaaaaaaa", "aaaaaaaa-aaaa-aaaa-8aaa-aaaaaaaaaaa"} {
		if _, err := CanonicalUUID(value); !errors.Is(err, ErrUUIDInvalid) {
			t.Fatalf("CanonicalUUID(%q) = %v", value, err)
		}
	}
}

type fakeSessionStore struct {
	err  error
	seen [sha256.Size]byte
	at   time.Time
}

func (s *fakeSessionStore) InsertSession(context.Context, Session) error { return nil }
func (s *fakeSessionStore) SelectActiveSession(_ context.Context, hash [sha256.Size]byte, at time.Time) (Session, error) {
	s.seen, s.at = hash, at
	if s.err != nil {
		return Session{}, s.err
	}
	return Session{TokenHash: hash, CreatedAt: at.Add(-time.Minute), ExpiresAt: at.Add(time.Minute)}, nil
}

func TestRequireSessionBackendFailureIsUnavailable(t *testing.T) {
	store := &fakeSessionStore{err: errors.New("database unavailable")}
	handler := RequireSession(store, time.Now,
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
	)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("called next") }))
	req := httptest.NewRequest(http.MethodPost, "/v1/submissions", nil)
	req.Header.Set("Authorization", "Bearer AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", res.Code)
	}
}

func TestRequireSessionCallsSameInvalidPath(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		store  error
	}{
		{name: "missing"},
		{name: "malformed", header: "Bearer bad"},
		{name: "unknown", header: "Bearer AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8", store: ErrSessionNotFound},
		{name: "expired", header: "Bearer AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8", store: ErrSessionNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeSessionStore{err: tc.store}
			invalid := 0
			middleware := RequireSession(store, func() time.Time { return time.Unix(0, 0) }, func(w http.ResponseWriter, _ *http.Request) {
				invalid++
				w.WriteHeader(http.StatusUnauthorized)
			}, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
			})
			handler := middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("called next") }))
			req := httptest.NewRequest(http.MethodPost, "/v1/submissions", nil)
			req.Header.Set("Authorization", tc.header)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusUnauthorized || invalid != 1 {
				t.Fatalf("status=%d invalid=%d", res.Code, invalid)
			}
		})
	}
}
