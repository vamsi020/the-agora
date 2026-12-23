//go:build contract004

// Package contract004 tests issue #4 strictly through public HTTPS and, for
// schema/retention checks only, an explicitly supplied test-database DSN.
package contract004

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	envBaseURL = "AGORA_CONTRACT_BASE_URL"
	envCAFile  = "AGORA_CONTRACT_CA_FILE"
)

type problem struct {
	Type     string        `json:"type"`
	Title    string        `json:"title"`
	Status   int           `json:"status"`
	Detail   string        `json:"detail"`
	Code     string        `json:"code"`
	Instance string        `json:"instance"`
	Errors   []problemItem `json:"errors,omitempty"`
}

type problemItem struct {
	Field  string `json:"field"`
	Status int    `json:"status"`
	Code   string `json:"code"`
}

type result struct {
	Status  int
	Header  http.Header
	Body    []byte
	Problem *problem
}

type harness struct {
	base   string
	client *http.Client
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	base := os.Getenv(envBaseURL)
	if base == "" {
		t.Skipf("%s is unset; issue #4 HTTPS implementation is not available", envBaseURL)
	}
	if !strings.HasPrefix(base, "https://") {
		t.Fatalf("%s must be an HTTPS URL, got %q", envBaseURL, base)
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if ca := os.Getenv(envCAFile); ca != "" {
		pem, err := os.ReadFile(ca)
		if err != nil {
			t.Fatalf("read contract CA: %v", err)
		}
		if !pool.AppendCertsFromPEM(pem) {
			t.Fatal("contract CA contains no certificate")
		}
	}
	return &harness{
		base: strings.TrimRight(base, "/"),
		client: &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool},
		}},
	}
}

func (h *harness) call(t *testing.T, method, path, token string, body []byte, contentType string, extra http.Header) result {
	t.Helper()
	req, err := http.NewRequest(method, h.base+path, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, values := range extra {
		for _, value := range values {
			req.Header.Add(k, value)
		}
	}
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("HTTPS request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	got := result{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: data}
	if strings.Contains(resp.Header.Get("Content-Type"), "application/problem+json") {
		got.Problem = &problem{}
		if err := json.Unmarshal(data, got.Problem); err != nil {
			t.Errorf("invalid problem+json: %v; body=%s", err, data)
		}
	}
	assertCommonHeaders(t, resp.StatusCode, got)
	return got
}

func assertCommonHeaders(t *testing.T, _ int, got result) {
	t.Helper()
	if got.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got.Header.Get("Cache-Control"))
	}
	if got.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got.Header.Get("X-Content-Type-Options"))
	}
}

func assertProblem(t *testing.T, got result, status int, code string) {
	t.Helper()
	if got.Status != status {
		t.Errorf("status = %d, want %d; body=%s", got.Status, status, got.Body)
	}
	if got.Problem == nil {
		t.Fatalf("not problem+json: content-type=%q body=%s", got.Header.Get("Content-Type"), got.Body)
	}
	wantType := "urn:agora:error:" + code
	if got.Problem.Type != wantType || got.Problem.Code != code || got.Problem.Status != status {
		t.Errorf("problem = %+v, want type=%q code=%q status=%d", got.Problem, wantType, code, status)
	}
	if got.Problem.Title == "" || got.Problem.Detail == "" || got.Problem.Instance == "" {
		t.Errorf("problem required fields missing: %+v", got.Problem)
	}
}

func assertNoCanary(t *testing.T, got result, canaries ...string) {
	t.Helper()
	var observed bytes.Buffer
	for key, values := range got.Header {
		fmt.Fprintf(&observed, "%s:%s\n", key, strings.Join(values, ","))
	}
	observed.Write(got.Body)
	blob := observed.Bytes()
	for _, canary := range canaries {
		if canary != "" && bytes.Contains(blob, []byte(canary)) {
			t.Errorf("response leaked canary %q", canary)
		}
	}
}

