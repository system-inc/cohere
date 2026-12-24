package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLintIsReachedOnlyWhereASummarySaysSo: a summary that names no phase proves nothing of lint, unless the run cache
// answered it whole, which names none by design.
func TestLintIsReachedOnlyWhereASummarySaysSo(test *testing.T) {
	test.Parallel()
	for summary, want := range map[string]bool{
		`,"phases":[{"name":"types","outcome":"ran"},{"name":"lint","outcome":"ran"}]`: true,
		`,"phases":[{"name":"lint","outcome":"not reached"}]`:                          false,
		``:                             false,
		`,"phases":"another shape"`:    false,
		`,"cache":{"replayed":true}`:   true,
		`,"cache":{"filesReplayed":3}`: false,
		`,"phases":[]`:                 false,
		`,"phases":[{"name":"lint","outcome":"skipped"}]`:                               false,
		`,"language":"TypeScript","phases":[]`:                                          false,
		`,"language":"TypeScript","cache":{"replayed":true}`:                            true,
		`,"cache":{"replayed":true},"phases":[{"name":"lint","outcome":"not reached"}]`: false,
	} {
		if got := answerOf(test, summary).account.LintReached; got != want {
			test.Errorf("a summary holding %q reached lint: %t, want %t", summary, got, want)
		}
	}
}

// TestTheRulesThatReadOtherFilesAreCountedApart: a run replayed every such rule when it took some from the cache and
// ran none again, over all its projects, and one that says nothing of them, or took none, didn't.
func TestTheRulesThatReadOtherFilesAreCountedApart(test *testing.T) {
	test.Parallel()
	const every = `{"kind":"summary","cache":{"projectWideRules":{"replayed":5,"ranAgain":0}}}`
	const other = `{"kind":"summary","cache":{"projectWideRules":{"replayed":2,"ranAgain":3}}}`
	for _, row := range []struct {
		name, printed      string
		replayed, ranAgain int
		want               bool
	}{
		{"all of them", every, 5, 0, true},
		{"some ran again in another project", every + "\n" + other, 7, 3, false},
		{"none was replayed", `{"kind":"summary","cache":{"projectWideRules":{"replayed":0,"ranAgain":0}}}`, 0, 0,
			false},
		{"it doesn't say", `{"kind":"summary","cache":{"filesReplayed":3}}`, 0, 0, false},
	} {
		read, readError := readAnswer(".", 0, []byte(row.printed), nil)
		if readError != nil {
			test.Fatal(readError)
		}
		total := read.account
		if total.RulesReplayed != row.replayed || total.RulesRanAgain != row.ranAgain ||
			total.isReplayingEveryRule() != row.want {
			test.Errorf("%s: %d replayed, %d run again, every one replayed %t, want %d, %d and %t", row.name,
				total.RulesReplayed, total.RulesRanAgain, total.isReplayingEveryRule(), row.replayed, row.ranAgain,
				row.want)
		}
	}
}

// TestEachProjectOfARunReachesLint: in a run of several projects one that couldn't be loaded reached no lint, whatever
// the others did, and one with no lint to reach, a check of folders' names or of format alone, takes nothing away.
func TestEachProjectOfARunReachesLint(test *testing.T) {
	test.Parallel()
	const linted = `{"kind":"summary","language":"TypeScript","phases":[{"name":"lint","outcome":"reused"}]}`
	for other, want := range map[string]bool{
		`{"kind":"summary","label":". (folders)","findings":2}`:                            true,
		`{"kind":"summary","language":"Format","phases":[{"name":"fix","outcome":"ran"}]}`: true,
		`{"kind":"summary","error":"it can't be loaded"}`:                                  false,
		`{"kind":"summary","phases":[{"name":"lint","outcome":"not reached"}]}`:            false,
		`{"kind":"summary","language":"Go"}`:                                               false,
	} {
		read, readError := readAnswer(".", 0, []byte(linted+"\n"+other), nil)
		if readError != nil {
			test.Fatal(readError)
		}
		if read.account.LintReached != want {
			test.Errorf("beside %s lint was reached: %t, want %t", other, read.account.LintReached, want)
		}
	}
}

