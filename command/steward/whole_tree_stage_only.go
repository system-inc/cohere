package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/system-inc/steward-go/source/gotest"
)

// wholeTreeOnlyBox names who ran a run of the due whole tree readers alone, in what its verdict and its refusals say:
// the machine that runs the stage, whichever that is.
const wholeTreeOnlyBox = "this machine"

// testExecEndInScript is the descriptor test-exec's end lands at in the run of the due readers alone, past the few a
// tool opens of its own and apart from the go-test verb's (goTestEndInScript).
const testExecEndInScript = 8

// sharedBoxTestsKept is where sharedBoxRunnerVariablesBlock lists the variables its tests start with
// (sharedBoxTestsVariables).
const sharedBoxTestsKept = `case " ` + sharedBoxTestsVariables + ` ${`

// withTestExecKept is script with testExecFdVariable kept among the variables its tests start with
// (sharedBoxRunnerVariablesBlock), so go test hands it to each reader's wrapper, whose exec prefix, the runner's
// test-exec, reads it, or why it can't be: a script that lists the kept variables other than once. go test starts
// the wrapper with every descriptor it was started with that isn't close-on-exec, as the script and the shell before
// it do, and the script keeps the end open for the readers' go tests (withTestExecLent), so the end the variable names
// is open there too.
func withTestExecKept(script string) (string, error) {
	if count := strings.Count(script, sharedBoxTestsKept); count != 1 {
		return "", fmt.Errorf("the script lists the variables its tests keep %d times, not once", count)
	}
	return strings.Replace(script, sharedBoxTestsKept, `case " `+sharedBoxTestsVariables+" "+testExecFdVariable+
		` ${`, 1), nil
}

// testExecLent is what withTestExecLent replaces in the script of the due readers' run alone behind test-exec, each
// from with to, each standing there once. Every go the script starts closes test-exec's end (sharedBoxPinnedGo), but
// the readers' two go tests, plain and -race, whose wrappers run test-exec, which start the pinned go by its path so it
// holds the end, while the filter each one's output runs through closes it. Once the readers' jobs have started the
// script closes the end itself, so nothing it starts after holds it.
func testExecLent() []struct{ from, to string } {
	closed := " " + strconv.Itoa(testExecEndInScript) + "<&-"
	lent := func(line string, job string) struct{ from, to string } {
		return struct{ from, to string }{
			from: line + " | besideFiltered " + job + " || failed=1",
			to: `"$goroot/bin/go"` + strings.TrimPrefix(line, "go") + " | besideFiltered " + job + closed +
				" || failed=1",
		}
	}
	return []struct{ from, to string }{
		{from: sharedBoxPinnedGo, to: `go() { "$goroot/bin/go" "$@"` + closed + `; }`},
		lent(wholeTreeTestLine, "whole-tree"),
		lent(wholeTreeRaceTestLine, "whole-tree-race"),
		{from: "  wholeTreeRaceJob=1\nfi\n", to: "  wholeTreeRaceJob=1\nfi\n# test-exec's end, lent to the readers' " +
			"go tests alone, is closed for all that follows.\nexec" + closed + "\n"},
	}
}

// withTestExecLent is script, the due readers' run alone behind test-exec, with test-exec's end lent to the readers'
// go tests alone (testExecLent), or why it can't be: a script holding any part it replaces other than once. bash 3.2
// can't mark a descriptor close-on-exec, so the end is closed command by command, as the go-test verb's is
// (goTestVerbBlock): every go, the readers' output filters and all the script starts once their jobs have started.
// What the script starts before the readers' go tests that isn't go, git, the system's tools and the jobs' own `date`,
// still holds it; none of them is the merge's code.
func withTestExecLent(script string) (string, error) {
	held := []error{}
	for _, part := range testExecLent() {
		if count := strings.Count(script, part.from); count != 1 {
			held = append(held, fmt.Errorf("the script holds %q %d times, not once", part.from, count))
		}
	}
	if heldError := errors.Join(held...); heldError != nil {
		return "", fmt.Errorf("test-exec's end can't be lent to the readers' go tests alone: %w", heldError)
	}
	lent := script
	for _, part := range testExecLent() {
		lent = strings.Replace(lent, part.from, part.to, 1)
	}
	return lent, nil
}

// testExecHanded is the environment and the files the run of the due readers alone starts with: environment as it is
// and none with no end of test-exec's, and otherwise the end handed at testExecEndInScript, named in
// testExecFdVariable (handedEnd).
func (stage *wholeTreeStage) testExecHanded(environment []string) ([]string, []*os.File) {
	return handedEnd(environment, stage.testExecEnd, testExecFdVariable, testExecEndInScript)
}

