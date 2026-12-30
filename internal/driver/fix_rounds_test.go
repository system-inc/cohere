package driver

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// errorStopHere ends a test's rounds where the test wants to look.
var errorStopHere = errors.New("stop here")

// sourceFilesOf is an empty source file of each of names.
func sourceFilesOf(names ...string) []*ast.SourceFile {
	files := make([]*ast.SourceFile, 0, len(names))
	for _, name := range names {
		files = append(files, parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: tspath.RootedFilePath(name), PathKey: tspath.PathKey(name),
		}, "", core.ScriptKindTS))
	}
	return files
}

// landed is a file ruleName's fix changed to text.
func landed(fileName string, text string, ruleName string) edit.FileResult {
	return edit.FileResult{
		FileName: fileName, Text: text, Changed: true, Converged: true, Passes: 1,
		Applied: []edit.Proposal{{RuleName: ruleName}},
	}
}

// The fix phase goes over the project until a round lands no fix, and no further than it must: once for a run that
// writes nothing or only formats, and FixRoundLimit times for rules that undo each other, whose files it names.
func TestFixesGoRoundUntilNoneLands(test *testing.T) {
	test.Parallel()
	formatted := edit.FileResult{FileName: "a.ts", Text: "formatted", Changed: true, Converged: true, Transformed: true}
	untouched := edit.FileResult{FileName: "a.ts", Text: "as it was", Converged: true}
	for _, testCase := range []struct {
		name  string
		write bool
		// rounds is what each round finds, the last one again for every round after it.
		rounds      [][]edit.FileResult
		wantRounds  int
		writtenLast int
		unsettled   []string
	}{
		{"nothing to do", true, [][]edit.FileResult{nil}, 1, 0, nil},
		{"only formatting", true, [][]edit.FileResult{{formatted}}, 1, 1, nil},
		{"a repair that didn't land", true, [][]edit.FileResult{{untouched}}, 1, 0, nil},
		{"a run that writes nothing", false, [][]edit.FileResult{{landed("a.ts", "1", "one")}}, 1, 1, nil},
		{"one fix", true, [][]edit.FileResult{{landed("a.ts", "1", "one")}, nil}, 2, 0, nil},
		{
			"a fix that uncovers another", true,
			[][]edit.FileResult{{landed("a.ts", "1", "one")}, {landed("a.ts", "2", "two")}, nil}, 3, 0, nil,
		},
		{
			"two rules that undo each other", true, [][]edit.FileResult{{landed("a.ts", "1", "one")}},
			FixRoundLimit, 1, []string{"a.ts"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			applied, rebuilt := 0, 0
			joined, _, settleError := settleFixes(
				fixedProgram{},
				testCase.write,
				func(_ fixedProgram, round int) (fixOutcome, error) {
					applied++
					if round != applied {
						test.Errorf("round %d was called round %d", applied, round)
					}
					return fixOutcome{results: testCase.rounds[min(round, len(testCase.rounds))-1]}, nil
				},
				func(over fixedProgram, _ int) (fixedProgram, error) { rebuilt++; return over, nil },
			)
			if settleError != nil {
				test.Fatal(settleError)
			}
			if applied != testCase.wantRounds || rebuilt != testCase.wantRounds-1 {
				test.Errorf("%d rounds and %d rebuilds, want %d and %d", applied, rebuilt, testCase.wantRounds,
					testCase.wantRounds-1)
			}
			if joined.writtenLast != testCase.writtenLast {
				test.Errorf("the last round wrote %d files, want %d", joined.writtenLast, testCase.writtenLast)
			}
			var unsettled []string
			for _, file := range joined.unsettled {
				unsettled = append(unsettled, file.FileName)
			}
			if !slices.Equal(unsettled, testCase.unsettled) {
				test.Errorf("still changing: %q, want %q", unsettled, testCase.unsettled)
			}
		})
	}
}

