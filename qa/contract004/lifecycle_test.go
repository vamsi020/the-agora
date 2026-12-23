//go:build contract004

package contract004

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

func contractDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("AGORA_CONTRACT_ADMIN_DSN")
	if dsn == "" {
		t.Skip("AGORA_CONTRACT_ADMIN_DSN unset; disposable lifecycle assertions unavailable")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func firstRegion(t *testing.T, h *harness) (string, int) {
	t.Helper()
	got := h.call(t, http.MethodGet, "/v1/regions", "", nil, "", nil)
	var catalog struct {
		Version int `json:"catalog_version"`
		Regions []struct {
			Code string `json:"code"`
		} `json:"regions"`
	}
	if got.Status != 200 || json.Unmarshal(got.Body, &catalog) != nil || len(catalog.Regions) == 0 {
		t.Fatalf("catalog unavailable: %d %s", got.Status, got.Body)
	}
	return catalog.Regions[0].Code, catalog.Version
}

func TestContractResolverKnownResultAndFallback(t *testing.T) {
	h := newHarness(t)
	region, version := firstRegion(t, h)
	known := h.call(t, http.MethodPost, "/v1/regions/resolve", "", []byte(`{"latitude":39.7392,"longitude":-104.9903}`), "application/json", nil)
	if known.Status != 200 {
		t.Fatalf("known point: %d %s", known.Status, known.Body)
	}
	var resolved struct {
		RegionCode     string `json:"region_code"`
		CatalogVersion int    `json:"catalog_version"`
	}
	if err := json.Unmarshal(known.Body, &resolved); err != nil || resolved.RegionCode != "US" || resolved.CatalogVersion != version {
		t.Errorf("resolved = %+v err=%v", resolved, err)
	}
	if region == "" {
		t.Fatal("catalog first region is empty")
	}
	ocean := h.call(t, http.MethodPost, "/v1/regions/resolve", "", []byte(`{"latitude":0,"longitude":0}`), "application/json; charset=utf-8", nil)
	assertProblem(t, ocean, 404, "REGION_NOT_RESOLVED")
	assertNoCanary(t, ocean, "0,0")
}

func TestContractScrubbedStorageAndNoRawCanary(t *testing.T) {
	h := newHarness(t)
	db := contractDB(t)
	token, _ := h.session(t, nil)
	region, version := firstRegion(t, h)
	id := "40000000-0000-4000-8000-000000000001"
	canaries := []string{"qa.person@example.invalid", "555-010-0199", "https://qa.example.invalid/path", "192.0.2.77"}
	text := "Synthetic contact " + strings.Join(canaries, " ") + " in a civic reflection"
	body := []byte(fmt.Sprintf(`{"submission_id":%q,"text":%q,"region_code":%q,"region_catalog_version":%d}`, id, text, region, version))
	got := h.call(t, http.MethodPost, "/v1/submissions", token, body, "application/json", nil)
	if got.Status != 201 {
		t.Fatalf("submission: %d %s", got.Status, got.Body)
	}
	var scrubbed string
	var hmac []byte
	if err := db.QueryRow(`select scrubbed_text, payload_hmac from self.submissions where id=$1`, id).Scan(&scrubbed, &hmac); err != nil {
		t.Fatal(err)
	}
	for _, canary := range canaries {
		if strings.Contains(scrubbed, canary) {
			t.Errorf("raw canary persisted: %q", canary)
		}
	}
	if !strings.Contains(scrubbed, "[EMAIL]") || !strings.Contains(scrubbed, "[PHONE]") || !strings.Contains(scrubbed, "[URL]") || !strings.Contains(scrubbed, "[IP]") || len(hmac) != sha256.Size {
		t.Errorf("unexpected scrubbed row: %q hmac-bytes=%d", scrubbed, len(hmac))
	}
}

func TestContractExpiryReceiptDeletionAndRetentionTransitions(t *testing.T) {
	h := newHarness(t)
	db := contractDB(t)
	token, _ := h.session(t, nil)
	var tokenHash []byte
	decoded, err := tokenBytes(token)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(decoded)
	if _, err := db.Exec(`update self.sessions set created_at=clock_timestamp() - interval '16 minutes', expires_at=clock_timestamp() - interval '1 minute' where token_hash=$1`, hash[:]); err != nil {
		t.Fatal(err)
	}
	region, version := firstRegion(t, h)
	body := []byte(fmt.Sprintf(`{"submission_id":"50000000-0000-4000-8000-000000000001","text":"expired token synthetic reflection","region_code":%q,"region_catalog_version":%d}`, region, version))
	assertProblem(t, h.call(t, http.MethodPost, "/v1/submissions", token, body, "application/json", nil), 401, "SESSION_INVALID")
	if err := db.QueryRow(`select token_hash from self.sessions where token_hash=$1`, hash[:]).Scan(&tokenHash); err != nil {
		t.Fatal(err)
	}

	active, _ := h.session(t, nil)
	id := "50000000-0000-4000-8000-000000000002"
	body = []byte(fmt.Sprintf(`{"submission_id":%q,"text":"retention synthetic reflection","region_code":%q,"region_catalog_version":%d}`, id, region, version))
	if got := h.call(t, http.MethodPost, "/v1/submissions", active, body, "application/json", nil); got.Status != 201 {
		t.Fatalf("seed: %d %s", got.Status, got.Body)
	}
	if got := h.call(t, http.MethodGet, "/v1/submissions/"+id+"/receipt", "", nil, "", nil); got.Status != 200 {
		t.Fatalf("before delete: %d %s", got.Status, got.Body)
	}
	survivorID := "50000000-0000-4000-8000-000000000003"
	body = []byte(fmt.Sprintf(`{"submission_id":%q,"text":"29 day synthetic reflection","region_code":%q,"region_catalog_version":%d}`, survivorID, region, version))
	if got := h.call(t, http.MethodPost, "/v1/submissions", active, body, "application/json", nil); got.Status != 201 {
		t.Fatalf("survivor seed: %d %s", got.Status, got.Body)
	}
	if _, err := db.Exec(`update self.submissions set created_at=now() - interval '29 days' where id=$1`, survivorID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`update self.submissions set created_at=now() - interval '30 days' where id=$1`, id); err != nil {
		t.Fatal(err)
	}
	var deleted int
	if err := db.QueryRow(`with deleted as (delete from self.submissions where created_at <= now() - interval '30 days' and id=$1 returning 1) select count(*) from deleted`, id).Scan(&deleted); err != nil || deleted != 1 {
		t.Fatalf("retention deleted=%d err=%v", deleted, err)
	}
	if err := db.QueryRow(`with deleted as (delete from self.submissions where created_at <= now() - interval '30 days' and id=$1 returning 1) select count(*) from deleted`, id).Scan(&deleted); err != nil || deleted != 0 {
		t.Fatalf("repeat retention deleted=%d err=%v", deleted, err)
	}
	assertProblem(t, h.call(t, http.MethodGet, "/v1/submissions/"+id+"/receipt", "", nil, "", nil), 404, "RECEIPT_NOT_FOUND")
	if got := h.call(t, http.MethodGet, "/v1/submissions/"+survivorID+"/receipt", "", nil, "", nil); got.Status != 200 {
		t.Errorf("29-day receipt status=%d body=%s", got.Status, got.Body)
	}
}

func tokenBytes(raw string) ([]byte, error) {
	if len(raw) != 43 {
		return nil, fmt.Errorf("token length %d", len(raw))
	}
	return base64.RawURLEncoding.DecodeString(raw)
}
