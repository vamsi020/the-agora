package api

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
	"github.com/vamsi020/the-agora/internal/region"
	"github.com/vamsi020/the-agora/internal/scrub"
	"github.com/vamsi020/the-agora/internal/storage"
	"net/http"
	"net/http/httptest"
)

const testSubmissionID = "11111111-1111-4111-8111-111111111111"

var validToken = func() string {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}()

var submissionSecret = []byte("0123456789abcdef0123456789abcdef")

type memorySubmissionStore struct {
	mu       sync.Mutex
	rows     map[string]storage.Submission
	insert   int
	releases int
	err      error
}

func (s *memorySubmissionStore) InsertOrReplay(_ context.Context, input storage.Submission, compare func(string, []byte) bool) (storage.SubmissionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return storage.SubmissionResult{}, s.err
	}
	if existing, ok := s.rows[input.ID]; ok {
		if !compare(existing.WeekStart, existing.PayloadHMAC[:]) {
			return storage.SubmissionResult{}, storage.ErrSubmissionConflict
		}
		return storage.SubmissionResult{SubmissionID: existing.ID, WeekStart: existing.WeekStart}, nil
	}
	if s.rows == nil {
		s.rows = make(map[string]storage.Submission)
	}
	s.rows[input.ID] = input
	s.insert++
	return storage.SubmissionResult{SubmissionID: input.ID, WeekStart: input.WeekStart, Created: true}, nil
}

type submissionSessions struct {
	hash [sha256.Size]byte
	err  error
}

func (s *submissionSessions) InsertSession(context.Context, auth.Session) error { return nil }
func (s *submissionSessions) SelectActiveSession(_ context.Context, hash [sha256.Size]byte, now time.Time) (auth.Session, error) {
	if s.err != nil {
		return auth.Session{}, s.err
	}
	if hash != s.hash {
		return auth.Session{}, auth.ErrSessionNotFound
	}
	return auth.Session{TokenHash: hash, CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute)}, nil
}

func submissionFixture(t *testing.T) (*SubmissionHandler, *memorySubmissionStore, *submissionSessions, time.Time) {
	t.Helper()
	catalog, err := region.Load()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	store := &memorySubmissionStore{}
	handler := NewSubmissionHandler(catalog, store, func() time.Time { return now }, submissionSecret)
	handler.Scrub = scrub.ProcessInProcess
	hash, err := auth.ParseToken(validToken)
	if err != nil {
		t.Fatal(err)
	}
	return handler, store, &submissionSessions{hash: hash}, now
}

func authenticatedSubmission(handler http.Handler, sessions auth.SessionStore, body string, remote string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/submissions", strings.NewReader(body))
	req.RemoteAddr = remote
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+validToken)
	res := httptest.NewRecorder()
	RequireSession(sessions, func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) })(handler).ServeHTTP(res, req)
	return res
}

func validSubmissionBody() string {
	return `{"submission_id":"` + testSubmissionID + `","text":"Synthetic civic reflection.","region_code":"US","region_catalog_version":1}`
}

func TestSubmissionAcceptedAndMatchingReplay(t *testing.T) {
	h, store, sessions, _ := submissionFixture(t)
	first := authenticatedSubmission(h, sessions, validSubmissionBody(), "192.0.2.1:1000")
	if first.Code != http.StatusCreated {
		t.Fatalf("first = %d %s", first.Code, first.Body)
	}
	assertReceipt(t, first, "2026-12-21")
	second := authenticatedSubmission(h, sessions, strings.Replace(validSubmissionBody(), testSubmissionID, "11111111-1111-4111-8111-111111111111", 1), "192.0.2.1:1001")
	if second.Code != http.StatusOK || store.insert != 1 {
		t.Fatalf("replay = %d %s inserts=%d", second.Code, second.Body, store.insert)
	}
	stored := store.rows[testSubmissionID]
	if stored.ScrubbedText != "Synthetic civic reflection." || len(stored.PayloadHMAC) != 32 {
		t.Fatalf("stored scrub/hash contract: scrub length=%d hmac length=%d", len(stored.ScrubbedText), len(stored.PayloadHMAC))
	}
	if strings.Contains(first.Body.String(), stored.ScrubbedText) || strings.Contains(second.Body.String(), stored.ScrubbedText) {
		t.Fatal("receipt exposed reflection text")
	}
}

