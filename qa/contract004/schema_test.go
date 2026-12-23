//go:build contract004

package contract004

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

// These checks use no application types. They inspect only the documented
// PostgreSQL public schema contract using a disposable test administrator DSN.
func TestContractMigrationAndStorageSurface(t *testing.T) {
	dsn := os.Getenv("AGORA_CONTRACT_ADMIN_DSN")
	if dsn == "" {
		t.Skip("AGORA_CONTRACT_ADMIN_DSN unset; migration/storage assertions blocked")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}

	for _, query := range []struct {
		name, sql string
		want      int
	}{
		{"weekly rate table absent", `select count(*) from information_schema.tables where table_schema='self' and table_name='weekly_rate_limits'`, 0},
		{"session weekly columns absent", `select count(*) from information_schema.columns where table_schema='self' and table_name='sessions' and column_name in ('weekly_pseudonym','week_start')`, 0},
		{"submission prohibited columns absent", `select count(*) from information_schema.columns where table_schema='self' and table_name='submissions' and column_name in ('session_id','install_id','weekly_pseudonym','ip','ip_address','coordinates','latitude','longitude','raw_text')`, 0},
		{"session exact expected fields present", `select count(*) from information_schema.columns where table_schema='self' and table_name='sessions' and column_name in ('token_hash','created_at','expires_at')`, 3},
		{"payload HMAC column present", `select count(*) from information_schema.columns where table_schema='self' and table_name='submissions' and column_name='payload_hmac'`, 1},
	} {
		var got int
		if err := db.QueryRow(query.sql).Scan(&got); err != nil {
			t.Fatalf("%s: %v", query.name, err)
		}
		if got != query.want {
			t.Errorf("%s count=%d, want %d", query.name, got, query.want)
		}
	}

	var apiCanDeleteSessions, apiCanSelectSubmissions, apiCanInsertSubmissions bool
	if err := db.QueryRow(`select has_table_privilege('agora_api','self.sessions','DELETE'), has_table_privilege('agora_api','self.submissions','SELECT'), has_table_privilege('agora_api','self.submissions','INSERT')`).Scan(&apiCanDeleteSessions, &apiCanSelectSubmissions, &apiCanInsertSubmissions); err != nil {
		t.Fatal(err)
	}
	if !apiCanDeleteSessions || !apiCanSelectSubmissions || !apiCanInsertSubmissions {
		t.Errorf("api privileges: session delete=%v submission select=%v insert=%v", apiCanDeleteSessions, apiCanSelectSubmissions, apiCanInsertSubmissions)
	}
}
