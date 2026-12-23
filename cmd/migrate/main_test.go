package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/lib/pq"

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
		"000002_unlimited_submissions.up.sql",
		"000002_unlimited_submissions.down.sql",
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
	if strings.Contains(sqlText, "agora.api_password") || strings.Contains(sqlText, "agora.worker_password") {
		t.Fatal("migration SQL must not set application role passwords through custom GUCs")
	}
	for _, required := range []string{
		"REVOKE ALL ON SCHEMA agora_migration FROM PUBLIC",
		"REVOKE ALL ON ALL TABLES IN SCHEMA agora_migration FROM PUBLIC",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("initial migration missing migration-ledger protection: %s", required)
		}
	}
}

func integrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("AGORA_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("AGORA_TEST_DATABASE_URL is required for PostgreSQL migration integration tests")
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

func roleDB(t *testing.T, envName string) *sql.DB {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(envName))
	if dsn == "" {
		t.Fatalf("%s is required for PostgreSQL role integration tests", envName)
	}
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open %s: %v", envName, err)
	}
	if err := database.Ping(); err != nil {
		database.Close()
		t.Fatalf("ping %s: %v", envName, err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func ensureInitialMigration(t *testing.T, database *sql.DB) {
	t.Helper()
	if err := ensureVersionLedger(database); err != nil {
		t.Fatalf("ensure ledger: %v", err)
	}
	applied, err := migrationApplied(database, "1")
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		return
	}
	if err := ensureMigrationTarget(database, "1"); err != nil {
		t.Fatalf("migration target preflight: %v", err)
	}
	up, err := migrationfiles.Read("000001_initial_schema.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMigration(database, "1", string(up)); err != nil {
		t.Fatalf("first migration: %v", err)
	}
}

func TestUnlimitedSubmissionsMigrationContract(t *testing.T) {
	up, err := migrationfiles.Read("000002_unlimited_submissions.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	down, err := migrationfiles.Read("000002_unlimited_submissions.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	upSQL := string(up)
	for _, required := range []string{
		"DROP TABLE self.weekly_rate_limits",
		"DROP COLUMN weekly_pseudonym",
		"DROP COLUMN week_start",
		"GRANT SELECT, INSERT ON self.submissions TO agora_api",
		"GRANT SELECT, INSERT, DELETE ON self.sessions TO agora_api",
	} {
		if !strings.Contains(upSQL, required) {
			t.Fatalf("000002 up migration missing contract: %s", required)
		}
	}
	if strings.Contains(upSQL, "AGORA_HMAC_SECRET") || strings.Contains(upSQL, "X-Agora-Install-ID") {
		t.Fatal("000002 restored an install identity contract")
	}
	downSQL := string(down)
	for _, required := range []string{
		"MANUAL, DESTRUCTIVE, AND LOSSY",
		"CREATE TABLE self.weekly_rate_limits",
		"ADD COLUMN weekly_pseudonym",
		"ADD COLUMN week_start",
	} {
		if !strings.Contains(downSQL, required) {
			t.Fatalf("000002 down migration missing rollback warning/object: %s", required)
		}
	}
}

func ensureUnlimitedMigration(t *testing.T, database *sql.DB) {
	t.Helper()
	ensureInitialMigration(t, database)
	applied, err := migrationApplied(database, "2")
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		return
	}
	up, err := migrationfiles.Read("000002_unlimited_submissions.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := applyMigration(database, "2", string(up)); err != nil {
		t.Fatalf("unlimited submissions migration: %v", err)
	}
}

func TestLiveUnlimitedSubmissionsSchemaAndPrivileges(t *testing.T) {
	database := integrationDB(t)
	migrationDB := roleDB(t, "AGORA_MIGRATION_DB_DSN")
	ensureUnlimitedMigration(t, migrationDB)

	for _, column := range []string{"weekly_pseudonym", "week_start"} {
		var exists bool
		if err := database.QueryRow(`SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'self' AND table_name = 'sessions' AND column_name = $1
		)`, column).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Fatalf("self.sessions.%s survived migration 000002", column)
		}
	}
	var weeklyTableExists bool
	if err := database.QueryRow(`SELECT to_regclass('self.weekly_rate_limits') IS NOT NULL`).Scan(&weeklyTableExists); err != nil {
		t.Fatal(err)
	}
	if weeklyTableExists {
		t.Fatal("self.weekly_rate_limits survived migration 000002")
	}

	for _, privilege := range []string{"SELECT", "INSERT", "DELETE"} {
		var allowed bool
		if err := database.QueryRow(`SELECT has_table_privilege('agora_api', 'self.sessions', $1)`, privilege).Scan(&allowed); err != nil {
			t.Fatal(err)
		}
		if !allowed {
			t.Fatalf("agora_api lacks %s on self.sessions", privilege)
		}
	}
	for _, privilege := range []string{"SELECT", "INSERT"} {
		var allowed bool
		if err := database.QueryRow(`SELECT has_table_privilege('agora_api', 'self.submissions', $1)`, privilege).Scan(&allowed); err != nil {
			t.Fatal(err)
		}
		if !allowed {
			t.Fatalf("agora_api lacks %s on self.submissions", privilege)
		}
	}
}

