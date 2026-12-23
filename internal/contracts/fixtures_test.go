package contracts_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func repositoryRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("locate repository root from %s: %v", wd, err)
	}
	return root
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
}

func TestFixtureJSONParsesAndIsSynthetic(t *testing.T) {
	root := repositoryRoot(t)
	for _, name := range []string{"api-contract.json", "api-schema.json", "region.json", "scrubbing.json"} {
		var fixture struct {
			Version    int  `json:"fixture_version"`
			APIVersion int  `json:"version"`
			Synthetic  bool `json:"synthetic"`
		}
		path := filepath.Join(root, "testdata", "fixtures", name)
		readJSON(t, path, &fixture)
		if (fixture.Version != 1 && fixture.APIVersion != 1) || !fixture.Synthetic {
			t.Fatalf("%s must be version 1 synthetic data", name)
		}
	}
}

func TestAPIContractCryptographicVectors(t *testing.T) {
	root := repositoryRoot(t)
	var fixture struct {
		Identifiers struct {
			RawHex          string   `json:"session_token_raw_bytes_hex"`
			Base64URLChunks []string `json:"session_token_base64url_chunks"`
			SHA256HexChunks []string `json:"session_token_sha256_hex_chunks"`
			UppercaseID     string   `json:"submission_id_uppercase"`
			SubmissionID    string   `json:"submission_id_input"`
		} `json:"identifiers"`
		Vectors []struct {
			Name            string   `json:"name"`
			SecretUTF8      []string `json:"secret_utf8_chunks"`
			SubmissionID    string   `json:"submission_id"`
			CanonicalID     string   `json:"canonical_submission_id"`
			WeekStart       string   `json:"week_start"`
			RegionCode      string   `json:"region_code"`
			CatalogVersion  int      `json:"catalog_version"`
			NormalizedText  string   `json:"normalized_raw_text"`
			Preimage        string   `json:"preimage_utf8"`
			ExpectedHMACHex string   `json:"hmac_sha256_hex"`
		} `json:"payload_hmac_vectors"`
	}
	readJSON(t, filepath.Join(root, "testdata", "fixtures", "api-contract.json"), &fixture)

	raw, err := hex.DecodeString(fixture.Identifiers.RawHex)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token raw bytes must decode to 32 bytes: %v", err)
	}
	wantBase64URL := strings.Join(fixture.Identifiers.Base64URLChunks, "")
	if got := base64.RawURLEncoding.EncodeToString(raw); got != wantBase64URL {
		t.Fatalf("token base64url = %q, want %q", got, wantBase64URL)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(wantBase64URL)
	if err != nil || !hmac.Equal(raw, decoded) {
		t.Fatalf("token base64url roundtrip mismatch: %v", err)
	}
	if len(wantBase64URL) != 43 || strings.Contains(wantBase64URL, "=") {
		t.Fatal("session token must be 43-character unpadded base64url")
	}
	tokenHash := sha256.Sum256(raw)
	wantTokenHash := strings.Join(fixture.Identifiers.SHA256HexChunks, "")
	if got := hex.EncodeToString(tokenHash[:]); got != wantTokenHash {
		t.Fatalf("session token hash = %s, want %s", got, wantTokenHash)
	}
	if strings.ToLower(fixture.Identifiers.UppercaseID) != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatal("uppercase UUID canonicalization vector is inconsistent")
	}
	if strings.ToLower(fixture.Identifiers.SubmissionID) != fixture.Identifiers.SubmissionID {
		t.Fatal("lowercase UUID vector is not canonical")
	}

	for _, vector := range fixture.Vectors {
		canonicalID := vector.SubmissionID
		if vector.CanonicalID != "" {
			canonicalID = vector.CanonicalID
		} else {
			canonicalID = strings.ToLower(canonicalID)
		}
		preimage := "agora-submission-v1:" + canonicalID + ":" + vector.WeekStart + ":" + vector.RegionCode + ":" + strconv.Itoa(vector.CatalogVersion) + ":" + vector.NormalizedText
		if preimage != vector.Preimage {
			t.Fatalf("%s preimage mismatch: %q", vector.Name, preimage)
		}
		mac := hmac.New(sha256.New, []byte(strings.Join(vector.SecretUTF8, "")))
		_, _ = mac.Write([]byte(preimage))
		if got := hex.EncodeToString(mac.Sum(nil)); got != vector.ExpectedHMACHex {
			t.Fatalf("%s HMAC = %s, want %s", vector.Name, got, vector.ExpectedHMACHex)
		}
	}
}

