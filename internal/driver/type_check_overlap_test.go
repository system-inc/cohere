package driver

import (
	"strings"
	"testing"
)

// The types phase's checking is done by the fix phase's walk (program.FusedCheck), and its result is used only if the
// walk leaves the graph in place. A type error is reported exactly once either way: taken from the walk's check when
// nothing was rewritten, and from a check of the rebuilt graph when the fixer rewrote a file, whose walk's result
// described bytes that are gone (#zqsdzbq).
func TestATypeErrorFoundByTheWalkIsReportedOnce(test *testing.T) {
	test.Parallel()
	for _, arguments := range [][]string{{"--no-fix"}, {"--no-fix", "--no-cache"}, {}} {
		name := strings.Join(arguments, " ")
		if name == "" {
			name = "a writing run that rewrites a file"
		}
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			fixScopeProject(test, root, map[string]string{"Broken.ts": "export const broken: number = \"text\";\n"})
			output, code := runCohereInProcess(test, root, arguments...)
			if count := strings.Count(output, "error TS2322"); count != 1 {
				test.Errorf("the type error was reported %d times, want once:\n%s", count, output)
			}
			if code == 0 {
				test.Errorf("a run with a type error exited 0:\n%s", output)
			}
			if len(arguments) == 0 && !strings.Contains(output, "graph rebuilt") {
				test.Fatalf(
					"the writing run rewrote nothing, so the walk's check was never thrown away and this proves nothing:\n%s",
					output,
				)
			}
		})
	}
}
