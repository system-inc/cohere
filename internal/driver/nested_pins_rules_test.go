//go:build cohere_rules

package driver

import (
	"encoding/json"
	"strings"
	"testing"
)

// A submodule's unmet pin refuses nothing a run started at the root does (#r1wsj43, S6): its lint passes and says the
// pin, and `--print-configuration` for a file in it answers by the submodule's own settings and notes the pin, as the
// run's own unmet pin would refuse. The binary is stamped as a release, so the settings loaders judge the pin.
func TestANestedPinRefusesNeitherTheLintNorThePrintedConfiguration(test *testing.T) {
	test.Parallel()
	binary := stampedCohere(test, nestedPinRelease)
	root := writeLibraryRepository(test, `{"extends":"cohere:typescript"}`,
		`{"extends":"cohere:typescript","cohere":"0.2.1213","rules":{"no-debugger":"off"}}`,
		map[string]string{"Root.ts": "export const root = 1;\n", "library/Thing.ts": "export const thing = 1;\n"})
	const segment = "library pins cohere 0.2.1213, judged by " + nestedPinRelease

	stdout, stderr, code := runStamped(test, binary, root, test.TempDir(), "--no-fix", "--lint", "--no-cache")
	if code != 0 || !strings.Contains(stdout+stderr, "• "+segment) {
		test.Errorf("the lint run: exit %d, want 0 and %q:\n%s%s", code, segment, stdout, stderr)
	}

	stdout, stderr, code = runStamped(test, binary, root, test.TempDir(), "--print-configuration", "library/Thing.ts")
	var printed struct {
		Rules map[string][]json.RawMessage `json:"rules"`
	}
	if code != 0 || !strings.Contains(stderr, "note: "+segment) || json.Unmarshal([]byte(stdout), &printed) != nil {
		test.Fatalf("--print-configuration: exit %d, want 0, the note %q and the view:\n%s%s", code, segment, stdout,
			stderr)
	}
	if got := printed.Rules["no-debugger"]; len(got) == 0 || string(got[0]) != "0" {
		test.Errorf("no-debugger printed as %s, want [0] by the library's own settings", got)
	}
}