// wholeTreeOnlyScript is script, the tests' script as the integrate job makes it (gateScript), its mode's, its
// forecast's and its whole tree lines still as macBoxScript has them, set to run due alone: its mode
// (macBoxWholeTreeOnlySetting), the due readers' two jobs beside each other, since they share nothing and the stage's
// wall is then the longer one's, and the line naming each due run with its wrapper (wholeTreeDueLine), the integrate
// job's own, so a reader's key, which holds how it runs, is the same in either run. With an exec prefix, test-exec's
// variable is kept for the wrappers too (withTestExecKept) and its end lent to the readers' go tests alone
// (withTestExecLent); with none, the script is set in those three lines alone.
// Nothing due is an error, since the run would test nothing and prove nothing, and so is a script whose lines are
// already set.
func (stage *wholeTreeStage) wholeTreeOnlyScript(script string, due []dueWholeTreeReader) (string, error) {
	if len(due) == 0 {
		return "", errors.New("no whole tree reader is due, so there is no run of them alone")
	}
	lined, lineError := replacedOnce(script, macBoxWholeTreeOnlyLine, macBoxWholeTreeOnlySetting)
	if lineError == nil {
		lined, lineError = replacedOnce(lined, macBoxBesideLine, "besideAsked=on")
	}
	if lineError == nil {
		lined, lineError = replacedOnce(lined, macBoxWholeTreeLine, wholeTreeDueLine(stage, due))
	}
	if lineError == nil && len(stage.execPrefix) > 0 {
		lined, lineError = withTestExecKept(lined)
	}
	if lineError == nil && len(stage.execPrefix) > 0 {
		lined, lineError = withTestExecLent(lined)
	}
	return lined, lineError
}

// runWholeTreeOnly runs due, the readers plan found due, alone: script set for that run (wholeTreeOnlyScript), handed
// the merge, its TypeScript pin, pin, where the merge holds TypeScript, typeScript, and no race token or package, in
// environment, what it prints of its own going to errorStream. testWork is the tests' work folder the script's testWork
// line names, which it empties first and reads each go test's test log from once the run ends. It hands back what
// provePlain and proveRaces hold each due run to (wholeTreeRunsRead): the plain run's logs and the -race run's by
// import path, the readers whose test failed in each, each gated reader's keyed run, each run go replayed and how each
// one ended; and the run's verdict (readWholeTreeOnlyRun), whose failures it says. A run that gave no verdict, or whose
// logs or output couldn't be read whole, is an error, since nothing it ran is then proven. Behind an exec prefix the
// script is handed test-exec's end (testExecHanded), and a prefix with no end to hand is an error before anything runs.
// The copied tree is the caller's to hold still while it runs (holdTreeStill).
func (stage *wholeTreeStage) runWholeTreeOnly(script string, pin string, typeScript string, testWork string,
	due []dueWholeTreeReader, environment []string, errorStream *bufio.Writer) (wholeTreeRunsRead, boxVerdict, error) {
	lined, scriptError := stage.wholeTreeOnlyScript(script, due)
	if scriptError != nil {
		return wholeTreeRunsRead{}, boxVerdict{}, scriptError
	}
	if len(stage.execPrefix) > 0 && stage.testExecEnd == nil {
		return wholeTreeRunsRead{}, boxVerdict{}, errors.New("the due readers run through the runner's test-exec, " +
			"and there is no end of test-exec's to hand them")
	}
	if workError := errors.Join(os.RemoveAll(testWork), os.MkdirAll(testWork, 0o755)); workError != nil {
		return wholeTreeRunsRead{}, boxVerdict{}, fmt.Errorf("emptying the tests' work folder: %w", workError)
	}
	handedEnvironment, handed := stage.testExecHanded(environment)
	output, runError := runIntegrateJobScriptHanding(stage.scratch, lined, []string{stage.merge, pin, "", typeScript},
		handedEnvironment, handed, errorStream)
	// The tests' stage says last when the script ended, which is the integrate job's to time, and no reader's.
	output, _, _ = cutScriptEnd(output)
	plain, race := []string{}, []string{}
	for _, each := range due {
		if each.race {
			race = append(race, each.importPath)
		} else {
			plain = append(plain, each.importPath)
		}
	}
	verdict, refusal := readWholeTreeOnlyRun(output, runError, wholeTreeOnlyBox, stage.merge, plain, race)
	if refusal != "" {
		return wholeTreeRunsRead{}, boxVerdict{}, fmt.Errorf("no verdict from the whole tree readers' run: %s",
			refusal)
	}
	reads, readsError := gotest.TestReads(testWork, wholeTreeTestLogName)
	if readsError != nil {
		return wholeTreeRunsRead{}, verdict, fmt.Errorf("the test logs at %s couldn't be read, so the whole tree "+
			"readers that ran can't be proven: %w", testWork, readsError)
	}
	tests := scriptTestsRun(output)
	logs, logsError := logsOfRunParts(tests.parts, tests.unread, reads, false)
	raceLogs, raceLogsError := logsOfRunParts(tests.parts, tests.unread, reads, true)
	gated, gatedError := gatedRunsOf(tests.parts, tests.unread, reads)
	if readError := errors.Join(logsError, raceLogsError, gatedError); readError != nil {
		return wholeTreeRunsRead{}, verdict, fmt.Errorf("the whole tree readers' run couldn't be read whole, so the "+
			"readers that ran can't be proven: %w", readError)
	}
	runs := wholeTreeRunsRead{reads: logs, raceReads: raceLogs, failed: verdict.packagesFailed, gated: gated,
		replays: wholeTreeGoReplaysOf(tests.parts), ends: wholeTreeEndsOf(tests.parts, verdict)}
	if verdict.race != nil {
		runs.raceFailed = verdict.race.packagesFailed
	}
	return runs, verdict, nil
}