func TestSubmissionReplayUsesOriginalWeekAfterMonday(t *testing.T) {
	h, _, sessions, mutable := submissionFixture(t)
	_ = mutable
	first := authenticatedSubmission(h, sessions, validSubmissionBody(), "192.0.2.1:1")
	if first.Code != http.StatusCreated {
		t.Fatal(first.Body.String())
	}
	nextWeek := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	h.Now = func() time.Time { return nextWeek }
	sessionsNow := RequireSession(sessions, func() time.Time { return nextWeek })
	req := httptest.NewRequest(http.MethodPost, "/v1/submissions", strings.NewReader(validSubmissionBody()))
	req.RemoteAddr = "192.0.2.1:2"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+validToken)
	res := httptest.NewRecorder()
	sessionsNow(h).ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("cross-week replay = %d %s", res.Code, res.Body)
	}
	assertReceipt(t, res, "2026-12-21")
}

func TestSubmissionConflictAndStaleBeforeReplay(t *testing.T) {
	h, store, sessions, _ := submissionFixture(t)
	if got := authenticatedSubmission(h, sessions, validSubmissionBody(), "192.0.2.1:1"); got.Code != http.StatusCreated {
		t.Fatal(got.Code)
	}
	changed := strings.Replace(validSubmissionBody(), "Synthetic civic reflection.", "A different synthetic reflection.", 1)
	conflict := authenticatedSubmission(h, sessions, changed, "192.0.2.1:2")
	assertProblem(t, conflict, "SUBMISSION_CONFLICT")
	if store.insert != 1 {
		t.Fatalf("conflict inserted: %d", store.insert)
	}
	stale := authenticatedSubmission(h, sessions, strings.Replace(validSubmissionBody(), `"region_catalog_version":1`, `"region_catalog_version":0`, 1), "192.0.2.1:3")
	assertProblem(t, stale, "VALIDATION_ERROR")
	stale = authenticatedSubmission(h, sessions, strings.Replace(validSubmissionBody(), `"region_catalog_version":1`, `"region_catalog_version":2`, 1), "192.0.2.1:4")
	assertProblem(t, stale, "REGION_CATALOG_STALE")
}

func TestSubmissionStrictValidation(t *testing.T) {
	h, _, sessions, _ := submissionFixture(t)
	cases := []struct {
		name, body, code string
	}{
		{"unknown field", strings.TrimSuffix(validSubmissionBody(), "}") + `,"extra":1}`, "VALIDATION_ERROR"},
		{"trailing", validSubmissionBody() + `{}`, "VALIDATION_ERROR"},
		{"bad uuid", strings.Replace(validSubmissionBody(), testSubmissionID, "bad", 1), "VALIDATION_ERROR"},
		{"unknown region", strings.Replace(validSubmissionBody(), `"US"`, `"ZZ"`, 1), "VALIDATION_ERROR"},
		{"empty text", strings.Replace(validSubmissionBody(), `"Synthetic civic reflection."`, `"   "`, 1), "VALIDATION_ERROR"},
		{"control", strings.Replace(validSubmissionBody(), `"Synthetic civic reflection."`, `"x\u0000y"`, 1), "VALIDATION_ERROR"},
		{"oversize", strings.Repeat(" ", int(SubmissionBodyLimit)+1), "BODY_TOO_LARGE"},
		{"valid prefix then oversize", validSubmissionBody() + strings.Repeat("x", int(SubmissionBodyLimit)+1), "BODY_TOO_LARGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := authenticatedSubmission(h, sessions, tc.body, "192.0.2.10:1")
			assertProblem(t, res, tc.code)
			if strings.Contains(res.Body.String(), "Synthetic") || strings.Contains(res.Body.String(), "x\\u0000y") {
				t.Fatal("problem echoed input")
			}
		})
	}
}

