package town

import (
	"database/sql"
	"errors"
	"os"
	"strings"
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

func TestReplaceSnapshotAndThemesRollbackAndPreservation(t *testing.T) {
	database := integrationDB(t)
	for _, relation := range []string{"town.weekly_snapshots", "town.weekly_themes"} {
		var exists bool
		if err := database.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, relation).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("migrated relation missing: %s (run migrate up before live Town tests)", relation)
		}
	}

	cleanup := func() {
		_, _ = database.Exec(`DELETE FROM town.weekly_themes WHERE region_code = 'US' AND week_start = '2026-12-21'`)
		_, _ = database.Exec(`DELETE FROM town.weekly_snapshots WHERE region_code = 'US' AND week_start = '2026-12-21'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	validSnapshot := `INSERT INTO town.weekly_snapshots(region_code, week_start, state, total_submissions)
		VALUES($1,$2,$3,$4)
		ON CONFLICT(region_code, week_start) DO UPDATE SET state=EXCLUDED.state,total_submissions=EXCLUDED.total_submissions`
	validTheme := `INSERT INTO town.weekly_themes(
		region_code, week_start, theme_key, label, summary, submission_count, sentiment_label, sentiment_score
	) VALUES($1,$2,$3,$4,'Synthetic theme',3,'neutral',0)`
	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "partial", 10}, []string{validTheme}, [][]any{{"US", "2026-12-21", "jobs", "Jobs"}}); err != nil {
		t.Fatal(err)
	}

	assertPriorState := func(t *testing.T) {
		t.Helper()
		var state string
		var count, themeCount int
		if err := database.QueryRow(`SELECT state,total_submissions FROM town.weekly_snapshots WHERE region_code='US' AND week_start='2026-12-21'`).Scan(&state, &count); err != nil {
			t.Fatal(err)
		}
		if state != "partial" || count != 10 {
			t.Fatalf("prior snapshot changed: state=%s count=%d", state, count)
		}
		if err := database.QueryRow(`SELECT count(*) FROM town.weekly_themes WHERE region_code='US' AND week_start='2026-12-21'`).Scan(&themeCount); err != nil {
			t.Fatal(err)
		}
		if themeCount != 1 {
			t.Fatalf("prior theme count = %d, want 1", themeCount)
		}
	}

	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "final", 99}, []string{validTheme}, nil); !errors.Is(err, ErrInvalidTheme) {
		t.Fatalf("mismatched theme slices: got %v, want ErrInvalidTheme", err)
	}
	assertPriorState(t)

	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "final", 99}, []string{validTheme}, [][]any{{}}); !errors.Is(err, ErrInvalidTheme) {
		t.Fatalf("empty theme args: got %v, want ErrInvalidTheme", err)
	}
	assertPriorState(t)

	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "final", 99}, []string{validTheme}, [][]any{{"US", "2026-12-21", "jobs", strings.Repeat("x", 61)}}); err == nil {
		t.Fatal("database-invalid theme unexpectedly succeeded")
	}
	assertPriorState(t)

	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "final", 12}, nil, nil); err != nil {
		t.Fatal(err)
	}
	var themeCount int
	if err := database.QueryRow(`SELECT count(*) FROM town.weekly_themes WHERE region_code='US' AND week_start='2026-12-21'`).Scan(&themeCount); err != nil {
		t.Fatal(err)
	}
	if themeCount != 0 {
		t.Fatalf("stale theme count = %d, want 0", themeCount)
	}
}
