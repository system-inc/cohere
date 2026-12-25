package driver

import (
	"maps"
	"slices"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/edit"
)

// settle fixes and formats each file to its end, in parallel, and writes those the guard has nothing to say about.
func (round *fixRound) settle() {
	// A speculative result stands for a file only where the parallel pass below would have computed the
	// same one: no proposal, and the bytes the walk read. The rest are formatted here, as before.
	speculated := round.speculation.keepable(round.proposed.byFileName, round.graph)
	// Formatted as if no comment were in it, so a file with code a comment covers is formatted here (silencedCode).
	silenced := newSilencedCode(round.result.Silenced, typedRules(round.rules))
	maps.DeleteFunc(speculated, func(fileName string, attempt formatAttempt) bool {
		return attempt.result.Changed && silenced.has(fileName)
	})
	transform := silenced.holding(round.transform)
	// Every other text it holds goes, before the guard builds the program over the fixes.
	round.speculation = nil
	if round.early != nil {
		round.early.programs.withdraw()
	}
	// A file's stall notice writes to the terminal itself, from a timer of its own, so what this run said first
	// is delivered first. See watchedFile.
	streams.Show(round.invocation.streams.errors)

	// A run that writes writes only inside writeRoot, the run's root with every link resolved: a file a
	// link leads outside it is fixed and formatted in memory and never written, and comes back naming
	// where it really is (#td3zta2). A run that writes nothing never asks.
	round.silenced = silenced
	round.judged = &judgedFiles{files: map[string]edit.SettledFile{}}
	attempts := settleInParallel(round.fileNames, speculated, round.write, func() fileSettler {
		asked := newRelinter(round.graph, round.rules, round.crashes.add)
		asked.silenced = silenced
		relint := asked.proposals
		return fileSettler{
			// A file a rule fixed waits for the guard. One only formatted is written as soon as every file is settled.
			keep: func(settled edit.SettledFile) bool {
				if !round.guard.guards(settled.Result) {
					return false
				}
				round.judged.add(settled)
				return true
			},
			settle: func(fileName string) (edit.SettledFile, error) {
				var settled edit.SettledFile
				_, settleError := round.watched(fileName, func() (edit.FileResult, error) {
					var fileError error
					settled, fileError = edit.SettleFile(fileName, round.proposed.propose(fileName, relint),
						transform, round.maximumPasses)
					return settled.Result, fileError
				})
				return settled, settleError
			},
			write: func(settled edit.SettledFile) (edit.FileResult, error) {
				return round.watched(settled.Result.FileName, func() (edit.FileResult, error) {
					return settled.Write(round.writeRoot)
				})
			},
		}
	})

	round.results = make([]edit.FileResult, 0, len(round.fileNames))
	for index, fileName := range round.fileNames {
		fileResult, processError := attempts[index].result, attempts[index].formatError
		if processError != nil {
			// One file failing must not abandon the rest. The failure is reported rather than
			// swallowed, and the tree is left in a state where every other fix still landed.
			round.outcome.failures[fileName] = processError

			// A failure is its own category rather than a flavor of "did not converge". The two send a
			// reader somewhere different: not-converged means the pass budget ran out with work still
			// landing, which points at two rules arguing, while a failure means the file never entered
			// the loop at all. A zero-value FileResult has Converged false, so leaving it alone would
			// file this under the wrong heading: a real number reported as the wrong finding.
			fileResult.FileName = fileName
			fileResult.Failed = true
			fileResult.Changed = false
		}
		// The walk found nothing in a file it never linted, so a save during its fix leaves no finding stale.
		if !round.proposed.linted[fileName] {
			fileResult.ChangedDuringRun = false
		}
		round.results = append(round.results, fileResult)
	}
}

// judge has the guard judge every file a rule fixed, and writes what it lets through.
func (round *fixRound) judge() error {
	if len(round.judged.files) > 0 {
		round.guard.settleAgainWith(round.rules, round.crashes.add, round.proposed.propose, round.silenced)
		holds, judgeError := round.guard.judge(round.results, round.judged, round.aliases, round.write)
		if judgeError != nil {
			return judgeError
		}
		// One carried from the round before is said once, for the later reason, where this round held its rule again.
		round.carried = slices.DeleteFunc(round.carried, func(repair heldRepair) bool {
			return holdNaming(holds[repair.fileName], repair.ruleName) != nil
		})
		round.outcome.held = slices.Concat(round.held, round.carried, round.onMadeUpTypes,
			round.guard.heldRepairs(holds, round.proposedBy, round.aliases))
		if round.write {
			for fileName, attempt := range writeInParallel(round.judged.files, func(settled edit.SettledFile) (
				edit.FileResult, error) {
				return round.watched(settled.Result.FileName, func() (edit.FileResult, error) {
					return settled.WriteJudged(round.writeRoot)
				})
			}) {
				written := attempt.result
				if attempt.formatError != nil {
					// As above: one file failing doesn't abandon the rest.
					round.outcome.failures[fileName] = attempt.formatError
					written.Failed, written.Changed = true, false
				}
				round.results[slices.Index(round.fileNames, fileName)] = written
			}
		}
	}
	return nil
}
