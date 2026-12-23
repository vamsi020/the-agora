package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vamsi020/the-agora/internal/storage"
)

type receiptStoreStub struct {
	receipt storage.SubmissionReceipt
	err     error
	id      string
}

func (s *receiptStoreStub) Receipt(_ context.Context, id string) (storage.SubmissionReceipt, error) {
	s.id = id
	return s.receipt, s.err
}

func TestReceiptCapabilityContract(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	store := &receiptStoreStub{receipt: storage.SubmissionReceipt{SubmissionID: testSubmissionID, WeekStart: "2026-12-21"}}
	h := NewReceiptHandler(store, func() time.Time { return now })
	req := httptest.NewRequest(http.MethodGet, "/v1/submissions/11111111-1111-4111-8111-111111111111/receipt", nil)
	upper := "11111111-1111-4111-8111-111111111111"
	req = httptest.NewRequest(http.MethodGet, "/v1/submissions/"+strings.ToUpper(upper)+"/receipt", nil)
	req.RemoteAddr = "192.0.2.50:1000"
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("receipt = %d %s", res.Code, res.Body)
	}
	assertReceipt(t, res, "2026-12-21")
	if store.id != testSubmissionID {
		t.Fatalf("lookup id = %q", store.id)
	}
	if req.Header.Get("Authorization") != "" {
		t.Fatal("test unexpectedly supplied authorization")
	}
}

func TestReceiptValidationNotFoundAndStorageFailure(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		name string
		path string
		err  error
		code string
	}{
		{"malformed", "/v1/submissions/not-a-uuid/receipt", nil, "VALIDATION_ERROR"},
		{"unknown", "/v1/submissions/" + testSubmissionID + "/receipt", storage.ErrReceiptNotFound, "RECEIPT_NOT_FOUND"},
		{"storage", "/v1/submissions/" + testSubmissionID + "/receipt", errors.New("database down"), "STORAGE_UNAVAILABLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewReceiptHandler(&receiptStoreStub{err: tc.err}, now)
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest(http.MethodGet, tc.path, nil))
			assertProblem(t, res, tc.code)
		})
	}
}

func TestReceiptMethodPathAndLimiterUseTCPPeer(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }
	store := &receiptStoreStub{receipt: storage.SubmissionReceipt{SubmissionID: testSubmissionID, WeekStart: "2026-12-21"}}
	h := NewReceiptHandler(store, now)
	h.Limiter = NewPeerLimiter(1, time.Minute, now)

	method := httptest.NewRecorder()
	h.ServeHTTP(method, httptest.NewRequest(http.MethodPost, "/v1/submissions/"+testSubmissionID+"/receipt", nil))
	assertProblem(t, method, "METHOD_NOT_ALLOWED")
	if method.Header().Get("Allow") != http.MethodGet {
		t.Fatal("receipt Allow header missing")
	}

	first := httptest.NewRequest(http.MethodGet, "/v1/submissions/"+testSubmissionID+"/receipt", nil)
	first.RemoteAddr = "192.0.2.60:1000"
	firstRes := httptest.NewRecorder()
	h.ServeHTTP(firstRes, first)
	if firstRes.Code != http.StatusOK {
		t.Fatal(firstRes.Code)
	}

	for _, forwarded := range []string{"", "198.51.100.20"} {
		second := httptest.NewRequest(http.MethodGet, "/v1/submissions/"+testSubmissionID+"/receipt", nil)
		second.RemoteAddr = "192.0.2.60:1001"
		second.Header.Set("X-Forwarded-For", forwarded)
		secondRes := httptest.NewRecorder()
		h.ServeHTTP(secondRes, second)
		assertProblem(t, secondRes, "NETWORK_LIMIT")
		if secondRes.Header().Get("Retry-After") != "60" {
			t.Fatalf("Retry-After = %q", secondRes.Header().Get("Retry-After"))
		}
	}
}

func TestReceiptPathShape(t *testing.T) {
	for _, path := range []string{
		"/v1/submissions/" + testSubmissionID + "/receipt/",
		"/v1/submissions/receipt",
		"/v1/submissions//receipt",
		"/v1/submissions/" + testSubmissionID + "/other",
	} {
		if IsReceiptPath(path) {
			t.Fatalf("accepted non-canonical path %q", path)
		}
	}
	if !IsReceiptPath("/v1/submissions/not-a-uuid/receipt") {
		t.Fatal("handler shape must pass malformed UUID onward for 400")
	}
}
