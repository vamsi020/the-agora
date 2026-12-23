package main

import (
	"testing"
)

func TestAPIEnvironmentRequired(t *testing.T) {
	values := map[string]string{}
	missing := safeRequiredEnvironment(func(name string) string { return values[name] })
	if len(missing) != len(required) {
		t.Fatalf("missing %d environment names, want %d", len(missing), len(required))
	}
	for _, name := range required {
		values[name] = "set"
	}
	if got := safeRequiredEnvironment(func(name string) string { return values[name] }); len(got) != 0 {
		t.Fatalf("configured environment reported missing: %v", got)
	}
}

func TestAPISecretNamesExcludeAI(t *testing.T) {
	for _, name := range required {
		if name == "AGORA_AI_API_KEY" || name == "AGORA_AI_MODEL" {
			t.Fatalf("API environment accidentally includes %s", name)
		}
	}
}
