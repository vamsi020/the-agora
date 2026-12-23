package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkerEnvironmentRequired(t *testing.T) {
	values := map[string]string{}
	missing := missingRequired(func(name string) string { return values[name] })
	if len(missing) != len(required) {
		t.Fatalf("missing %d environment names, want %d", len(missing), len(required))
	}
	for _, name := range required {
		values[name] = "set"
	}
	if got := missingRequired(func(name string) string { return values[name] }); len(got) != 0 {
		t.Fatalf("configured environment reported missing: %v", got)
	}
}

type manualWorkerTicker struct {
	ch        chan time.Time
	stopCount atomic.Int32
}

func (t *manualWorkerTicker) C() <-chan time.Time { return t.ch }
func (t *manualWorkerTicker) Stop()               { t.stopCount.Add(1) }

func TestWorkerRetentionRetriesWithFreshClockAndSafeAlert(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticker := &manualWorkerTicker{ch: make(chan time.Time)}
	firstClock := time.Date(2026, 12, 23, 13, 0, 0, 0, time.UTC)
	currentClock := firstClock
	attempts := make(chan time.Time, 2)
	var attemptCount atomic.Int32
	secretError := errors.New("secret fixture row must not leak")
	logs := make([]string, 0, 1)
	wait := runSubmissionRetention(
		ctx,
		func() time.Time { return currentClock },
		func(_ context.Context, at time.Time) error {
			attempts <- at
			if attemptCount.Add(1) == 1 {
				return secretError
			}
			return nil
		},
		ticker,
		func(message string) { logs = append(logs, message) },
		func() {},
	)

	ticker.ch <- firstClock
	if at := <-attempts; !at.Equal(firstClock) {
		t.Fatalf("first tick clock = %s", at)
	}
	currentClock = firstClock.Add(time.Hour)
	ticker.ch <- currentClock
	if at := <-attempts; !at.Equal(currentClock) {
		t.Fatalf("retry clock = %s", at)
	}
	cancel()
	wait()
	if ticker.stopCount.Load() != 1 {
		t.Fatalf("ticker stopped %d times", ticker.stopCount.Load())
	}
	if len(logs) != 1 || logs[0] != "worker retention alert: SUBMISSION_RETENTION_FAILED" {
		t.Fatalf("alerts = %q", logs)
	}
	if strings.Contains(logs[0], secretError.Error()) || strings.Contains(logs[0], "fixture") {
		t.Fatal("safe alert leaked error details")
	}
}

func TestWorkerRetentionCancellationStopsTicks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ticker := &manualWorkerTicker{ch: make(chan time.Time)}
	wait := runSubmissionRetention(ctx, time.Now, func(context.Context, time.Time) error { return nil }, ticker, func(string) {}, func() {})
	cancel()
	finished := make(chan struct{})
	go func() { wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("worker retention did not terminate")
	}
	if ticker.stopCount.Load() != 1 {
		t.Fatalf("ticker stopped %d times", ticker.stopCount.Load())
	}
}

func TestWorkerHourlyTickOwnerCancellation(t *testing.T) {
	ticks := newHourlyRetentionTicks(func() time.Time {
		return time.Date(2026, 12, 23, 13, 30, 0, 0, time.UTC)
	})
	finished := make(chan struct{})
	go func() { ticks.Stop(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("hourly tick owner did not terminate")
	}
	if _, ok := <-ticks.C(); ok {
		t.Fatal("tick channel remained open")
	}
}

func TestWorkerNeverRequiresTLSOrHMAC(t *testing.T) {
	for _, name := range required {
		if name == "AGORA_HMAC_SECRET" || name == "AGORA_PAYLOAD_HMAC_SECRET" || name == "AGORA_TLS_CERT_FILE" || name == "AGORA_TLS_KEY_FILE" {
			t.Fatalf("worker environment accidentally includes %s", name)
		}
	}
}
