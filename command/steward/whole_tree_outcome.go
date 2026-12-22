package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
)

// wholeTreeOutcome is what steward whole-tree says of one keyed run of a whole tree reader in its directory, its -race
// run when race is set: said, one of wholeTreeSkipped, wholeTreePassed and wholeTreeRed, with why for a skip or a red,
// and for a red the failures its test printed, as failureReport says them, empty when it printed none.
type wholeTreeOutcome struct {
	directory string
	race      bool
	said      string
	why       string
	failures  string
}

// wholeTreeSkipped, wholeTreePassed and wholeTreeRed are what an outcome says of its run, the word its line opens with.
// wholeTreeUnkept says of a run that passed what of its pass the store couldn't keep, with why: its record or its
// verdicts. Its pass stands and moves no exit; the next run only judges it again.
const (
	wholeTreeSkipped = "skipped"
	wholeTreePassed  = "passed"
	wholeTreeRed     = "red"
	wholeTreeUnkept  = "unkept"
)

// line is outcome's line of the command's output: `<said> <directory>[ -race]`, and `: <why>` after it when it has a
// why, each of the why's own line breaks said as `; `, so the line is one line, as the integrate job reads it
// (readWholeTreeAnswer): a why is often an error's text, which errors.Join breaks over lines.
func (outcome wholeTreeOutcome) line() string {
	line := outcome.said + " " + outcome.directory + raceSaid(outcome.race)
	if outcome.why == "" {
		return line
	}
	return line + ": " + strings.ReplaceAll(strings.TrimRight(outcome.why, "\n"), "\n", "; ")
}

// skippedOutcomes is each of skips, a run plan skipped, as its outcome.
func skippedOutcomes(skips []wholeTreeSkip) []wholeTreeOutcome {
	outcomes := []wholeTreeOutcome{}
	for _, skip := range skips {
		outcomes = append(outcomes, wholeTreeOutcome{directory: skip.directory, race: skip.race,
			said: wholeTreeSkipped, why: skip.why})
	}
	return outcomes
}

// fallbackOutcomes is each of fallbacks, a run plan left to the module's go test, as red, naming why: the command has
// no module run behind it, so the run would happen nowhere.
func fallbackOutcomes(fallbacks []wholeTreeFallback) []wholeTreeOutcome {
	outcomes := []wholeTreeOutcome{}
	for _, fallback := range fallbacks {
		outcomes = append(outcomes, wholeTreeOutcome{directory: fallback.directory, race: fallback.token != "",
			said: wholeTreeRed, why: "it falls back to a module run, and none stands behind this command: " +
				fallback.why})
	}
	return outcomes
}

// runRedOutcomes is each of due as red for why, a run that proved none of them.
func runRedOutcomes(due []dueWholeTreeReader, why string) []wholeTreeOutcome {
	outcomes := []wholeTreeOutcome{}
	for _, each := range due {
		outcomes = append(outcomes, wholeTreeOutcome{directory: each.reader.Directory, race: each.race,
			said: wholeTreeRed, why: why})
	}
	return outcomes
}

// wholeTreeStoppedWhy is why a run a red elsewhere stopped is red (wholeTreeEnds.stopped): it never passed, and it is
// no failure of its own.
const wholeTreeStoppedWhy = "stopped at the run's first red before it ended, so it is unproven, no failure of its own"

// dueOutcome is each's outcome once its run was proven: red when its test failed, naming failures, when its proof
// refused anything (refusals), or when it proved nothing of what it read (unproven), each said; passed otherwise.
func dueOutcome(each dueWholeTreeReader, refusals []string, failed bool, unproven []string,
	failures string) wholeTreeOutcome {
	reasons := []string{}
	if failed {
		reasons = append(reasons, "its test failed")
	}
	reasons = append(append(reasons, refusals...), unproven...)
	if len(reasons) == 0 {
		return wholeTreeOutcome{directory: each.reader.Directory, race: each.race, said: wholeTreePassed}
	}
	return wholeTreeOutcome{directory: each.reader.Directory, race: each.race, said: wholeTreeRed,
		why: strings.Join(reasons, "; "), failures: failures}
}

// failuresOf is what verdict's failureReport says of importPath's package alone: each of its failed tests and the
// package itself when it failed, each with its output.
func failuresOf(verdict boxVerdict, importPath string) string {
	own := boxVerdict{failedOutput: verdict.failedOutput, timeouts: verdict.timeouts}
	for _, failure := range verdict.failedTests {
		if strings.HasPrefix(failure, importPath+" ") {
			own.failedTests = append(own.failedTests, failure)
		}
	}
	if slices.Contains(verdict.packagesFailed, importPath) {
		own.packagesFailed = []string{importPath}
	}
	return own.failureReport()
}

// sayWholeTreeOutcomes writes the command's output after its binaries folder, which sayWholeTreeCommand says before any
// reader runs, to output: each of outcomes' line by directory, a plain run before its -race run, each red's failures
// after it, ending with a newline though the last output it holds has none, so the next line starts a line of its
// own, then each of notes as its own line (wholeTreeStage.wholeTreeNotes). It returns the exit code: 0 when no
// outcome was red, and 1 when any was or the output couldn't be written, since the runner reads it.
func sayWholeTreeOutcomes(output io.Writer, outcomes []wholeTreeOutcome, notes []string) int {
	said := strings.Builder{}
	sorted := slices.SortedStableFunc(slices.Values(outcomes), func(left wholeTreeOutcome,
		right wholeTreeOutcome) int {
		if byDirectory := cmp.Compare(left.directory, right.directory); byDirectory != 0 {
			return byDirectory
		}
		if left.race == right.race {
			return 0
		}
		if left.race {
			return 1
		}
		return -1
	})
	code := 0
	for _, outcome := range sorted {
		failures := outcome.failures
		if failures != "" && !strings.HasSuffix(failures, "\n") {
			failures += "\n"
		}
		fmt.Fprintf(&said, "%s\n%s", outcome.line(), failures)
		if outcome.said == wholeTreeRed {
			code = 1
		}
	}
	for _, note := range notes {
		fmt.Fprintf(&said, "%s\n", note)
	}
	if _, writeError := io.WriteString(output, said.String()); writeError != nil {
		return 1
	}
	return code
}