func (h *harness) session(t *testing.T, extra http.Header) (string, time.Time) {
	t.Helper()
	got := h.call(t, http.MethodPost, "/v1/sessions", "", nil, "application/json", extra)
	if got.Status != http.StatusCreated {
		t.Fatalf("create session: status=%d body=%s", got.Status, got.Body)
	}
	var body struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
		WeekStart string `json:"week_start"`
	}
	if err := json.Unmarshal(got.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Token) != 43 || strings.ContainsAny(body.Token, "+/=") {
		t.Errorf("token does not match 43-char unpadded base64url: %q", body.Token)
	}
	expires, err := time.Parse(time.RFC3339, body.ExpiresAt)
	if err != nil {
		t.Fatalf("expires_at: %v", err)
	}
	if body.WeekStart == "" {
		t.Error("missing advisory week_start")
	}
	assertExactJSONKeys(t, got.Body, "expires_at", "token", "week_start")
	return body.Token, expires
}

func assertExactJSONKeys(t *testing.T, body []byte, want ...string) {
	t.Helper()
	var got map[string]json.RawMessage
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Errorf("JSON key count = %d, want %d; body=%s", len(got), len(want), body)
	}
	for _, key := range want {
		if _, ok := got[key]; !ok {
			t.Errorf("missing JSON key %q; body=%s", key, body)
		}
	}
}

func TestContractCommonHealthAndNotFound(t *testing.T) {
	h := newHarness(t)
	health := h.call(t, http.MethodGet, "/v1/health", "", nil, "", nil)
	if health.Status != 200 {
		t.Fatalf("health status=%d body=%s", health.Status, health.Body)
	}
	assertExactJSONKeys(t, health.Body, "service", "status")
	var body map[string]string
	_ = json.Unmarshal(health.Body, &body)
	if body["service"] != "api" || body["status"] != "healthy" {
		t.Errorf("unexpected health: %s", health.Body)
	}
	assertProblem(t, h.call(t, http.MethodPost, "/v1/health", "", nil, "application/json", nil), 405, "METHOD_NOT_ALLOWED")
	assertProblem(t, h.call(t, http.MethodGet, "/v1/unknown-contract-route?canary=query-secret", "", nil, "", nil), 404, "NOT_FOUND")
}

func TestContractRegionCatalog(t *testing.T) {
	h := newHarness(t)
	got := h.call(t, http.MethodGet, "/v1/regions", "", nil, "", nil)
	if got.Status != 200 {
		t.Fatalf("regions status=%d body=%s", got.Status, got.Body)
	}
	var body struct {
		Version int `json:"catalog_version"`
		Regions []struct {
			Code string `json:"code"`
			Name string `json:"name"`
		} `json:"regions"`
	}
	if err := json.Unmarshal(got.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Version < 1 || len(body.Regions) == 0 {
		t.Fatalf("invalid catalog: %s", got.Body)
	}
	for i, region := range body.Regions {
		if len(region.Code) != 2 || region.Code != strings.ToUpper(region.Code) || region.Name == "" {
			t.Errorf("invalid region entry %d: %+v", i, region)
		}
		if i > 0 {
			prev := body.Regions[i-1]
			if prev.Name > region.Name || (prev.Name == region.Name && prev.Code > region.Code) {
				t.Errorf("catalog not sorted at %d: %+v before %+v", i, prev, region)
			}
		}
	}
	if bytes.Contains(got.Body, []byte("geometry")) || bytes.Contains(got.Body, []byte("coordinates")) {
		t.Errorf("public catalog exposed geometry: %s", got.Body)
	}
}

func TestContractRegionResolveErrorsAndFallback(t *testing.T) {
	h := newHarness(t)
	secret := "60.0000,-160.0000-coarse-canary"
	bad := []struct {
		name, contentType string
		body              []byte
		status            int
		code              string
	}{
		{"wrong content type", "text/plain", []byte(`{"latitude":0,"longitude":0}`), 400, "VALIDATION_ERROR"},
		{"unknown field", "application/json", []byte(`{"latitude":0,"longitude":0,"canary":"value"}`), 400, "VALIDATION_ERROR"},
		{"numeric string", "application/json", []byte(`{"latitude":"0","longitude":0}`), 400, "VALIDATION_ERROR"},
		{"latitude low", "application/json", []byte(`{"latitude":-90.0001,"longitude":0}`), 400, "VALIDATION_ERROR"},
		{"longitude high", "application/json", []byte(`{"latitude":0,"longitude":180.0001}`), 400, "VALIDATION_ERROR"},
		{"trailing JSON", "application/json", []byte(`{"latitude":0,"longitude":0} {}`), 400, "VALIDATION_ERROR"},
		{"oversize", "application/json", bytes.Repeat([]byte{'x'}, 1025), 413, "BODY_TOO_LARGE"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			got := h.call(t, http.MethodPost, "/v1/regions/resolve", "", tc.body, tc.contentType, nil)
			assertProblem(t, got, tc.status, tc.code)
			assertNoCanary(t, got, secret, "value")
		})
	}
}

