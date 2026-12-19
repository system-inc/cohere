package driver

import (
	"encoding/json"
	"strings"
	"testing"
)

// Kirk's rulings on what an ignore leaves checked (#cxeq6jw): a plain entry means never checked at all, its files'
// type errors dropped and their count in no total; an entry with `"check": "Types"` keeps the type check, its
// files' type errors reported, never linted or formatted, and counted as types-only; where both match a file the
// explicit one keeps types. cohere's defaults, testdata and Vendor, are listed as ignores and act on no file a
// tsconfig includes.

// checkIgnoreSummary is the summary line of a `--json` run's output.
func checkIgnoreSummary(test *testing.T, output string) summaryJson {
	test.Helper()
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var kind struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal([]byte(line), &kind) != nil || kind.Kind != "summary" {
			continue
		}
		var summary summaryJson
		if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
			test.Fatal(decodeError)
		}
		return summary
	}
	test.Fatalf("no summary line:\n%s", output)
	return summaryJson{}
}
