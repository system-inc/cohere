package native

import (
	"strings"
	"testing"
)

// FormatStandard is the house format whatever directory it runs in: a generator's JSON comes out with the house's
// four-space indentation and a short array on one line, a second pass changes nothing, which is what lets a
// regeneration leave the tree as it was, and a file type no printer reads is refused rather than written
// unformatted (#4wjhppw).
func TestFormatStandardIsTheStandardFormatAndAFixedPoint(test *testing.T) {
	test.Parallel()
	generated := "{\n  \"rules\": {\n    \"a\": [\n      \"x\",\n      \"y\"\n    ]\n  }\n}\n"
	formatted, formatStandardError := FormatStandard("documentation/generated/rules.json", []byte(generated))
	if formatStandardError != nil {
		test.Fatal(formatStandardError)
	}
	if want := "{\n    \"rules\": {\n        \"a\": [\"x\", \"y\"]\n    }\n}\n"; string(formatted) != want {
		test.Fatalf("formatted %q, want %q", formatted, want)
	}
	again, formatStandardError := FormatStandard("documentation/generated/rules.json", formatted)
	if formatStandardError != nil {
		test.Fatal(formatStandardError)
	}
	if string(again) != string(formatted) {
		test.Errorf("a second pass changed %q to %q", formatted, again)
	}

	if _, formatStandardError := FormatStandard("NOTICE", []byte("text\n")); formatStandardError == nil ||
		!strings.Contains(formatStandardError.Error(), "NOTICE") {
		test.Errorf("a file no printer reads was not refused by name: %v", formatStandardError)
	}
}