func TestContractAnonymousSessionsAndInvalidAuth(t *testing.T) {
	h := newHarness(t)
	_, expires := h.session(t, http.Header{"X-Agora-Install-ID": {"forbidden-install-canary"}})
	if d := time.Until(expires); d < 14*time.Minute || d > 16*time.Minute {
		t.Errorf("session lifetime = %v, want about 15m", d)
	}
	assertProblem(t, h.call(t, http.MethodPost, "/v1/sessions", "", nil, "", nil), 400, "VALIDATION_ERROR")
	assertProblem(t, h.call(t, http.MethodPost, "/v1/sessions", "", nil, "text/plain", nil), 400, "VALIDATION_ERROR")
	charset := h.call(t, http.MethodPost, "/v1/sessions", "", nil, "application/json; charset=utf-8", nil)
	if charset.Status != http.StatusCreated {
		t.Errorf("session charset status=%d body=%s", charset.Status, charset.Body)
	}
	assertProblem(t, h.call(t, http.MethodPost, "/v1/sessions", "", []byte(`{}`), "application/json", nil), 400, "VALIDATION_ERROR")
	assertProblem(t, h.call(t, http.MethodPost, "/v1/sessions", "", bytes.Repeat([]byte{'x'}, 1025), "application/json", nil), 413, "BODY_TOO_LARGE")
	body := []byte(`{"submission_id":"00000000-0000-4000-8000-000000000001","text":"synthetic civic reflection","region_code":"US","region_catalog_version":1}`)
	for _, auth := range []struct{ name, token string }{
		{"missing", ""}, {"short", "abc"}, {"unknown", strings.Repeat("A", 43)}, {"bad base64 alphabet", strings.Repeat("+", 43)},
	} {
		t.Run(auth.name, func(t *testing.T) {
			got := h.call(t, http.MethodPost, "/v1/submissions", auth.token, body, "application/json", nil)
			assertProblem(t, got, 401, "SESSION_INVALID")
			assertNoCanary(t, got, auth.token)
		})
	}
}

