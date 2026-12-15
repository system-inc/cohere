package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"

	"github.com/system-inc/steward-go/source/gotest"
)

// wholeTreeOnlyBox names who ran a run of the due whole tree readers alone, in what its verdict and its refusals say:
// the machine that runs the stage, whichever that is.
const wholeTreeOnlyBox = "this machine"

// wholeTreeOnlyScript is script, the tests' script as the integrate job makes it (gateScript), its mode's, its
// forecast's and its whole tree lines still as macBoxScript has them, set to run due alone: its mode
// (macBoxWholeTreeOnlySetting), the due readers' two jobs beside each other, since they share nothing and the stage's
// wall is then the longer one's, and the line naming each due run with its wrapper (wholeTreeDueLine), the integrate
// job's own, so a reader's key, which holds how it runs, is the same in either run. Nothing due is an error, since the
// run would test nothing and prove nothing, and so is a script whose lines are already set.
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
	return lined, lineError
}

// runWholeTreeOnly runs due, the readers plan found due, alone: script set for that run (wholeTreeOnlyScript), handed
// the merge, its TypeScript pin, pin, where the merge holds TypeScript, typeScript, and no race token or package, in
// environment, what it prints of its own going to errorStream. testWork is the tests' work folder the script's
// testWork line names, which it empties first and reads each go test's test log from once the run ends. It hands back
// what prove holds each due run to (wholeTreeRunsRead): the plain run's logs and the -race run's by import path, the
// readers whose test failed in each, each gated reader's keyed run and each run go replayed; and the run's verdict
// (readWholeTreeOnlyRun), whose failures it says. A run that gave no verdict, or whose logs or output couldn't be read
// whole, is an error, since nothing it ran is then proven. The copied tree is the caller's to hold still while it
// runs (holdTreeStill).
func (stage *wholeTreeStage) runWholeTreeOnly(script string, pin string, typeScript string, testWork string,
	due []dueWholeTreeReader, environment []string, errorStream *bufio.Writer) (wholeTreeRunsRead, boxVerdict, error) {
	lined, scriptError := stage.wholeTreeOnlyScript(script, due)
	if scriptError != nil {
		return wholeTreeRunsRead{}, boxVerdict{}, scriptError
	}
	if workError := errors.Join(os.RemoveAll(testWork), os.MkdirAll(testWork, 0o755)); workError != nil {
		return wholeTreeRunsRead{}, boxVerdict{}, fmt.Errorf("emptying the tests' work folder: %w", workError)
	}
	output, runError := runIntegrateJobScript(stage.scratch, lined, []string{stage.merge, pin, "", typeScript},
		environment, errorStream)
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
		replays: wholeTreeGoReplaysOf(tests.parts)}
	if verdict.race != nil {
		runs.raceFailed = verdict.race.packagesFailed
	}
	return runs, verdict, nil
}
