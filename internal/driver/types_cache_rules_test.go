//go:build cohere_rules

package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A warm run's type diagnostics are a cold run's, through every kind of edit: a comment, which
// re-checks only the edited file; one to a body or an export, which must re-check the files importing it; and a
// type error in the edited file itself, each introduced and then removed (#zqsdzbq).
//
// b.ts imports a.ts and five other files import nothing, so a comment in a.ts leaves the other six
// replayable, and any other edit leaves only the five. Enough of them that re-checking a.ts and b.ts is
// under half the project, where the full check would take over.
func TestTypeDiagnosticsReplayOnlyWhatAnEditCannotReach(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	write := func(name string, contents string) {
		test.Helper()
		path := filepath.Join(root, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	write(
		"tsconfig.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
	)
	write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`))
	write("package.json", `{"name":"fixture","private":true,"type":"module"}`)
	write(".gitignore", ".cache/\nnode_modules/\n")
	const original = "export function value(): number {\n    return 1;\n}\n"
	write("source/a.ts", original)
	write("source/b.ts", "import { value } from './a';\nexport const b: number = value();\n")
	for index := range 5 {
		write(fmt.Sprintf("source/c%d.ts", index), fmt.Sprintf("export const c%d: number = %d;\n", index, index))
	}

	typeError := regexp.MustCompile(`(?m)^\S+:\d+:\d+ - error TS\d+: .*$`)
	replayed := regexp.MustCompile(`; (\d+) of 7 files' semantic diagnostics replayed from cache`)
	run := func(arguments ...string) string {
		test.Helper()
		output, _ := runCohereInProcess(test, root, append([]string{"--no-fix"}, arguments...)...)
		return output
	}
	run()

	for _, step := range []struct {
		name         string
		aTs          string
		wantErrors   int
		mostReplayed int
	}{
		{"a comment", "// a note\n" + original, 0, 6},
		{"a body edit", "export function value(): number {\n    return 2;\n}\n", 0, 5},
		{"an export edit its importer cannot take", "export function value(): string {\n    return 'two';\n}\n", 1, 5},
		{"the export edit undone", original, 0, 5},
		{"a type error in the edited file", "export function value(): number {\n    return 'one';\n}\n", 1, 5},
		{"the type error removed", original, 0, 5},
	} {
		write("source/a.ts", step.aTs)
		warm, cold := run(), run("--no-cache")
		warmErrors, coldErrors := typeError.FindAllString(warm, -1), typeError.FindAllString(cold, -1)
		if strings.Join(warmErrors, "\n") != strings.Join(coldErrors, "\n") || len(coldErrors) != step.wantErrors {
			test.Fatalf("%s: warm reports %d type errors and cold %d, want %d\n--- warm\n%s\n--- cold\n%s",
				step.name, len(warmErrors), len(coldErrors), step.wantErrors, warm, cold)
		}
		if strings.HasPrefix(warm, "cached: ") {
			test.Fatalf("%s: the run after the edit replayed the run before it:\n%s", step.name, warm)
		}
		match := replayed.FindStringSubmatch(warm)
		if match == nil {
			test.Fatalf(
				"%s: the warm run replayed no file's semantic diagnostics, so it proves nothing about replaying:\n%s",
				step.name,
				warm,
			)
		}
		// Ignored: the pattern captures digits only.
		if count, _ := strconv.Atoi(match[1]); count > step.mostReplayed {
			test.Fatalf("%s: %d files replayed, at most %d may: an edit that reaches an importer must re-check it\n%s",
				step.name, count, step.mostReplayed, warm)
		}
	}
}

// A run whose fixer rewrites a file still replays what the rewrite left alone (#891h54d). The rewrite
// rebuilds the graph, and the rebuilt graph used to carry neither shapes nor the findings cache, so the
// types phase full-checked the program and lint walked every rule over every file, though one file had
// changed. Here one file of seven gains a debugger statement the fixer removes: the run after the rewrite
// replays the other files' types and findings, and reports exactly what a run with no cache reports.
func TestARunWhoseFixRewritesAFileStillReplays(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	write := func(name string, contents string) {
		test.Helper()
		path := filepath.Join(root, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	write(
		"tsconfig.json",
		`{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
	)
	write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`))
	write("package.json", `{"name":"fixture","private":true,"type":"module"}`)
	write(".gitignore", ".cache/\nnode_modules/\n")
	write("source/a.ts", "export function value(): number {\n    return 1;\n}\n")
	for index := range 6 {
		write(
			fmt.Sprintf("source/c%d.ts", index),
			fmt.Sprintf("import { value } from './a';\nexport const c%d: number = value() + %d;\n", index, index),
		)
	}
	runCohereInProcess(test, root)
	runCohereInProcess(test, root)

	write("source/a.ts", "export function value(): number {\n    debugger;\n    return 1;\n}\n")
	warm, _ := runCohereInProcess(test, root)
	if !strings.Contains(warm, "graph rebuilt") {
		test.Fatalf("the fixer rewrote nothing, so the rebuild this test is about never ran:\n%s", warm)
	}
	for _, clause := range []string{"files' semantic diagnostics replayed from cache", "files replayed from cache"} {
		if !strings.Contains(warm, clause) {
			test.Errorf("after the rewrite the run replayed nothing (%q missing):\n%s", clause, warm)
		}
	}
	cold, _ := runCohereInProcess(test, root, "--no-cache")
	findings := func(output string) string {
		kept := []string{}
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(line, " - ") {
				kept = append(kept, line)
			}
		}
		return strings.Join(kept, "\n")
	}
	if findings(warm) != findings(cold) {
		test.Errorf(
			"the run after the rewrite found something other than a run with no cache:\n--- warm\n%s\n--- cold\n%s",
			warm,
			cold,
		)
	}
}
