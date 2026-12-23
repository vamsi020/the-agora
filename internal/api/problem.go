// Package api provides shared HTTP contracts and route handlers.
package api

import (
	"encoding/json"
	"net/http"
)

type Problem struct {
	Type     string        `json:"type"`
	Title    string        `json:"title"`
	Status   int           `json:"status"`
	Detail   string        `json:"detail"`
	Code     string        `json:"code"`
	Instance string        `json:"instance"`
	Errors   []ProblemItem `json:"errors,omitempty"`
}

type ProblemItem struct {
	Field  string `json:"field"`
	Status int    `json:"status"`
	Code   string `json:"code"`
}

type problemDefinition struct {
	Status int
	Title  string
	Detail string
}

var problemDefinitions = map[string]problemDefinition{
	"VALIDATION_ERROR":     {400, "Validation failed", "Request validation failed."},
	"SESSION_INVALID":      {401, "Session invalid", "Session credentials are invalid or expired."},
	"NOT_FOUND":            {404, "Not found", "The requested resource was not found."},
	"RECEIPT_NOT_FOUND":    {404, "Receipt not found", "The submission receipt was not found."},
	"METHOD_NOT_ALLOWED":   {405, "Method not allowed", "The request method is not allowed."},
	"BODY_TOO_LARGE":       {413, "Body too large", "Request body exceeds the allowed size."},
	"NETWORK_LIMIT":        {429, "Network limit", "Too many requests from this network peer."},
	"SUBMISSION_CONFLICT":  {409, "Submission conflict", "The submission identifier was already used for another payload."},
	"REGION_CATALOG_STALE": {409, "Region catalog stale", "Refresh the region catalog before submitting."},
	"SCRUBBER_UNAVAILABLE": {503, "Scrubber unavailable", "The service is temporarily unavailable."},
	"REGION_NOT_RESOLVED":  {404, "Region not resolved", "Choose a region manually."},
	"REGION_AMBIGUOUS":     {409, "Region ambiguous", "Choose a region manually."},
	"RESOLVER_UNAVAILABLE": {503, "Resolver unavailable", "Choose a region manually."},
	"STORAGE_UNAVAILABLE":  {503, "Storage unavailable", "The service is temporarily unavailable."},
}

func SetCommonHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func WriteProblem(w http.ResponseWriter, code string, fields ...string) {
	instance := ""
	if carrier, ok := w.(interface{ RequestID() string }); ok {
		instance = carrier.RequestID()
	}
	if instance == "" {
		instance = NewRequestID()
	}
	if instance == "" {
		instance = "p2-entropy-unavailable"
	}
	WriteProblemWithInstance(w, code, instance, fields...)
}

// WriteProblemWithInstance is reserved for the entropy-failure refusal path;
// ordinary handlers use WriteProblem so each request receives a random ID.
func WriteProblemWithInstance(w http.ResponseWriter, code, instance string, fields ...string) {
	definition, ok := problemDefinitions[code]
	if !ok {
		panic("unknown problem code: " + code)
	}
	SetCommonHeaders(w)
	w.Header().Set("Content-Type", "application/problem+json")
	problem := Problem{
		Type: "urn:agora:error:" + code, Title: definition.Title,
		Status: definition.Status, Detail: definition.Detail, Code: code,
		Instance: instance,
	}
	for _, field := range fields {
		problem.Errors = append(problem.Errors, ProblemItem{Field: field, Status: definition.Status, Code: "INVALID"})
	}
	w.WriteHeader(definition.Status)
	_ = json.NewEncoder(w).Encode(problem)
}
