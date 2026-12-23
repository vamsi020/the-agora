package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vamsi020/the-agora/internal/auth"
)

func submissionInput(id, week, raw string) Submission {
	mac, err := auth.PayloadHMAC([]byte("0123456789abcdef0123456789abcdef"), auth.Payload{
		SubmissionID: id, WeekStart: week, RegionCode: "US", CatalogVersion: 1, NormalizedText: raw,
	})
	if err != nil {
		panic(err)
	}
	return Submission{ID: id, WeekStart: week, RegionCode: "US", CatalogVersion: 1, ScrubbedText: "[SYNTHETIC]", PayloadHMAC: mac}
}

func TestSubmissionStoreCreateReplayConflictAndUnlimitedWeek(t *testing.T) {
	database := integrationDB(t)
	store := NewSubmissionStore(database)
	ctx := context.Background()
	ids := []string{
		"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb0",
		"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1",
		"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2",
	}
	t.Cleanup(func() {
		for _, id := range ids {
			_, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id)
		}
	})
	for _, id := range ids {
		input := submissionInput(id, "2026-12-21", "Synthetic civic reflection.")
		result, err := store.InsertOrReplay(ctx, input, matchingHMAC(input.PayloadHMAC[:]))
		if err != nil || !result.Created {
			t.Fatalf("insert %s = %+v, %v", id, result, err)
		}
	}
	input := submissionInput(ids[0], "2026-12-21", "Synthetic civic reflection.")
	replay, err := store.InsertOrReplay(ctx, input, matchingHMAC(input.PayloadHMAC[:]))
	if err != nil || replay.Created || replay.WeekStart != "2026-12-21" {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	changed := submissionInput(ids[0], "2026-12-21", "A changed synthetic reflection.")
	if _, err := store.InsertOrReplay(ctx, changed, matchingHMAC(changed.PayloadHMAC[:])); !errors.Is(err, ErrSubmissionConflict) {
		t.Fatalf("conflict error = %v", err)
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM self.submissions WHERE id = ANY($1)`, ids).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("same-week distinct rows = %d, want 3", count)
	}
}

func TestSubmissionStoreConcurrentIdenticalRetries(t *testing.T) {
	database := integrationDB(t)
	store := NewSubmissionStore(database)
	const id = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const workers = 24
	input := submissionInput(id, "2026-12-21", "Concurrent synthetic reflection.")
	_, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id)
	t.Cleanup(func() { _, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id) })

	start := make(chan struct{})
	results := make(chan SubmissionResult, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := store.InsertOrReplay(context.Background(), input, matchingHMAC(input.PayloadHMAC[:]))
			results <- result
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	created := 0
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent replay error: %v", err)
		}
	}
	for result := range results {
		if result.SubmissionID != id || result.WeekStart != "2026-12-21" {
			t.Fatalf("unexpected result: %+v", result)
		}
		if result.Created {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created outcomes = %d, want exactly 1", created)
	}
	var rows int
	if err := database.QueryRow(`SELECT count(*) FROM self.submissions WHERE id = $1`, id).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("concurrent rows = %d", rows)
	}
}

func TestSubmissionStoreConcurrentMixedPayloads(t *testing.T) {
	database := integrationDB(t)
	store := NewSubmissionStore(database)
	const id = "cccccccc-dddd-4ddd-8ddd-dddddddddddd"
	const workers = 24
	_, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id)
	t.Cleanup(func() { _, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id) })

	inputs := make([]Submission, workers)
	for i := range inputs {
		inputs[i] = submissionInput(id, "2026-12-21", fmt.Sprintf("Mixed synthetic payload %d", i))
	}
	start := make(chan struct{})
	outcomes := make(chan struct {
		input  Submission
		result SubmissionResult
		err    error
	}, workers)
	var wg sync.WaitGroup
	for i := range inputs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			input := inputs[i]
			result, err := store.InsertOrReplay(context.Background(), input, matchingHMAC(input.PayloadHMAC[:]))
			outcomes <- struct {
				input  Submission
				result SubmissionResult
				err    error
			}{input, result, err}
		}(i)
	}
	close(start)
	wg.Wait()
	close(outcomes)

	created, conflicts := 0, 0
	var winner Submission
	for outcome := range outcomes {
		switch {
		case outcome.err == nil && outcome.result.Created:
			created++
			winner = outcome.input
		case errors.Is(outcome.err, ErrSubmissionConflict):
			conflicts++
		case outcome.err != nil:
			t.Fatalf("unexpected race outcome: %v", outcome.err)
		default:
			t.Fatalf("unexpected successful replay with mixed payload: %+v", outcome.result)
		}
	}
	if created != 1 || conflicts != workers-1 {
		t.Fatalf("created=%d conflicts=%d want 1/%d", created, conflicts, workers-1)
	}
	var rows int
	var storedHMAC []byte
	if err := database.QueryRow(`SELECT count(*), (array_agg(payload_hmac))[1] FROM self.submissions WHERE id = $1`, id).Scan(&rows, &storedHMAC); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || !hmac.Equal(storedHMAC, winner.PayloadHMAC[:]) {
		t.Fatalf("mixed race stored rows=%d winner=%t", rows, hmac.Equal(storedHMAC, winner.PayloadHMAC[:]))
	}
}

func TestSubmissionStoreForcedUniqueRaceRetriesWholeTransaction(t *testing.T) {
	database := integrationDB(t)
	store := NewSubmissionStore(database)
	const id = "cccccccc-dddd-4ddd-8ddd-ddddddddddde"
	_, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id)
	t.Cleanup(func() { _, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id) })

	arrived := make(chan struct{})
	release := make(chan struct{})
	store.testSkipAdvisoryLock = true
	var hookCount atomic.Int32
	store.testBeforeInsert = func() {
		if hookCount.Add(1) == 1 {
			close(arrived)
			<-release
		}
	}
	first := submissionInput(id, "2026-12-21", "Forced race loser A.")
	second := submissionInput(id, "2026-12-21", "Forced race winner B.")

	firstResult := make(chan SubmissionResult, 1)
	firstErr := make(chan error, 1)
	go func() {
		result, err := store.InsertOrReplay(context.Background(), first, matchingHMAC(first.PayloadHMAC[:]))
		firstResult <- result
		firstErr <- err
	}()
	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first insert did not reach race barrier")
	}
	winner, winnerErr := store.InsertOrReplay(context.Background(), second, matchingHMAC(second.PayloadHMAC[:]))
	if winnerErr != nil || !winner.Created {
		close(release)
		t.Fatalf("winner insert = %+v, %v", winner, winnerErr)
	}
	close(release)
	loser := <-firstResult
	if err := <-firstErr; !errors.Is(err, ErrSubmissionConflict) {
		t.Fatalf("forced unique loser = %+v, %v", loser, err)
	}
	var rows int
	var storedHMAC []byte
	if err := database.QueryRow(`SELECT count(*), (array_agg(payload_hmac))[1] FROM self.submissions WHERE id = $1`, id).Scan(&rows, &storedHMAC); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || !hmac.Equal(storedHMAC, second.PayloadHMAC[:]) {
		t.Fatalf("forced unique rows=%d winner=%t", rows, hmac.Equal(storedHMAC, second.PayloadHMAC[:]))
	}
}

func TestSubmissionStoreRollsBackInsertFailure(t *testing.T) {
	database := integrationDB(t)
	store := NewSubmissionStore(database)
	const id = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	t.Cleanup(func() { _, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id) })
	bad := submissionInput(id, "2026-12-21", "Synthetic rollback reflection.")
	bad.ScrubbedText = "" // violates the database text-length constraint
	if _, err := store.InsertOrReplay(context.Background(), bad, matchingHMAC(bad.PayloadHMAC[:])); err == nil {
		t.Fatal("invalid insert unexpectedly succeeded")
	}
	var rows int
	if err := database.QueryRow(`SELECT count(*) FROM self.submissions WHERE id = $1`, id).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("failed transaction left %d rows", rows)
	}
}

func TestSubmissionStoreStoresOnlyScrubbedTextAndHMAC(t *testing.T) {
	database := integrationDB(t)
	store := NewSubmissionStore(database)
	const id = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	const canary = "synthetic-raw-canary@example.invalid"
	input := submissionInput(id, "2026-12-21", canary)
	input.ScrubbedText = "Please contact [EMAIL]."
	t.Cleanup(func() { _, _ = database.Exec(`DELETE FROM self.submissions WHERE id = $1`, id) })
	if _, err := store.InsertOrReplay(context.Background(), input, matchingHMAC(input.PayloadHMAC[:])); err != nil {
		t.Fatal(err)
	}
	var scrubbed string
	var digest []byte
	if err := database.QueryRow(`SELECT scrubbed_text, payload_hmac FROM self.submissions WHERE id = $1`, id).Scan(&scrubbed, &digest); err != nil {
		t.Fatal(err)
	}
	if scrubbed != input.ScrubbedText || hmac.Equal(digest, sha256.New().Sum(nil)) || len(digest) != 32 {
		t.Fatalf("stored values invalid: text=%q hmac_len=%d", scrubbed, len(digest))
	}
	var rawMatches int
	if err := database.QueryRow(`SELECT count(*) FROM self.submissions WHERE id = $1 AND scrubbed_text LIKE $2`, id, "%"+canary+"%").Scan(&rawMatches); err != nil {
		t.Fatal(err)
	}
	if rawMatches != 0 {
		t.Fatal("raw canary persisted")
	}
}

func matchingHMAC(expected []byte) func(string, []byte) bool {
	return func(_ string, stored []byte) bool { return hmac.Equal(expected, stored) }
}

func TestSubmissionLockKeyDeterministic(t *testing.T) {
	key1 := submissionLockKey("11111111-1111-4111-8111-111111111111")
	key2 := submissionLockKey("11111111-1111-4111-8111-111111111111")
	if key1 != key2 || key1 == 0 {
		t.Fatal("advisory lock key is not deterministic")
	}
}
