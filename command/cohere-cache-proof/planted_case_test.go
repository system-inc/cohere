package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"
)

// TestEveryPlantedCaseReads: every case the command carries is one it can lay.
func TestEveryPlantedCaseReads(test *testing.T) {
	test.Parallel()
	cases, readError := readPlantedCases()
	if readError != nil {
		test.Fatal(readError)
	}
	if len(cases) == 0 {
		test.Fatal("the command carries no planted case")
	}
	for _, each := range cases {
		root := test.TempDir()
		if layError := each.layBefore(root); layError != nil {
			test.Errorf("%s before its edit: %v", each.name, layError)
			continue
		}
		if layError := each.layEdited(root); layError != nil {
			test.Errorf("%s after its edits: %v", each.name, layError)
		}
	}
}

// TestEarlierEditsAreMadeInOrder: the earlier edits are laid one after another, each over the last, and the planted one
// over them all.
func TestEarlierEditsAreMadeInOrder(test *testing.T) {
	test.Parallel()
	planted, readError := readPlantedCase("case", []byte("About it.\n-- before/A.ts --\nbefore\n"+
		"-- earlier-2/A.ts --\nsecond\n-- earlier-1/A.ts --\nfirst\n-- earlier-1/B.ts --\nfirst\n"+
		"-- after/A.ts --\nafter\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	root := test.TempDir()
	for _, row := range []struct {
		lay    func() error
		first  string
		second string
	}{
		{func() error { return planted.layEarlier(root, 0) }, "before\n", ""},
		{func() error { return planted.layEarlier(root, 1) }, "first\n", "first\n"},
		{func() error { return planted.layEarlier(root, 2) }, "second\n", "first\n"},
		{func() error { return planted.layEdited(root) }, "after\n", "first\n"},
	} {
		if layError := row.lay(); layError != nil {
			test.Fatal(layError)
		}
		for name, want := range map[string]string{"A.ts": row.first, "B.ts": row.second} {
			held, readError := os.ReadFile(filepath.Join(root, name))
			if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
				test.Fatal(readError)
			}
			if string(held) != want {
				test.Errorf("%s holds %q, want %q", name, held, want)
			}
		}
	}
}

// TestAPlantedCaseThatSaysLessThanItSeemsIsRefused: a setting misspelled, no edit, or no words.
func TestAPlantedCaseThatSaysLessThanItSeemsIsRefused(test *testing.T) {
	test.Parallel()
	for contents, want := range map[string]string{
		"About it.\nstil: a control\n-- after/A.ts --\n":                      `the setting "stil"`,
		"About it.\nopen: #a on bare\n-- after/A.ts --\n":                     "needs open and shows together",
		"About it.\nshows: exit code\n-- after/A.ts --\n":                     "needs open and shows together",
		"About it.\nopen: #a\n-- after/A.ts --\n":                             "needs the road it is so on",
		"About it.\nopen: #a on mars\n-- after/A.ts --\n":                     "needs the road it is so on",
		"About it.\nempty: why on bare, sometimes\n-- after/A.ts --\n":        "needs the road it is so on",
		"About it.\ntypes: many\n-- after/A.ts --\n":                          "a count of files",
		"About it.\n-- before/Cohere.ts --\nruntimes: {}\n-- after/A.ts --\n": "has a runtime and needs types",
		"About it.\nempty: why\n-- after/A.ts --\n":                           "needs the road it is so on",
		"About it.\nempty: on bare\n-- after/A.ts --\n":                       "needs the road it is so on",
		"About it.\n-- before/A.ts --\n":                                      "plants no edit",
		"-- after/A.ts --\n":                                                  "says nothing",
		"About it.\nmoved: B.ts\n-- after/A.ts --\n":                          "an earlier edit moves",
		"About it.\nmoved: C\n-- earlier-1/A --\n-- after/A --\n":             "an earlier edit moves",
		"About it.\n-- later/A.ts --\n":                                       "no before/, earlier-1/, after/ or removed/",
		"About it.\n-- after/../A.ts --\n":                                    "no before/, earlier-1/, after/ or removed/",
		"About it.\n-- earlier-1/A.ts --\n":                                   "plants no edit",
		"About it.\n-- earlier-2/A.ts --\n-- after/A.ts --\n":                 "none is earlier-1/",
	} {
		_, readError := readPlantedCase("case", []byte(contents))
		if readError == nil || !strings.Contains(readError.Error(), want) {
			test.Errorf("%q: %v, want %q", contents, readError, want)
		}
	}
}

// TestACaseIsHeldToWhatItSaysOfItself: an edit that moves no cold answer proves nothing unless the case is a control,
// a control's must move none, and a hole marked open fails once it closes. Each of those is the case's own fault, and a
// cached run that differs is never called one.
func TestACaseIsHeldToWhatItSaysOfItself(test *testing.T) {
	test.Parallel()
	const known = `cold only: {"kind":"finding","rule":"SA1019","path":"/work/a.go","line":7}`
	shows := []string{"exit code: cached 0, cold 1", "cold only: finding SA1019 a.go:7", `summary "" verdict`}
	shown := []string{"exit code: cached 0, cold 1", secondRun + known,
		`summary "" verdict: cached "pass", cold "fail"`}
	for _, row := range []struct {
		name string
		held plantedCase
		made step
		want outcome
	}{
		{"an edit that moves the answer, agreed on", plantedCase{}, step{Outcome: outcomeAgrees, ColdMoved: true},
			outcomeAgrees},
		{"an edit that moves nothing", plantedCase{}, step{Outcome: outcomeAgrees}, outcomeMisstated},
		{"an edit that moves nothing, explained", plantedCase{}, step{Outcome: outcomeExplained}, outcomeMisstated},
		{"an edit that moves nothing, and a stale answer", plantedCase{}, step{Outcome: outcomeDiffers},
			outcomeDiffers},
		{"a cold run explains it", plantedCase{}, step{Outcome: outcomeExplained, ColdMoved: true}, outcomeExplained},
		{"a cold run explains it, where none may", plantedCase{steady: "one answer"},
			step{Outcome: outcomeExplained, ColdMoved: true}, outcomeDiffers},
		{"it agrees, where no cold run may explain", plantedCase{steady: "one answer"},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeAgrees},
		{"a control", plantedCase{still: "a comment"}, step{Outcome: outcomeAgrees}, outcomeAgrees},
		{"a control that moves the answer", plantedCase{still: "a comment"},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeMisstated},
		{"a control that moves the answer, and a stale one", plantedCase{still: "a comment"},
			step{Outcome: outcomeDiffers, ColdMoved: true}, outcomeDiffers},
		{"an open hole that shows", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: shown}, outcomeOpen},
		{"another finding behind an open hole", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: append(slices.Clone(shown),
				`cold only: {"kind":"finding","rule":"SA1019","path":"/work/b.go","line":7}`)}, outcomeDiffers},
		{"a summary's field behind an open hole", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: append(slices.Clone(shown),
				`summary "" gaps: cached 1, cold 0`)}, outcomeDiffers},
		{"an exit code behind an open hole", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows[1:]},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: shown}, outcomeDiffers},
		{"an open hole that closed", plantedCase{open: map[string]string{roadBare: "#a"}},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeMisstated},
		{"a hole that shows sometimes, agreed on", plantedCase{open: map[string]string{roadBare: "#a"},
			sometimes: map[string]bool{roadBare: true}}, step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeAgrees},
		{"a hole that shows sometimes, showing", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows,
			sometimes: map[string]bool{roadBare: true}},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: shown}, outcomeOpen},
		{"a hole open on another road, agreed on here", plantedCase{open: map[string]string{roadInstalled: "#a"}},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeAgrees},
		{"a hole open on another road, showing here", plantedCase{open: map[string]string{roadInstalled: "#a"}},
			step{Outcome: outcomeDiffers, ColdMoved: true}, outcomeDiffers},
	} {
		row.held.judge(&row.made, road{name: roadBare})
		if row.made.Outcome != row.want {
			test.Errorf("%s: %s, want %s", row.name, row.made.Outcome, row.want)
		}
		if row.want == outcomeMisstated && row.made.Explanation == "" {
			test.Errorf("%s is misstated and doesn't say how", row.name)
		}
	}
}

