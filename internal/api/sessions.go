package api

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
)

const SessionBodyLimit int64 = 1 << 10
const SessionLifetime = 15 * time.Minute

// SessionHandler creates anonymous bearer credentials and stores only hashes.
type SessionHandler struct {
	Store   auth.SessionStore
	Now     func() time.Time
	Limiter *PeerLimiter
	Random  io.Reader
}

type sessionResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	WeekStart string    `json:"week_start"`
}

func NewSessionHandler(store auth.SessionStore, now func() time.Time, random io.Reader) *SessionHandler {
	return &SessionHandler{
		Store: store, Now: now, Random: random,
		Limiter: NewPeerLimiter(20, SessionLifetime, now),
	}
}

func (h *SessionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	SetCommonHeaders(w)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		WriteProblem(w, "METHOD_NOT_ALLOWED")
		return
	}
	if !isJSONContentType(r.Header.Get("Content-Type")) {
		WriteProblem(w, "VALIDATION_ERROR")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, SessionBodyLimit)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			WriteProblem(w, "BODY_TOO_LARGE")
			return
		}
		WriteProblem(w, "VALIDATION_ERROR")
		return
	}
	if len(data) != 0 {
		WriteProblem(w, "VALIDATION_ERROR", "body")
		return
	}

	release, allowed, wait := h.Limiter.Reserve(r)
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		WriteProblem(w, "NETWORK_LIMIT")
		return
	}

	now := h.Now().UTC()
	token, hash, err := auth.NewToken(h.Random)
	if err != nil {
		release()
		WriteProblem(w, "STORAGE_UNAVAILABLE")
		return
	}
	committed := false
	defer func() {
		if !committed {
			release()
		}
	}()
	if err := h.Store.InsertSession(r.Context(), auth.Session{
		TokenHash: hash, CreatedAt: now, ExpiresAt: now.Add(SessionLifetime),
	}); err != nil {
		WriteProblem(w, "STORAGE_UNAVAILABLE")
		return
	}
	committed = true

	SetCommonHeaders(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(sessionResponse{
		Token: token, ExpiresAt: now.Add(SessionLifetime).UTC(), WeekStart: utcWeekStart(now),
	})
}

func isJSONContentType(value string) bool {
	mediaType, _, err := mime.ParseMediaType(value)
	return err == nil && strings.EqualFold(mediaType, "application/json")
}

func utcWeekStart(now time.Time) string {
	now = now.UTC()
	weekday := (int(now.Weekday()) + 6) % 7
	return now.AddDate(0, 0, -weekday).Format("2006-01-02")
}
