package driver

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestTheOutputSettingIsHonored runs the default view, with no flag, over a project whose settings set
// "output": { "phases": true }: the footer leads its parentheses with the phase timings. The same project
// without the setting does not, which is what makes the first half mean something. A key the block does
// not know, and the block in a file another extends, are refused by name.
func TestTheOutputSettingIsHonored(test *testing.T) {
	test.Parallel()
	run := func(settings map[string]string) (string, int) {
		test.Helper()
		root := test.TempDir()
		files := map[string]string{"tsconfig.json": fixScopeTsconfig, "Clean.ts": "export const clean = 1;\n"}
		for name, contents := range settings {
			files[name] = contents
		}
		writeTree(test, root, files)
		// The default view, so not runCohereInProcess, which asks for --verbose.
		return runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	}
	footerOf := func(output string) string {
		for _, line := range strings.Split(output, "\n") {
			if strings.HasPrefix(line, "✓ 💎 ") || strings.HasPrefix(line, "✗ ☠️ ") {
				return line
			}
		}
		return ""
	}

	withPhases, code := run(
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"output":{"phases":true}}`)},
	)
	if footer := footerOf(withPhases); code != 0 || !strings.Contains(footer, "(🕸 ") {
		test.Errorf("phases: true did not put the timings in the footer (exit %d):\n%s", code, withPhases)
	}
	without, code := run(map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{}`)})
	if footer := footerOf(without); code != 0 || footer == "" || strings.Contains(footer, "🕸") {
		test.Errorf("a project with no output setting printed the timings, or no footer (exit %d):\n%s", code, without)
	}

	unknown, code := run(map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"output":{"phase":true}}`)})
	if code == 0 || !strings.Contains(unknown, `"output" block`) {
		test.Errorf("an output key the block does not know was not refused (exit %d):\n%s", code, unknown)
	}
	inherited, code := run(map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":"./Base.json"}`),
		"Base.json": `{"output":{"phases":true}}`,
	})
	if code == 0 || !strings.Contains(inherited, `declares "output"`) {
		test.Errorf("an output block in a file another extends was not refused (exit %d):\n%s", code, inherited)
	}
}