// TestACaseThatTestedNoCacheIsEmpty: a case tests a cache when it held every answer but the unrelated edit's before the
// planted one. One that says why it can't is spared, on the road it names alone, and one that differs was answered from
// a cache whatever its counts say.
func TestACaseThatTestedNoCacheIsEmpty(test *testing.T) {
	test.Parallel()
	whole := account{FilesInScope: 9, ReplayedWhole: true, LintReached: true}
	linted := account{FilesInScope: 9, TypesReplayed: 8, FilesReplayed: 8, LintReached: true}
	stopped := account{FilesInScope: 9, TypesReplayed: 8}
	unlinted := account{FilesInScope: 9, TypesReplayed: 3}
	waiting := account{FilesInScope: 9, TypesReplayed: 8, FilesReplayed: 7, LintReached: true}
	marked := map[string]string{roadBare: "it can't"}
	source, stylesheet := txtar.File{Name: "earlier-1/A.ts"}, txtar.File{Name: "earlier-1/a.css"}
	twoSources := []txtar.File{source, {Name: "earlier-1/B.ts"}, {Name: "after/A.ts"}}
	lastOfTwo := append(slices.Clone(twoSources), txtar.File{Name: "earlier-2/A.ts"})
	for _, row := range []struct {
		name          string
		held          plantedCase
		before, after account
		made, want    outcome
	}{
		{"each file but one was answered", plantedCase{}, linted, linted, outcomeAgrees, outcomeAgrees},
		{"a type error stopped both runs", plantedCase{}, stopped, unlinted, outcomeAgrees, outcomeAgrees},
		{"a file with a fix waiting is never kept", plantedCase{}, waiting, linted, outcomeAgrees, outcomeEmpty},
		{"one is never kept, and a type error is what moved", plantedCase{}, waiting, unlinted, outcomeAgrees,
			outcomeAgrees},
		{"a file's types weren't kept", plantedCase{}, account{FilesInScope: 9, TypesReplayed: 7}, unlinted,
			outcomeAgrees, outcomeEmpty},
		{"a runtime's cache held too few beside a whole one", plantedCase{types: 12},
			account{FilesInScope: 9, TypesReplayed: 11}, unlinted, outcomeAgrees, outcomeEmpty},
		{"a runtime's cache held its own too", plantedCase{types: 12}, account{FilesInScope: 9, TypesReplayed: 12},
			unlinted, outcomeAgrees, outcomeAgrees},
		{"everything was checked again after the edit", plantedCase{}, linted,
			account{FilesInScope: 9, LintReached: true}, outcomeAgrees, outcomeAgrees},
		{"an explained step that tested nothing", plantedCase{}, account{FilesInScope: 9}, linted, outcomeExplained,
			outcomeEmpty},
		{"a type error stopped the run before the edit alone", plantedCase{}, stopped, linted, outcomeAgrees,
			outcomeAgrees},
		{"a Go run answered whole", plantedCase{language: "Go"}, whole, linted, outcomeAgrees, outcomeAgrees},
		{"a Go run whose every package was answered", plantedCase{language: "Go"},
			account{FilesInScope: 9, FilesReplayed: 9, LintReached: true}, linted, outcomeAgrees, outcomeAgrees},
		{"a Go run answered in part", plantedCase{language: "Go"}, linted, linted, outcomeAgrees, outcomeEmpty},
		{"two files edited just before", plantedCase{earlier: 1, files: twoSources},
			account{FilesInScope: 9, TypesReplayed: 7, FilesReplayed: 7, LintReached: true}, linted, outcomeAgrees,
			outcomeAgrees},
		{"an Adamic file edited beside another",
			plantedCase{earlier: 1, files: []txtar.File{source, {Name: "earlier-1/B.a"}}},
			account{FilesInScope: 9, TypesReplayed: 7, FilesReplayed: 7, LintReached: true}, linted, outcomeAgrees,
			outcomeAgrees},
		{"two files edited, and one just before", plantedCase{earlier: 2, files: lastOfTwo}, waiting, linted,
			outcomeAgrees, outcomeEmpty},
		{"a file the earlier edit moved, said",
			plantedCase{earlier: 1, files: []txtar.File{source}, moved: []string{"B.ts"}},
			account{FilesInScope: 9, TypesReplayed: 7, FilesReplayed: 8, LintReached: true}, linted, outcomeAgrees,
			outcomeAgrees},
		{"another file's types weren't kept beside it",
			plantedCase{earlier: 1, files: []txtar.File{source}, moved: []string{"B.ts"}},
			account{FilesInScope: 9, TypesReplayed: 6, FilesReplayed: 8, LintReached: true}, linted, outcomeAgrees,
			outcomeEmpty},
		{"a moved file's finding wasn't kept",
			plantedCase{earlier: 1, files: []txtar.File{source}, moved: []string{"B.ts"}},
			account{FilesInScope: 9, TypesReplayed: 7, FilesReplayed: 7, LintReached: true}, linted, outcomeAgrees,
			outcomeEmpty},
		{"a file said to move that didn't",
			plantedCase{earlier: 1, files: []txtar.File{source}, moved: []string{"B.ts"}},
			account{FilesInScope: 9, TypesReplayed: 8, FilesReplayed: 8, LintReached: true}, linted, outcomeAgrees,
			outcomeEmpty},
		{"a stylesheet moved a finding, unsaid", plantedCase{earlier: 1, files: []txtar.File{source, stylesheet}},
			waiting, linted, outcomeAgrees, outcomeEmpty},
		{"a stale answer", plantedCase{}, account{FilesInScope: 9}, account{}, outcomeDiffers, outcomeDiffers},
		{"a known hole", plantedCase{}, account{FilesInScope: 9}, account{}, outcomeOpen, outcomeOpen},
		{"an empty case that says why", plantedCase{empty: marked}, account{FilesInScope: 9}, linted, outcomeAgrees,
			outcomeSpared},
		{"one that says why of another road", plantedCase{empty: map[string]string{roadInstalled: "it can't"}},
			account{FilesInScope: 9}, linted, outcomeAgrees, outcomeEmpty},
		{"one that says why and isn't empty", plantedCase{empty: marked}, linted, linted, outcomeAgrees,
			outcomeMisstated},
	} {
		made := step{Outcome: row.made, Account: row.after}
		row.held.judgeEmpty(&made, road{name: roadBare}, row.before)
		if made.Outcome != row.want {
			test.Errorf("%s: %s (%s), want %s", row.name, made.Outcome, made.Explanation, row.want)
		}
		if (made.Outcome == outcomeEmpty || made.Outcome == outcomeSpared) && made.Explanation == "" {
			test.Errorf("%s is %s and doesn't say why", row.name, made.Outcome)
		}
	}
	oneChecker := road{name: roadOneChecker, cold: coldKind{singleThreaded: true}}
	for name, language := range map[string]string{"TypeScript keeps no finding there": "", "Go does": "Go"} {
		made := step{Outcome: outcomeAgrees, Account: linted}
		plantedCase{language: language}.judgeEmpty(&made, oneChecker, waiting)
		if isEmpty := made.Outcome == outcomeEmpty; isEmpty != (language == "Go") {
			test.Errorf("on one checker, where %s: %s (%s)", name, made.Outcome, made.Explanation)
		}
	}
}

