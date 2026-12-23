package api

import (
	"net/http"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
)

// RequireSession is the shared bearer middleware for future protected routes.
// Every lookup failure maps to the same problem response, including storage
// errors, so callers cannot distinguish credential state from availability.
func RequireSession(store auth.SessionStore, now func() time.Time) func(http.Handler) http.Handler {
	return auth.RequireSession(store, now,
		func(w http.ResponseWriter, _ *http.Request) { WriteProblem(w, "SESSION_INVALID") },
		func(w http.ResponseWriter, _ *http.Request) { WriteProblem(w, "STORAGE_UNAVAILABLE") },
	)
}
