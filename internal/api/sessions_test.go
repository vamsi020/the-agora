package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
)

func sessionRequest(body io.Reader) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/v1/sessions", body)
	req.Header.Set("Content-Type", "application/json")
	return req
}

type memorySessions struct {
	inserted  []auth.Session
	insertErr error
	lookup    [sha256.Size]byte
	lookErr   error
}

func (s *memorySessions) InsertSession(_ context.Context, session auth.Session) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.inserted = append(s.inserted, session)
	return nil
}
func (s *memorySessions) SelectActiveSession(context.Context, [sha256.Size]byte, time.Time) (auth.Session, error) {
	return auth.Session{}, s.lookErr
}

func TestSessionCreationContract(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	raw, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	store := &memorySessions{}
	handler := NewSessionHandler(store, func() time.Time { return now }, bytes.NewReader(raw))
	req := sessionRequest(nil)
	req.RemoteAddr = "192.0.2.10:4321"
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", res.Code, res.Body.String())
	}
	assertCommonJSON(t, res, "application/json")
	var exact map[string]json.RawMessage
	if err := json.Unmarshal(res.Body.Bytes(), &exact); err != nil {
		t.Fatal(err)
	}
	if len(exact) != 3 || exact["token"] == nil || exact["expires_at"] == nil || exact["week_start"] == nil {
		t.Fatalf("unexpected response fields: %v", exact)
	}
	var got sessionResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Token != "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8" || got.WeekStart != "2026-12-21" || !got.ExpiresAt.Equal(now.Add(SessionLifetime)) {
		t.Fatalf("response = %+v", got)
	}
	if len(store.inserted) != 1 || hex.EncodeToString(store.inserted[0].TokenHash[:]) != "630dcd2966c4336691125448bbb25b4ff412a49c732db2c8abc1b8581bd710dd" {
		t.Fatalf("stored = %+v", store.inserted)
	}
	if store.inserted[0].CreatedAt != now || store.inserted[0].ExpiresAt != now.Add(SessionLifetime) {
		t.Fatalf("timestamps = %+v", store.inserted[0])
	}
}

func TestSessionContentTypeContract(t *testing.T) {
	for _, tc := range []struct {
		name, contentType string
		want              int
	}{
		{"missing", "", http.StatusBadRequest},
		{"wrong", "text/plain", http.StatusBadRequest},
		{"malformed", "application/json; charset", http.StatusBadRequest},
		{"json", "application/json", http.StatusCreated},
		{"json charset", "application/json; charset=utf-8", http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewSessionHandler(&memorySessions{}, time.Now, strings.NewReader(strings.Repeat("x", 32)))
			req := httptest.NewRequest(http.MethodPost, "/v1/sessions", nil)
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
			}
			if tc.want != http.StatusCreated {
				assertProblem(t, res, "VALIDATION_ERROR")
			}
		})
	}
}

func TestSessionMethodContract(t *testing.T) {
	h := NewSessionHandler(&memorySessions{}, time.Now, nil)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/v1/sessions", nil))
	if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("status=%d allow=%q", res.Code, res.Header().Get("Allow"))
	}
	assertProblem(t, res, "METHOD_NOT_ALLOWED")
}

func TestSessionBodyValidationAndCommonHeaders(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want int
		code string
	}{
		{"nonempty", "{}", http.StatusBadRequest, "VALIDATION_ERROR"},
		{"oversize", strings.Repeat("x", 1025), http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewSessionHandler(&memorySessions{}, time.Now, strings.NewReader("01234567890123456789012345678901"))
			res := httptest.NewRecorder()
			h.ServeHTTP(res, sessionRequest(strings.NewReader(tc.body)))
			if res.Code != tc.want {
				t.Fatalf("status=%d body=%s", res.Code, res.Body.String())
			}
			assertProblem(t, res, tc.code)
		})
	}
}

func TestInvalidAndFailedSessionCreationsDoNotConsumeLimit(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	store := &memorySessions{insertErr: errors.New("database unavailable")}
	h := NewSessionHandler(store, func() time.Time { return now }, bytes.NewReader(bytes.Repeat([]byte("x"), 32*45)))

	for i := 0; i < 25; i++ {
		req := sessionRequest(strings.NewReader("{}"))
		req.RemoteAddr = "192.0.2.50:1000"
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("invalid request %d status=%d", i, res.Code)
		}
	}
	for i := 0; i < 25; i++ {
		req := sessionRequest(nil)
		req.RemoteAddr = "192.0.2.50:1000"
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusServiceUnavailable {
			t.Fatalf("failed request %d status=%d", i, res.Code)
		}
	}

	store.insertErr = nil
	for i := 0; i < 20; i++ {
		req := sessionRequest(nil)
		req.RemoteAddr = "192.0.2.50:1000"
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusCreated {
			t.Fatalf("successful request %d status=%d: %s", i, res.Code, res.Body.String())
		}
	}
}

