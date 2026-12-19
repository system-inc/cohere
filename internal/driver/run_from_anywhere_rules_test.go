//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestAScopedRunKeepsItsScopeAfterAFixRewritesAFile holds the scope across the rebuild the fix phase
// triggers.
//
// The rebuild reset the file list to every project file, so a run asked about one file reported
// `1 in scope` on the graph line and then type-checked and linted the whole program. Three files is
// enough to see it: the scoped one carries a debugger statement for the fixer to remove, and the two
// unrelated ones must not appear in either phase's count.
func TestAScopedRunKeepsItsScopeAfterAFixRewritesAFile(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": incrementalFixtureConfiguration,
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
		"Scoped.ts":     "export function scoped(): number {\n    debugger;\n    return 1;\n}\n",
		"Other.ts":      "export const other: number = 2;\n",
		"Another.ts":    "export const another: number = 3;\n",
	})

	output, code := runCohereInProcess(test, root, "Scoped.ts")
	if code != 0 {
		test.Fatalf("exit %d:\n%s", code, output)
	}

	// The precondition: a fix landed and the graph was rebuilt. Without it this test would pass on a
	// run that never reached the code it is about.
	if !strings.Contains(output, "graph rebuilt") {
		test.Fatalf("no fix was applied, so the rebuild this test is about never ran:\n%s", output)
	}
	if fixed, readError := os.ReadFile(
		filepath.Join(root, "Scoped.ts"),
	); readError != nil || strings.Contains(string(fixed), "debugger") {
		test.Fatalf("the debugger statement was not removed (read error %v):\n%s", readError, fixed)
	}

	for _, want := range []string{"types: 0 diagnostics over 1 files", "rules over 1 files"} {
		if !strings.Contains(output, want) {
			test.Errorf("the scope did not survive the rebuild, want %q in:\n%s", want, output)
		}
	}
}