// TestARunIsReplayedWholeByItsProjects: a run is replayed whole when each of its projects is, and it has one at least.
// The check of folders' names beside them keeps no run, so it takes nothing away, and one that couldn't be loaded, or
// that judged a file, is a project.
func TestARunIsReplayedWholeByItsProjects(test *testing.T) {
	test.Parallel()
	const replayed = `{"kind":"summary","language":"TypeScript","filesInScope":3,"cache":{"replayed":true}}`
	const folders = `{"kind":"summary","label":". (folders)","filesInScope":0,"cache":{"replayed":false}}`
	for output, want := range map[string]bool{
		replayed:                  true,
		replayed + "\n" + folders: true,
		folders:                   false,
		replayed + "\n" + `{"kind":"summary","language":"Swift","filesInScope":0,"cache":{"replayed":false}}`: false,
		replayed + "\n" + `{"kind":"summary","filesInScope":2,"cache":{"replayed":false}}`:                    false,
		replayed + "\n" + `{"kind":"summary","filesInScope":0,"error":"it can't be loaded"}`:                  false,
	} {
		read, readError := readAnswer(".", 0, []byte(output), nil)
		if readError != nil {
			test.Fatal(readError)
		}
		if read.account.ReplayedWhole != want {
			test.Errorf("replayed whole is %t, want %t, of:\n%s", read.account.ReplayedWhole, want, output)
		}
	}
}

// TestAProjectReplayedWholeHeldItsTypes: a project answered whole beside another that wasn't counts each of its files'
// types as held, though its summary names none, and one answered in part counts what it says.
func TestAProjectReplayedWholeHeldItsTypes(test *testing.T) {
	test.Parallel()
	const whole = `{"kind":"summary","language":"TypeScript","filesInScope":2,"cache":{"replayed":true}}`
	const part = `{"kind":"summary","language":"TypeScript","filesInScope":10,"cache":{"typesReplayed":9}}`
	for output, want := range map[string]int{part: 9, whole: 2, whole + "\n" + part: 11} {
		read, readError := readAnswer(".", 0, []byte(output), nil)
		if readError != nil {
			test.Fatal(readError)
		}
		if read.account.TypesReplayed != want {
			test.Errorf("%d files' types were held, want %d, of:\n%s", read.account.TypesReplayed, want, output)
		}
	}
}

// TestARunAnswersForAsManyFiles: a cached run shares its files out between checked and cached otherwise than a cold
// one, and answers for as many. Fewer is said, though filesInScope is the same.
func TestARunAnswersForAsManyFiles(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		cached, cold string
		want         int
	}{
		{`,"checked":2,"cached":8,"filesInScope":10`, `,"checked":10,"cached":0,"filesInScope":10`, 0},
		{`,"checked":2,"cached":3,"filesInScope":10`, `,"checked":10,"cached":0,"filesInScope":10`, 1},
		{`,"placedPackages":{"checked":0,"cached":2}`, `,"placedPackages":{"checked":2,"cached":0}`, 0},
		{`,"placedPackages":{"checked":0,"cached":1}`, `,"placedPackages":{"checked":2,"cached":0}`, 1},
	} {
		if found := differences(answerOf(test, row.cached), answerOf(test, row.cold)); len(found) != row.want {
			test.Errorf("%s against %s: %q, want %d", row.cached, row.cold, found, row.want)
		}
	}
}

// TestASlowFileIsCountedAndNotCompared: the line that says a file is taking long by the clock is set aside, every other
// line on stderr is compared, and the words are ones cohere prints, so a rewording is noticed here.
func TestASlowFileIsCountedAndNotCompared(test *testing.T) {
	test.Parallel()
	const summary = `{"kind":"summary"}`
	slow, readError := readAnswer(".", 0, []byte(summary), []byte("cohere: /a/B.ts"+slowFileNotice+
		"30s, which no file should take.\nanother line\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	if slow.account.SlowFiles != 1 || len(slow.errorLines) != 1 || slow.errorLines[0] != "another line" {
		test.Errorf("%d slow files and the lines %q, want one, and the other line alone", slow.account.SlowFiles,
			slow.errorLines)
	}
	source, sourceError := os.ReadFile(filepath.Join("..", "..", "internal", "driver", "fix.go"))
	if sourceError != nil || !strings.Contains(string(source), slowFileNotice) {
		test.Errorf("internal/driver/fix.go doesn't print %q (%v)", slowFileNotice, sourceError)
	}
}

// TestAFieldOfAnotherShapeIsComparedWhole: a field this command knows, held in a shape it doesn't, is compared as it
// was printed and never dropped with the account.
func TestAFieldOfAnotherShapeIsComparedWhole(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ cached, cold string }{
		{`,"phases":"one"`, `,"phases":"other"`},
		{`,"builds":{"visited":1}`, `,"builds":{"visited":2}`},
		{`,"builds":[1]`, `,"builds":[2]`},
		{`,"swift":"one"`, `,"swift":"other"`},
	} {
		if len(differences(answerOf(test, row.cached), answerOf(test, row.cold))) != 1 {
			test.Errorf("%s against %s wasn't said to differ", row.cached, row.cold)
		}
	}
}
