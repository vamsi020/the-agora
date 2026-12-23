package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/vamsi020/the-agora/internal/auth"
	"github.com/vamsi020/the-agora/internal/region"
	"github.com/vamsi020/the-agora/internal/scrub"
	"github.com/vamsi020/the-agora/internal/storage"
)

const SubmissionBodyLimit int64 = 16 << 10

// SubmissionSaver is the transactional boundary used by the submission route.
type SubmissionSaver interface {
	InsertOrReplay(context.Context, storage.Submission, func(string, []byte) bool) (storage.SubmissionResult, error)
}

// SubmissionHandler implements POST /v1/submissions. Validation, normalization,
// scrubbing, and HMAC construction complete before any transaction begins.
type SubmissionHandler struct {
	Catalog *region.Catalog
	Store   SubmissionSaver
	Now     func() time.Time
	Secret  []byte
	Limiter *PeerLimiter
	Scrub   func(context.Context, string) (string, error)
}

type submissionRequest struct {
	SubmissionID         string `json:"submission_id"`
	Text                 string `json:"text"`
	RegionCode           string `json:"region_code"`
	RegionCatalogVersion int    `json:"region_catalog_version"`
}

type receiptResponse struct {
	SubmissionID string `json:"submission_id"`
	WeekStart    string `json:"week_start"`
	Status       string `json:"status"`
}

func NewSubmissionHandler(catalog *region.Catalog, store SubmissionSaver, now func() time.Time, secret []byte) *SubmissionHandler {
	secretCopy := append([]byte(nil), secret...)
	return &SubmissionHandler{
		Catalog: catalog, Store: store, Now: now, Secret: secretCopy,
		Limiter: NewPeerLimiter(30, time.Minute, now), Scrub: scrub.Process,
	}
}

func (h *SubmissionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	SetCommonHeaders(w)
	if r.Method != http.MethodPost {
		writeMethod(w, http.MethodPost)
		return
	}

	var request submissionRequest
	if code := decodeJSON(r, &request, SubmissionBodyLimit); code != "" {
		WriteProblem(w, code)
		return
	}
	id, err := auth.CanonicalUUID(request.SubmissionID)
	if err != nil {
		WriteProblem(w, "VALIDATION_ERROR", "submission_id")
		return
	}
	if request.RegionCatalogVersion <= 0 || !validRegionCode(request.RegionCode) {
		WriteProblem(w, "VALIDATION_ERROR", "region_catalog_version", "region_code")
		return
	}
	if request.RegionCatalogVersion != h.Catalog.Version() {
		WriteProblem(w, "REGION_CATALOG_STALE")
		return
	}
	if !h.Catalog.Has(request.RegionCode) {
		WriteProblem(w, "VALIDATION_ERROR", "region_code")
		return
	}
	normalized, err := scrub.Normalize(request.Text)
	if err != nil {
		WriteProblem(w, "VALIDATION_ERROR", "text")
		return
	}

	// Only validation failures release this reservation. Accepted attempts,
	// retries, and conflicts all consume network capacity.
	release, allowed, wait := h.Limiter.Reserve(r)
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		WriteProblem(w, "NETWORK_LIMIT")
		return
	}
	committedLimit := false
	defer func() {
		if !committedLimit {
			release()
		}
	}()

	now := h.Now().UTC()
	week := utcWeekStart(now)
	payloadHMAC, err := auth.PayloadHMAC(h.Secret, auth.Payload{
		SubmissionID: id, WeekStart: week, RegionCode: request.RegionCode,
		CatalogVersion: request.RegionCatalogVersion, NormalizedText: normalized,
	})
	if err != nil {
		WriteProblem(w, "VALIDATION_ERROR", "text")
		return
	}
	scrubbedText, err := h.Scrub(r.Context(), normalized)
	if errors.Is(err, scrub.ErrInvalidText) || errors.Is(err, scrub.ErrOutputTooLarge) {
		WriteProblem(w, "VALIDATION_ERROR", "text")
		return
	}
	outputPoints := utf8.RuneCountInString(scrubbedText)
	if err != nil || outputPoints == 0 || outputPoints > scrub.MaxOutputCodePoints {
		WriteProblem(w, "SCRUBBER_UNAVAILABLE")
		return
	}
	input := storage.Submission{
		ID: id, WeekStart: week, RegionCode: request.RegionCode,
		CatalogVersion: request.RegionCatalogVersion, ScrubbedText: scrubbedText,
		PayloadHMAC: payloadHMAC,
	}
	result, err := h.Store.InsertOrReplay(r.Context(), input, func(storedWeek string, stored []byte) bool {
		// Replay identity is tied to the original server-derived week, so a retry
		// remains equivalent after Monday without changing the stored receipt.
		replayed, hmacErr := auth.PayloadHMAC(h.Secret, auth.Payload{
			SubmissionID: id, WeekStart: storedWeek, RegionCode: request.RegionCode,
			CatalogVersion: request.RegionCatalogVersion, NormalizedText: normalized,
		})
		return hmacErr == nil && auth.ComparePayloadHMAC(stored, replayed[:])
	})
	if errors.Is(err, storage.ErrSubmissionConflict) {
		committedLimit = true
		WriteProblem(w, "SUBMISSION_CONFLICT")
		return
	}
	if err != nil {
		WriteProblem(w, "STORAGE_UNAVAILABLE")
		return
	}
	committedLimit = true
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	writeJSON(w, status, receiptResponse{result.SubmissionID, result.WeekStart, "accepted"})
}

func validRegionCode(code string) bool {
	return len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z'
}