func TestAPISharedSchemaContract(t *testing.T) {
	root := repositoryRoot(t)
	var raw map[string]json.RawMessage
	readJSON(t, filepath.Join(root, "testdata", "fixtures", "api-schema.json"), &raw)
	var contract struct {
		CommonHeaders struct {
			Required []string          `json:"required"`
			Values   map[string]string `json:"values"`
		} `json:"common_response_headers"`
		Schemas map[string]struct {
			Type                 string          `json:"type"`
			Required             []string        `json:"required"`
			AdditionalProperties *bool           `json:"additionalProperties"`
			Properties           json.RawMessage `json:"properties"`
		} `json:"schemas"`
		Routes []struct {
			Method             string                     `json:"method"`
			Path               string                     `json:"path"`
			Authentication     any                        `json:"authentication"`
			BodyBytes          *int                       `json:"request_body_bytes"`
			RequestSchema      string                     `json:"request_schema"`
			RequestContentType string                     `json:"request_content_type"`
			ForbiddenHeaders   []string                   `json:"forbidden_headers"`
			Responses          map[string]json.RawMessage `json:"responses"`
		} `json:"routes"`
		Examples            map[string]any `json:"examples"`
		CommonErrorStatuses []int          `json:"common_error_statuses"`
		ForbiddenFields     []string       `json:"forbidden_fields"`
	}
	readJSON(t, filepath.Join(root, "testdata", "fixtures", "api-schema.json"), &contract)

	if raw["contract"] == nil || raw["schemas"] == nil || raw["routes"] == nil {
		t.Fatal("api schema fixture missing contract, schemas, or routes")
	}
	wantHeaders := map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"}
	if len(contract.CommonHeaders.Required) != len(wantHeaders) {
		t.Fatal("common response header allowlist is incomplete")
	}
	for name, want := range wantHeaders {
		if contract.CommonHeaders.Values[name] != want || !contains(contract.CommonHeaders.Required, name) {
			t.Fatalf("common header %s not fixed to %q", name, want)
		}
	}
	for _, schemaName := range []string{"Problem", "RegionList", "ResolveRequest", "ResolveResponse", "SessionResponse", "SubmissionRequest", "Receipt", "Health"} {
		schema, ok := contract.Schemas[schemaName]
		if !ok || schema.Type != "object" {
			t.Fatalf("missing object schema %s", schemaName)
		}
		if schema.AdditionalProperties == nil || *schema.AdditionalProperties {
			t.Fatalf("schema %s must forbid additional properties", schemaName)
		}
		if len(schema.Required) == 0 || len(schema.Properties) == 0 {
			t.Fatalf("schema %s lacks required fields/properties", schemaName)
		}
	}

	wantRoutes := map[string]struct{ method, body, auth string }{
		"/v1/health":                     {"GET", "none", "false"},
		"/v1/regions":                    {"GET", "none", "false"},
		"/v1/regions/resolve":            {"POST", "1024", "false"},
		"/v1/sessions":                   {"POST", "1024", "false"},
		"/v1/submissions":                {"POST", "16384", "bearer"},
		"/v1/submissions/{uuid}/receipt": {"GET", "none", "capability"},
	}
	seen := make(map[string]bool)
	for _, route := range contract.Routes {
		want, ok := wantRoutes[route.Path]
		if !ok {
			t.Fatalf("unexpected route %s", route.Path)
		}
		if seen[route.Path] || route.Method != want.method {
			t.Fatalf("route %s duplicate or wrong method %s", route.Path, route.Method)
		}
		seen[route.Path] = true
		body := "none"
		if route.BodyBytes != nil {
			body = strconv.Itoa(*route.BodyBytes)
		}
		if body != want.body {
			t.Fatalf("route %s body limit = %s, want %s", route.Path, body, want.body)
		}
		auth := fmt.Sprint(route.Authentication)
		if !strings.Contains(strings.ToLower(auth), want.auth) {
			t.Fatalf("route %s auth = %s, want %s", route.Path, auth, want.auth)
		}
		if route.RequestSchema != "" && contract.Schemas[strings.TrimPrefix(route.RequestSchema, "#/schemas/")].Type == "" {
			t.Fatalf("route %s has unresolved request schema %s", route.Path, route.RequestSchema)
		}
		if route.RequestSchema != "" && route.RequestContentType != "application/json" {
			t.Fatalf("route %s request content type not fixed", route.Path)
		}
		for status, responseJSON := range route.Responses {
			var response struct {
				Schema      string   `json:"schema"`
				ContentType string   `json:"content_type"`
				Headers     []string `json:"headers"`
				Code        string   `json:"code"`
				CodeOneOf   []string `json:"code_one_of"`
			}
			if err := json.Unmarshal(responseJSON, &response); err != nil {
				t.Fatal(err)
			}
			if contract.Schemas[strings.TrimPrefix(response.Schema, "#/schemas/")].Type == "" {
				t.Fatalf("route %s %s has unresolved response schema", route.Path, status)
			}
			if response.ContentType == "" {
				t.Fatalf("route %s %s lacks content type", route.Path, status)
			}
			if status == "429" && !contains(response.Headers, "Retry-After") {
				t.Fatalf("route %s 429 lacks Retry-After", route.Path)
			}
			if response.ContentType == "application/problem+json" && response.Code == "" && len(response.CodeOneOf) == 0 && status != "405" {
				t.Fatalf("route %s %s lacks fixed error code", route.Path, status)
			}
		}
	}
	if len(seen) != len(wantRoutes) {
		t.Fatalf("route count = %d, want %d", len(seen), len(wantRoutes))
	}
	for _, status := range []int{400, 404, 405, 413} {
		if !containsInt(contract.CommonErrorStatuses, status) {
			t.Fatalf("common error status %d missing", status)
		}
	}
	for _, field := range []string{"raw_text", "scrubbed_text", "install_uuid", "weekly_pseudonym", "token_hash", "payload_hmac", "coordinates", "ip_address"} {
		if !contains(contract.ForbiddenFields, field) {
			t.Fatalf("forbidden field %s missing", field)
		}
	}
	for _, example := range []string{"problem", "resolve_request", "resolve_response", "session_response", "submission_request", "receipt", "health", "region_list"} {
		if contract.Examples[example] == nil {
			t.Fatalf("missing %s example", example)
		}
	}
	// Validate representative exact object fields and values in addition to schema references.
	validateExactFields(t, contract.Examples["problem"], []string{"type", "title", "status", "detail", "code", "instance", "errors"})
	validateExactFields(t, contract.Examples["submission_request"], []string{"submission_id", "text", "region_code", "region_catalog_version"})
	validateExactFields(t, contract.Examples["receipt"], []string{"submission_id", "week_start", "status"})
}

