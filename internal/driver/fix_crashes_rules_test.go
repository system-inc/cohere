//go:build cohere_rules

package driver

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A rule that crashes on the text a fix leaves costs its own next fixes and nothing else (#wpgcwea): the run names the
// rule and the file once, keeps every other fix, fails, and finishes. Without a boundary there the panic, on a worker
// of the fix phase, ended the process with nothing said and nothing written.
//
// The rule is planted (planted_panic_rule.go), and no-debugger's fix is what moves the text under it.
func TestARuleThatCrashesWhileFixesAreAppliedIsNamedAndTheRunGoesOn(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	const planted = "cohere-test/panics-on-marked-file"
	const whileFixing = "crashed on this file as its fixes leave it"
	const onTheFile = "crashed on this file ("

	for _, fixture := range []struct {
		name      string
		marker    string
		body      string
		arguments []string
		// isFixed is whether the run writes the fix the rule crashed after.
		isFixed bool
		// said is the words of the one crash line.
		said string
	}{
		{name: "a rule that crashes on the file as found and as fixed", marker: "cohere-test: panic here",
			isFixed: true, said: onTheFile},
		{name: "one that crashes as fixed alone, which lint then meets in the written file",
			marker: "cohere-test: panic once fixed", isFixed: true, said: onTheFile},
		{name: "the same on a run that writes nothing, where lint never meets that text",
			marker: "cohere-test: panic once fixed", arguments: []string{"--no-fix"}, said: whileFixing},
		{name: "the same where a type error stops the run before lint", marker: "cohere-test: panic once fixed",
			body: "export const wrong: number = 'text';\n", arguments: []string{"--no-fix"}, said: whileFixing},
	} {
		for _, view := range []string{"", "--verbose", "--json"} {
			test.Run(strings.TrimSpace(fixture.name+" "+view), func(test *testing.T) {
				test.Parallel()
				root := test.TempDir()
				const fixable = "export function check(flag: boolean): boolean {\n\tdebugger;\n\treturn !flag;\n}\n"
				writeTree(test, root, map[string]string{
					"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"crashes.ts", "survives.ts"`, 1),
					"Cohere.ts": settings_fixture.CohereTypeScript(
						`{"rules":{"` + planted + `":"error","no-debugger":"error"}}`),
					"crashes.ts":  "// " + fixture.marker + "\n" + fixable + fixture.body,
					"survives.ts": fixable,
				})
				arguments := append([]string{"--no-format", "--no-cache"}, fixture.arguments...)
				if view != "" {
					arguments = append(arguments, view)
				}
				command := exec.Command(binary, arguments...)
				command.Dir = root
				combined, runError := command.CombinedOutput()
				output := string(combined)
				var exitError *exec.ExitError
				if !errors.As(runError, &exitError) || childExitCode(test, exitError) != 1 {
					test.Fatalf("the run ended with %v, want exit 1:\n%s", runError, output)
				}
				if strings.Contains(output, "goroutine ") {
					test.Fatalf("the run died of the rule's panic:\n%s", output)
				}

				for _, name := range []string{"crashes.ts", "survives.ts"} {
					contents, readError := os.ReadFile(filepath.Join(root, name))
					if readError != nil {
						test.Fatal(readError)
					}
					if isFixed := !strings.Contains(string(contents), "debugger;"); isFixed != fixture.isFixed {
						test.Errorf("%s is fixed: %t, want %t:\n%s", name, isFixed, fixture.isFixed, contents)
					}
				}
				if view == "--json" {
					requireOneCrashInJson(test, output, planted, filepath.Join(root, "crashes.ts"))
					return
				}
				crashLines := []string{}
				for line := range strings.Lines(output) {
					if strings.HasPrefix(line, "  crashed: ") {
						crashLines = append(crashLines, line)
					}
				}
				if len(crashLines) != 1 || !strings.Contains(crashLines[0], planted) ||
					!strings.Contains(crashLines[0], filepath.Join(root, "crashes.ts")) ||
					!strings.Contains(crashLines[0], fixture.said) {
					test.Errorf("the crash lines are %q, want one naming the rule and the file, saying %q:\n%s",
						crashLines, fixture.said, output)
				}
				lines := strings.Split(strings.TrimRight(output, "\n"), "\n")
				if footer := lines[len(lines)-1]; !strings.Contains(footer, "1 rule crash") {
					test.Errorf("the footer is %q, want it to count the crash", footer)
				}
			})
		}
	}
}

// requireOneCrashInJson requires one crash line of rule on path, and a failing summary that lists the same one.
func requireOneCrashInJson(test *testing.T, output string, rule string, path string) {
	test.Helper()
	crashes := []runCrash{}
	for line := range strings.Lines(output) {
		var record struct {
			runCrash
			Kind    string `json:"kind"`
			Verdict string `json:"verdict"`
			Gaps    struct {
				RuleCrashes int        `json:"ruleCrashes"`
				Crashes     []runCrash `json:"crashes"`
			} `json:"gaps"`
		}
		if decodeError := json.Unmarshal([]byte(line), &record); decodeError != nil {
			test.Fatalf("a --json line is not JSON: %v\n%s", decodeError, line)
		}
		switch record.Kind {
		case "crash":
			crashes = append(crashes, record.runCrash)
		case "summary":
			if record.Verdict != "fail" || record.Gaps.RuleCrashes != 1 || len(record.Gaps.Crashes) != 1 {
				test.Errorf("the summary says %s, %d rule crashes and lists %+v, want fail and the one",
					record.Verdict, record.Gaps.RuleCrashes, record.Gaps.Crashes)
			}
		}
	}
	if len(crashes) != 1 || crashes[0].Rule != rule || crashes[0].Path != path {
		test.Errorf("--json names the crashes %+v, want one of %s on %s:\n%s", crashes, rule, path, output)
	}
}
