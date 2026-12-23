// Package main applies the repository's embedded, versioned PostgreSQL migrations.
package main

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/lib/pq"
	migrationfiles "github.com/vamsi020/the-agora/migrations"
)

var errMigrationNotApplied = errors.New("migration version is not applied")

var migrationUp = []struct {
	version string
	path    string
}{
	{version: "1", path: "000001_initial_schema.up.sql"},
	{version: "2", path: "000002_unlimited_submissions.up.sql"},
}

var migrationDown = map[string]string{
	"1": "000001_initial_schema.down.sql",
	"2": "000002_unlimited_submissions.down.sql",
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
		if err := ensureVersionLedger(db); err != nil {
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
			if err := ensureMigrationTarget(db, migration.version); err != nil {
				fatal("migration target contains preexisting schema objects")
			}
			sqlText, err := migrationfiles.Read(migration.path)
			if err != nil {
				fatal("unable to read embedded migration")
			}
			if err := applyMigration(db, migration.version, string(sqlText)); err != nil {
				fatal(fmt.Sprintf("migration %s failed atomically", migration.version))
			}
		}
		fmt.Println("migration up complete")

	case "version":
		if err := db.Ping(); err != nil {
			fatal("migration database is unavailable")
		}
		if err := ensureVersionLedger(db); err != nil {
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
		if err := applyDownMigration(db, version, string(sqlText)); err != nil {
			if errors.Is(err, errMigrationNotApplied) {
				fatal("down migration version is not applied")
			}
			fatal("down migration failed atomically")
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

type queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func ensureMigrationTarget(db *sql.DB, version string) error {
	if version != "1" {
		return nil
	}
	// Migration 1 owns the application schemas. Fail instead of recording a
	// false success when unledgered schema objects already exist.
	return ensureSchemasAbsent(db, "self", "town")
}

func ensureSchemasAbsent(db queryer, schemas ...string) error {
	rows, err := db.Query(`SELECT nspname FROM pg_namespace WHERE nspname = ANY($1) ORDER BY nspname`, pq.Array(schemas))
	if err != nil {
		return err
	}
	defer rows.Close()
	var existing []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		existing = append(existing, name)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(existing) > 0 {
		return fmt.Errorf("application schemas already exist: %s", strings.Join(existing, ", "))
	}
	return nil
}

func ensureVersionLedger(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		CREATE SCHEMA IF NOT EXISTS agora_migration AUTHORIZATION agora_migration;
		ALTER SCHEMA agora_migration OWNER TO agora_migration;
		REVOKE ALL ON SCHEMA agora_migration FROM PUBLIC;
		REVOKE ALL ON SCHEMA agora_migration FROM agora_api, agora_worker;
		GRANT USAGE ON SCHEMA agora_migration TO agora_migration;
		CREATE TABLE IF NOT EXISTS agora_migration.ledger (
			version text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now(),
			CONSTRAINT ledger_version_positive CHECK (version ~ '^[0-9]+$')
		);
		REVOKE ALL ON TABLE agora_migration.ledger FROM PUBLIC, agora_api, agora_worker;
		GRANT SELECT, INSERT, DELETE ON TABLE agora_migration.ledger TO agora_migration;
	`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func applyMigration(db *sql.DB, version, sqlText string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err = tx.Exec(sqlText); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err = tx.Exec(`INSERT INTO agora_migration.ledger(version) VALUES ($1)`, version); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func applyDownMigration(db *sql.DB, version, sqlText string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	result, err := tx.Exec(`DELETE FROM agora_migration.ledger WHERE version = $1`, version)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if affected != 1 {
		_ = tx.Rollback()
		return errMigrationNotApplied
	}
	if _, err = tx.Exec(sqlText); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func migrationApplied(db *sql.DB, version string) (bool, error) {
	var exists bool
	err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM agora_migration.ledger WHERE version = $1)`, version).Scan(&exists)
	return exists, err
}

func appliedVersions(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT version FROM agora_migration.ledger ORDER BY version::integer`)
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

	fmt.Printf("This manually executes destructive down migration %s and deletes application schema objects. Type 'down %s' to continue: ", version, version)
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
