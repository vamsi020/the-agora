package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"time"
)

var requestIDRandom = rand.Reader

// NewRequestID creates an opaque identifier safe for access logs and problem
// instances. It never derives from request values or credentials.
func NewRequestID() string {
	value := make([]byte, 16)
	if _, err := io.ReadFull(requestIDRandom, value); err != nil {
		clear(value)
		return ""
	}
	return hex.EncodeToString(value)
}

// AccessLogger records only allowlisted route templates, status, latency, and
// an opaque request ID. It deliberately never receives request values, peer
// addresses, headers, query strings, or bodies.
func AccessLogger(output io.Writer, now func() time.Time, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := now()
		requestID := NewRequestID()
		if requestID == "" {
			// A deterministic instance must be avoided for normal requests, but a
			// fixed, explicit P2 marker still lets entropy refusal return valid
			// problem+json without routing any request through the application.
			WriteProblemWithInstance(w, "STORAGE_UNAVAILABLE", "p2-entropy-unavailable")
			return
		}
		response := &statusWriter{ResponseWriter: w, status: http.StatusOK, requestID: requestID}
		defer func() {
			if recover() != nil {
				response.status = http.StatusServiceUnavailable
				if !response.wroteHeader {
					WriteProblem(response, "STORAGE_UNAVAILABLE")
				}
			}
			_, _ = fmt.Fprintf(output, "route=%s status=%d latency_ms=%d request_id=%s\n",
				RouteTemplate(r.URL.Path), response.status, now().Sub(started).Milliseconds(), requestID)
		}()
		next.ServeHTTP(response, r)
	})
}

// RouteTemplate collapses every unknown route rather than logging path values.
func RouteTemplate(path string) string {
	switch path {
	case "/v1/health", "/v1/regions", "/v1/regions/resolve", "/v1/sessions", "/v1/submissions":
		return path
	default:
		return "unknown"
	}
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	requestID   string
}

func (w *statusWriter) RequestID() string { return w.requestID }

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}
