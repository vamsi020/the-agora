package main

import (
	"strings"
	"testing"

	migrationfiles "github.com/vamsi020/the-agora/migrations"
)

func TestConfirmedDownRequiresVersionAndPhrase(t *testing.T) {
	migrations := map[string]string{"1": "000001_initial_schema.down.sql"}
	if _, err := confirmedDownVersion(nil, migrations); err == nil {
		t.Fatal("down without confirmation unexpectedly succeeded")
	}
	if _, err := confirmedDownVersion([]string{"-confirm", "9"}, migrations); err == nil {
		t.Fatal("down with unknown version unexpectedly succeeded")
	}
}

func TestValidMigrationDSNRejectsPlaceholders(t *testing.T) {
	for _, dsn := range []string{
		"",
		"postgres://postgres:replace-me@db:5432/agora?sslmode=disable",
		"postgres://postgres:change-me@db:5432/agora?sslmode=disable",
	} {
		if validMigrationDSN(dsn) {
			t.Fatalf("weak DSN unexpectedly accepted: %q", dsn)
		}
	}
	if !validMigrationDSN("postgres://postgres:strong-random-value@db:5432/agora?sslmode=disable") {
		t.Fatal("strong synthetic DSN unexpectedly rejected")
	}
}

func TestEmbeddedMigrationFilesExist(t *testing.T) {
	for _, path := range []string{
		"000001_initial_schema.up.sql",
		"000001_initial_schema.down.sql",
	} {
		if _, err := migrationfiles.Read(path); err != nil {
			t.Fatalf("missing embedded migration %s: %v", path, err)
		}
	}
}

func TestInitialMigrationContract(t *testing.T) {
	up, err := migrationfiles.Read("000001_initial_schema.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(up)
	for _, required := range []string{
		"CREATE SCHEMA IF NOT EXISTS self",
		"CREATE SCHEMA IF NOT EXISTS town",
		"CREATE TABLE IF NOT EXISTS self.submissions",
		"CREATE TABLE IF NOT EXISTS self.sessions",
		"CREATE TABLE IF NOT EXISTS self.weekly_rate_limits",
		"CREATE TABLE IF NOT EXISTS self.aggregation_runs",
		"CREATE TABLE IF NOT EXISTS town.weekly_snapshots",
		"CREATE TABLE IF NOT EXISTS town.weekly_themes",
		"GRANT SELECT, INSERT ON self.submissions TO agora_api",
		"GRANT DELETE ON self.submissions TO agora_worker",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("initial migration missing contract: %s", required)
		}
	}
	if strings.Contains(sqlText, "REFERENCES self.") {
		t.Fatal("cross-schema Town-to-Self foreign key is forbidden")
	}
}