func TestSessionLimitUsesTCPPeerAndIgnoresXFF(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	h := NewSessionHandler(&memorySessions{}, func() time.Time { return now }, bytes.NewReader(bytes.Repeat([]byte("x"), 32*21)))
	for i := 0; i < 20; i++ {
		req := sessionRequest(nil)
		req.RemoteAddr = "192.0.2.1:1000"
		req.Header.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i%10))
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if res.Code != http.StatusCreated {
			t.Fatalf("request %d status=%d body=%s", i, res.Code, res.Body.String())
		}
	}
	req := sessionRequest(nil)
	req.RemoteAddr = "192.0.2.1:2000"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusTooManyRequests || res.Header().Get("Retry-After") != "900" {
		t.Fatalf("limited status=%d retry=%q body=%s", res.Code, res.Header().Get("Retry-After"), res.Body.String())
	}
	assertProblem(t, res, "NETWORK_LIMIT")

	now = now.Add(15*time.Minute + time.Nanosecond)
	allowed := httptest.NewRecorder()
	h.ServeHTTP(allowed, sessionRequest(nil))
	if allowed.Code != http.StatusCreated {
		t.Fatalf("rolling window did not reset: %d %s", allowed.Code, allowed.Body.String())
	}
}

func TestSessionWeekAdvisoryDoesNotRestrictExpiry(t *testing.T) {
	now := time.Date(2026, 12, 22, 1, 0, 0, 0, time.FixedZone("plus-one", 3600))
	h := NewSessionHandler(&memorySessions{}, func() time.Time { return now }, strings.NewReader(strings.Repeat("x", 32)))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, sessionRequest(nil))
	if res.Code != http.StatusCreated {
		t.Fatal(res.Code)
	}
	var got sessionResponse
	_ = json.Unmarshal(res.Body.Bytes(), &got)
	if got.WeekStart != "2026-12-21" || got.ExpiresAt.Sub(now.UTC()) != SessionLifetime {
		t.Fatalf("response = %+v", got)
	}
}

func TestRequireSessionStorageFailureIsUnavailable(t *testing.T) {
	store := &memorySessions{lookErr: errors.New("database unavailable")}
	h := RequireSession(store, time.Now)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("called next") }))
	req := httptest.NewRequest(http.MethodPost, "/v1/submissions", nil)
	req.Header.Set("Authorization", "Bearer AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	assertProblem(t, res, "STORAGE_UNAVAILABLE")
}

func TestRequireSessionProblemsAreIndistinguishable(t *testing.T) {
	for _, header := range []string{"", "bearer x", "Bearer bad", "Bearer AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"} {
		store := &memorySessions{lookErr: auth.ErrSessionNotFound}
		h := RequireSession(store, time.Now)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("called next") }))
		req := httptest.NewRequest(http.MethodPost, "/v1/submissions", nil)
		req.Header.Set("Authorization", header)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		assertProblem(t, res, "SESSION_INVALID")
	}
}

func assertCommonJSON(t *testing.T, res *httptest.ResponseRecorder, contentType string) {
	t.Helper()
	if res.Header().Get("Cache-Control") != "no-store" || res.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("common headers = %v", res.Header())
	}
	if res.Header().Get("Content-Type") != contentType {
		t.Fatalf("content type = %q", res.Header().Get("Content-Type"))
	}
}

func assertProblem(t *testing.T, res *httptest.ResponseRecorder, code string) {
	t.Helper()
	assertCommonJSON(t, res, "application/problem+json")
	var problem Problem
	if err := json.Unmarshal(res.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Code != code || problem.Type != "urn:agora:error:"+code || problem.Instance == "" {
		t.Fatalf("problem = %+v", problem)
	}
	if !strings.Contains(res.Body.String(), strconv.Itoa(problem.Status)) {
		t.Fatalf("problem omits status: %s", res.Body.String())
	}
}
