package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAPIEnvironmentRequired(t *testing.T) {
	values := map[string]string{}
	missing := safeRequiredEnvironment(func(name string) string { return values[name] })
	if len(missing) != len(required) {
		t.Fatalf("missing %d environment names, want %d", len(missing), len(required))
	}
	for _, name := range required {
		values[name] = "set"
	}
	if got := safeRequiredEnvironment(func(name string) string { return values[name] }); len(got) != 0 {
		t.Fatalf("configured environment reported missing: %v", got)
	}
}

func TestAPISecretNamesExcludeAI(t *testing.T) {
	for _, name := range required {
		if name == "AGORA_AI_API_KEY" || name == "AGORA_AI_MODEL" || name == "AGORA_HMAC_SECRET" {
			t.Fatalf("API environment accidentally includes %s", name)
		}
	}
}

func TestHealthAndUnknownRouteContracts(t *testing.T) {
	handler := newHandler(nil)

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/v1/health", nil))
	if health.Code != http.StatusOK || health.Header().Get("Cache-Control") != "no-store" || health.Header().Get("X-Content-Type-Options") != "nosniff" || health.Body.String() != "{\"service\":\"api\",\"status\":\"healthy\"}\n" {
		t.Fatalf("health response: %d %v %s", health.Code, health.Header(), health.Body.String())
	}

	method := httptest.NewRecorder()
	handler.ServeHTTP(method, httptest.NewRequest(http.MethodPost, "/v1/health", nil))
	if method.Code != http.StatusMethodNotAllowed || method.Header().Get("Allow") != http.MethodGet || method.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("method response: %d %v %s", method.Code, method.Header(), method.Body.String())
	}

	unknown := httptest.NewRecorder()
	handler.ServeHTTP(unknown, httptest.NewRequest(http.MethodGet, "/v1/unknown", nil))
	if unknown.Code != http.StatusNotFound || unknown.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("unknown response: %d %v %s", unknown.Code, unknown.Header(), unknown.Body.String())
	}
}

type manualRetentionTicker struct {
	ch        chan time.Time
	stopCount atomic.Int32
}

func (t *manualRetentionTicker) C() <-chan time.Time { return t.ch }
func (t *manualRetentionTicker) Stop()               { t.stopCount.Add(1) }

func TestSessionJanitorRetriesWithFreshClockAndSafeAlert(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticker := &manualRetentionTicker{ch: make(chan time.Time)}
	firstClock := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	currentClock := firstClock
	attempts := make(chan time.Time, 2)
	var attemptCount atomic.Int32
	secretError := errors.New("secret fixture token must not leak")
	logs := make([]string, 0, 1)
	wait := runSessionJanitor(
		ctx,
		func() time.Time { return currentClock },
		func(_ context.Context, at time.Time) error {
			attempts <- at
			if attemptCount.Add(1) == 1 {
				return secretError
			}
			return nil
		},
		ticker,
		func(message string) { logs = append(logs, message) },
	)
	if at := <-attempts; !at.Equal(firstClock) {
		t.Fatalf("startup clock = %s", at)
	}
	currentClock = firstClock.Add(time.Hour)
	ticker.ch <- firstClock.Add(time.Hour)
	if at := <-attempts; !at.Equal(currentClock) {
		t.Fatalf("retry clock = %s", at)
	}
	cancel()
	wait()
	if ticker.stopCount.Load() != 1 {
		t.Fatalf("ticker stopped %d times", ticker.stopCount.Load())
	}
	if len(logs) != 1 || logs[0] != "api session retention alert: SESSION_RETENTION_FAILED" {
		t.Fatalf("alerts = %q", logs)
	}
	if strings.Contains(logs[0], secretError.Error()) || strings.Contains(logs[0], "token") {
		t.Fatal("safe alert leaked error details")
	}
}

func TestSessionJanitorCancellationDoesNotLeakTicker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ticker := &manualRetentionTicker{ch: make(chan time.Time)}
	wait := runSessionJanitor(ctx, time.Now, func(context.Context, time.Time) error { return nil }, ticker, func(string) {})
	cancel()
	finished := make(chan struct{})
	go func() { wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("janitor did not terminate")
	}
	if ticker.stopCount.Load() != 1 {
		t.Fatalf("ticker stopped %d times", ticker.stopCount.Load())
	}
}

func TestHTTPServerDiscardsProtocolErrors(t *testing.T) {
	server := newHTTPServer(nil, tls.Certificate{})
	if server.ErrorLog == nil {
		t.Fatal("http.Server ErrorLog is nil")
	}
	if server.ErrorLog.Writer() != io.Discard {
		t.Fatal("http.Server ErrorLog does not discard")
	}
	var captured bytes.Buffer
	server.ErrorLog.Print("TLS handshake error from 192.0.2.99:443: canary")
	if captured.Len() != 0 || bytes.Contains(captured.Bytes(), []byte("192.0.2.99")) {
		t.Fatalf("discarding ErrorLog leaked peer: %q", captured.String())
	}
}

func TestSubmissionRouteIsComposedWithAuthentication(t *testing.T) {
	h := newHandler(nil)
	req := httptest.NewRequest(http.MethodPost, "https://example.invalid/v1/submissions", strings.NewReader(`{"submission_id":"11111111-1111-4111-8111-111111111111","text":"synthetic","region_code":"US","region_catalog_version":1}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("submission without bearer = %d: %s", res.Code, res.Body)
	}
}

func TestReceiptRouteIsComposedWithoutAuthentication(t *testing.T) {
	h := newHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "https://example.invalid/v1/submissions/11111111-1111-4111-8111-111111111111/receipt", nil)
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), "STORAGE_UNAVAILABLE") {
		t.Fatalf("receipt route = %d: %s", res.Code, res.Body)
	}

	malformed := httptest.NewRecorder()
	h.ServeHTTP(malformed, httptest.NewRequest(http.MethodGet, "https://example.invalid/v1/submissions/bad/receipt", nil))
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("malformed receipt = %d: %s", malformed.Code, malformed.Body)
	}
}

func TestRegionRoutesAreComposed(t *testing.T) {
	h := newHandler(nil)
	for _, tc := range []struct {
		method, path, body, contentType string
		status                          int
	}{
		{"GET", "/v1/regions", "", "", 200},
		{"POST", "/v1/regions/resolve", `{"latitude":39.7392,"longitude":-104.9903}`, "application/json", 200},
		{"GET", "/v1/missing", "", "", 404},
	} {
		r := httptest.NewRequest(tc.method, "https://example.invalid"+tc.path, strings.NewReader(tc.body))
		r.RemoteAddr = "192.0.2.1:1234"
		if tc.contentType != "" {
			r.Header.Set("Content-Type", tc.contentType)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s %s = %d: %s", tc.method, tc.path, w.Code, w.Body)
		}
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("safe headers missing")
		}
	}
}
