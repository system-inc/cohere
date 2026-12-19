//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestTheFormatOnlyGateExitsOnFormattingAlone is the commit gate's command, run in process: `--no-fix
// --format-only` exits 0 over a tree whose only findings are lint's, and nonzero, naming the file, when
// formatting would change one in the repository or in a nested repository it reads, or when the formatter
// could not read one of the repository's own. One in a nested repository it could not read is a named gap.
func TestTheFormatOnlyGateExitsOnFormattingAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	debugged := "export function value(): number {\n  debugger;\n  return 1;\n}\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		),
		"NexusCohere.jsonc": `{"format":{"ignore":["tsconfig.json"]}}`,
		".gitignore":        ".cache/\n",
		// Formatted, and a lint finding with a fix: the gate's verdict must not hear it.
		"Producer.ts":         debugged,
		".gitmodules":         "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git":        "gitdir: ../.git/modules/library\n",
		"library/Inner.ts":    "export const inner = 1;\n",
		"library/Debugged.ts": debugged,
	})
	// The settings files are formatted by a writing run first, which proposes no fixes either.
	if output, code := runCohereInProcess(test, root, "--format-only"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	if got := readForTest(test, filepath.Join(root, "Producer.ts")); got != debugged {
		test.Fatalf("--format-only applied a lint fix:\n%s", got)
	}
	// A file formatting does change is re-linted on its next pass in a run that fixes. Here nothing may
	// propose: it is formatted, and its finding is left for the run that fixes.
	writeTree(
		test,
		root,
		map[string]string{"Reformatted.ts": "export function other(): number {\n  debugger;\n  return   2;\n}\n"},
	)
	if output, code := runCohereInProcess(test, root, "--format-only", "Reformatted.ts"); code != 0 {
		test.Fatalf("the writing format-only run exited %d:\n%s", code, output)
	}
	if got := readForTest(
		test,
		filepath.Join(root, "Reformatted.ts"),
	); got != "export function other(): number {\n  debugger;\n  return 2;\n}\n" {
		test.Fatalf("--format-only did not format the file, or fixed it once formatting changed it:\n%s", got)
	}

	gate := func(label string, wantExit int, wantLines ...string) {
		test.Helper()
		for _, arguments := range [][]string{
			{"--no-fix", "--format-only"},
			{"--no-fix", "--format-only", "--format-all"},
		} {
			output, code := runCohereInProcess(test, root, arguments...)
			if code != wantExit {
				test.Fatalf("%s, %v: exit %d, want %d:\n%s", label, arguments, code, wantExit, output)
			}
			for _, line := range wantLines {
				if !strings.Contains(output, line) {
					test.Fatalf("%s, %v: missing %q:\n%s", label, arguments, line, output)
				}
			}
			if !strings.Contains(output, "fix checked in") ||
				!strings.Contains(output, "(formatting only, no fixes proposed)") ||
				!strings.Contains(output, "types skipped (not requested) · lint skipped (not requested)") {
				test.Fatalf("%s, %v: the phase line does not say what ran:\n%s", label, arguments, output)
			}
		}
	}

	// Nothing to format, lint findings present here and in the library: 0. A whole run says otherwise.
	gate("lint findings and nothing to format", 0, "0 files would change")
	if _, code := runCohereInProcess(test, root, "--no-fix"); code == 0 {
		test.Fatalf("the lint finding was not a finding to a whole run, so this test proves nothing")
	}

	inner := filepath.Join(root, "library", "Inner.ts")
	writeTree(test, root, map[string]string{"library/Inner.ts": "export const inner   =   1;\n"})
	gate(
		"an unformatted file in a nested repository",
		1,
		inner+":1:1 - the formatter would rewrite this file in nested repository library",
	)
	writeTree(test, root, map[string]string{"library/Inner.ts": "export const inner = 1;\n"})

	ugly := filepath.Join(root, "Ugly.ts")
	writeTree(test, root, map[string]string{"Ugly.ts": "export const ugly   =   1;\n"})
	gate(
		"an unformatted file in the repository",
		1,
		ugly+":1:1 - --fix would rewrite this file: format [fix/would-change]",
	)
	removeForTest(test, ugly)

	broken := filepath.Join(root, "broken.json")
	writeTree(test, root, map[string]string{"broken.json": "{ \"a\": \n"})
	gate("a file the formatter cannot read in the repository", 1,
		broken+":1:1 - the formatter could not check this file: "+unparseableSkipReason+" [format/unchecked]")
	removeForTest(test, broken)

	nestedBroken := filepath.Join(root, "library", "broken.json")
	writeTree(test, root, map[string]string{"library/broken.json": "{ \"a\": \n"})
	// A gap the account names and the footer counts, never the verdict: the nested repository's own gate is the one
	// that fails on it (#zmt3tv5).
	gate("a file the formatter cannot read in a nested repository", 0,
		"note: "+nestedBroken+" not checked: in nested repository library, "+unparseableSkipReason,
		"⚠ 1 nested file not checked")
	removeForTest(test, nestedBroken)

	gate("neither", 0, "0 files would change")

	for _, other := range []string{"--fix", "--types", "--lint", "--unused"} {
		output, code := runCohereInProcess(test, root, "--no-fix", "--format-only", other)
		if code == 0 || !strings.Contains(output, "--format-only and "+other+" contradict each other") {
			test.Fatalf("--format-only with %s was not refused by name, exit %d:\n%s", other, code, output)
		}
	}
}

func removeForTest(test *testing.T, fileName string) {
	test.Helper()
	if removeError := os.Remove(fileName); removeError != nil {
		test.Fatal(removeError)
	}
}