func TestSubmissionAuthenticationAndFailureMapping(t *testing.T) {
	h, store, sessions, _ := submissionFixture(t)
	for _, tc := range []struct {
		header     string
		sessionErr error
		code       string
	}{
		{"", nil, "SESSION_INVALID"},
		{"bearer " + validToken, nil, "SESSION_INVALID"},
		{"Bearer bad", nil, "SESSION_INVALID"},
		{"Bearer " + validToken, auth.ErrSessionNotFound, "SESSION_INVALID"},
		{"Bearer " + validToken, errors.New("database unavailable"), "STORAGE_UNAVAILABLE"},
	} {
		sessions.err = tc.sessionErr
		req := httptest.NewRequest(http.MethodPost, "/v1/submissions", strings.NewReader(validSubmissionBody()))
		req.Header.Set("Content-Type", "application/json")
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		res := httptest.NewRecorder()
		RequireSession(sessions, time.Now)(h).ServeHTTP(res, req)
		assertProblem(t, res, tc.code)
	}
	sessions.err = nil
	store.err = errors.New("storage down")
	assertProblem(t, authenticatedSubmission(h, sessions, validSubmissionBody(), "192.0.2.2:1"), "STORAGE_UNAVAILABLE")
	store.err = nil
	h.Scrub = func(context.Context, string) (string, error) { return "", scrub.ErrUnavailable }
	assertProblem(t, authenticatedSubmission(h, sessions, validSubmissionBody(), "192.0.2.3:1"), "SCRUBBER_UNAVAILABLE")
}

func TestSubmissionLimiterUsesTCPPeerAndIgnoresForwarding(t *testing.T) {
	h, _, sessions, _ := submissionFixture(t)
	h.Limiter = NewPeerLimiter(1, time.Minute, func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) })
	first := validSubmissionBody()
	if got := authenticatedSubmission(h, sessions, first, "192.0.2.20:111"); got.Code != http.StatusCreated {
		t.Fatal(got.Code)
	}
	secondBody := strings.Replace(first, testSubmissionID, "22222222-2222-4222-8222-222222222222", 1)
	second := authenticatedSubmission(h, sessions, secondBody, "192.0.2.20:222")
	secondReq := httptest.NewRequest(http.MethodPost, "/v1/submissions", strings.NewReader(secondBody))
	secondReq.Header.Set("X-Forwarded-For", "198.51.100.1")
	secondReq.RemoteAddr = "192.0.2.20:333"
	secondReq.Header.Set("Content-Type", "application/json")
	secondReq.Header.Set("Authorization", "Bearer "+validToken)
	res := httptest.NewRecorder()
	RequireSession(sessions, h.Now)(h).ServeHTTP(res, secondReq)
	assertProblem(t, second, "NETWORK_LIMIT")
	assertProblem(t, res, "NETWORK_LIMIT")
	if res.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
}

func TestSubmissionDistinctUUIDsUnlimitedInWeek(t *testing.T) {
	h, store, sessions, _ := submissionFixture(t)
	for i := 0; i < 5; i++ {
		id := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa" + string(rune('0'+i))
		body := strings.Replace(validSubmissionBody(), testSubmissionID, id, 1)
		if got := authenticatedSubmission(h, sessions, body, "192.0.2.30:1"); got.Code != http.StatusCreated {
			t.Fatalf("submission %d = %d %s", i, got.Code, got.Body)
		}
	}
	if store.insert != 5 || len(store.rows) != 5 {
		t.Fatalf("distinct inserts=%d rows=%d", store.insert, len(store.rows))
	}
}

func TestSubmissionTextP2Boundary(t *testing.T) {
	for _, n := range []int{4 * scrub.MaxInputCodePoints, 4*scrub.MaxInputCodePoints + 1} {
		_, err := scrub.Normalize(strings.Repeat("界", n))
		if err == nil {
			t.Fatalf("Normalize accepted %d code points", n)
		}
	}
}

func assertReceipt(t *testing.T, res *httptest.ResponseRecorder, week string) {
	t.Helper()
	assertCommonJSON(t, res, "application/json")
	var got receiptResponse
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.SubmissionID != testSubmissionID || got.WeekStart != week || got.Status != "accepted" {
		t.Fatalf("receipt = %+v", got)
	}
	if strings.Contains(res.Body.String(), "text") || strings.Contains(res.Body.String(), "region") {
		t.Fatalf("receipt leaked submission data: %s", res.Body)
	}
}
