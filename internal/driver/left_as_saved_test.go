//go:build cohere_rules

package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A file somebody saves again before every write keeps each save, and the run that could not finish it fails and names
// it, in every way a run writes: a bare run, `--fix`, `--format-only`, a file with rules and one without, and in every
// view. The file beside it is formatted all the same, so the run was a writing one (#8x4e32d). Without the look before
// the write the run formats the file over the saves and exits 0.
func TestAFileSavedUnderEveryWriteIsLeftAsSavedAndFailsTheRun(test *testing.T) {
	test.Parallel()
	source := map[string]string{
		"Saved.ts": "export  const saved = 1;\n", "saved.css": ".a  {}\n",
		// A file a rule fixes waits for the type guard, and a save made meanwhile leaves it unfixed at once.
		"Fixed.ts": "let  fixed = 1;\nexport const saved = fixed;\n",
	}
	for _, testCase := range []struct {
		name, saved string
		arguments   []string
		// unlinted is a file no rule walked, so its saves leave no finding stale and the run says none is.
		unlinted bool
	}{
		{name: "a bare run", saved: "Saved.ts"},
		{name: "--fix", saved: "Saved.ts", arguments: []string{"--fix"}},
		{name: "--format-only", saved: "Saved.ts", arguments: []string{"--format-only"}, unlinted: true},
		{name: "--fix on a stylesheet", saved: "saved.css", arguments: []string{"--fix"}, unlinted: true},
		{name: "a bare run over a file it fixes", saved: "Fixed.ts"},
		{name: "--fix over a file it fixes", saved: "Fixed.ts", arguments: []string{"--fix", "--format"}},
		{name: "--fix --json", saved: "Saved.ts", arguments: []string{"--fix", "--json"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := realPathIn(test, test.TempDir(), ".")
			writeTree(test, root, map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true},"include":["**/*.ts"]}`,
				"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error"}}`),
				"Beside.ts":     "export  const beside = 1;\n",
				testCase.saved:  source[testCase.saved],
			})
			saved := filepath.Join(root, testCase.saved)

			output, exitCode := runCohereInProcessWithEnvironment(
				test, root, []string{"COHERE_TEST_SAVE_DURING_FORMAT=" + saved}, testCase.arguments...)

			held := readForTest(test, saved)
			saves, kept := strings.CutPrefix(held, source[testCase.saved])
			if !kept || strings.Trim(saves, "\n") != "" || saves == "" {
				test.Fatalf("the file holds %q, want what it held and each save after it:\n%s", held, output)
			}
			if exitCode != 1 {
				test.Fatalf("the run exited %d over a file it could not finish, want 1:\n%s", exitCode, output)
			}
			if beside := readForTest(test, filepath.Join(root, "Beside.ts")); beside != "export const beside = 1;\n" {
				test.Fatalf("Beside.ts was not formatted, so the run proves nothing: %q\n%s", beside, output)
			}
			assertNamedLeftAsSaved(test, output, saved, slices.Contains(testCase.arguments, "--json"))
			if testCase.unlinted && strings.Contains(output, "changed during the run") {
				test.Fatalf("the run called findings stale in a file no rule walked:\n%s", output)
			}
		})
	}
}

// assertNamedLeftAsSaved fails unless output holds one left-as-saved finding naming saved, as a line of its own or,
// asJson, as a finding record.
func assertNamedLeftAsSaved(test *testing.T, output string, saved string, asJson bool) {
	test.Helper()
	named := 0
	for line := range strings.Lines(output) {
		if !asJson {
			if strings.HasPrefix(line, saved+":1:1 - ") && strings.Contains(line, "[fix/left-as-saved]") {
				named++
			}
			continue
		}
		var record struct {
			Kind      string `json:"kind"`
			Path      string `json:"path"`
			MessageId string `json:"messageId"`
		}
		if json.Unmarshal([]byte(line), &record) == nil && record.Kind == "finding" &&
			record.MessageId == "left-as-saved" && filepath.Base(record.Path) == filepath.Base(saved) {
			named++
		}
	}
	if named != 1 {
		test.Fatalf("the run named %s as left as saved %d times, want once:\n%s", saved, named, output)
	}
}

// A nested repository's file is written by a pass of its own, which keeps a save and fails the run as the project's
// does.
func TestANestedFileSavedUnderEveryWriteIsLeftAsSaved(test *testing.T) {
	test.Parallel()
	root := realPathIn(test, test.TempDir(), ".")
	source := "# Title\n\n* one\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json":     `{"compilerOptions":{"strict":true,"noEmit":true},"include":["*.ts"]}`,
		"Cohere.ts":         settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error"}}`),
		"Main.ts":           "export const main = 1;\n",
		".gitmodules":       "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		".git/HEAD":         "ref: refs/heads/main\n",
		"library/.git/HEAD": "ref: refs/heads/main\n",
		"library/saved.md":  source,
		"library/beside.md": source,
	})
	saved := filepath.Join(root, "library", "saved.md")
	output, exitCode := runCohereInProcessWithEnvironment(
		test, root, []string{"COHERE_TEST_SAVE_DURING_FORMAT=" + saved}, "--fix")
	if held := readForTest(test, saved); !strings.HasPrefix(held, source+"\n") {
		test.Fatalf("the file holds %q, want what it held and each save after it:\n%s", held, output)
	}
	if beside := readForTest(test, filepath.Join(root, "library", "beside.md")); beside == source {
		test.Fatalf("beside.md was not formatted, so the nested pass wrote nothing:\n%s", output)
	}
	if exitCode != 1 {
		test.Fatalf("the run exited %d over a file it could not finish, want 1:\n%s", exitCode, output)
	}
	assertNamedLeftAsSaved(test, output, saved, false)
}

// A run with no such variable writes as it always did, and names nothing.
func TestARunNobodySavedUnderNamesNoFileLeftAsSaved(test *testing.T) {
	test.Parallel()
	root := realPathIn(test, test.TempDir(), ".")
	writeTree(test, root, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true},"include":["**/*.ts"]}`,
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"prefer-const":"error"}}`),
		"Main.ts":       "export  const main = 1;\n",
	})
	output, exitCode := runCohereInProcess(test, root, "--fix")
	if exitCode != 0 || strings.Contains(output, "left-as-saved") || strings.Contains(output, "left as saved") {
		test.Fatalf("exit %d:\n%s", exitCode, output)
	}
	if _, statError := os.Stat(filepath.Join(root, "Main.ts")); statError != nil {
		test.Fatal(statError)
	}
	if held := readForTest(test, filepath.Join(root, "Main.ts")); held != "export const main = 1;\n" {
		test.Fatalf("Main.ts holds %q", held)
	}
}
