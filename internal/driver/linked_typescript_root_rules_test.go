//go:build cohere_rules

package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A cold run at a linked root and its replay print the same paths, each under the link (#r7zqw26, as #k68pw60 did for a
// Go root). The program names files by the real path, so a cold run that printed them so would read one way and its
// replay, which spells the recording under the root as given, another.
func TestAColdTypeScriptRunAndItsReplayAtALinkedRootPrintTheSamePaths(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()
	link := filepath.Join(test.TempDir(), "linked-project")
	if linkError := os.Symlink(fixture.root, link); linkError != nil {
		test.Skipf("this filesystem cannot make symbolic links: %v", linkError)
	}
	environment := []string{"PWD=" + link}
	run := func() string {
		test.Helper()
		output, _ := fixture.runAs(
			inProcessRun{}, link, environment, verboseArguments([]string{"--no-fix", "--no-format"})...)
		return output
	}
	// Primed as TestEverySpellingOfTheRootIsOneCache is: a run over files written this second is not recorded.
	cold := run()
	run()
	replayed := run()
	if isRunCacheReplay(cold) || !isRunCacheReplay(replayed) {
		test.Fatalf("want a cold run then a replay\ncold:\n%s\nreplay:\n%s", cold, replayed)
	}
	want := filepath.Join(link, "source", "debug.ts") + ":"
	paths := func(output string) []string {
		var lines []string
		for line := range strings.SplitSeq(output, "\n") {
			if strings.Contains(line, "debug.ts:") && strings.Contains(line, "[no-debugger/") {
				lines = append(lines, line)
			}
		}
		return lines
	}
	for name, output := range map[string]string{"cold": cold, "replayed": replayed} {
		lines := paths(output)
		if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
			test.Errorf("the %s run's finding lines are %q, want one starting %s\n%s", name, lines, want, output)
		}
	}
}

// A Cohere.ts override under a linked root governs through the link as it does at the real path (#r7zqw26): a rule off
// for one file stays off there, and on for the file beside it. The settings are looked up by the file's name, so a file
// the program held under a second spelling would have been judged by no override.
func TestAnOverrideStillGovernsAtALinkedRoot(test *testing.T) {
	test.Parallel()
	settings := `{"extends":["cohere:typescript"],"rules":{"no-var":"error"},"overrides":[` +
		`{"files":["source/shared/Shape.ts"],"rules":{"no-var":"off"},"reason":"fixture"}],` + twoRuntimes + `}`
	_, link := linkedRuntimesProject(test, settings, map[string]string{
		"source/shared/Shape.ts": linkedShape + "export var exempt = 1;\n",
		"source/shared/Other.ts": "export var flagged = 1;\n",
	})
	output, _ := runAtLink(test, link, "--no-fix", "--lint", "--json")
	var noVariableFindings []string
	for line := range strings.SplitSeq(output, "\n") {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding printedTypeError
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatalf("a finding line that does not decode (%v): %s", decodeError, line)
		}
		if finding.Rule == "no-var" {
			noVariableFindings = append(noVariableFindings, finding.Path)
		}
	}
	if want := []string{filepath.Join(link, "source", "shared", "Other.ts")}; !slices.Equal(noVariableFindings, want) {
		test.Errorf(
			"no-var is reported at %q, want %q (off for Shape.ts by its override)\n%s",
			noVariableFindings, want, output)
	}
}
