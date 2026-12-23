package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

type failedEntropy struct{}

func (failedEntropy) Read([]byte) (int, error) { return 0, errors.New("synthetic entropy failure") }

func TestAccessLogUsesOnlyAllowlistedSafeFields(t *testing.T) {
	var output bytes.Buffer
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	handler := AccessLogger(&output, func() time.Time {
		now = now.Add(time.Millisecond)
		return now
	}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	req := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "https://example.invalid/v1/sessions?secret=query", nil)
		r.Header.Set("Content-Type", "application/json")
		return r
	}()
	req.RemoteAddr = "192.0.2.44:12345"
	req.Header.Set("Authorization", "Bearer sensitive")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	line := output.String()
	pattern := `^route=/v1/sessions status=201 latency_ms=[0-9]+ request_id=[0-9a-f]{32}\n$`
	if !regexp.MustCompile(pattern).MatchString(line) {
		t.Fatalf("unsafe log format: %q", line)
	}
	for _, secret := range []string{"192.0.2.44", "secret=query", "sensitive", "Authorization"} {
		if strings.Contains(line, secret) {
			t.Fatalf("log leaked %q: %q", secret, line)
		}
	}
}

func TestAccessLoggerEntropyFailureReturnsProblemJSON(t *testing.T) {
	oldRandom := requestIDRandom
	requestIDRandom = failedEntropy{}
	t.Cleanup(func() { requestIDRandom = oldRandom })
	var output bytes.Buffer
	called := false
	handler := AccessLogger(&output, time.Now, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "https://example.invalid/v1/sessions?canary=query-secret", strings.NewReader("body-secret"))
		r.Header.Set("Content-Type", "application/json")
		return r
	}())
	if called {
		t.Fatal("application ran after request-ID entropy failure")
	}
	if res.Code != http.StatusServiceUnavailable || res.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("entropy refusal = %d %v %s", res.Code, res.Header(), res.Body.String())
	}
	var got Problem
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid problem JSON: %v", err)
	}
	if got.Type != "urn:agora:error:STORAGE_UNAVAILABLE" || got.Code != "STORAGE_UNAVAILABLE" || got.Status != 503 || got.Instance != "p2-entropy-unavailable" {
		t.Fatalf("entropy problem = %+v", got)
	}
	if res.Header().Get("Cache-Control") != "no-store" || res.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("entropy refusal omitted common headers")
	}
	if output.Len() != 0 || strings.Contains(res.Body.String(), "body-secret") || strings.Contains(res.Body.String(), "query-secret") {
		t.Fatal("entropy refusal leaked request data")
	}
}

func TestWriteProblemSurvivesEntropyFailure(t *testing.T) {
	oldRandom := requestIDRandom
	requestIDRandom = failedEntropy{}
	t.Cleanup(func() { requestIDRandom = oldRandom })
	res := httptest.NewRecorder()
	WriteProblem(res, "SESSION_INVALID")
	var got Problem
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid direct problem JSON: %v", err)
	}
	if got.Instance != "p2-entropy-unavailable" || got.Type != "urn:agora:error:SESSION_INVALID" {
		t.Fatalf("direct entropy fallback = %+v", got)
	}
}

func TestAccessLogCollapsesUnknownPathAndRecoversPanicSafely(t *testing.T) {
	var output bytes.Buffer
	handler := AccessLogger(&output, time.Now, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("192.0.2.99 token canary")
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/private/submission-id?token=canary", nil))
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", res.Code)
	}
	if strings.Contains(output.String(), "192.0.2.99") || strings.Contains(output.String(), "submission-id") || strings.Contains(output.String(), "token=canary") || !strings.Contains(output.String(), "route=unknown status=503") {
		t.Fatalf("unsafe panic access log: %q", output.String())
	}
	if res.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("panic response headers: %v", res.Header())
	}
	var problem Problem
	if err := json.Unmarshal(res.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "request_id="+problem.Instance) {
		t.Fatalf("log and problem request IDs differ: log=%q problem=%q", output.String(), problem.Instance)
	}
}

func TestLimiterReleasesReservationAndCapsPeers(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	limiter := NewPeerLimiter(1, time.Minute, func() time.Time { return now })
	limiter.peerCap = 2

	request := func(ip string) *http.Request {
		req := func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/v1/sessions", nil)
			r.Header.Set("Content-Type", "application/json")
			return r
		}()
		req.RemoteAddr = ip + ":1234"
		return req
	}
	release, allowed, _ := limiter.Reserve(request("192.0.2.1"))
	if !allowed {
		t.Fatal("first reservation rejected")
	}
	if _, allowed, _ := limiter.Reserve(request("192.0.2.1")); allowed {
		t.Fatal("second reservation unexpectedly allowed")
	}
	release()
	if _, allowed, _ := limiter.Reserve(request("192.0.2.1")); !allowed {
		t.Fatal("released reservation retained capacity")
	}
	if _, allowed, _ := limiter.Reserve(request("192.0.2.2")); !allowed {
		t.Fatal("second peer rejected before cap")
	}
	if _, allowed, _ := limiter.Reserve(request("192.0.2.3")); allowed {
		t.Fatal("peer cap did not reject a new peer")
	}
	if len(limiter.entries) > limiter.peerCap {
		t.Fatalf("peer entries = %d, cap = %d", len(limiter.entries), limiter.peerCap)
	}

	now = now.Add(time.Minute + time.Nanosecond)
	if _, allowed, _ := limiter.Reserve(request("192.0.2.3")); !allowed {
		t.Fatal("stale peer entries were not pruned")
	}
}