// A fix held in what a round only formatted is said by the walk of the round after, so there is one. Rounds that each
// leave such a hold end like any that don't settle.
func TestAFixHeldInFormattedTextIsWalkedOnceMore(test *testing.T) {
	test.Parallel()
	formatted := []edit.FileResult{{FileName: "a.ts", Text: "formatted", Changed: true, Transformed: true}}
	for name, testCase := range map[string]struct {
		write bool
		// old is how many rounds hold a fix in what they formatted.
		old, wantRounds, wantHeld, wantUnsettled int
	}{
		"a run that writes":         {true, 1, 2, 1, 0},
		"a run that writes nothing": {false, 1, 1, 0, 0},
		"rounds that never settle":  {true, FixRoundLimit, FixRoundLimit, 0, 1},
	} {
		applied := 0
		joined, _, settleError := settleFixes(fixedProgram{}, testCase.write,
			func(_ fixedProgram, round int) (fixOutcome, error) {
				applied++
				if round > testCase.old {
					return fixOutcome{held: []heldRepair{{fileName: "a.ts"}}}, nil
				}
				return fixOutcome{results: formatted, hasOldHolds: true}, nil
			},
			func(over fixedProgram, _ int) (fixedProgram, error) { return over, nil })
		if settleError != nil || applied != testCase.wantRounds || len(joined.held) != testCase.wantHeld ||
			len(joined.unsettled) != testCase.wantUnsettled {
			test.Errorf("%s: %v after %d rounds, %d held and %d unsettled, want %+v", name, settleError, applied,
				len(joined.held), len(joined.unsettled), testCase)
		}
	}
}

// A program no guard checked is walked whole after a fix, since that walk is what type-checks it, and walking part
// of it would leave the rest unchecked.
func TestARoundOverAnUncheckedProgramWalksItWhole(test *testing.T) {
	test.Parallel()
	files := sourceFilesOf("/a.ts", "/b.ts")
	rounds := 0
	_, _, settleError := settleFixes(fixedProgram{files: files}, true,
		func(over fixedProgram, round int) (fixOutcome, error) {
			rounds = round
			if walked := len(over.toWalk()); walked != len(files) {
				test.Errorf("round %d walks %d files, want all %d", round, walked, len(files))
			}
			if round > 1 {
				return fixOutcome{}, nil
			}
			return fixOutcome{results: []edit.FileResult{landed(filepath.Clean("/a.ts"), "1", "one")}}, nil
		},
		func(fixedProgram, int) (fixedProgram, error) {
			return fixedProgram{files: files, guard: &typeGuard{}}, nil
		})
	if settleError != nil {
		test.Fatal(settleError)
	}
	if rounds != 2 {
		test.Errorf("%d rounds, want 2", rounds)
	}
}

// What the rounds did adds up by file, and what is left to say is the last round's.
func TestTheRoundsAreJoinedByFile(test *testing.T) {
	test.Parallel()
	rounds := []fixOutcome{
		{
			results:  []edit.FileResult{landed("a.ts", "a1", "one"), landed("c.ts", "c1", "one")},
			failures: map[string]error{"gone.css": errors.New("gone"), "b.ts": errors.New("busy")},
			held:     []heldRepair{{fileName: "a.ts"}},
			crashes:  []runCrash{{Path: "a.ts", Rule: "one"}, {Path: "c.ts", Rule: "one", Fixing: true}},
		},
		{results: []edit.FileResult{landed("b.ts", "b2", "two"), landed("c.ts", "c2", "two")}},
		{
			results: []edit.FileResult{{FileName: "a.ts", Text: "a1", Converged: true}},
			held:    []heldRepair{{fileName: "b.ts"}},
			crashes: []runCrash{{Path: "b.ts", Rule: "two"}},
		},
	}
	joined, _, settleError := settleFixes(fixedProgram{}, true,
		func(_ fixedProgram, round int) (fixOutcome, error) { return rounds[round-1], nil },
		func(over fixedProgram, _ int) (fixedProgram, error) { return over, nil })
	if settleError != nil {
		test.Fatal(settleError)
	}
	texts := map[string]string{}
	for _, result := range joined.results {
		texts[result.FileName] = result.Text
	}
	if len(joined.results) != 3 || texts["a.ts"] != "a1" || texts["b.ts"] != "b2" || texts["c.ts"] != "c2" {
		test.Errorf("the files hold %v, want a1, b2 and c2", texts)
	}
	summary := edit.Summarize(joined.results)
	if summary.FilesChanged != 3 || summary.FixesApplied != 4 {
		test.Errorf("%d files changed by %d fixes, want 3 by 4", summary.FilesChanged, summary.FixesApplied)
	}
	if len(joined.held) != 1 || joined.held[0].fileName != "b.ts" {
		test.Errorf("held %v, want the last round's: b.ts", joined.held)
	}
	if len(joined.crashes) != 2 || joined.crashes[0].Path != "b.ts" || joined.crashes[1].Path != "c.ts" {
		test.Errorf("crashed %v, want the last round's, b.ts, and the first's while fixing, c.ts", joined.crashes)
	}
	// b.ts was written on the second round, and nothing asked about gone.css again.
	if len(joined.failures) != 1 || joined.failures["gone.css"] == nil {
		test.Errorf("failed %v, want gone.css alone", joined.failures)
	}
}

