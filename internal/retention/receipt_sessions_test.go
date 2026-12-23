package retention

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vamsi020/the-agora/internal/storage"
)

func TestPurgeExpiredSessionsBoundaryAndIdempotence(t *testing.T) {
	database := integrationDB(t)
	apiDB := roleDB(t, "AGORA_API_DB_DSN")
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	prefix := []byte{0xA0, 0x04, 0x06}
	hashes := make([][]byte, 3)
	for i := range hashes {
		hashes[i] = append(append([]byte(nil), prefix...), make([]byte, 29)...)
		hashes[i][2] = byte(i + 1)
	}
	cleanup := func() {
		_, _ = database.Exec(`DELETE FROM self.sessions WHERE token_hash = ANY($1)`, hashes)
	}
	cleanup()
	t.Cleanup(cleanup)
	for i, hash := range hashes {
		created := now.Add(-time.Hour)
		expires := []time.Time{now.Add(time.Second), now, now.Add(-time.Second)}[i]
		if _, err := database.Exec(`INSERT INTO self.sessions(token_hash, created_at, expires_at) VALUES($1,$2,$3)`, hash, created, expires); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := PurgeExpiredSessionsAt(ctx, apiDB, now)
	if err != nil || deleted != 2 {
		t.Fatalf("first purge = %d, %v", deleted, err)
	}
	var remaining int
	if err := database.QueryRow(`SELECT count(*) FROM self.sessions WHERE token_hash = ANY($1)`, hashes).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("remaining sessions = %d", remaining)
	}
	deleted, err = PurgeExpiredSessionsAt(ctx, apiDB, now)
	if err != nil || deleted != 0 {
		t.Fatalf("second purge = %d, %v", deleted, err)
	}
}

func TestRetentionRoleDeleteBoundaries(t *testing.T) {
	apiDB := roleDB(t, "AGORA_API_DB_DSN")
	workerDB := roleDB(t, "AGORA_WORKER_DB_DSN")
	if _, err := apiDB.Exec(`DELETE FROM self.submissions WHERE false`); err == nil {
		t.Fatal("api role unexpectedly deleted submissions")
	}
	if _, err := workerDB.Exec(`DELETE FROM self.sessions WHERE false`); err == nil {
		t.Fatal("worker role unexpectedly deleted sessions")
	}
}

func TestReceiptLookupAndRetentionBoundary(t *testing.T) {
	database := integrationDB(t)
	workerDB := roleDB(t, "AGORA_WORKER_DB_DSN")
	ctx := context.Background()
	const retained = "00000000-0000-0000-0000-000000000029"
	const expired = "00000000-0000-0000-0000-000000000030"
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	cleanup := func() { _, _ = database.Exec(`DELETE FROM self.submissions WHERE id IN ($1,$2)`, retained, expired) }
	cleanup()
	t.Cleanup(cleanup)
	if _, err := database.Exec(`INSERT INTO self.submissions(
		id, week_start, region_code, region_catalog_version, scrubbed_text, payload_hmac, created_at, processing_state
	) VALUES
		($1, '2026-12-21', 'US', 1, 'synthetic', decode(repeat('00',32),'hex'), $3, 'aggregated'),
		($2, '2026-12-21', 'US', 1, 'synthetic', decode(repeat('00',32),'hex'), $4, 'failed')`,
		retained, expired, now.Add(-29*24*time.Hour), now.Add(-30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	store := storage.NewSubmissionStore(database)
	for _, id := range []string{retained, expired} {
		receipt, err := store.Receipt(context.Background(), id)
		if err != nil || receipt.SubmissionID != id || receipt.WeekStart != "2026-12-21" {
			t.Fatalf("receipt %s = %+v, %v", id, receipt, err)
		}
	}
	if deleted, err := PurgeExpiredSubmissionsAt(ctx, workerDB, now); err != nil || deleted != 1 {
		t.Fatalf("purge = %d, %v", deleted, err)
	}
	if _, err := store.Receipt(context.Background(), expired); !errors.Is(err, storage.ErrReceiptNotFound) {
		t.Fatalf("expired receipt error = %v", err)
	}
	if receipt, err := store.Receipt(context.Background(), retained); err != nil || receipt.SubmissionID != retained {
		t.Fatalf("29-day receipt = %+v, %v", receipt, err)
	}
}
