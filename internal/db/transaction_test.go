package db

import (
	"database/sql"
	"fmt"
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

func TestWithTransactionRollbackAndCommit(t *testing.T) {
	database := integrationDB(t)
	if _, err := database.Exec(`CREATE TEMP TABLE tx_contract (id integer PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}

	err := WithTransaction(database, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO tx_contract (id) VALUES (1)`); err != nil {
			return err
		}
		return fmt.Errorf("forced insert failure")
	})
	if err == nil {
		t.Fatal("expected transaction failure")
	}
	var count int
	if err := database.QueryRow(`SELECT count(*) FROM tx_contract`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rollback retained %d rows", count)
	}

	if err := WithTransaction(database, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO tx_contract (id) VALUES (2)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT count(*) FROM tx_contract WHERE id = 2`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("commit retained %d matching rows", count)
	}
}
