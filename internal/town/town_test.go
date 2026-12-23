package town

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

func TestReplaceSnapshotAndThemesRollbackAndPreservation(t *testing.T) {
	database := integrationDB(t)
	if _, err := database.Exec(`CREATE SCHEMA IF NOT EXISTS town`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`
		CREATE TABLE town.weekly_snapshots (
			region_code char(2) NOT NULL, week_start date NOT NULL, state text NOT NULL,
			 total_submissions integer NOT NULL, PRIMARY KEY(region_code, week_start));
		CREATE TABLE town.weekly_themes (
			region_code char(2) NOT NULL, week_start date NOT NULL, theme_key text NOT NULL,
			label text NOT NULL, PRIMARY KEY(region_code, week_start, theme_key),
			FOREIGN KEY(region_code, week_start) REFERENCES town.weekly_snapshots(region_code, week_start));`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = database.Exec(`DROP TABLE IF EXISTS town.weekly_themes CASCADE; DROP TABLE IF EXISTS town.weekly_snapshots CASCADE`)
	})

	validSnapshot := `INSERT INTO town.weekly_snapshots(region_code, week_start, state, total_submissions)
		VALUES($1,$2,$3,$4)
		ON CONFLICT(region_code, week_start) DO UPDATE SET state=EXCLUDED.state,total_submissions=EXCLUDED.total_submissions`
	validTheme := `INSERT INTO town.weekly_themes(region_code, week_start, theme_key, label) VALUES($1,$2,$3,$4)`
	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "partial", 10}, []string{validTheme}, [][]any{{"US", "2026-12-21", "jobs", "Jobs"}}); err != nil {
		t.Fatal(err)
	}

	priorState := "partial"
	priorCount := 10
	if err := ReplaceSnapshotAndThemes(database, "US", "2026-12-21", validSnapshot,
		[]any{"US", "2026-12-21", "final", 99}, []string{validTheme}, [][]any{{}}); err != ErrInvalidTheme {
		t.Fatalf("invalid theme: got %v, want ErrInvalidTheme", err)
	}
	if err := database.QueryRow(`SELECT state,total_submissions FROM town.weekly_snapshots WHERE region_code='US' AND week_start='2026-12-21'`).Scan(&priorState, &priorCount); err != nil {
		t.Fatal(err)
	}
	if priorState != "partial" || priorCount != 10 {
		t.Fatalf("prior snapshot changed: state=%s count=%d", priorState, priorCount)
	}
	var themeCount int
	if err := database.QueryRow(`SELECT count(*) FROM town.weekly_themes WHERE region_code='US' AND week_start='2026-12-21'`).Scan(&themeCount); err != nil {
		t.Fatal(err)
	}
	if themeCount != 1 {
		t.Fatalf("theme count = %d, want 1", themeCount)
	}
}
