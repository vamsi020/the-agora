// Package api exposes the issue-4 HTTP handlers with fail-closed, non-echoing errors.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"strings"

	"github.com/vamsi020/the-agora/internal/region"
)

type resolveRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}
type resolveResponse struct {
	RegionCode     string `json:"region_code"`
	CatalogVersion int    `json:"catalog_version"`
}
type listResponse struct {
	CatalogVersion int             `json:"catalog_version"`
	Regions        []region.Region `json:"regions"`
}

// NewRegionHandler builds routes for GET /v1/regions and POST /v1/regions/resolve.
// The limiter identity is RemoteAddr only; forwarding headers are deliberately never read.
func NewRegionHandler(catalog *region.Catalog, limiter *PeerLimiter, concurrency int) http.Handler {
	if concurrency <= 0 {
		concurrency = 4
	}
	return &regionHandler{catalog: catalog, limiter: limiter, semaphore: make(chan struct{}, concurrency)}
}

type regionHandler struct {
	catalog   *region.Catalog
	limiter   *PeerLimiter
	semaphore chan struct{}
}

func (h *regionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	SetCommonHeaders(w)
	switch r.URL.Path {
	case "/v1/regions":
		h.list(w, r)
	case "/v1/regions/resolve":
		h.resolve(w, r)
	default:
		WriteProblem(w, "NOT_FOUND")
	}
}
func (h *regionHandler) list(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethod(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, listResponse{h.catalog.Version(), h.catalog.Regions()})
}
func (h *regionHandler) resolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethod(w, http.MethodPost)
		return
	}
	var req resolveRequest
	if code := decodeJSON(r, &req, 1024); code != "" {
		if code == "BODY_TOO_LARGE" {
			WriteProblem(w, "BODY_TOO_LARGE")
		} else {
			WriteProblem(w, "VALIDATION_ERROR")
		}
		return
	}
	if req.Latitude == nil || req.Longitude == nil || math.IsNaN(*req.Latitude) || math.IsInf(*req.Latitude, 0) || *req.Latitude < -90 || *req.Latitude > 90 || math.IsNaN(*req.Longitude) || math.IsInf(*req.Longitude, 0) || *req.Longitude < -180 || *req.Longitude > 180 {
		WriteProblem(w, "VALIDATION_ERROR")
		return
	}

	// Only syntactically valid resolution attempts reserve capacity. A request
	// that does not reach the resolver releases its reservation; completed
	// resolver outcomes (including 404 and 409) consume one event.
	release, allowed, wait := h.limiter.Reserve(r)
	if !allowed {
		w.Header().Set("Retry-After", fmt.Sprint(wait))
		WriteProblem(w, "NETWORK_LIMIT")
		return
	}
	completed := false
	defer func() {
		if !completed {
			release()
		}
	}()

	select {
	case h.semaphore <- struct{}{}:
		defer func() { <-h.semaphore }()
	default:
		WriteProblem(w, "RESOLVER_UNAVAILABLE")
		return
	}
	code, err := h.catalog.Resolve(*req.Latitude, *req.Longitude)
	switch {
	case errors.Is(err, region.ErrNotResolved):
		completed = true
		WriteProblem(w, "REGION_NOT_RESOLVED")
	case errors.Is(err, region.ErrAmbiguous):
		completed = true
		WriteProblem(w, "REGION_AMBIGUOUS")
	case err != nil:
		WriteProblem(w, "RESOLVER_UNAVAILABLE")
	default:
		completed = true
		writeJSON(w, http.StatusOK, resolveResponse{code, h.catalog.Version()})
	}
}
func setSafeHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}
func writeMethod(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	WriteProblem(w, "METHOD_NOT_ALLOWED")
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decodeJSON(r *http.Request, dst any, limit int64) string {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		med, _, err := mime.ParseMediaType(ct)
		if err != nil || !strings.EqualFold(med, "application/json") {
			return "VALIDATION_ERROR"
		}
	} else {
		return "VALIDATION_ERROR"
	}
	body := http.MaxBytesReader(nil, r.Body, limit)
	defer body.Close()
	payload, err := io.ReadAll(body)
	if err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			return "BODY_TOO_LARGE"
		}
		return "VALIDATION_ERROR"
	}
	dec := json.NewDecoder(strings.NewReader(string(payload)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return "VALIDATION_ERROR"
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return "VALIDATION_ERROR"
	}
	return ""
}
