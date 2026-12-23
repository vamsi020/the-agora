package scrub

import (
	"context"
	"strings"
	"testing"
)

func TestEveryEmbeddedStreetSuffix(t *testing.T) {
	for suffix := range streetSuffixes.values {
		input := "Meet at 123 Example " + suffix + "."
		got, err := ProcessInProcess(context.Background(), input)
		if err != nil || got != "Meet at [ADDRESS]." {
			t.Fatalf("suffix %q => %q, %v", suffix, got, err)
		}
	}
}

func TestGivenNameContextAndFalsePositives(t *testing.T) {
	positive := map[string]string{
		"Alex Morgan shared a thought.": "[PERSON] shared a thought.",
		"Dr. Alex Morgan spoke today.":  "[PERSON] spoke today.",
		"Professor Taylor said hello.":  "[PERSON] said hello.",
	}
	for input, want := range positive {
		got, err := ProcessInProcess(context.Background(), input)
		if err != nil || got != want {
			t.Fatalf("%q => %q want %q, %v", input, got, want, err)
		}
	}
	negative := []string{
		"Alex is a common field in the form.",
		"The Taylor Model 2 remains available.",
		"Morgan and Lee approve the proposal.",
		"People First asked for a public review.",
		"The address is 12 metres wide.",
		"Order 123 Road 2 after the marker.",
	}
	for _, input := range negative {
		got, err := ProcessInProcess(context.Background(), input)
		if err != nil || got != input {
			t.Fatalf("false positive %q => %q, %v", input, got, err)
		}
	}
}

func TestAddressRequiresLocalContextAndEmbeddedSuffix(t *testing.T) {
	for _, input := range []string{
		"The route is 12 kilometres roadworks.",
		"Version 2 Road model 3.",
		"Meet at 123 Definitely Not A Street (unrelated).",
	} {
		got, err := ProcessInProcess(context.Background(), input)
		if err != nil || strings.Contains(got, "[ADDRESS]") {
			t.Fatalf("false address %q => %q, %v", input, got, err)
		}
	}
}
