package retention

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()
	return roleDB(t, "AGORA_TEST_DATABASE_URL")
}

func roleDB(t *testing.T, name string) *sql.DB {
	t.Helper()
	dsn := os.Getenv(name)
	if dsn == "" {
		t.Skipf("%s is required for PostgreSQL integration tests", name)
	}
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	if err := database.Ping(); err != nil {
		database.Close()
		t.Fatalf("connect PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func uniqueUUIDs(t *testing.T, count int) []string {
	t.Helper()
	ids := make([]string, count)
	for i := range ids {
		value := make([]byte, 16)
		if _, err := rand.Read(value); err != nil {
			t.Fatalf("generate test UUID: %v", err)
		}
		value[6] = (value[6] & 0x0f) | 0x40
		value[8] = (value[8] & 0x3f) | 0x80
		ids[i] = fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", value[:4], value[4:6], value[6:8], value[8:10], value[10:])
	}
	return ids
}

func uniqueTokenHashes(t *testing.T, count int) [][]byte {
	t.Helper()
	hashes := make([][]byte, count)
	for i := range hashes {
		hashes[i] = make([]byte, 32)
		if _, err := rand.Read(hashes[i]); err != nil {
			t.Fatalf("generate test token hash: %v", err)
		}
	}
	return hashes
}

func TestPurgeExpiredSubmissionsBoundaryAndIdempotence(t *testing.T) {
	database := integrationDB(t)
	workerDB := roleDB(t, "AGORA_WORKER_DB_DSN")
	ctx := context.Background()
	for _, relation := range []string{"self.submissions", "town.weekly_snapshots"} {
		var exists bool
		if err := database.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, relation).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("migrated relation missing: %s (run migrate up before live retention tests)", relation)
		}
	}

	ids := uniqueUUIDs(t, 3)
	cleanup := func() {
		_, _ = database.Exec(`DELETE FROM self.submissions WHERE id = ANY($1)`, ids)
		_, _ = database.Exec(`DELETE FROM town.weekly_snapshots WHERE region_code = 'US' AND week_start = '2026-12-21'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	now := time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC)
	if _, err := database.Exec(`INSERT INTO self.submissions(
		id, week_start, region_code, region_catalog_version, scrubbed_text, payload_hmac, created_at, processing_state
	) VALUES
		($1, '2026-12-21', 'US', 1, 'synthetic reflection', decode(repeat('00',32),'hex'), $4, 'accepted'),
		($2, '2026-12-21', 'US', 1, 'synthetic reflection', decode(repeat('00',32),'hex'), $5, 'accepted'),
		($3, '2026-12-21', 'US', 1, 'synthetic reflection', decode(repeat('00',32),'hex'), $6, 'accepted')`,
		ids[0], ids[1], ids[2], now.Add(-29*24*time.Hour), now.Add(-30*24*time.Hour), now.Add(-31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO town.weekly_snapshots(region_code,week_start,state,total_submissions) VALUES('US','2026-12-21','partial',10)`); err != nil {
		t.Fatal(err)
	}

	deleted, err := PurgeExpiredSubmissionsAt(ctx, workerDB, now)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("deleted %d rows, want 2", deleted)
	}
	var remaining int
	if err := database.QueryRow(`SELECT count(*) FROM self.submissions WHERE id = ANY($1)`, ids).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("remaining test submissions = %d, want 1", remaining)
	}
	var retainedID string
	if err := database.QueryRow(`SELECT id::text FROM self.submissions WHERE id = ANY($1)`, ids).Scan(&retainedID); err != nil {
		t.Fatal(err)
	}
	if retainedID != ids[0] {
		t.Fatalf("retained submission = %s, want the 29-day row", retainedID)
	}

	deleted, err = PurgeExpiredSubmissionsAt(ctx, workerDB, now)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 0 {
		t.Fatalf("second purge deleted %d rows, want 0", deleted)
	}
	var townCount int
	if err := database.QueryRow(`SELECT count(*) FROM town.weekly_snapshots WHERE region_code = 'US' AND week_start = '2026-12-21'`).Scan(&townCount); err != nil {
		t.Fatal(err)
	}
	if townCount != 1 {
		t.Fatalf("Town snapshot count = %d, want 1", townCount)
	}
}
