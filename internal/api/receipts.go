package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
	"github.com/vamsi020/the-agora/internal/storage"
)

// ReceiptStore is the narrow storage capability exposed by the public receipt route.
type ReceiptStore interface {
	Receipt(context.Context, string) (storage.SubmissionReceipt, error)
}

// ReceiptHandler implements GET /v1/submissions/{uuid}/receipt. The UUID itself
// is the bearer capability; no session or processing-state disclosure is needed.
type ReceiptHandler struct {
	Store   ReceiptStore
	Limiter *PeerLimiter
}

func NewReceiptHandler(store ReceiptStore, now func() time.Time) *ReceiptHandler {
	return &ReceiptHandler{Store: store, Limiter: NewPeerLimiter(60, time.Minute, now)}
}

func (h *ReceiptHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	SetCommonHeaders(w)
	if r.Method != http.MethodGet {
		writeMethod(w, http.MethodGet)
		return
	}

	idText, ok := receiptPathID(r.URL.Path)
	if !ok {
		WriteProblem(w, "NOT_FOUND")
		return
	}
	id, err := auth.CanonicalUUID(idText)
	if err != nil {
		WriteProblem(w, "VALIDATION_ERROR", "submission_id")
		return
	}

	allowed, wait := h.Limiter.Allow(r)
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		WriteProblem(w, "NETWORK_LIMIT")
		return
	}

	receipt, err := h.Store.Receipt(r.Context(), id)
	if errors.Is(err, storage.ErrReceiptNotFound) {
		WriteProblem(w, "RECEIPT_NOT_FOUND")
		return
	}
	if err != nil {
		WriteProblem(w, "STORAGE_UNAVAILABLE")
		return
	}
	writeJSON(w, http.StatusOK, receiptResponse{receipt.SubmissionID, receipt.WeekStart, "accepted"})
}

func receiptPathID(path string) (string, bool) {
	if !strings.HasPrefix(path, "/v1/submissions/") {
		return "", false
	}
	rest := strings.TrimPrefix(path, "/v1/submissions/")
	id, found := strings.CutSuffix(rest, "/receipt")
	return id, found && id != "" && !strings.Contains(id, "/")
}

// IsReceiptPath reports only the exact public receipt path shape; UUID syntax is
// validated by ReceiptHandler and reported as VALIDATION_ERROR.
func IsReceiptPath(path string) bool {
	_, ok := receiptPathID(path)
	return ok
}
