package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A project whose settings are still CohereSettings.json, with no Cohere.jsonc, is refused by name, never run as if it
// had no settings file: that run would print green over the settings the file meant. Renamed Cohere.jsonc, it is
// refused again, naming the converter, and once `--write-cohere-ts` has written its Cohere.ts the same project runs.
// Under --lint, which formats nothing, so the refusal is the located project's and never the format walk's.
func TestARunRefusesARetiredSettingsFileAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json":       `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`,
		"CohereSettings.json": `{"rules": {}}`,
		"index.ts":            "export const value = 1;\n",
	})
	run := inProcessRun{children: buildCohere(test)}
	output, exitCode := runCohereInProcessAs(test, run, root, "--lint")
	want := "CohereSettings.json is no longer read; rename it Cohere.jsonc"
	if exitCode == 0 || !strings.Contains(output, want) {
		test.Fatalf("exit %d, and the run does not say %q:\n%s", exitCode, want, output)
	}
	if renameError := os.Rename(filepath.Join(root, "CohereSettings.json"),
		filepath.Join(root, "Cohere.jsonc")); renameError != nil {
		test.Fatal(renameError)
	}
	output, exitCode = runCohereInProcessAs(test, run, root, "--lint")
	want = "Cohere.jsonc is no longer read; run `cohere --write-cohere-ts`"
	if exitCode == 0 || !strings.Contains(output, want) {
		test.Fatalf("the renamed project: exit %d, and the run does not say %q:\n%s", exitCode, want, output)
	}
	if output, exitCode = runCohereInProcessAs(test, run, root, "--write-cohere-ts"); exitCode != 0 {
		test.Fatalf("the converter exited %d:\n%s", exitCode, output)
	}
	output, _ = runCohereInProcessAs(test, run, root, "--lint")
	if strings.Contains(output, "no longer read") {
		test.Fatalf("the converted project is still refused:\n%s", output)
	}
}

// A root that is no project's own, a repository holding projects below it, is refused by name for a lone retired
// settings file too: it is never located, so only discovery's first read of its settings can refuse it, and under
// --lint nothing else does (#jxjbf8z, the Go Square's must on #509).
func TestARootOfProjectsRefusesARetiredSettingsFileAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"CohereSettings.json": `{"rules": {}}`,
		"app/tsconfig.json":   `{"compilerOptions": {"strict": true, "noEmit": true}, "include": ["*.ts"]}`,
		"app/index.ts":        "export const value = 1;\n",
	})
	output, exitCode := runCohereInProcessAs(test, inProcessRun{children: buildCohere(test)}, root, "--lint")
	want := "CohereSettings.json is no longer read; rename it Cohere.jsonc"
	if exitCode == 0 || !strings.Contains(output, want) {
		test.Fatalf("exit %d, and the run does not say %q:\n%s", exitCode, want, output)
	}
}
