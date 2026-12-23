// Package main applies the repository's embedded, versioned PostgreSQL migrations.
package main

import (
	"bufio"
	"database/sql"
	"fmt"
	"os"
	"strings"

	_ "github.com/lib/pq"
	migrationfiles "github.com/vamsi020/the-agora/migrations"
)

var migrationUp = []struct {
	version string
	path    string
}{
	{version: "1", path: "000001_initial_schema.up.sql"},
}

var migrationDown = map[string]string{
	"1": "000001_initial_schema.down.sql",
}

func main() {
	if len(os.Args) < 2 {
		fatal("usage: migrate up | migrate version | migrate down -confirm 1")
	}

	dsn := strings.TrimSpace(os.Getenv("AGORA_MIGRATION_DB_DSN"))
	if dsn == "" {
		fatal("AGORA_MIGRATION_DB_DSN is required")
	}
	if !validMigrationDSN(dsn) {
		fatal("AGORA_MIGRATION_DB_DSN is weak or invalid")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fatal("unable to configure migration database")
	}
	defer db.Close()

	switch os.Args[1] {
	case "up":
		if err := db.Ping(); err != nil {
			fatal("migration database is unavailable")
		}
		if err := ensureVersionTable(db); err != nil {
			fatal("unable to initialize migration ledger")
		}
		for _, migration := range migrationUp {
			applied, err := migrationApplied(db, migration.version)
			if err != nil {
				fatal("unable to read migration ledger")
			}
			if applied {
				continue
			}
			sqlText, err := migrationfiles.Read(migration.path)
			if err != nil {
				fatal("unable to read embedded migration")
			}
			if _, err := db.Exec(string(sqlText)); err != nil {
				fatal("migration 1 failed atomically")
			}
			if _, err := db.Exec(`INSERT INTO agora_schema_migrations(version) VALUES ($1)`, migration.version); err != nil {
				fatal("unable to record migration; review migration ledger")
			}
		}
		fmt.Println("migration up complete")

	case "version":
		if err := db.Ping(); err != nil {
			fatal("migration database is unavailable")
		}
		if err := ensureVersionTable(db); err != nil {
			fatal("unable to initialize migration ledger")
		}
		versions, err := appliedVersions(db)
		if err != nil {
			fatal("unable to read migration ledger")
		}
		if len(versions) == 0 {
			fmt.Println("no migrations applied")
			return
		}
		fmt.Printf("applied migrations: %s\n", strings.Join(versions, ","))

	case "down":
		version, err := confirmedDownVersion(os.Args[2:], migrationDown)
		if err != nil {
			fatal(err.Error())
		}
		if err := db.Ping(); err != nil {
			fatal("migration database is unavailable")
		}
		sqlText, err := migrationfiles.Read(migrationDown[version])
		if err != nil {
			fatal("unable to read embedded down migration")
		}
		if _, err := db.Exec(string(sqlText)); err != nil {
			fatal("down migration failed atomically")
		}
		if _, err := db.Exec(`DELETE FROM agora_schema_migrations WHERE version = $1`, version); err != nil {
			fatal("unable to update migration ledger")
		}
		fmt.Printf("down migration %s complete\n", version)

	default:
		fatal("usage: migrate up | migrate version | migrate down -confirm 1")
	}
}

func fatal(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}

func validMigrationDSN(dsn string) bool {
	lower := strings.ToLower(dsn)
	if len(dsn) < 20 || strings.Contains(lower, "replace-") || strings.Contains(lower, "replace-me") || strings.Contains(lower, "change-me") {
		return false
	}
	return strings.Contains(dsn, "postgres://") || strings.Contains(dsn, "postgresql://")
}

func ensureVersionTable(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS agora_schema_migrations (
		version text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`)
	return err
}

func migrationApplied(db *sql.DB, version string) (bool, error) {
	var exists bool
	err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM agora_schema_migrations WHERE version = $1)`, version).Scan(&exists)
	return exists, err
}

func appliedVersions(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT version FROM agora_schema_migrations ORDER BY version::integer`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var versions []string
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	return versions, rows.Err()
}

func confirmedDownVersion(args []string, migrations map[string]string) (string, error) {
	if len(args) != 2 || args[0] != "-confirm" {
		return "", fmt.Errorf("down requires explicit confirmation: migrate down -confirm <version>")
	}
	version := strings.TrimSpace(args[1])
	if _, ok := migrations[version]; !ok {
		return "", fmt.Errorf("unknown down migration version")
	}

	fmt.Printf("This manually executes destructive down migration %s and deletes 003-b schema objects. Type 'down %s' to continue: ", version, version)
	reader := bufio.NewReader(os.Stdin)
	answer, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("down confirmation could not be read")
	}
	if strings.TrimSpace(answer) != "down "+version {
		return "", fmt.Errorf("down migration cancelled")
	}
	return version, nil
}