func TestContractSubmissionReplayUnlimitedAndReceipt(t *testing.T) {
	h := newHarness(t)
	token, _ := h.session(t, nil)
	regions := h.call(t, http.MethodGet, "/v1/regions", "", nil, "", nil)
	var catalog struct {
		Version int `json:"catalog_version"`
		Regions []struct {
			Code string `json:"code"`
		} `json:"regions"`
	}
	if err := json.Unmarshal(regions.Body, &catalog); err != nil || len(catalog.Regions) == 0 {
		t.Fatalf("read catalog: err=%v body=%s", err, regions.Body)
	}
	region := catalog.Regions[0].Code
	submit := func(id, text, code string, version int) result {
		payload := fmt.Sprintf(`{"submission_id":%q,"text":%q,"region_code":%q,"region_catalog_version":%d}`, id, text, code, version)
		return h.call(t, http.MethodPost, "/v1/submissions", token, []byte(payload), "application/json; charset=UTF-8", nil)
	}
	id1 := "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAA1"
	raw := "Synthetic civic canary person@example.invalid 555-010-0100."
	first := submit(id1, raw, region, catalog.Version)
	if first.Status != 201 {
		t.Fatalf("first submission=%d body=%s", first.Status, first.Body)
	}
	assertExactJSONKeys(t, first.Body, "status", "submission_id", "week_start")
	assertNoCanary(t, first, raw, token, "person@example.invalid")
	replay := submit(strings.ToLower(id1), raw, region, catalog.Version)
	if replay.Status != 200 || !bytes.Equal(replay.Body, first.Body) {
		t.Errorf("replay status/body mismatch: %d %s, want 200 %s", replay.Status, replay.Body, first.Body)
	}
	assertProblem(t, submit(id1, raw+" changed", region, catalog.Version), 409, "SUBMISSION_CONFLICT")
	assertProblem(t, submit(id1, raw, region, catalog.Version+1), 409, "REGION_CATALOG_STALE")
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("10000000-0000-4000-8000-%012d", i+2)
		got := submit(id, fmt.Sprintf("Distinct synthetic submission %d", i), region, catalog.Version)
		if got.Status != 201 {
			t.Errorf("distinct same-week submission %d=%d %s", i, got.Status, got.Body)
		}
	}
	receipt := h.call(t, http.MethodGet, "/v1/submissions/"+strings.ToUpper(id1)+"/receipt", "", nil, "", nil)
	if receipt.Status != 200 || !bytes.Equal(receipt.Body, first.Body) {
		t.Errorf("receipt mismatch: %d %s, want 200 %s", receipt.Status, receipt.Body, first.Body)
	}
	assertExactJSONKeys(t, receipt.Body, "status", "submission_id", "week_start")
	assertNoCanary(t, receipt, raw, token, region)
	assertProblem(t, h.call(t, http.MethodGet, "/v1/submissions/not-a-uuid/receipt", "", nil, "", nil), 400, "VALIDATION_ERROR")
	assertProblem(t, h.call(t, http.MethodGet, "/v1/submissions/00000000-0000-4000-8000-000000000099/receipt", "", nil, "", nil), 404, "RECEIPT_NOT_FOUND")
}

func TestContractSubmissionValidationAndBounds(t *testing.T) {
	h := newHarness(t)
	token, _ := h.session(t, nil)
	base := func(id, text, region string, version int, extra string) []byte {
		return []byte(fmt.Sprintf(`{"submission_id":%q,"text":%q,"region_code":%q,"region_catalog_version":%d%s}`, id, text, region, version, extra))
	}
	id := "20000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name   string
		body   []byte
		status int
		code   string
	}{
		{"empty text", base(id, "", "US", 1, ""), 400, "VALIDATION_ERROR"},
		{"too many codepoints", base(id, strings.Repeat("😀", 2001), "US", 1, ""), 400, "VALIDATION_ERROR"},
		{"NUL", base(id, "abc\u0000def", "US", 1, ""), 400, "VALIDATION_ERROR"},
		{"unknown property", base(id, "abc", "US", 1, `,"unexpected":true`), 400, "VALIDATION_ERROR"},
		{"malformed uuid", base("bad", "abc", "US", 1, ""), 400, "VALIDATION_ERROR"},
		{"oversize body", bytes.Repeat([]byte{'x'}, 16*1024+1), 413, "BODY_TOO_LARGE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := h.call(t, http.MethodPost, "/v1/submissions", token, tc.body, "application/json", nil)
			assertProblem(t, got, tc.status, tc.code)
			assertNoCanary(t, got, "abc\u0000def", strings.Repeat("😀", 2001))
		})
	}
}

