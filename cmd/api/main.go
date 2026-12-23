package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/vamsi020/the-agora/internal/api"
	"github.com/vamsi020/the-agora/internal/region"
	"github.com/vamsi020/the-agora/internal/retention"
	"github.com/vamsi020/the-agora/internal/scrubworker"
	"github.com/vamsi020/the-agora/internal/storage"
)

var required = []string{
	"AGORA_API_DB_DSN",
	"AGORA_PAYLOAD_HMAC_SECRET",
	"AGORA_TLS_CERT_FILE",
	"AGORA_TLS_KEY_FILE",
}

func safeRequiredEnvironment(getenv func(string) string) []string {
	missing := make([]string, 0)
	for _, name := range required {
		value := strings.TrimSpace(getenv(name))
		if value == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

func newHTTPServer(database *sql.DB, certificate tls.Certificate) *http.Server {
	return &http.Server{
		Addr: ":8443", Handler: newHandler(database),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
		ErrorLog:          log.New(io.Discard, "", 0),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
}

func newHandler(database *sql.DB) http.Handler {
	catalog, err := region.Load()
	if err != nil {
		log.Print("api configuration error: region catalog unavailable")
		os.Exit(2)
	}
	regionHandler := api.NewRegionHandler(catalog, api.NewPeerLimiter(30, time.Hour, time.Now).WithPeerCap(api.DefaultPeerCap), 4)
	mux := http.NewServeMux()
	mux.Handle("/v1/regions", regionHandler)
	mux.Handle("/v1/regions/resolve", regionHandler)
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, r *http.Request) {
		api.SetCommonHeaders(w)
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			api.WriteProblem(w, "METHOD_NOT_ALLOWED")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(struct {
			Service string `json:"service"`
			Status  string `json:"status"`
		}{"api", "healthy"})
	})
	sessionStore := storage.NewSessionStore(database)
	mux.Handle("/v1/sessions", api.NewSessionHandler(sessionStore, time.Now, nil))
	submissionHandler := api.NewSubmissionHandler(
		catalog,
		storage.NewSubmissionStore(database),
		time.Now,
		[]byte(strings.TrimSpace(os.Getenv("AGORA_PAYLOAD_HMAC_SECRET"))),
	)
	mux.Handle("/v1/submissions", api.RequireSession(sessionStore, time.Now)(submissionHandler))
	mux.Handle("/v1/submissions/", api.NewReceiptHandler(storage.NewSubmissionStore(database), time.Now))
	router := commonHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/health" && r.URL.Path != "/v1/sessions" && r.URL.Path != "/v1/regions" && r.URL.Path != "/v1/regions/resolve" && r.URL.Path != "/v1/submissions" && !api.IsReceiptPath(r.URL.Path) {
			api.WriteProblem(w, "NOT_FOUND")
			return
		}
		mux.ServeHTTP(w, r)
	}))
	return api.AccessLogger(os.Stdout, time.Now, router)
}

func commonHTTPHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.SetCommonHeaders(w)
		next.ServeHTTP(w, r)
	})
}

type retentionTicker interface {
	C() <-chan time.Time
	Stop()
}

type timeTicker struct{ *time.Ticker }

func (t timeTicker) C() <-chan time.Time { return t.Ticker.C }

type sessionPurge func(context.Context, time.Time) error

func runSessionJanitor(ctx context.Context, now func() time.Time, purge sessionPurge, ticker retentionTicker, alert func(string)) func() {
	run := func() {
		if err := purge(ctx, now().UTC()); err != nil {
			alert("api session retention alert: SESSION_RETENTION_FAILED")
		}
	}
	run()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-ticker.C():
				if !ok {
					return
				}
				run()
			}
		}
	}()
	return func() { <-done }
}

func main() {
	if os.Getenv(scrubworker.Environment) == "1" {
		os.Exit(scrubworker.Run())
	}
	missing := safeRequiredEnvironment(os.Getenv)
	if len(missing) > 0 {
		log.Print("api configuration error: required environment variables missing")
		os.Exit(2)
	}
	if len([]byte(strings.TrimSpace(os.Getenv("AGORA_PAYLOAD_HMAC_SECRET")))) < 32 {
		log.Print("api configuration error: required secret is weak")
		os.Exit(2)
	}
	certFile := os.Getenv("AGORA_TLS_CERT_FILE")
	keyFile := os.Getenv("AGORA_TLS_KEY_FILE")
	if _, err := os.Stat(certFile); err != nil {
		log.Print("api configuration error: TLS certificate file unavailable")
		os.Exit(2)
	}
	if _, err := os.Stat(keyFile); err != nil {
		log.Print("api configuration error: TLS key file unavailable")
		os.Exit(2)
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		log.Print("api configuration error: TLS certificate and key invalid")
		os.Exit(2)
	}

	database, err := sql.Open("postgres", os.Getenv("AGORA_API_DB_DSN"))
	if err != nil {
		log.Print("api storage configuration error")
		os.Exit(2)
	}
	defer database.Close()
	if err := database.Ping(); err != nil {
		log.Print("api storage unavailable")
		os.Exit(1)
	}

	server := newHTTPServer(database, certificate)
	janitorContext, stopJanitor := context.WithCancel(context.Background())
	janitorDone := runSessionJanitor(
		janitorContext,
		time.Now,
		func(ctx context.Context, at time.Time) error {
			_, err := retention.PurgeExpiredSessionsAt(ctx, database, at)
			return err
		},
		timeTicker{time.NewTicker(time.Hour)},
		func(message string) { log.Print(message) },
	)
	defer func() {
		stopJanitor()
		janitorDone()
	}()
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-shutdown
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Print("api HTTPS shutdown incomplete")
		}
	}()
	log.Print("api HTTPS listener starting")
	if err := server.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
		log.Print("api HTTPS listener stopped")
		os.Exit(1)
	}
}
