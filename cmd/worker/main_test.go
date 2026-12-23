package main

import "testing"

func TestWorkerEnvironmentRequired(t *testing.T) {
	values := map[string]string{}
	missing := missingRequired(func(name string) string { return values[name] })
	if len(missing) != len(required) {
		t.Fatalf("missing %d environment names, want %d", len(missing), len(required))
	}
	for _, name := range required {
		values[name] = "set"
	}
	if got := missingRequired(func(name string) string { return values[name] }); len(got) != 0 {
		t.Fatalf("configured environment reported missing: %v", got)
	}
}

func TestWorkerNeverRequiresTLSOrHMAC(t *testing.T) {
	for _, name := range required {
		if name == "AGORA_HMAC_SECRET" || name == "AGORA_PAYLOAD_HMAC_SECRET" || name == "AGORA_TLS_CERT_FILE" || name == "AGORA_TLS_KEY_FILE" {
			t.Fatalf("worker environment accidentally includes %s", name)
		}
	}
}
