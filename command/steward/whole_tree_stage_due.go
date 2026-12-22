package main

import (
	"bufio"
	"slices"
)

// runDue runs due, the readers plan found due, alone (runWholeTreeOnly), script, pin, typeScript, environment and
// errorStream as that takes them, the tests' work folder the stage's scratch's (testWorkIn), and returns each one's
// outcome. The tree is held still while the run runs and given back its modes once it ends (holdTreeStill), as the
// integrate job holds it while its tests run, so a reader writing into the tree fails, and the readers' build before
// it runs as the integrate job's does. A tree that can't be held or given back, a run that gave no verdict, or one
// that the box refused is red for every due reader, naming why. Each other is proven alone (provePlain, or proveRaces
// for a -race run), so each refusal is its own reader's, and one whose run a red elsewhere stopped is red saying so
// (wholeTreeStoppedWhy), never passed. Only when every due run passed and proved are the passes kept and their pending
// verdicts moved into the store (keepWholeTreePasses).
func (stage *wholeTreeStage) runDue(script string, pin string, typeScript string, due []dueWholeTreeReader,
	environment []string, errorStream *bufio.Writer) []wholeTreeOutcome {
	release, holdError := holdTreeStill(stage.tree)
	if holdError != nil {
		return runRedOutcomes(due, holdError.Error())
	}
	runs, verdict, runError := stage.runWholeTreeOnly(script, pin, typeScript, testWorkIn(stage.scratch), due,
		environment, errorStream)
	if releaseError := release(); releaseError != nil {
		return runRedOutcomes(due, "giving the tree back its modes after the run: "+releaseError.Error())
	}
	if runError != nil {
		return runRedOutcomes(due, runError.Error())
	}
	if verdict.refused != "" {
		return runRedOutcomes(due, "the run refused: "+verdict.refused)
	}
	outcomes := []wholeTreeOutcome{}
	for _, each := range due {
		unprovenBefore := len(stage.unproven)
		prove := stage.provePlain
		if each.race {
			prove = stage.proveRaces
		}
		refusals, proveError := prove([]dueWholeTreeReader{each}, runs)
		if proveError != nil {
			outcomes = append(outcomes, runRedOutcomes([]dueWholeTreeReader{each}, proveError.Error())...)
			continue
		}
		if runs.ends.stopped(each) {
			outcomes = append(outcomes, runRedOutcomes([]dueWholeTreeReader{each}, wholeTreeStoppedWhy)...)
			continue
		}
		failed, half := slices.Contains(runs.failed, each.importPath), verdict
		if each.race {
			failed = slices.Contains(runs.raceFailed, each.importPath)
			if verdict.race != nil {
				half = *verdict.race
			}
		}
		outcomes = append(outcomes, dueOutcome(each, refusals, failed, stage.unproven[unprovenBefore:],
			failuresOf(half, each.importPath)))
	}
	if !slices.ContainsFunc(outcomes, func(outcome wholeTreeOutcome) bool { return outcome.said != wholeTreePassed }) {
		stage.keepWholeTreePasses()
	}
	return outcomes
}