func TestLiveUnlimitedSubmissionsDownPreservesAnonymousSessions(t *testing.T) {
	database := integrationDB(t)
	migrationDB := roleDB(t, "AGORA_MIGRATION_DB_DSN")
	ensureUnlimitedMigration(t, migrationDB)

	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		t.Fatalf("generate anonymous session identity: %v", err)
	}
	tokenHex := hex.EncodeToString(rawToken)
	if _, err := database.Exec(`INSERT INTO self.sessions(token_hash, created_at, expires_at)
		VALUES (decode($1, 'hex'), now(), now() + interval '15 minutes')`, tokenHex); err != nil {
		t.Fatalf("insert anonymous session: %v", err)
	}
	t.Cleanup(func() {
		if _, err := database.Exec(`DELETE FROM self.sessions WHERE token_hash = decode($1, 'hex')`, tokenHex); err != nil {
			t.Errorf("delete anonymous session fixture: %v", err)
		}
	})

	down, err := migrationfiles.Read("000002_unlimited_submissions.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := applyDownMigration(migrationDB, "2", string(down)); err != nil {
		t.Fatalf("down migration 000002: %v", err)
	}

	var weeklyPseudonym, weekStart any
	if err := database.QueryRow(`SELECT weekly_pseudonym, week_start FROM self.sessions WHERE token_hash = decode($1, 'hex')`, tokenHex).Scan(&weeklyPseudonym, &weekStart); err != nil {
		t.Fatal(err)
	}
	if weeklyPseudonym != nil || weekStart != nil {
		t.Fatalf("restored legacy values = (%v, %v), want NULL, NULL", weeklyPseudonym, weekStart)
	}
	var weeklyTableExists, ledgerApplied bool
	if err := database.QueryRow(`SELECT to_regclass('self.weekly_rate_limits') IS NOT NULL`).Scan(&weeklyTableExists); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT EXISTS (SELECT 1 FROM agora_migration.ledger WHERE version = '2')`).Scan(&ledgerApplied); err != nil {
		t.Fatal(err)
	}
	if !weeklyTableExists || ledgerApplied {
		t.Fatalf("down state table=%v migration-2-ledger=%v, want true/false", weeklyTableExists, ledgerApplied)
	}
	for _, privilege := range []string{"SELECT", "INSERT", "DELETE"} {
		var allowed bool
		if err := database.QueryRow(`SELECT has_table_privilege('agora_api', 'self.weekly_rate_limits', $1)`, privilege).Scan(&allowed); err != nil {
			t.Fatal(err)
		}
		if !allowed {
			t.Fatalf("agora_api lacks %s on restored weekly table", privilege)
		}
	}
}

func TestLiveMigrationCleanRoleBootstrapAndRerun(t *testing.T) {
	database := integrationDB(t)
	for _, role := range []string{"agora_migration", "agora_api", "agora_worker"} {
		var exists, superuser, createRole, createDB, bypassRLS bool
		if err := database.QueryRow(`
			SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)
		`, role).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("bootstrap role missing: %s", role)
		}
		if err := database.QueryRow(`
			SELECT rolsuper, rolcreaterole, rolcreatedb, rolbypassrls
			FROM pg_roles WHERE rolname = $1
		`, role).Scan(&superuser, &createRole, &createDB, &bypassRLS); err != nil {
			t.Fatal(err)
		}
		if superuser || createRole || createDB || bypassRLS {
			t.Fatalf("role %s unexpectedly has elevated attributes: super=%v createrole=%v createdb=%v bypassrls=%v", role, superuser, createRole, createDB, bypassRLS)
		}

		var connectAllowed bool
		if err := database.QueryRow(`SELECT has_database_privilege($1, current_database(), 'CONNECT')`, role).Scan(&connectAllowed); err != nil {
			t.Fatal(err)
		}
		if !connectAllowed {
			t.Fatalf("database CONNECT denied for %s", role)
		}
	}

	migrationDB := roleDB(t, "AGORA_MIGRATION_DB_DSN")
	_ = roleDB(t, "AGORA_API_DB_DSN")
	_ = roleDB(t, "AGORA_WORKER_DB_DSN")

	ensureInitialMigration(t, migrationDB)
	applied, err := migrationApplied(migrationDB, "1")
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("migration ledger did not record successful migration")
	}
	ensureInitialMigration(t, migrationDB)
	var ledgerCount int
	if err := migrationDB.QueryRow(`SELECT count(*) FROM agora_migration.ledger WHERE version = '1'`).Scan(&ledgerCount); err != nil {
		t.Fatal(err)
	}
	if ledgerCount != 1 {
		t.Fatalf("ledger version 1 count = %d, want 1", ledgerCount)
	}
}

func TestLiveMigrationLedgerAtomicityAndPrivileges(t *testing.T) {
	database := integrationDB(t)
	migrationDB := roleDB(t, "AGORA_MIGRATION_DB_DSN")
	if err := ensureVersionLedger(migrationDB); err != nil {
		t.Fatalf("ensure ledger: %v", err)
	}

	if err := applyMigration(migrationDB, "900001", `CREATE TABLE agora_migration.atomic_probe(id integer); INSERT INTO agora_migration.ledger VALUES ('900001', now()); SELECT 1 / 0;`); err == nil {
		t.Fatal("forced failing migration unexpectedly succeeded")
	}
	var probeExists bool
	if err := database.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'agora_migration' AND tablename = 'atomic_probe')`).Scan(&probeExists); err != nil {
		t.Fatal(err)
	}
	if probeExists {
		t.Fatal("migration SQL was retained after transaction rollback")
	}

	var publicUsage bool
	if err := database.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM aclexplode(COALESCE(
				(SELECT nspacl FROM pg_namespace WHERE nspname = 'agora_migration'),
				acldefault('n', (SELECT nspowner FROM pg_namespace WHERE nspname = 'agora_migration'))
			))
			WHERE grantee = 0 AND privilege_type = 'USAGE'
		)
	`).Scan(&publicUsage); err != nil {
		t.Fatal(err)
	}
	if publicUsage {
		t.Fatal("ledger schema unexpectedly grants PUBLIC usage")
	}
	for _, grantee := range []string{"agora_api", "agora_worker"} {
		var allowed bool
		if err := database.QueryRow(`SELECT has_schema_privilege($1, 'agora_migration', 'USAGE')`, grantee).Scan(&allowed); err != nil {
			t.Fatal(err)
		}
		if allowed {
			t.Fatalf("ledger schema unexpectedly accessible to %s", grantee)
		}

		for _, privilege := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE", "REFERENCES", "TRIGGER"} {
			if err := database.QueryRow(`SELECT has_table_privilege($1, 'agora_migration.ledger', $2)`, grantee, privilege).Scan(&allowed); err != nil {
				t.Fatal(err)
			}
			if allowed {
				t.Fatalf("ledger table unexpectedly grants %s to %s", privilege, grantee)
			}
		}
	}

	var migrationLEDGER bool
	if err := database.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'agora_migration' AND tablename = 'ledger')`).Scan(&migrationLEDGER); err != nil {
		t.Fatal(err)
	}
	if !migrationLEDGER {
		t.Fatal("migration ledger was not created by ensureVersionLedger")
	}

	var forcedVersionExists bool
	if err := database.QueryRow(`SELECT EXISTS (SELECT 1 FROM agora_migration.ledger WHERE version = '900001')`).Scan(&forcedVersionExists); err != nil {
		t.Fatal(err)
	}
	if forcedVersionExists {
		t.Fatal("forced failing migration was retained in ledger")
	}
}

