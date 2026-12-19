//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The built binary, on the shapes the quiet hundred met (#wvgxtey): a lint config named relative to where
// the run started still discovers, and every project's run reads it; a file two tsconfigs include is
// reported once, by the nearer; a solution root runs what it references; and the format walk leaves a
// nested project's directory to its own run, so a file is reported as unformatted once.
//
// In process; a root of several projects starts each one's run as a child, the built cohere.
func TestOneRunChecksEveryNestedProjectAndEachFileOnce(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	settings := `{"rules":{"no-debugger":"error"}}`
	debugger := "export function value(): number {\n  debugger;\n  return 1;\n}\n"
	root := newRepository(test, map[string]string{
		"tsconfig.json":            `{` + ownershipOptions + `,"include":["**/*.ts"]}`,
		"index.ts":                 "export const index = 1;\n",
		"packages/a/tsconfig.json": `{` + ownershipOptions + `,"include":["src"]}`,
		"packages/a/src/inner.ts":  debugger,
		"packages/a/notes.json":    `{"a":1}`,
		"settings/Cohere.json":     settings,
	})

	output, code := runInProcessWithSwiftBinary(test, withChildren, "", root, "--no-fix", "--lint-configuration",
		"settings/Cohere.json")
	if code == 0 {
		test.Fatalf("a debugger statement passed the run:\n%s", output)
	}
	if count := strings.Count(output, "inner.ts:2:3"); count != 1 {
		test.Errorf(
			"the finding in a file two tsconfigs include was reported %d times, want once, by packages/a:\n%s",
			count,
			output,
		)
	}
	if count := strings.Count(
		output,
		filepath.Join("packages", "a", "notes.json")+":1:1 - --fix would rewrite",
	); count != 1 {
		test.Errorf("a nested project's unformatted file was reported %d times, want once:\n%s", count, output)
	}
	for _, want := range []string{
		"== packages/a (TypeScript) ==",
		"projects: 2 checked (2 TypeScript)",
		"left 1 files the tsconfig includes",
	} {
		if !strings.Contains(output, want) {
			test.Errorf("the report lacks %q:\n%s", want, output)
		}
	}

	solution := newRepository(test, map[string]string{
		"tsconfig.json":     `{"files":[],"references":[{"path":"./tsconfig.app.json"}]}`,
		"tsconfig.app.json": `{` + ownershipOptions + `,"include":["src"]}`,
		"src/main.ts":       debugger,
		"Cohere.ts":         settings_fixture.CohereTypeScript(settings),
	})
	output, code = runInProcessWithSwiftBinary(test, withChildren, "", solution, "--no-fix", "--no-format")
	if code == 0 ||
		!strings.Contains(output, "main.ts:2:3") ||
		!strings.Contains(output, ". not run: a solution tsconfig") {
		test.Fatalf("a solution root did not run what it references (exit %d):\n%s", code, output)
	}
}
