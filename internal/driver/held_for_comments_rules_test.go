//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A comment somebody wrote is still there after a run with fixes, and the finding whose fix would have deleted it says
// so, whichever of a run's ways a fix reaches a file by. Each fixture is one rule's fix that deletes a comment today:
// a rule that learns to keep it needs another rule in its place here, since a fix that keeps it holds nothing.

const (
	// commentedDebugger is a finding of the walk whose fix deletes the comment.
	commentedDebugger = "export function stop(): void {\n    debugger /* why */;\n}\n"
	// commentedTernary has a finding whose fix keeps the comment, and over what it writes, `!! /* why */ count`, one
	// whose fix deletes it. So only a pass over text a fix already changed meets that one.
	commentedTernary = "export function isSet(count: number): boolean {\n" +
		"    return ! /* why */ count ? false : true;\n}\n"
	// commentedTernaryFixed is what the first of them leaves.
	commentedTernaryFixed = "export function isSet(count: number): boolean {\n    return !! /* why */ count;\n}\n"

	heldForItsComment = "not fixed: the fix would delete the comment `/* why */`"
)

// commentsProject is a project of Source.ts, holding text, under the rules these fixtures break.
func commentsProject(test *testing.T, text string) string {
	test.Helper()
	return roundsProject(test, map[string]string{
		"Source.ts": text,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules":{` +
			`"no-debugger":"error","no-unneeded-ternary":"error","no-implicit-coercion":"error",` +
			`"@typescript-eslint/no-array-constructor":"error"}}`),
	})
}

func TestARunWithFixesKeepsACommentAndSaysWhy(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ text, fixed string }{
		"a fix of the walk":                      {commentedDebugger, commentedDebugger},
		"a fix met after another fix has landed": {commentedTernary, commentedTernaryFixed},
	} {
		for _, arguments := range [][]string{
			{"--no-format"}, {"--no-format", "--no-cache"}, {"--no-format", "--verbose"}, {"--fix"},
		} {
			test.Run(name+" "+strings.Join(append([]string{"cohere"}, arguments...), " "), func(test *testing.T) {
				test.Parallel()
				root := commentsProject(test, row.text)
				output, exitCode := runCohereInProcess(test, root, arguments...)
				if got := readForTest(test, filepath.Join(root, "Source.ts")); got != row.fixed {
					test.Errorf("the run left\n%s\nwant\n%s", got, row.fixed)
				}
				if said := strings.Count(output, heldForItsComment); said != 1 {
					test.Errorf("the run says why the fix is held %d times, want once", said)
				}
				if exitCode != 1 {
					test.Errorf("exit %d, want 1 for the finding that is left", exitCode)
				}
				if test.Failed() {
					test.Log(output)
				}
			})
		}
	}
}

// A file whose only fix is held is named as changing by no run, and the footer and `--json` count the fix held.
func TestACheckCountsAFixHeldForItsComment(test *testing.T) {
	test.Parallel()
	root := commentsProject(test, commentedDebugger)
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	if !strings.Contains(check, heldForItsComment) || !strings.Contains(check, "⚠ 1 repair held") ||
		wouldRewrite(check, "Source.ts") {
		test.Errorf("the check doesn't count the fix held, or names the file as changing:\n%s", check)
	}
	checkJson, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	held := heldFindingsIn(test, checkJson)["Source.ts no-debugger"]
	if held.FixHeld.Reason != "the fix would delete the comment `/* why */`" || len(held.FixHeld.Runtimes) != 0 {
		test.Errorf("the finding's held fix is %+v\n%s", held.FixHeld, checkJson)
	}
	if count := summaryOfRun(test, checkJson).RepairsHeld; count != 1 {
		test.Errorf("the summary counts %d repairs held, want 1\n%s", count, checkJson)
	}
}

