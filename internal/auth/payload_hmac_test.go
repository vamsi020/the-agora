package auth

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPayloadHMACFixtureVectors(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fixtures", "api-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Vectors []struct {
			Name, Secret, ID, CanonicalID, Week, Region, Text, Preimage, Expected string
			SecretUTF8                                                            string `json:"secret_utf8"`
			SubmissionID                                                          string `json:"submission_id"`
			CanonicalSubmissionID                                                 string `json:"canonical_submission_id"`
			WeekStart                                                             string `json:"week_start"`
			RegionCode                                                            string `json:"region_code"`
			CatalogVersion                                                        int    `json:"catalog_version"`
			NormalizedRawText                                                     string `json:"normalized_raw_text"`
			PreimageUTF8                                                          string `json:"preimage_utf8"`
			HMACSHA256Hex                                                         string `json:"hmac_sha256_hex"`
		} `json:"payload_hmac_vectors"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, vector := range fixture.Vectors {
		id := vector.SubmissionID
		if vector.CanonicalSubmissionID != "" {
			id = vector.CanonicalSubmissionID
		}
		payload := Payload{SubmissionID: id, WeekStart: vector.WeekStart, RegionCode: vector.RegionCode, CatalogVersion: vector.CatalogVersion, NormalizedText: vector.NormalizedRawText}
		preimage, err := CanonicalPayload(payload)
		if err != nil || string(preimage) != vector.PreimageUTF8 {
			t.Fatalf("%s preimage: %q %v", vector.SubmissionID, preimage, err)
		}
		got, err := PayloadHMAC([]byte(vector.SecretUTF8), payload)
		if err != nil {
			t.Fatal(err)
		}
		want, err := hex.DecodeString(vector.HMACSHA256Hex)
		if err != nil || !bytes.Equal(got[:], want) {
			t.Fatalf("%s HMAC mismatch: %x", vector.SubmissionID, got)
		}
		if !ComparePayloadHMAC(got[:], want) {
			t.Fatal("equal comparison failed")
		}
		want[0] ^= 1
		if ComparePayloadHMAC(got[:], want) {
			t.Fatal("different comparison succeeded")
		}
	}
}

func TestPayloadHMACRejectsNonCanonicalComponents(t *testing.T) {
	valid := Payload{
		SubmissionID: "11111111-1111-4111-8111-111111111111",
		WeekStart:    "2026-12-21", RegionCode: "US", CatalogVersion: 1,
		NormalizedText: "Synthetic civic reflection.",
	}
	cases := map[string]func(*Payload){
		"uppercase uuid":        func(p *Payload) { p.SubmissionID = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA" },
		"nonhyphen uuid":        func(p *Payload) { p.SubmissionID = "11111111111141118111111111111111" },
		"invalid uuid":          func(p *Payload) { p.SubmissionID = "not-a-uuid" },
		"nonmonday":             func(p *Payload) { p.WeekStart = "2026-12-22" },
		"nonpadded date":        func(p *Payload) { p.WeekStart = "2026-1-05" },
		"date time":             func(p *Payload) { p.WeekStart = "2026-12-21T00:00:00Z" },
		"lower region":          func(p *Payload) { p.RegionCode = "us" },
		"long region":           func(p *Payload) { p.RegionCode = "USA" },
		"zero catalog":          func(p *Payload) { p.CatalogVersion = 0 },
		"negative catalog":      func(p *Payload) { p.CatalogVersion = -1 },
		"empty text":            func(p *Payload) { p.NormalizedText = "" },
		"trimmed text required": func(p *Payload) { p.NormalizedText = " text " },
		"nfc required":          func(p *Payload) { p.NormalizedText = "Cafe\u0301" },
		"lf only":               func(p *Payload) { p.NormalizedText = "one\r\ntwo" },
		"controls":              func(p *Payload) { p.NormalizedText = "one\x00two" },
		"too long":              func(p *Payload) { p.NormalizedText = strings.Repeat("x", 2001) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			payload := valid
			mutate(&payload)
			if _, err := CanonicalPayload(payload); !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("accepted noncanonical payload: %+v", payload)
			}
		})
	}
	if ComparePayloadHMAC(make([]byte, 31), make([]byte, 31)) {
		t.Fatal("accepted invalid length")
	}
}