func validateExactFields(t *testing.T, value any, want []string) {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("example is %T, want object", value)
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sort.Strings(want)
	if strings.Join(keys, "|") != strings.Join(want, "|") {
		t.Fatalf("example fields = %v, want %v", keys, want)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func containsInt(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestCatalogManifestContract(t *testing.T) {
	root := repositoryRoot(t)
	var catalog struct {
		Version      *int   `json:"catalog_version"`
		Publishable  bool   `json:"publishable"`
		SourceState  string `json:"source_state"`
		ContractName string `json:"schema"`
		Provenance   struct {
			DatasetSHA256 *string `json:"dataset_sha256"`
			Release       string  `json:"release"`
		} `json:"provenance"`
		Crosswalk struct {
			Standard string `json:"standard"`
			State    string `json:"review_state"`
		} `json:"crosswalk"`
		Regions []struct {
			Code     string   `json:"code"`
			Name     string   `json:"name"`
			Mappings []string `json:"natural_earth_mappings"`
		} `json:"regions"`
	}
	readJSON(t, filepath.Join(root, "regions", "catalog.json"), &catalog)
	if catalog.ContractName != "agora-region-source-contract" {
		t.Fatal("region manifest must identify the source contract schema")
	}
	if catalog.SourceState == "pending-ingestion" {
		if catalog.Version != nil || catalog.Publishable || catalog.Provenance.DatasetSHA256 != nil || len(catalog.Regions) != 0 {
			t.Fatal("pending catalog must not publish a version, checksum, or regions")
		}
		if catalog.Crosswalk.State != "pending-ingestion" {
			t.Fatal("pending source must also retain a pending crosswalk")
		}
		return
	}
	if catalog.SourceState != "checked-in" || !catalog.Publishable || catalog.Version == nil || *catalog.Version <= 0 || catalog.Provenance.DatasetSHA256 == nil {
		t.Fatal("checked-in catalog must be publishable with positive version and checksum")
	}
	if matched, _ := regexp.MatchString(`^[0-9a-f]{64}$`, *catalog.Provenance.DatasetSHA256); !matched {
		t.Fatal("catalog dataset checksum must be lowercase SHA-256")
	}
	if catalog.Crosswalk.Standard != "ISO 3166-1 alpha-2" || catalog.Crosswalk.State != "reviewed" || len(catalog.Regions) == 0 {
		t.Fatal("checked-in catalog must have reviewed full ISO crosswalk")
	}
	codes := make(map[string]bool)
	for _, region := range catalog.Regions {
		if len(region.Code) != 2 || region.Code != strings.ToUpper(region.Code) || region.Name == "" || len(region.Mappings) == 0 || codes[region.Code] {
			t.Fatalf("invalid or duplicate catalog entry: %+v", region)
		}
		codes[region.Code] = true
	}
	ordered := append([]struct {
		Code     string   `json:"code"`
		Name     string   `json:"name"`
		Mappings []string `json:"natural_earth_mappings"`
	}(nil), catalog.Regions...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Name == ordered[j].Name {
			return ordered[i].Code < ordered[j].Code
		}
		return ordered[i].Name < ordered[j].Name
	})
	for i := range catalog.Regions {
		if !reflect.DeepEqual(catalog.Regions[i], ordered[i]) {
			t.Fatal("catalog regions are not sorted by display name then code")
		}
	}
}

func TestFrozenPublicContractsExcludeInstallIdentity(t *testing.T) {
	root := repositoryRoot(t)
	for _, name := range []string{
		filepath.Join(".env.example"),
		"compose.yaml",
		filepath.Join("cmd", "api", "main.go"),
	} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if strings.Contains(text, "AGORA_HMAC_SECRET=") || strings.Contains(text, "X-Agora-Install-ID") {
			t.Fatalf("%s contains a live obsolete identity contract", name)
		}
	}
}

func TestCatalogCrosswalkReconcilesEveryFeature(t *testing.T) {
	root := repositoryRoot(t)
	var manifest struct {
		Regions []struct {
			Code     string   `json:"code"`
			Mappings []string `json:"natural_earth_mappings"`
		} `json:"regions"`
		Manual []struct {
			NaturalEarthID int `json:"natural_earth_id"`
		} `json:"manual_only_features"`
	}
	var geometry struct {
		Features []struct {
			ID     int     `json:"natural_earth_id"`
			Code   *string `json:"code"`
			Manual bool    `json:"manual_only"`
		} `json:"features"`
	}
	readJSON(t, filepath.Join(root, "regions", "catalog.json"), &manifest)
	readJSON(t, filepath.Join(root, "regions", "geometry", "admin0-multipolygon.json"), &geometry)
	wanted := map[string]string{}
	for _, r := range manifest.Regions {
		for _, mapping := range r.Mappings {
			if _, exists := wanted[mapping]; exists {
				t.Fatalf("duplicate crosswalk mapping %s", mapping)
			}
			wanted[mapping] = r.Code
		}
	}
	codes := map[string]int{}
	manual := map[int]bool{}
	for _, m := range manifest.Manual {
		manual[m.NaturalEarthID] = true
	}
	seenManual := map[int]bool{}
	for _, f := range geometry.Features {
		id := fmt.Sprintf("ne:%d", f.ID)
		if f.Manual {
			if f.Code != nil || !manual[f.ID] || seenManual[f.ID] {
				t.Fatalf("invalid manual feature %d", f.ID)
			}
			seenManual[f.ID] = true
			continue
		}
		if f.Code == nil || wanted[id] != *f.Code {
			t.Fatalf("feature %d maps to %v, crosswalk says %s", f.ID, f.Code, wanted[id])
		}
		codes[*f.Code]++
		delete(wanted, id)
	}
	for _, r := range manifest.Regions {
		if codes[r.Code] != 1 {
			t.Fatalf("region %s has %d features", r.Code, codes[r.Code])
		}
	}
	if len(wanted) != 0 || len(seenManual) != len(manual) {
		t.Fatalf("unreconciled mappings=%d manual=%d/%d", len(wanted), len(seenManual), len(manual))
	}
}