func TestLiveMigrationTargetRejectsPreexistingSchema(t *testing.T) {
	database := integrationDB(t)
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	probe := fmt.Sprintf("agora_drift_probe_%d", os.Getpid())
	if err := ensureSchemasAbsent(tx, probe); err != nil {
		t.Fatalf("absent schema unexpectedly rejected: %v", err)
	}
	if _, err := tx.Exec(`CREATE SCHEMA ` + pq.QuoteIdentifier(probe)); err != nil {
		t.Fatal(err)
	}
	if err := ensureSchemasAbsent(tx, probe); err == nil {
		t.Fatal("preexisting schema was not rejected")
	}
}

func TestLiveDownMigrationRequiresAppliedLedgerAndRollsBackFailure(t *testing.T) {
	_ = integrationDB(t)
	migrationDB := roleDB(t, "AGORA_MIGRATION_DB_DSN")
	if err := ensureVersionLedger(migrationDB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = migrationDB.Exec(`DELETE FROM agora_migration.ledger WHERE version IN ('999998', '999999')`)
	})
	if _, err := migrationDB.Exec(`DELETE FROM agora_migration.ledger WHERE version IN ('999998', '999999')`); err != nil {
		t.Fatal(err)
	}

	probeName := fmt.Sprintf("down_probe_%d", os.Getpid())
	probeQualified := "agora_migration." + probeName
	probeTable := "agora_migration." + pq.QuoteIdentifier(probeName)
	if err := applyDownMigration(migrationDB, "999999", `CREATE TABLE `+probeTable+` (id integer)`); !errors.Is(err, errMigrationNotApplied) {
		t.Fatalf("unapplied down migration error = %v, want %v", err, errMigrationNotApplied)
	}
	var probeExists bool
	if err := migrationDB.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, probeQualified).Scan(&probeExists); err != nil {
		t.Fatal(err)
	}
	if probeExists {
		t.Fatal("unapplied down migration executed SQL")
	}

	if _, err := migrationDB.Exec(`INSERT INTO agora_migration.ledger(version) VALUES ('999998')`); err != nil {
		t.Fatal(err)
	}
	err := applyDownMigration(migrationDB, "999998", `CREATE TABLE `+probeTable+` (id integer); SELECT 1 / 0;`)
	if err == nil || errors.Is(err, errMigrationNotApplied) {
		t.Fatalf("failing down migration error = %v, want execution failure", err)
	}
	var ledgerStillExists bool
	if err := migrationDB.QueryRow(`SELECT EXISTS (SELECT 1 FROM agora_migration.ledger WHERE version = '999998')`).Scan(&ledgerStillExists); err != nil {
		t.Fatal(err)
	}
	if !ledgerStillExists {
		t.Fatal("failing down migration removed its ledger row before rollback")
	}
	if err := migrationDB.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, probeQualified).Scan(&probeExists); err != nil {
		t.Fatal(err)
	}
	if probeExists {
		t.Fatal("failing down migration retained its SQL changes")
	}
}

