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

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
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
		// isClean is whether neither file has anything to fix.
		isClean bool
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
		{name: "one on the file as found where the run only fixes", marker: "cohere-test: panic here",
			arguments: []string{"--fix"}, isFixed: true, said: onTheFile},
		{name: "the same where the run checks types too", marker: "cohere-test: panic here",
			arguments: []string{"--fix", "--types"}, isFixed: true, said: onTheFile},
		{name: "one on the file as found where a type error stops the run before lint",
			marker: "cohere-test: panic here", body: "export const wrong: number = 'text';\n", isFixed: true,
			said: onTheFile},
		{name: "one on the file as found with nothing to fix", marker: "cohere-test: panic here",
			arguments: []string{"--fix"}, isClean: true, isFixed: true, said: onTheFile},
	} {
		for _, view := range []string{"", "--verbose", "--json"} {
			test.Run(strings.TrimSpace(fixture.name+" "+view), func(test *testing.T) {
				test.Parallel()
				root := test.TempDir()
				fixable := "export function check(flag: boolean): boolean {\n\tdebugger;\n\treturn !flag;\n}\n"
				if fixture.isClean {
					fixable = strings.Replace(fixable, "\tdebugger;\n", "", 1)
				}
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

// A rule that crashes on what the first round of fixes leaves, and on nothing a later round does, is named once and
// fails the run (#51yf0eg). The rounds after it ask the rule about the file again and hear no crash, so a run that kept
// only its last round's would end green.
func TestARuleThatCrashesInTheFirstRoundOnlyIsNamed(test *testing.T) {
	test.Parallel()
	const planted = "cohere-test/panics-on-marked-file"
	const marked = "// cohere-test: panic between two rounds\n"
	binary := buildPlantedPanicCohere(test)
	for _, arguments := range [][]string{{"--json"}, {"--json", "--fix"}} {
		test.Run(strings.Join(arguments, " "), func(test *testing.T) {
			test.Parallel()
			root := roundsProject(test, map[string]string{
				"crashes.ts": marked + uncoveredReturn,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{"` + planted + `":"error",` +
					`"nexus/consistency-require-matching-return-type":"error","no-useless-return":"error"}}`),
			})
			command := exec.Command(binary, append([]string{"--no-cache"}, arguments...)...)
			command.Dir = root
			combined, runError := command.CombinedOutput()
			var exitError *exec.ExitError
			if !errors.As(runError, &exitError) || childExitCode(test, exitError) != 1 {
				test.Fatalf("the run ended with %v, want exit 1:\n%s", runError, combined)
			}
			requireOneCrashInJson(test, string(combined), planted, filepath.Join(root, "crashes.ts"))
			contents, readError := os.ReadFile(filepath.Join(root, "crashes.ts"))
			if readError != nil {
				test.Fatal(readError)
			}
			if string(contents) != marked+uncoveredReturnFixed {
				test.Errorf("the file is left as %q, want both rounds' fixes in it", contents)
			}
		})
	}
}

// A rule that crashes only on a file as the type guard settles it again, with a fix held, is named as well (#2srp9gn).
// Nothing is written, so lint never meets that text and only the guard can say it.
func TestARuleThatCrashesOnceAFixIsHeldIsNamed(test *testing.T) {
	test.Parallel()
	const planted = "cohere-test/panics-on-marked-file"
	root := writeGuardedProject(test, map[string]string{
		"crashes.ts": "// cohere-test: panic with one fix held\n" + guardedCounter + guardedOwns,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"` + planted + `":"error","prefer-const":"error","prefer-object-has-own":"error"}}`),
	})
	command := exec.Command(buildPlantedPanicCohere(test), "--no-fix", "--no-cache", "--json")
	command.Dir = root
	combined, runError := command.CombinedOutput()
	var exitError *exec.ExitError
	if !errors.As(runError, &exitError) || childExitCode(test, exitError) != 1 {
		test.Fatalf("the run ended with %v, want exit 1:\n%s", runError, combined)
	}
	requireOneCrashInJson(test, string(combined), planted, filepath.Join(root, "crashes.ts"))
}

// A save is answered with the other rules' fixes, exit 0, and the crash is said once on stderr.
func TestASaveWhoseRuleCrashesIsAnsweredWithTheOtherFixes(test *testing.T) {
	test.Parallel()
	binary := buildPlantedPanicCohere(test)
	const planted = "cohere-test/panics-on-marked-file"
	root := test.TempDir()
	const kept = "// cohere-test: panic once fixed\nexport function check(flag: boolean): boolean {\n"
	writeTree(test, root, map[string]string{
		"tsconfig.json": strings.Replace(fixScopeTsconfig, `"**/*.ts"`, `"crashes.ts"`, 1),
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules":{"` + planted + `":"error","no-debugger":"error"}}`),
		"crashes.ts": "",
	})
	command := exec.Command(binary, "--fix", "--no-format", "--stdin-filepath", "crashes.ts")
	command.Dir = root
	command.Stdin = strings.NewReader(kept + "\tdebugger;\n\treturn !flag;\n}\n")
	var errorOutput strings.Builder
	command.Stderr = &errorOutput
	answered, runError := command.Output()
	if runError != nil {
		test.Fatalf("the save ended with %v:\n%s", runError, errorOutput.String())
	}
	if text := string(answered); !strings.HasPrefix(text, kept) || strings.Contains(text, "debugger;") {
		test.Errorf("the save was answered with %q, want no-debugger's fix in it", text)
	}
	if said := strings.Count(errorOutput.String(), "cohere's rule "+planted+" crashed"); said != 1 {
		test.Errorf("stderr says the crash %d times, want once:\n%s", said, errorOutput.String())
	}
}

// A rule that crashed never finished the file, so nothing it proposed for it is applied, a directive that names it is
// not called dead for its silence, and the rules beside it are heard.
func TestARelintDropsWhatACrashedRuleProposed(test *testing.T) {
	test.Parallel()
	const crashing = "test-crashes-after-reporting"
	entries := []rule.Entry{
		rule_testing.EntryOf(test, rule.Rule[rule.NoOptions]{Name: crashing, Run: func(ruleContext rule.Context,
			_ rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindDebuggerStatement: func(node *ast.Node) {
				ruleContext.ReportNodeWithFixes(node, rule.Message{Id: "planted", Description: "planted"},
					ruleContext.RemoveNode(node))
				panic("planted")
			}}
		}}),
		rule_testing.EntryOf(test, core.NoDebugger),
	}
	crashes := &fixCrashes{}
	asked := newRelinter(&program.Graph{}, entries, crashes.add)
	for range 2 {
		proposals, proposalsError := asked.proposals("/Probe.ts",
			"// cohere-disable-next-line "+crashing+"\nexport const value = 1;\ndebugger;\n")
		if proposalsError != nil {
			test.Fatal(proposalsError)
		}
		if len(proposals) != 1 || proposals[0].RuleName != core.NoDebugger.Name {
			test.Errorf("the proposals are %+v, want no-debugger's alone", proposals)
		}
	}
	if found := crashes.sorted(); len(found) != 1 || found[0].Rule != crashing || !found[0].Fixing {
		test.Errorf("asked twice, the crashes kept are %+v, want the one", found)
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
