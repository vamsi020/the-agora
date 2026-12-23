package retention

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("AGORA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AGORA_TEST_DATABASE_URL is required for PostgreSQL integration tests")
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

func TestPurgeExpiredSubmissionsBoundaryAndIdempotence(t *testing.T) {
	database := integrationDB(t)
	statements := []string{
		`CREATE SCHEMA IF NOT EXISTS self`,
		`CREATE SCHEMA IF NOT EXISTS town`,
		`CREATE TABLE self.submissions (id uuid PRIMARY KEY, created_at timestamptz NOT NULL)`,
		`CREATE TABLE town.weekly_snapshots (region_code char(2), week_start date, state text, PRIMARY KEY(region_code, week_start))`,
	}
	for _, statement := range statements {
		if _, err := database.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = database.Exec(`DROP TABLE IF EXISTS town.weekly_snapshots CASCADE`)
		_, _ = database.Exec(`DROP TABLE IF EXISTS self.submissions CASCADE`)
	})

	if _, err := database.Exec(`INSERT INTO self.submissions(id,created_at) VALUES
		('00000000-0000-0000-0000-000000000029', now() - interval '29 days'),
		('00000000-0000-0000-0000-000000000030', now() - interval '30 days'),
		('00000000-0000-0000-0000-000000000031', now() - interval '31 days')`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO town.weekly_snapshots(region_code,week_start,state) VALUES('US','2026-12-21','partial')`); err != nil {
		t.Fatal(err)
	}

	deleted, err := PurgeExpiredSubmissions(database)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Fatalf("deleted %d rows, want 2", deleted)
	}
	var remaining int
	if err := database.QueryRow(`SELECT count(*) FROM self.submissions`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("remaining submissions = %d, want 1", remaining)
	}

	deleted, err = PurgeExpiredSubmissions(database)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 0 {
		t.Fatalf("second purge deleted %d rows, want 0", deleted)
	}
	var townCount int
	if err := database.QueryRow(`SELECT count(*) FROM town.weekly_snapshots`).Scan(&townCount); err != nil {
		t.Fatal(err)
	}
	if townCount != 1 {
		t.Fatalf("Town snapshot count = %d, want 1", townCount)
	}
}