// A repair of a file no round could write is counted once, however many rounds asked for it.
func TestARepairNoRoundCouldWriteIsCountedOnce(test *testing.T) {
	test.Parallel()
	unwritten := landed("a.ts", "1", "one")
	unwritten.Changed, unwritten.NotWritten = false, "/elsewhere/a.ts"
	if joined := unwritten.Then(unwritten).Then(unwritten); len(joined.Applied) != 1 {
		test.Errorf("%d repairs, want 1", len(joined.Applied))
	}
}

// A guard takes the check a guard before it made of the very program it is over, from the round before or, when that
// one wrote nothing, from the one before that. Without it every round would walk the whole project to check it again. A
// check of another program, or of one the disk doesn't hold, is never taken.
func TestAGuardStandsOnTheCheckMadeBeforeIt(test *testing.T) {
	test.Parallel()
	graph := &program.Graph{}
	made := &guardedProgram{graph: graph}
	kept := &typeGuard{checked: made, kept: true}
	second := &typeGuard{graph: graph}
	second.standOn(kept)
	third := &typeGuard{graph: graph}
	third.standOn(second)
	if second.standing != made || third.standing != made {
		test.Errorf("the next two guards stand on %v and %v, want the check made before them", second.standing,
			third.standing)
	}
	elsewhere := &typeGuard{graph: &program.Graph{}}
	elsewhere.standOn(kept)
	farther := &typeGuard{graph: &program.Graph{}}
	farther.standOn(second)
	unwritten := &typeGuard{graph: graph}
	unwritten.standOn(&typeGuard{checked: made})
	if elsewhere.stands() || farther.stands() || unwritten.stands() {
		test.Error("a guard stands on a check of another program, or of one the disk doesn't hold")
	}
}

// What a round held in a file with no finding to name it stands for the rest of the run, as its other holds do, and a
// round that held the file again says so for its own reason.
func TestAnUnnamedHoldStandsWithTheOthers(test *testing.T) {
	test.Parallel()
	first := &typeGuard{unnamed: []unnamedHold{{fileName: "b.ts", reason: "first"}}}
	second := &typeGuard{}
	second.standOn(first)
	second.unnamed = []unnamedHold{{fileName: "a.ts", reason: "second"}}
	third := &typeGuard{}
	third.standOn(second)
	names := func() string {
		var held []string
		for _, hold := range third.unnamedHolds() {
			held = append(held, hold.fileName+" "+hold.reason)
		}
		return strings.Join(held, ", ")
	}
	if got := names(); got != "a.ts second, b.ts first" {
		test.Errorf("after two rounds, %q stands", got)
	}
	third.unnamed = []unnamedHold{{fileName: "a.ts", reason: "third"}}
	if got := names(); got != "a.ts third, b.ts first" {
		test.Errorf("held again in one file, %q stands", got)
	}
}

// A round that can't be made stops the run with why, whichever half of it failed.
func TestARoundThatFailsStopsTheRun(test *testing.T) {
	test.Parallel()
	broke := errors.New("it broke")
	fixes := func(fixedProgram, int) (fixOutcome, error) {
		return fixOutcome{results: []edit.FileResult{landed("a.ts", "1", "one")}}, nil
	}
	stopped, _, laterError := settleFixes(fixedProgram{}, true,
		func(over fixedProgram, round int) (fixOutcome, error) {
			done, _ := fixes(over, round) // Ignored: fixes never fails.
			done.crashes = []runCrash{{Path: "a.ts", Rule: strconv.Itoa(round)}}
			if round > 1 {
				return fixOutcome{crashes: done.crashes}, broke
			}
			return done, nil
		},
		func(over fixedProgram, _ int) (fixedProgram, error) { return over, nil })
	if !errors.Is(laterError, broke) || len(stopped.results) != 1 {
		test.Errorf("a second round ended with %v and %d files, want why and the first round's file", laterError,
			len(stopped.results))
	}
	if len(stopped.crashes) != 2 || stopped.crashes[0].Rule != "2" {
		test.Errorf("the run that stopped names the crashes %v, want both rounds'", stopped.crashes)
	}
	_, _, applyError := settleFixes(fixedProgram{}, true,
		func(fixedProgram, int) (fixOutcome, error) { return fixOutcome{}, broke },
		func(over fixedProgram, _ int) (fixedProgram, error) { return over, nil })
	_, _, againError := settleFixes(fixedProgram{}, true, fixes,
		func(fixedProgram, int) (fixedProgram, error) { return fixedProgram{}, broke })
	if !errors.Is(applyError, broke) || !errors.Is(againError, broke) {
		test.Errorf("the run ended with %v and %v, want both to say it broke", applyError, againError)
	}
}