// An editor's save keeps the comment too, in the text it hands over and in what a first fix makes of it.
func TestASaveKeepsAComment(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct{ text, fixed string }{
		"a fix of the walk":                      {commentedDebugger, commentedDebugger},
		"a fix met after another fix has landed": {commentedTernary, commentedTernaryFixed},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := commentsProject(test, settledText)
			saved, said, exitCode := runCohereWithStdin(test, inProcessRun{}, root, row.text,
				"--fix", "--stdin-filepath", "Source.ts")
			if saved != row.fixed || exitCode != 0 {
				test.Errorf("exit %d, and the save is answered with\n%s\nwant\n%s\nit said:\n%s",
					exitCode, saved, row.fixed, said)
			}
		})
	}
}

// Why a fix is held is the same words from the cache as from a run without one: from the cache of each file's findings,
// after an edit to another file, and from the cache of the whole run. Each step first shows that it replayed.
func TestAHeldFixSaysWhyFromTheCache(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("source/Stop.ts", commentedDebugger)
	fixture.commit()
	check := func(arguments ...string) (string, summaryJson) {
		output, _ := fixture.runAs(inProcessRun{}, fixture.root, nil,
			append(arguments, "--no-fix", "--no-format", "--json")...)
		return output, summaryOfRun(test, output)
	}
	findingIn := func(output string) string {
		for line := range strings.SplitSeq(output, "\n") {
			if strings.Contains(line, `"rule":"no-debugger"`) {
				return line
			}
		}
		return ""
	}

	uncached, _ := check("--no-cache")
	want := findingIn(uncached)
	if !strings.Contains(want, "\"reason\":\"the fix would delete the comment `/* why */`\"") {
		test.Fatalf("a run with no cache doesn't say why the fix is held:\n%s", uncached)
	}
	check()
	fixture.write("source/nested/b.ts", "import { a } from \"../a\";\nexport const b = a + 2;\n")
	edited, summary := check()
	if summary.Cache.Replayed || summary.Checked != 1 || summary.Cache.FilesReplayed == 0 {
		test.Fatalf("after an edit to another file %d files were checked and %d replayed, so Stop.ts's finding may "+
			"not be the cache's:\n%s", summary.Checked, summary.Cache.FilesReplayed, edited)
	}
	if got := findingIn(edited); got != want {
		test.Errorf("the finding replayed for its file is\n%s\nwant\n%s", got, want)
	}
	check()
	whole, summary := check()
	if !summary.Cache.Replayed {
		test.Fatalf("a run over an unchanged tree wasn't replayed whole:\n%s", whole)
	}
	if got := findingIn(whole); got != want {
		test.Errorf("the finding of a run replayed whole is\n%s\nwant\n%s", got, want)
	}

	fixture.runAs(inProcessRun{}, fixture.root, nil, "--no-format")
	if got := readForTest(test, filepath.Join(fixture.root, "source/Stop.ts")); got != commentedDebugger {
		test.Errorf("a run with fixes over the cached finding left\n%s", got)
	}
}

// A suggestion that would delete a comment is still offered. Its line says that it would, and `--json` has the comment.
func TestASuggestionThatDeletesACommentIsOfferedAndSaysSo(test *testing.T) {
	test.Parallel()
	root := commentsProject(test, "export const list: unknown[] = Array /* why */ ();\n"+
		"export const other: unknown[] = Array();\n")
	check, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache")
	if strings.Count(check, "· suggestion, not applied: ") != 2 ||
		strings.Count(check, "It also deletes a comment.") != 1 {
		test.Errorf("the check doesn't offer both and say which deletes a comment:\n%s", check)
	}
	checkJson, _ := runInProcess(test, root, nil, "--no-fix", "--no-format", "--no-cache", "--json")
	if strings.Count(checkJson, `"deletes":["/* why */"]`) != 1 || strings.Count(checkJson, `"deletes"`) != 1 {
		test.Errorf("the comment isn't named by the one suggestion that deletes it:\n%s", checkJson)
	}
}
