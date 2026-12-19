package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// `--explain` explains the file as it stands and writes nothing (#sm79kfv, ruled by @system_cohere).
//
// It used to run the writing fix phase before explaining, so `cohere --explain SecretRow.tsx` in ahra
// rewrote two other files and explained a tree that was no longer the one asked about. Now it is a
// `--no-fix` run with an explanation after it: the fixable file's bytes stay put, the fix phase says what it
// would rewrite, and naming `--fix` beside it is refused.
func TestExplainWritesNothing(test *testing.T) {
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
	write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error"}}`))
	write("package.json", `{"name":"fixture","private":true,"type":"module"}`)
	write(".gitignore", ".cache/\nnode_modules/\n")
	const fixable = "export function fixable(): number {\n    let unchanged = 1;\n    return unchanged;\n}\n"
	write("source/fixable.ts", fixable)

	output, _ := runCohereInProcess(test, root, "--explain", "source/fixable.ts")
	onDisk, readError := os.ReadFile(filepath.Join(root, "source/fixable.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if string(onDisk) != fixable {
		test.Fatalf("--explain rewrote the file:\n%s\noutput:\n%s", onDisk, output)
	}
	if !strings.Contains(output, "would be rewritten") || strings.Contains(output, "graph rebuilt in") {
		test.Fatalf("--explain's fix phase should say what it would rewrite and rebuild nothing:\n%s", output)
	}
	if !strings.Contains(output, "explain: ") {
		test.Fatalf("no explanation was printed, so the run never reached what it was asked for:\n%s", output)
	}

	refused, exitCode := runCohereInProcess(test, root, "--explain", "source/fixable.ts", "--fix")
	if exitCode == 0 || !strings.Contains(refused, "--explain and --fix contradict each other") {
		test.Fatalf("--explain with --fix was not refused (exit %d):\n%s", exitCode, refused)
	}
}
