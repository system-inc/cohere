package driver

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// fixOutcome is what one round of the fix phase came to, or every round joined.
type fixOutcome struct {
	// results is what each file considered came to, sorted by name.
	results []edit.FileResult
	// failures is why each file that failed did, by name.
	failures map[string]error
	// walk is the rules' walk of the program as it was before the round's writes.
	walk program.Result
	// lineEndings is the files that arrived with CRLF line endings.
	lineEndings *crlfFiles
	// held is the repairs held back.
	held []heldRepair
	// hasOldHolds is whether a fix is held in a file the round wrote, so held leaves it out or says where it stood.
	hasOldHolds bool
	// crashes is what crashed, on the files as the round found them and on what its fixes made of them.
	crashes []runCrash
	// withheld is the files outside the write scope with a repair, and outsideRepository how many repairs each
	// repository the run doesn't write has.
	withheld          map[string]struct{}
	outsideRepository map[string]int
	// writtenLast is how many files the last round wrote, so the program it worked over is out of date unless zero.
	writtenLast int
	// unsettled is the files the last round allowed still changed, each with what changed it. Empty for a run that
	// settled.
	unsettled []edit.ChangedFile
}

// then is outcome with the round after it joined. What the rounds did to a file adds up, and what is left to say, the
// walk, the crashes, the repairs held and those outside the scope, is the later round's, which asked every rule again.
// A round that walked only some files, walked, says it of those alone, and the rest stands as it was. A crash on what a
// round's fixes made of a file stands whatever came after: no later round asks about that text again.
func (outcome fixOutcome) then(later fixOutcome, walked []*ast.SourceFile) fixOutcome {
	if outcome.results == nil {
		later.writtenLast = changedCount(later.results)
		return later
	}
	joined := later
	joined.lineEndings = outcome.lineEndings
	joined.writtenLast = changedCount(later.results)
	joined.results = slices.Clone(outcome.results)
	// A file that failed stays failed until a later round has a result for it. Nothing asks again about one that no
	// rule has a fix for, since a later round formats only what it fixes.
	joined.failures = map[string]error{}
	maps.Copy(joined.failures, outcome.failures)
	for _, result := range later.results {
		delete(joined.failures, result.FileName)
	}
	maps.Copy(joined.failures, later.failures)
	for _, result := range later.results {
		place, isKnown := slices.BinarySearchFunc(joined.results, result.FileName,
			func(known edit.FileResult, fileName string) int { return strings.Compare(known.FileName, fileName) })
		if isKnown {
			joined.results[place] = joined.results[place].Then(result)
			continue
		}
		joined.results = slices.Insert(joined.results, place, result)
	}
	asked := map[string]bool{}
	for _, sourceFile := range walked {
		asked[filepath.Clean(sourceFile.FileName().AsString())] = true
	}
	// The later round's first, since the run says the first of two on one file by one rule (nameFixCrashes).
	joined.crashes = slices.Concat(later.crashes,
		slices.DeleteFunc(slices.Clone(outcome.crashes), func(crash runCrash) bool {
			return !crash.Fixing && (walked == nil || asked[filepath.Clean(crash.Path)])
		}))
	if walked == nil {
		return joined
	}
	joined.held = slices.Concat(slices.DeleteFunc(slices.Clone(outcome.held), func(repair heldRepair) bool {
		return asked[repair.fileName]
	}), later.held)
	joined.withheld, joined.outsideRepository = outcome.withheld, outcome.outsideRepository
	return joined
}

// changedCount is how many of results changed.
func changedCount(results []edit.FileResult) int {
	count := 0
	for _, result := range results {
		if result.Changed {
			count++
		}
	}
	return count
}

// reportStopped says what the rounds before a failed one did, for a run that ends on that failure: their fixes are on
// the disk, and the failure alone would leave nobody knowing.
func (outcome fixOutcome) reportStopped(invocation *cohereInvocation, writable formatScope, root string, write bool) {
	if len(outcome.results) == 0 {
		return
	}
	summary := outcome.report(invocation, writable, write)
	printProvenance(invocation, accountOutput(invocation, invocation.streams.output), "%v\n", summary)
	recordFixedFiles(invocation, summary, root, write)
}

// report says what the rounds did not do and why, and returns their summary.
func (outcome fixOutcome) report(invocation *cohereInvocation, writable formatScope, write bool) edit.Summary {
	for _, fileName := range slices.Sorted(maps.Keys(outcome.failures)) {
		fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", sentence.FromError(outcome.failures[fileName]))
	}
	reportWithheld(invocation, outcome.withheld, writable)
	reportOutsideRepository(accountOutput(invocation, invocation.streams.errors), outcome.outsideRepository)
	showWarning(invocation)
	invocation.formatIgnores.settle(outcome.results)
	outcome.lineEndings.report(accountOutput(invocation, invocation.streams.errors), write)
	showWarning(invocation)

	summary := edit.Summarize(outcome.results)
	summary.Checked = !write
	reportNotWritten(accountOutput(invocation, invocation.streams.errors), summary.NotWritten)
	reportChangedDuringRun(accountOutput(invocation, invocation.streams.errors), summary.ChangedDuringRun)
	for _, file := range outcome.unsettled {
		fmt.Fprintf(accountOutput(invocation, invocation.streams.errors),
			"  fix unsettled: %s was still changing after %d rounds, by %s\n",
			file.FileName, FixRoundLimit, strings.Join(file.Changers, ", "))
		invocation.summary.Gaps.FixUnsettled = append(invocation.summary.Gaps.FixUnsettled, file.FileName)
	}
	showWarning(invocation)
	return summary
}
