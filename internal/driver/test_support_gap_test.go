//go:build cohere_rules

package driver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// testSupportProject is a project whose one helper only its tests import, beside its product, as kind declares it,
// with the test material rule on.
func testSupportProject(test *testing.T, kind string) string {
	test.Helper()
	return testSupportProjectRuling(test, kind, "error")
}

// testSupportProjectRuling is testSupportProject with the rule at severity.
func testSupportProjectRuling(test *testing.T, kind string, severity string) string {
	test.Helper()
	declaration := ""
	if kind != "" {
		declaration = "    \"project\": \"" + kind + "\",\n"
	}
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		".gitignore": ".cache/\n",
		"Cohere.ts": settings_fixture.CohereTypeScript("{\n    \"extends\": \"cohere:typescript\",\n" + declaration +
			"    \"rules\": { \"nexus/consistency-require-test-material-in-tests-folder\": \"" + severity +
			"\" },\n}\n"),
		"tsconfig.json": "{ \"compilerOptions\": { \"strict\": true, \"noEmit\": true }, " +
			"\"include\": [\"source\"] }\n",
		"source/codec/Codec.ts":      "export function decode(text: string): string { return text; }\n",
		"source/codec/Vectors.ts":    "export const vector = 'a';\n",
		"source/codec/Codec.Test.ts": "import { decode } from './Codec';\nimport { vector } from './Vectors';\n\nexport const decoded = decode(vector);\n",
	})
	return root
}

// testSupportGapOf is the gap a run's `--json` summary names for the test support it left unjudged.
func testSupportGapOf(test *testing.T, records string) string {
	test.Helper()
	for _, line := range strings.Split(strings.TrimSpace(records), "\n") {
		var record struct {
			Kind string `json:"kind"`
			Gaps struct {
				TestSupportFilesNotJudged string `json:"testSupportFilesNotJudged"`
			} `json:"gaps"`
		}
		if json.Unmarshal([]byte(line), &record) == nil && record.Kind == "summary" {
			return record.Gaps.TestSupportFilesNotJudged
		}
	}
	test.Fatalf("the run printed no summary:\n%s", records)
	return ""
}

// A library's run leaves a single file of test support unjudged, since other projects import a library's files, and
// says so: the footer marks it, `--verbose` says the sentence, and `--json` names the gap. An application's run,
// which is every project that declares nothing, judges the file and says no gap.
func TestALibrarysRunSaysItLeftTestSupportFilesUnjudged(test *testing.T) {
	test.Parallel()

	library := testSupportProject(test, "Library")
	output, _ := runCohereInProcess(test, library, "--no-fix")
	if strings.Contains(output, "This file holds only what tests use") ||
		!strings.Contains(output, testSupportFilesNotJudgedSentence) ||
		!strings.Contains(output, "⚠ test-support files not judged") {
		test.Errorf("a library's run should judge no single file and say so, marked in its footer:\n%s", output)
	}
	records, _ := runCohereInProcess(test, library, "--no-fix", "--json")
	if gap := testSupportGapOf(test, records); gap != testSupportFilesNotJudgedSentence {
		test.Errorf("a library's --json named the gap %q, want %q", gap, testSupportFilesNotJudgedSentence)
	}

	// A library that turns the rule off leaves nothing of it unjudged, so it says no gap.
	records, _ = runCohereInProcess(test, testSupportProjectRuling(test, "Library", "off"), "--no-fix", "--json")
	if gap := testSupportGapOf(test, records); gap != "" {
		test.Errorf("a library with the rule off named the gap %q", gap)
	}

	for _, kind := range []string{"", "Application"} {
		application := testSupportProject(test, kind)
		output, _ := runCohereInProcess(test, application, "--no-fix")
		if !strings.Contains(output, "Vectors.ts") ||
			!strings.Contains(output, "This file holds only what tests use") ||
			strings.Contains(output, "test-support files not judged") {
			test.Errorf("an application declared as %q should judge the helper and say no gap:\n%s", kind, output)
		}
		records, _ := runCohereInProcess(test, application, "--no-fix", "--json")
		if gap := testSupportGapOf(test, records); gap != "" {
			test.Errorf("an application's --json named the gap %q", gap)
		}
	}
}
