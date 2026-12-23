package main

import (
	"context"
	"database/sql"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/vamsi020/the-agora/internal/retention"
)

var required = []string{
	"AGORA_WORKER_DB_DSN",
	"AGORA_AI_BASE_URL",
	"AGORA_AI_API_KEY",
	"AGORA_AI_MODEL",
}

func missingRequired(getenv func(string) string) []string {
	missing := make([]string, 0)
	for _, name := range required {
		if strings.TrimSpace(getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

type retentionTicker interface {
	C() <-chan time.Time
	Stop()
}

type timeTicker struct{ *time.Ticker }

func (t timeTicker) C() <-chan time.Time { return t.Ticker.C }

type hourlyRetentionTicks struct {
	ch     chan time.Time
	stop   chan struct{}
	closed chan struct{}
}

func newHourlyRetentionTicks(now func() time.Time) *hourlyRetentionTicks {
	ticks := &hourlyRetentionTicks{ch: make(chan time.Time), stop: make(chan struct{}), closed: make(chan struct{})}
	go func() {
		defer close(ticks.closed)
		defer close(ticks.ch)
		current := now().UTC()
		next := current.Truncate(time.Hour).Add(time.Hour)
		timer := time.NewTimer(time.Until(next))
		for {
			select {
			case <-ticks.stop:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				return
			case at := <-timer.C:
				select {
				case <-ticks.stop:
					return
				case ticks.ch <- at.UTC():
				}
				timer.Reset(time.Hour)
			}
		}
	}()
	return ticks
}

func (t *hourlyRetentionTicks) C() <-chan time.Time { return t.ch }
func (t *hourlyRetentionTicks) Stop() {
	select {
	case <-t.stop:
	default:
		close(t.stop)
	}
	<-t.closed
}

type submissionPurge func(context.Context, time.Time) error

func runSubmissionRetention(ctx context.Context, now func() time.Time, purge submissionPurge, ticks retentionTicker, alert func(string), afterTick func()) func() {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ticks.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-ticks.C():
				if !ok {
					return
				}
				if err := purge(ctx, now().UTC()); err != nil {
					alert("worker retention alert: SUBMISSION_RETENTION_FAILED")
				}
				afterTick()
			}
		}
	}()
	return func() { <-done }
}

func main() {
	if missing := missingRequired(os.Getenv); len(missing) > 0 {
		log.Print("worker configuration error: required environment variables missing")
		os.Exit(2)
	}
	for _, name := range []string{"AGORA_AI_API_KEY", "AGORA_AI_MODEL", "AGORA_AI_BASE_URL", "AGORA_WORKER_DB_DSN"} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			log.Print("worker configuration error: required value is empty")
			os.Exit(2)
		}
	}

	database, err := sql.Open("postgres", os.Getenv("AGORA_WORKER_DB_DSN"))
	if err != nil {
		log.Print("worker storage configuration error")
		os.Exit(1)
	}
	defer database.Close()
	if err := database.Ping(); err != nil {
		log.Print("worker storage unavailable")
		os.Exit(1)
	}

	marker := "/tmp/agora-worker-live"
	if err := os.WriteFile(marker, []byte("scheduler-live\n"), 0o600); err != nil {
		log.Print("worker scheduler liveness marker unavailable")
		os.Exit(1)
	}
	log.Print("worker scheduler initialized: minute 0 of every UTC hour")
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ticks := newHourlyRetentionTicks(time.Now)
	wait := runSubmissionRetention(
		ctx,
		time.Now,
		func(ctx context.Context, at time.Time) error {
			_, err := retention.PurgeExpiredSubmissionsAt(ctx, database, at)
			return err
		},
		ticks,
		func(message string) { log.Print(message) },
		func() { _ = os.WriteFile(marker, []byte("scheduler-live\n"), 0o600) },
	)
	<-ctx.Done()
	wait()
}
