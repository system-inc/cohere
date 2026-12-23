//go:build cohere_rules

package driver

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// plantedPanicText is a file the planted printer panics on.
const plantedPanicText = "cohere-test: panic here\n"

// A formatter that breaks on a file is cohere's bug, and a full run that meets one names the file, fails, and says the
// same when it's replayed (#rekp998). The run used to say nothing and end green, so a file cohere could never format
// read as a formatted one.
//
// The printer that breaks is planted (planted_panic_rule.go), for a file type only the test's binary formats.
func TestAFormatterThatFailsOnAFileFailsTheRunAndIsNamed(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	const failed = "cohere's formatter failed on this file (planted: slice bounds out of range [8:7]). " +
		"This is a bug in cohere, not in your code"

	for _, fixture := range []struct {
		name string
		body string
		// arguments are the run's beside its view.
		arguments []string
	}{
		{name: "a run that writes"},
		{name: "one that writes nothing", arguments: []string{"--no-fix"}},
		{name: "one without caches", arguments: []string{"--no-cache"}},
		{name: "one a type error stops before lint", body: "export const wrong: number = 'text';\n",
			arguments: []string{"--no-fix"}},
	} {
		for _, view := range []string{"", "--verbose", "--json"} {
			test.Run(strings.TrimSpace(fixture.name+" "+view), func(test *testing.T) {
				test.Parallel()
				root := plantedFormatProject(test, map[string]string{
					"broken.planted": plantedPanicText,
					"whole.planted":  "nothing planted\n",
					"Source.ts":      "export const value = 1;\n" + fixture.body,
				})
				arguments := fixture.arguments
				if view != "" {
					arguments = append(arguments[:len(arguments):len(arguments)], view)
				}
				// The second run is the first one's replay wherever the run cache records it, and says the same.
				for _, pass := range []string{"first", "second"} {
					output, code := runPlanted(test, binary, root, arguments...)
					if code != 1 {
						test.Fatalf("the %s run exited %d, want 1:\n%s", pass, code, output)
					}
					broken := filepath.Join(root, "broken.planted")
					if view == "--json" {
						requireOneCrashInJson(test, output, formatterRuleName, broken)
						continue
					}
					if said := strings.Count(output, "  crashed: "+broken+": "+failed); said != 1 {
						test.Errorf("the %s run names the file %d times, want once:\n%s", pass, said, output)
					}
					if strings.Contains(output, "whole.planted:") {
						test.Errorf("the %s run names a file that formatted:\n%s", pass, output)
					}
					lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
					footer := lines[len(lines)-1]
					if !strings.HasPrefix(footer, "✗ ☠️ ") ||
						!strings.Contains(footer, "⚠ 1 file the formatter failed on") {
						test.Errorf("the %s run's footer is %q, want it to fail and count the file", pass, footer)
					}
				}
			})
		}
	}
}

// A file that doesn't parse is the types phase's to report, and the formatter's skip, so a run with nothing else wrong
// with it stays green: the crash words are for cohere's own failures.
func TestAFileThatDoesNotParseIsNoFormatterFailure(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	root := plantedFormatProject(test, map[string]string{"broken.json": "{ \"a\": \n"})
	if output, code := runPlanted(test, binary, root); code != 0 || strings.Contains(output, "crashed") {
		test.Errorf("the run exited %d, want 0 and no crash:\n%s", code, output)
	}
}

// A folder whose format options are refused is the project's to fix, so each of its files is a finding that says so and
// never a crash of cohere's.
func TestAFileWhoseFormatOptionsAreRefusedIsAFinding(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	root := plantedFormatProject(test, map[string]string{
		"below/.prettierrc":   "{}\n",
		"below/whole.planted": "nothing planted\n",
	})
	output, code := runPlanted(test, binary, root)
	if code != 1 || strings.Contains(output, "crashed") {
		test.Errorf("the run exited %d, want 1 and no crash:\n%s", code, output)
	}
	if !strings.Contains(output, "below/whole.planted") || !strings.Contains(output, ".prettierrc") {
		test.Errorf("the run doesn't name the file and what refused its options:\n%s", output)
	}
}

// plantedFormatProject is a project of files, clean but for what they plant.
func plantedFormatProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	tree := map[string]string{
		"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"Source.ts"`, 1),
		"Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules":{"no-debugger":"error"}}`),
		"Source.ts":     "export const value = 1;\n",
	}
	for name, text := range files {
		tree[name] = text
	}
	writeTree(test, root, tree)
	return root
}

// runPlanted is binary's output and exit in root.
func runPlanted(test *testing.T, binary string, root string, arguments ...string) (string, int) {
	test.Helper()
	command := exec.Command(binary, arguments...)
	command.Dir = root
	output, runError := command.CombinedOutput()
	var exitError *exec.ExitError
	if runError != nil && !errors.As(runError, &exitError) {
		test.Fatalf("running cohere: %v\n%s", runError, output)
	}
	if exitError == nil {
		return string(output), 0
	}
	return string(output), childExitCode(test, exitError)
}