// A round after one that landed a fix walks only the files it landed in, and none that was only formatted. Everything
// is walked again once such a round lands nothing, so a fix uncovered in another file lands too. What is held in a file
// no later round walked is kept, and what crashed there.
func TestARoundAfterAFixWalksWhatItWrote(test *testing.T) {
	test.Parallel()
	files := sourceFilesOf("/a.ts", "/b.ts", "/c.ts")
	holds := func(fileName string) []heldRepair { return []heldRepair{{fileName: fileName}} }
	// Each round's crashes are in the files it holds a fix in, so the two are kept and dropped together.
	crashesIn := func(held []heldRepair) []runCrash {
		var crashes []runCrash
		for _, repair := range held {
			crashes = append(crashes, runCrash{Path: repair.fileName, Rule: "one"})
		}
		return crashes
	}
	sorted := func(crashes []runCrash) []string {
		var names []string
		for _, crash := range crashes {
			names = append(names, crash.Path)
		}
		slices.Sort(names)
		return names
	}
	first, second := filepath.Clean("/a.ts"), filepath.Clean("/b.ts")
	rounds := []struct {
		walks string
		comes fixOutcome
		held  string
	}{
		{
			"/a.ts /b.ts /c.ts",
			fixOutcome{
				results: []edit.FileResult{
					landed(first, "1", "one"), {FileName: second, Changed: true, Transformed: true},
				},
				held: holds("/c.ts"),
			},
			"/c.ts",
		},
		{
			"/a.ts",
			fixOutcome{results: []edit.FileResult{landed(first, "2", "two")}, held: holds("/a.ts")}, "/c.ts /a.ts",
		},
		{"/a.ts", fixOutcome{}, "/c.ts"},
		{"/a.ts /b.ts /c.ts", fixOutcome{results: []edit.FileResult{landed(second, "1", "one")}}, ""},
		{"/b.ts", fixOutcome{}, ""},
		{"/a.ts /b.ts /c.ts", fixOutcome{held: holds("/b.ts")}, "/b.ts"},
	}
	for last := range rounds {
		walked := 0
		joined, _, settleError := settleFixes(fixedProgram{files: files}, true,
			func(over fixedProgram, round int) (fixOutcome, error) {
				if round > last+1 {
					return fixOutcome{}, errorStopHere
				}
				var names []string
				for _, sourceFile := range over.toWalk() {
					names = append(names, sourceFile.FileName().AsString())
				}
				if walks := strings.Join(names, " "); walks != rounds[round-1].walks {
					test.Errorf("round %d walks %s, want %s", round, walks, rounds[round-1].walks)
				}
				walked = round
				comes := rounds[round-1].comes
				comes.crashes = crashesIn(comes.held)
				return comes, nil
			},
			func(fixedProgram, int) (fixedProgram, error) {
				return fixedProgram{files: files, guard: &typeGuard{standing: &guardedProgram{}}}, nil
			})
		if last == len(rounds)-1 && settleError != nil || settleError != nil && !errors.Is(settleError, errorStopHere) {
			test.Fatal(settleError)
		}
		if walked != last+1 {
			test.Errorf("%d rounds, want %d", walked, last+1)
		}
		var held []string
		for _, repair := range joined.held {
			held = append(held, repair.fileName)
		}
		if got := strings.Join(held, " "); got != rounds[last].held {
			test.Errorf("after round %d, held in %q, want %q", last+1, got, rounds[last].held)
		}
		if got, want := sorted(joined.crashes), sorted(crashesIn(joined.held)); !slices.Equal(got, want) {
			test.Errorf("after round %d, crashed in %q, want %q", last+1, got, want)
		}
	}
}
