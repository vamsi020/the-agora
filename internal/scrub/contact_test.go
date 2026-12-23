package scrub

import (
	"context"
	"testing"
)

func TestIPv6Forms(t *testing.T) {
	for _, input := range []string{
		"2001:db8::1",
		"::ffff:192.0.2.128",
		"fe80::1%eth0",
		"2001:db8:0:1:1:1:1:1",
	} {
		got, err := ProcessInProcess(context.Background(), "Node "+input+" failed.")
		if err != nil || got != "Node [IP] failed." {
			t.Fatalf("%q => %q, %v", input, got, err)
		}
	}
}

func TestInternationalPhoneDigitsAndSeparators(t *testing.T) {
	for _, input := range []string{
		"+٤٤ ٢٠ ٧٩٤٦ ٠٩٥٨",
		"+９１ ９０ １２３４ ５６７８",
		"+49\u00a030\u00a01234\u00a05678",
		"+1.202.555.0147",
	} {
		got, err := ProcessInProcess(context.Background(), "Call "+input+" today.")
		if err != nil || got != "Call [PHONE] today." {
			t.Fatalf("%q => %q, %v", input, got, err)
		}
	}
}

func TestURLCandidateValidation(t *testing.T) {
	accepted := []struct{ input, want string }{
		{"https://例子.测试/路径?q=1#片段", "[URL]"},
		{"https://münich.example:8443/path?q=1#fragment.", "[URL]."},
		{"(https://fixture.example.invalid/canary).", "([URL])."},
		{"https://[2001:db8::1]:8443/path?x=1#y", "[URL]"},
		{"http://192.0.2.44:8080/a", "[URL]"},
	}
	for _, test := range accepted {
		got, err := ProcessInProcess(context.Background(), test.input)
		if err != nil || got != test.want {
			t.Fatalf("accepted %q => %q, %v", test.input, got, err)
		}
	}
	for _, input := range []string{
		"https://user:secret@fixture.example.invalid/path",
		"https://fixture.example.invalid:65536/path",
		"https://fixture.example.invalid:notaport/path",
		"https://2001:db8::1/path",
		"https://[192.0.2.44]/path",
	} {
		got, err := ProcessInProcess(context.Background(), input)
		if err != nil || got == "[URL]" {
			t.Fatalf("rejected URL %q => %q, %v", input, got, err)
		}
	}
}