// TestAFileThatHoldsItsContentsIsLeftAlone: putting a project back moves the time of no file that didn't change, since
// a moved time makes cohere look again, and a cache that never noticed the planted edit would go unseen.
func TestAFileThatHoldsItsContentsIsLeftAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	planted := plantedCase{files: []txtar.File{{Name: "before/A.ts", Data: []byte("held\n")}}}
	if layError := planted.layBefore(root); layError != nil {
		test.Fatal(layError)
	}
	place, long := filepath.Join(root, "A.ts"), time.Unix(1, 0)
	if timesError := os.Chtimes(place, long, long); timesError != nil {
		test.Fatal(timesError)
	}
	if layError := planted.layBefore(root); layError != nil {
		test.Fatal(layError)
	}
	if held, statError := os.Stat(place); statError != nil || !held.ModTime().Equal(long) {
		test.Errorf("an unchanged file was written again: %v (%v)", held.ModTime(), statError)
	}
}

// TestACaseIsEmptyByTheRunJustBeforeItsEdit: a cache that held every answer before an earlier edit and lost them to it
// has nothing for the planted one to make stale.
func TestACaseIsEmptyByTheRunJustBeforeItsEdit(test *testing.T) {
	test.Parallel()
	planted, readError := readPlantedCase("case", []byte("About it.\n-- before/answer.ts --\nclean\n"+
		"-- earlier-1/answer.ts --\nwaiting\n-- after/answer.ts --\nbroken\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	for behavior, want := range map[string]outcome{standInHonest: outcomeAgrees, standInUnkept: outcomeEmpty} {
		steps, runError := runPlanted(options{cohere: standInCohere(test, behavior), work: test.TempDir()}, planted,
			io.Discard, io.Discard)
		if runError != nil || len(steps) != 1 || steps[0].Outcome != want {
			test.Errorf("%s: the steps are %+v (%v), want one that is %s", behavior, steps, runError, want)
		}
	}
}

// TestACaseMayTakeNoColdRunForAnExcuse: a cached answer that a cold run on another number of checkers gives too is
// explained, unless the case says no run may give it.
func TestACaseMayTakeNoColdRunForAnExcuse(test *testing.T) {
	test.Parallel()
	for setting, want := range map[string]outcome{"": outcomeExplained, "steady: one answer\n": outcomeDiffers} {
		planted, readError := readPlantedCase("case", []byte("About it.\n"+setting+
			"-- before/answer.ts --\nclean\n-- after/answer.ts --\nbroken\n"))
		if readError != nil {
			test.Fatal(readError)
		}
		given := options{cohere: standInCohere(test, standInOrdered), work: test.TempDir()}
		steps, runError := runPlanted(given, planted, io.Discard, io.Discard)
		if runError != nil || len(steps) != 1 || steps[0].Outcome != want {
			test.Errorf("%q: the steps are %+v (%v), want one that is %s", setting, steps, runError, want)
		}
	}
}

// TestACheckSaysWhatTheCacheHeldForTheFixAfterIt: a run that writes counts the files of the text it leaves, so after a
// check it can say it replayed none of the ones it took its fixes from. The road that checks first is asked by its
// check, and the bare road, which has none, by its bare run.
func TestACheckSaysWhatTheCacheHeldForTheFixAfterIt(test *testing.T) {
	test.Parallel()
	planted, readError := readPlantedCase("case",
		[]byte("About it.\n-- before/answer.ts --\nclean\n-- after/answer.ts --\nnot clean\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	for behavior, want := range map[string]map[string]outcome{
		standInRecounting:    {roadBare: outcomeAgrees, roadCheckThenFix: outcomeAgrees},
		standInUncachedCheck: {roadBare: outcomeAgrees, roadCheckThenFix: outcomeEmpty},
	} {
		steps, runError := runPlanted(options{cohere: standInCohere(test, behavior), bare: true, work: test.TempDir()},
			planted, io.Discard, io.Discard)
		if runError != nil {
			test.Fatal(runError)
		}
		for _, each := range steps {
			if made, isAsked := want[each.Road]; isAsked && each.Outcome != made {
				test.Errorf("%s, %s: %s (%s), want %s", behavior, each.Road, each.Outcome, each.Explanation, made)
			}
		}
	}
}

// TestAHoleThatComesAndGoesIsLookedForAgain: a case whose hole shows now and then on every road it names passes when it
// shows, is run again when it doesn't, and fails once it has been missed in every run. A hole marked as always showing
// on a road is judged by its first run, and one on a road that isn't run is not looked for.
func TestAHoleThatComesAndGoesIsLookedForAgain(test *testing.T) {
	test.Parallel()
	const edited = "shows: exit code: cached 0, cold 1\nshows: cold only: finding stand-in answer.ts:0\n" +
		"shows: summary \"\" verdict\n-- before/answer.ts --\nclean\n-- after/answer.ts --\nbroken\n"
	for _, row := range []struct {
		name, behavior, road string
		steps                int
		want                 outcome
	}{
		{"it shows at once", standInStale, "installed, sometimes", 1, outcomeOpen},
		{"it shows the third time", standInThirdStale, "installed, sometimes", 3, outcomeOpen},
		{"it never shows", standInHonest, "installed, sometimes", showingRuns + 1, outcomeMisstated},
		{"its road isn't run", standInHonest, "bare, sometimes", 1, outcomeAgrees},
		{"it always showed, and doesn't", standInHonest, "installed", 1, outcomeMisstated},
	} {
		planted, readError := readPlantedCase("case", []byte("About it.\nopen: #a on "+row.road+"\n"+edited))
		if readError != nil {
			test.Fatal(readError)
		}
		var shown strings.Builder
		steps, runError := runUntilShown(options{cohere: standInCohere(test, row.behavior), work: test.TempDir()},
			planted, io.Discard, &shown)
		if runError != nil || len(steps) != row.steps || steps[len(steps)-1].Outcome != row.want {
			test.Errorf("%s: %d steps ending %s (%v), want %d ending %s:\n%s", row.name, len(steps),
				steps[len(steps)-1].Outcome, runError, row.steps, row.want, shown.String())
		}
	}
}

// TestARoadThatWritesHasAProjectOfItsOwn: a bare run rewrites files and they are put back, which moves their times, so
// it never runs in the project the roads that only read replay whole over.
func TestARoadThatWritesHasAProjectOfItsOwn(test *testing.T) {
	test.Parallel()
	planted, readError := readPlantedCase("case",
		[]byte("About it.\n-- before/answer.ts --\nclean\n-- after/answer.ts --\nnot clean\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	work := test.TempDir()
	steps, runError := runPlanted(options{cohere: standInCohere(test, standInHonest), bare: true, work: work}, planted,
		io.Discard, io.Discard)
	if runError != nil {
		test.Fatal(runError)
	}
	for index, want := range []struct{ road, folder string }{{roadInstalled, "reading"}, {roadBare, "writing"},
		{roadCheckThenFix, "writing"}} {
		if len(steps) != 3 || steps[index].Road != want.road || steps[index].Outcome != outcomeAgrees {
			test.Fatalf("the steps are %+v, want one that agrees on each of the three roads", steps)
		}
		place := filepath.Join(work, "planted", "case", want.folder, "project", "answer.ts")
		if held, heldError := os.ReadFile(place); heldError != nil || string(held) != "not clean\n" {
			test.Errorf("the %s road's own project holds %q (%v), want the case after its edit",
				want.road, held, heldError)
		}
	}
}
