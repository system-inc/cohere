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

// A run the run cache does not record, scoped and flagged the way the editor's save is, replays the types
// section too, and after an edit it still reports what a cold run of the same scope does (#hfv0ae3). Before,
// such a run read and rewrote the incremental build info whatever its scope.
func TestTypeDiagnosticsReplayOnAScopedRun(test *testing.T) {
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
	// The clause counts the files the line reports on, never the whole program the check covered: a scoped run
	// once read "3955 of 1 files" (#rxqptqp).
	replayed := regexp.MustCompile(`; (\d+) of (\d+) files' semantic diagnostics replayed from cache`)
	scoped := []string{"--types", "source/b.ts"}
	runCohereInProcess(test, root, scoped...)

	for _, step := range []struct {
		name       string
		aTs        string
		wantErrors int
	}{
		{"a body edit", "export function value(): number {\n    return 2;\n}\n", 0},
		{"an export edit the scoped file cannot take", "export function value(): string {\n    return 'two';\n}\n", 1},
		{"the export edit undone", original, 0},
	} {
		write("source/a.ts", step.aTs)
		warm, _ := runCohereInProcess(test, root, scoped...)
		cold, _ := runCohereInProcess(test, root, append([]string{"--no-cache"}, scoped...)...)
		warmErrors, coldErrors := typeError.FindAllString(warm, -1), typeError.FindAllString(cold, -1)
		if strings.Join(warmErrors, "\n") != strings.Join(coldErrors, "\n") || len(coldErrors) != step.wantErrors {
			test.Fatalf("%s: warm reports %d type errors and cold %d, want %d\n--- warm\n%s\n--- cold\n%s",
				step.name, len(warmErrors), len(coldErrors), step.wantErrors, warm, cold)
		}
		clause := replayed.FindStringSubmatch(warm)
		if clause != nil {
			// Ignored: the pattern captures digits only.
			replayedCount, _ := strconv.Atoi(clause[1])
			total, _ := strconv.Atoi(clause[2]) // Ignored: digits only, as above.
			if replayedCount > total || total != 1 {
				test.Errorf(
					"%s: the replay clause counts %d of %d files on a run scoped to one:\n%s",
					step.name,
					replayedCount,
					total,
					warm,
				)
			}
		}
		// This fixture has no build info, so no file has a recorded declaration signature and every shape is
		// keyed on content (#5txm9gg): a body edit moves a.ts's shape and so b.ts's fingerprint, and b.ts is
		// checked again rather than replayed. That it is checked, and agrees with cold above, is the claim here.
		// Shape replay across a body edit is proven where a real signature is recorded (shape_reuse_test.go).
		if step.name == "a body edit" && clause != nil && clause[1] != "0" {
			test.Fatalf(
				"%s: the scoped run replayed its one file across a body edit to a content-keyed import:\n%s",
				step.name,
				warm,
			)
		}
		if step.name == "a body edit" && !strings.Contains(warm, "keyed on content") {
			test.Fatalf("%s: the run does not say its shapes are keyed on content:\n%s", step.name, warm)
		}
	}
}

// A file's semantic diagnostics depend on the compiler options as much as on its text, and no shape
// fingerprint sees an option. So turning on strict, with no source file touched, must not replay the
// diagnostics a lax run recorded: the implicit any it now reports would be replayed as clean (#hfv0ae3).
func TestTypeDiagnosticsDoNotReplayAcrossCompilerOptions(test *testing.T) {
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
	tsconfig := func(strict bool) string {
		return fmt.Sprintf(
			`{"compilerOptions":{"strict":%t,"noEmit":true,"target":"es2022","module":"esnext","moduleResolution":"bundler"},"include":["source"]}`,
			strict,
		)
	}
	write("tsconfig.json", tsconfig(false))
	write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`))
	write("package.json", `{"name":"fixture","private":true,"type":"module"}`)
	write(".gitignore", ".cache/\nnode_modules/\n")
	write("source/a.ts", "export function identity(value) {\n    return value;\n}\n")
	for index := range 5 {
		write(fmt.Sprintf("source/c%d.ts", index), fmt.Sprintf("export const c%d: number = %d;\n", index, index))
	}

	typeError := regexp.MustCompile(`(?m)^\S+:\d+:\d+ - error TS\d+: .*$`)
	if lax, _ := runCohereInProcess(test, root, "--no-fix"); len(typeError.FindAllString(lax, -1)) != 0 {
		test.Fatalf("the lax run reports a type error, so the fixture proves nothing:\n%s", lax)
	}

	write("tsconfig.json", tsconfig(true))
	warm, _ := runCohereInProcess(test, root, "--no-fix")
	cold, _ := runCohereInProcess(test, root, "--no-fix", "--no-cache")
	warmErrors, coldErrors := typeError.FindAllString(warm, -1), typeError.FindAllString(cold, -1)
	if len(coldErrors) == 0 {
		test.Fatalf("the strict cold run reports no type error, so the fixture proves nothing:\n%s", cold)
	}
	if strings.Join(warmErrors, "\n") != strings.Join(coldErrors, "\n") {
		test.Fatalf("after turning on strict, warm reports %d type errors and cold %d\n--- warm\n%s\n--- cold\n%s",
			len(warmErrors), len(coldErrors), warm, cold)
	}
}
