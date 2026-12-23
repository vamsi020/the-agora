package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vamsi020/the-agora/internal/region"
)

func testRegionHandler(t *testing.T, capacity, concurrency int) (http.Handler, *time.Time) {
	t.Helper()
	c, e := region.Load()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return NewRegionHandler(c, NewPeerLimiter(capacity, time.Hour, func() time.Time { return now }), concurrency), &now
}
func request(h http.Handler, method, path, body, peer string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = peer
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func problemCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var p Problem
	if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	if p.Type != "urn:agora:error:"+p.Code || p.Instance == "" {
		t.Fatalf("invalid problem: %+v", p)
	}
	return p.Code
}
func TestRegionListHasNoGeometry(t *testing.T) {
	h, _ := testRegionHandler(t, 30, 4)
	w := request(h, http.MethodGet, "/v1/regions", "", "192.0.2.10:1234", nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "geometry") || strings.Contains(body, "coordinates") {
		t.Fatal("geometry leaked")
	}
	var got listResponse
	if e := json.Unmarshal(w.Body.Bytes(), &got); e != nil {
		t.Fatal(e)
	}
	if got.CatalogVersion != 1 || len(got.Regions) < 200 {
		t.Fatalf("unexpected catalog %+v", got)
	}
	for i := 1; i < len(got.Regions); i++ {
		if strings.ToLower(got.Regions[i-1].Name) > strings.ToLower(got.Regions[i].Name) {
			t.Fatal("not name sorted")
		}
	}
}
func TestResolveAndFallback(t *testing.T) {
	h, _ := testRegionHandler(t, 30, 4)
	for _, v := range []struct {
		body   string
		status int
		code   string
	}{{`{"latitude":39.7392,"longitude":-104.9903}`, 200, ""}, {`{"latitude":0,"longitude":0}`, 404, "REGION_NOT_RESOLVED"}, {`{"latitude":91,"longitude":0}`, 400, "VALIDATION_ERROR"}, {`{"latitude":"0","longitude":0}`, 400, "VALIDATION_ERROR"}, {`{"latitude":0,"longitude":0,"extra":true}`, 400, "VALIDATION_ERROR"}, {`{"latitude":0,"longitude":NaN}`, 400, "VALIDATION_ERROR"}} {
		w := request(h, http.MethodPost, "/v1/regions/resolve", v.body, "192.0.2.11:1234", map[string]string{"Content-Type": "application/json"})
		if w.Code != v.status {
			t.Fatalf("%s status %d: %s", v.body, w.Code, w.Body)
		}
		if v.code != "" && problemCode(t, w) != v.code {
			t.Fatal("wrong problem")
		}
		if strings.Contains(w.Body.String(), "91.0") || strings.Contains(w.Body.String(), "39.7392") || strings.Contains(w.Body.String(), "-104.9903") {
			t.Fatal("coordinate echoed")
		}
	}
}
func TestResolveHeadersContentTypeAndLimits(t *testing.T) {
	h, _ := testRegionHandler(t, 30, 4)
	w := request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":0,"longitude":0}`, "192.0.2.1:1", nil)
	if w.Code != 400 || problemCode(t, w) != "VALIDATION_ERROR" {
		t.Fatal(w.Code, w.Body)
	}
	for _, oversized := range []string{
		strings.Repeat(" ", 1025),
		`{"latitude":0,"longitude":0}` + strings.Repeat("x", 1025),
	} {
		w = request(h, http.MethodPost, "/v1/regions/resolve", oversized, "192.0.2.1:1", map[string]string{"Content-Type": "application/json"})
		if w.Code != 413 || problemCode(t, w) != "BODY_TOO_LARGE" {
			t.Fatal(w.Code, w.Body)
		}
	}
	w = request(h, http.MethodPost, "/v1/regions/resolve", "{}", "192.0.2.1:1", map[string]string{"Content-Type": "application/json"})
	for _, k := range []string{"Cache-Control", "X-Content-Type-Options"} {
		if w.Header().Get(k) == "" {
			t.Fatal("missing", k)
		}
	}
	if w.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatal(w.Header().Get("Content-Type"))
	}
}
func TestResolveLimiterUsesTCPPeerNotXFF(t *testing.T) {
	h, _ := testRegionHandler(t, 1, 4)
	makeReq := func(forwarded, peer string) *httptest.ResponseRecorder {
		return request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":0,"longitude":0}`, peer, map[string]string{"Content-Type": "application/json", "X-Forwarded-For": forwarded})
	}
	if w := makeReq("198.51.100.1", "203.0.113.9:1"); w.Code != 404 {
		t.Fatal(w.Code)
	}
	w := makeReq("198.51.100.2", "203.0.113.9:2")
	if w.Code != 429 || problemCode(t, w) != "NETWORK_LIMIT" {
		t.Fatal(w.Code, w.Body)
	}
	if n, e := strconv.Atoi(w.Header().Get("Retry-After")); e != nil || n <= 0 {
		t.Fatal("invalid retry", w.Header().Get("Retry-After"))
	}
	if w := makeReq("198.51.100.1", "203.0.113.10:2"); w.Code != 404 {
		t.Fatal("new peer blocked", w.Code)
	}
}
func TestResolverSemaphoreRejectsWhenOccupied(t *testing.T) {
	h, _ := testRegionHandler(t, 1, 1)
	rh := h.(*regionHandler)
	rh.semaphore <- struct{}{}
	w := request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":39.7392,"longitude":-104.9903}`, "192.0.2.5:1", map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusServiceUnavailable || problemCode(t, w) != "RESOLVER_UNAVAILABLE" {
		t.Fatal(w.Code, w.Body)
	}
	<-rh.semaphore

	w = request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":39.7392,"longitude":-104.9903}`, "192.0.2.5:1", map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	w = request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":39.7392,"longitude":-104.9903}`, "192.0.2.5:2", map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusTooManyRequests || problemCode(t, w) != "NETWORK_LIMIT" {
		t.Fatal(w.Code, w.Body)
	}
}

func TestResolveValidationDoesNotReserveLimiterCapacity(t *testing.T) {
	h, _ := testRegionHandler(t, 1, 4)
	w := request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":91,"longitude":0}`, "192.0.2.5:1", map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusBadRequest {
		t.Fatal(w.Code, w.Body)
	}
	w = request(h, http.MethodPost, "/v1/regions/resolve", `{"latitude":39.7392,"longitude":-104.9903}`, "192.0.2.5:2", map[string]string{"Content-Type": "application/json"})
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
}
func TestUnknownAndMethodErrors(t *testing.T) {
	h, _ := testRegionHandler(t, 30, 4)
	w := request(h, http.MethodPost, "/v1/regions", "", "192.0.2.1:1", nil)
	if w.Code != 405 || w.Header().Get("Allow") != "GET" || problemCode(t, w) != "METHOD_NOT_ALLOWED" {
		t.Fatal(w.Code, w.Body)
	}
	w = request(h, http.MethodGet, "/missing", "", "192.0.2.1:1", nil)
	if w.Code != 404 || problemCode(t, w) != "NOT_FOUND" {
		t.Fatal(w.Code, w.Body)
	}
	_, _ = io.Copy(io.Discard, w.Body)
}