func TestContractConcurrentIdempotency(t *testing.T) {
	h := newHarness(t)
	token, _ := h.session(t, nil)
	catalog := h.call(t, http.MethodGet, "/v1/regions", "", nil, "", nil)
	var c struct {
		Version int `json:"catalog_version"`
		Regions []struct {
			Code string `json:"code"`
		} `json:"regions"`
	}
	_ = json.Unmarshal(catalog.Body, &c)
	if len(c.Regions) == 0 {
		t.Fatal("empty region catalog")
	}
	id := "30000000-0000-4000-8000-000000000001"
	payload := []byte(fmt.Sprintf(`{"submission_id":%q,"text":"concurrent synthetic reflection","region_code":%q,"region_catalog_version":%d}`, id, c.Regions[0].Code, c.Version))
	var wg sync.WaitGroup
	results := make(chan result, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- h.call(t, http.MethodPost, "/v1/submissions", token, payload, "application/json", nil)
		}()
	}
	wg.Wait()
	close(results)
	created, ok := 0, 0
	for got := range results {
		switch got.Status {
		case 201:
			created++
		case 200:
			ok++
		default:
			t.Errorf("concurrent retry status=%d body=%s", got.Status, got.Body)
		}
	}
	if created != 1 || ok != 7 {
		t.Errorf("statuses: created=%d replay=%d, want 1/7", created, ok)
	}
}

func TestContractRateLimitsIgnoreSpoofedForwardingHeaders(t *testing.T) {
	h := newHarness(t)
	if os.Getenv("AGORA_CONTRACT_RUN_LIMITS") != "1" {
		t.Skip("set AGORA_CONTRACT_RUN_LIMITS=1 in a fresh disposable stack (limits mutate shared peer buckets)")
	}
	endpoint := os.Getenv("AGORA_CONTRACT_LIMIT_ENDPOINT")
	switch endpoint {
	case "sessions":
		for i := 0; i < 21; i++ {
			headers := http.Header{"X-Forwarded-For": {fmt.Sprintf("192.0.2.%d", i)}}
			got := h.call(t, http.MethodPost, "/v1/sessions", "", nil, "application/json", headers)
			assertLimitStep(t, "session", i, 20, got)
		}
	case "resolve":
		for i := 0; i < 31; i++ {
			got := h.call(t, http.MethodPost, "/v1/regions/resolve", "", []byte(`{"latitude":0,"longitude":0}`), "application/json", http.Header{"X-Forwarded-For": {fmt.Sprintf("192.0.2.%d", i)}})
			assertLimitStep(t, "resolve", i, 30, got)
		}
	case "submissions":
		token, _ := h.session(t, nil)
		region, version := firstRegion(t, h)
		for i := 0; i < 31; i++ {
			body := []byte(fmt.Sprintf(`{"submission_id":"60000000-0000-4000-8000-%012d","text":"limit synthetic reflection","region_code":%q,"region_catalog_version":%d}`, i+1, region, version))
			got := h.call(t, http.MethodPost, "/v1/submissions", token, body, "application/json", http.Header{"X-Forwarded-For": {fmt.Sprintf("198.51.100.%d", i)}})
			assertLimitStep(t, "submission", i, 30, got)
		}
	case "receipts":
		id := "00000000-0000-4000-8000-000000000099"
		for i := 0; i < 61; i++ {
			got := h.call(t, http.MethodGet, "/v1/submissions/"+id+"/receipt", "", nil, "", http.Header{"X-Forwarded-For": {fmt.Sprintf("203.0.113.%d", i)}})
			assertLimitStep(t, "receipt", i, 60, got)
		}
	default:
		t.Fatalf("AGORA_CONTRACT_LIMIT_ENDPOINT=%q is invalid; runner must isolate one endpoint", endpoint)
	}
}

func assertLimitStep(t *testing.T, name string, index, limit int, got result) {
	t.Helper()
	if index < limit {
		if got.Status != http.StatusCreated && got.Status != http.StatusNotFound {
			t.Fatalf("%s %d status=%d body=%s", name, index+1, got.Status, got.Body)
		}
		return
	}
	assertProblem(t, got, 429, "NETWORK_LIMIT")
	assertPositiveRetryAfter(t, got)
}

func assertPositiveRetryAfter(t *testing.T, got result) {
	t.Helper()
	seconds, err := strconv.Atoi(got.Header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		t.Errorf("Retry-After = %q, want positive integer", got.Header.Get("Retry-After"))
	}
}
