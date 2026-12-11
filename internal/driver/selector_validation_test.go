package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestPipelineRefusesAZeroMatchOverrideSelector proves the validation is in the live command, not
// merely available as an unused configuration helper.
//
// The second run is the mutation control: changing only the selector from an impossible path to the
// file that exists must turn the configuration failure into a successful lint run. Without the call
// in run(), the first invocation exits cleanly and this test catches the original vacuous pass.
func TestPipelineRefusesAZeroMatchOverrideSelector(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	writeSelectorValidationProject(test, directory, "missing/**")
	// The run stands in an empty directory of its own, so the project is the one --directory names.
	elsewhere := test.TempDir()

	output, code := runInProcess(test, elsewhere, nil, "--lint", "--no-fix", "--directory", directory)
	if code == 0 {
		test.Fatalf("the pipeline exited successfully with a zero-match override selector:\n%s", output)
	}
	if !strings.Contains(output, "missing/**") {
		test.Fatalf("the pipeline failure does not name the selector to repair:\n%s", output)
	}

	writeSelectorValidationProject(test, directory, "**/*.ts")
	if output, code := runInProcess(test, elsewhere, nil, "--lint", "--no-fix", "--directory", directory); code != 0 {
		test.Fatalf(
			"the same project failed after its selector was changed to match index.ts: exit %d\n%s",
			code,
			output,
		)
	}
}

func writeSelectorValidationProject(test *testing.T, directory string, selector string) {
	test.Helper()

	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true},"include":["*.ts"]}`,
		"index.ts":      "export const value = 1;\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{},"overrides":[{"files":["` + selector +
			`"],"rules":{"no-debugger":"off"}}]}`),
	}
	for name, contents := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
}