func TestRegionLimiterCapsPeerEntries(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := NewPeerLimiter(30, time.Hour, func() time.Time { return now }).WithPeerCap(2)
	allow := func(peer string) {
		r := httptest.NewRequest(http.MethodPost, "/v1/regions/resolve", nil)
		r.RemoteAddr = peer
		if ok, _ := limiter.Allow(r); !ok {
			t.Fatalf("peer %s unexpectedly limited", peer)
		}
	}
	allow("192.0.2.1:1")
	now = now.Add(time.Second)
	allow("192.0.2.2:1")
	now = now.Add(time.Second)
	r := httptest.NewRequest(http.MethodPost, "/v1/regions/resolve", nil)
	r.RemoteAddr = "192.0.2.3:1"
	if ok, retry := limiter.Allow(r); ok || retry <= 0 {
		t.Fatal("over-cap peer was not safely rejected")
	}
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if len(limiter.entries) != 2 {
		t.Fatalf("entries=%d, want 2", len(limiter.entries))
	}
}

func TestRegionLimiterSweepsExpiredPeers(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter := NewPeerLimiter(30, time.Hour, func() time.Time { return now })
	for _, peer := range []string{"192.0.2.1:1", "192.0.2.2:1"} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.RemoteAddr = peer
		limiter.Allow(r)
	}
	now = now.Add(2 * time.Hour)
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.RemoteAddr = "192.0.2.3:1"
	limiter.Allow(r)
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if len(limiter.entries) != 1 {
		t.Fatalf("expired peers retained: %d", len(limiter.entries))
	}
}