func TestLiveRuntimeRoleDenials(t *testing.T) {
	_ = integrationDB(t)
	migrationDB := roleDB(t, "AGORA_MIGRATION_DB_DSN")
	ensureUnlimitedMigration(t, migrationDB)
	apiDB := roleDB(t, "AGORA_API_DB_DSN")
	workerDB := roleDB(t, "AGORA_WORKER_DB_DSN")

	assertAllowed := func(t *testing.T, database *sql.DB, name, query string) {
		t.Helper()
		var count int
		if err := database.QueryRow(query).Scan(&count); err != nil {
			t.Fatalf("%s unexpectedly denied: %v", name, err)
		}
	}
	assertDeniedQuery := func(t *testing.T, database *sql.DB, name, query string) {
		t.Helper()
		var count int
		if err := database.QueryRow(query).Scan(&count); err == nil {
			t.Fatalf("%s unexpectedly allowed", name)
		}
	}
	assertDeniedExec := func(t *testing.T, database *sql.DB, name, query string, args ...any) {
		t.Helper()
		tx, err := database.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec(query, args...); err == nil {
			t.Fatalf("%s unexpectedly allowed", name)
		}
	}

	assertAllowed(t, apiDB, "api self.submissions select", `SELECT count(id) FROM self.submissions`)
	assertAllowed(t, apiDB, "api session retention delete", `SELECT count(*) FROM self.sessions`)
	assertDeniedExec(t, apiDB, "api self submission update", `UPDATE self.submissions SET processing_state = 'failed' WHERE false`)
	assertAllowed(t, apiDB, "api town snapshot select", `SELECT count(*) FROM town.weekly_snapshots`)
	assertDeniedExec(t, apiDB, "api town snapshot insert", `INSERT INTO town.weekly_snapshots(region_code, week_start, state, total_submissions) VALUES ('US', '2026-12-21', 'partial', 1)`)
	assertDeniedExec(t, apiDB, "api town snapshot delete", `DELETE FROM town.weekly_snapshots`)
	assertDeniedExec(t, apiDB, "api self submission delete", `DELETE FROM self.submissions WHERE id = '00000000-0000-0000-0000-000000000000'`)
	assertDeniedQuery(t, apiDB, "api aggregation run access", `SELECT count(*) FROM self.aggregation_runs`)
	assertDeniedQuery(t, apiDB, "api migration ledger access", `SELECT count(*) FROM agora_migration.ledger`)
	assertDeniedExec(t, apiDB, "api set migration role", `SET ROLE agora_migration`)
	assertDeniedExec(t, apiDB, "api create role", `CREATE ROLE agora_api_escape`)

	assertAllowed(t, workerDB, "worker submission id select", `SELECT count(id) FROM self.submissions`)
	var workerCanDelete bool
	if err := workerDB.QueryRow(`SELECT has_table_privilege(current_user, 'self.submissions', 'DELETE')`).Scan(&workerCanDelete); err != nil || !workerCanDelete {
		t.Fatalf("worker retention delete privilege unavailable: %v", err)
	}
	assertDeniedQuery(t, workerDB, "worker session access", `SELECT count(*) FROM self.sessions`)
	assertDeniedQuery(t, workerDB, "worker payload_hmac select", `SELECT payload_hmac FROM self.submissions LIMIT 1`)
	assertDeniedQuery(t, workerDB, "worker migration ledger access", `SELECT count(*) FROM agora_migration.ledger`)
	assertDeniedExec(t, workerDB, "worker submission insert", `INSERT INTO self.submissions(id, week_start, region_code, region_catalog_version, scrubbed_text, payload_hmac, processing_state) VALUES ('00000000-0000-0000-0000-000000000001', '2026-12-21', 'US', 1, 'synthetic', decode(repeat('00', 32), 'hex'), 'accepted')`)
	assertDeniedExec(t, workerDB, "worker set migration role", `SET ROLE agora_migration`)
	assertDeniedExec(t, workerDB, "worker create role", `CREATE ROLE agora_worker_escape`)
}
