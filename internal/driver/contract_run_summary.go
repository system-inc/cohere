package driver

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/duplicate_functions"
)

func (run *contractRun) acceptSummary(record *contractSummaryRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a summary record in a %s run", run.mode)
	}
	if record.Findings == nil || record.Complete == nil || record.ExitCode == nil {
		return fmt.Errorf("a summary missing findings, complete or exitCode")
	}
	if run.nextPhase != len(phaseOrder) {
		// The reason markRemainingNotReached exists: a phase absent from the report reads the same as
		// one the reporter forgot.
		return fmt.Errorf("a summary with no record for phase %s", phaseOrder[run.nextPhase])
	}
	// A run that asked for `--timing` and got no record would print nothing about its CPU and read as a run that
	// measured what was asked, so the stream is refused (#3apgjer): cohere-go writes the record on every check run
	// that asks.
	if run.timingRequested && !run.timingReceived {
		return fmt.Errorf("a summary with no timing record, in a run that asked for one with --timing")
	}
	// The same for `--timeline`, whose record cohere-go writes on every check run that asks (#3v2zp7g).
	if run.timelineRequested && !run.timelineReceived {
		return fmt.Errorf("a summary with no timeline record, in a run that asked for one with --timeline")
	}
	if run.duplicatesRequested && !run.duplicatesWritten {
		return fmt.Errorf("a summary with no duplicates record, which --duplicates asked for")
	}
	run.sayGoMemory(0, 0)
	if *record.Findings != run.findings {
		return fmt.Errorf(
			"the summary counts %d findings and %d finding records arrived",
			*record.Findings,
			run.findings,
		)
	}

	// The two views of completeness are compared in one direction only. Where the records show a gap
	// and the summary claims none, the child is printing green over work it did not do, which is the
	// failure this tool exists to stop, and the run is refused. The other direction is allowed: a child
	// that says it fell short is believed, even where no record shows the gap.
	// A file not written was checked, and its fixes withheld, so it is named apart from the files nothing checked.
	uncheckedGaps := run.filesWithoutRecord > 0 || run.crashes > 0 || len(run.unreadable) > 0
	// Nor did a file the typed rules did not judge go unchecked: every other rule judged it.
	namedGaps := uncheckedGaps || len(run.notWritten) > 0 || run.notJudged
	// Judged by the phases the caller asked for: `complete` means every requested phase ran, so `--lint`
	// with fix and types skipped as not requested is complete. Any other skip is still a gap.
	gapInRecords := !run.report.checkedEveryRequestedPhase() || namedGaps
	if gapInRecords && *record.Complete {
		return fmt.Errorf("the summary calls the run complete, and its own records show what it did not check")
	}
	if missed := run.censusMissedTheLoad(); missed != "" && *record.Complete {
		return fmt.Errorf("the summary calls the run complete, and %s", missed)
	}
	unaccounted := run.findingsNotAccountedFor()
	// A child that gave an account that doesn't add up knows it fell short. One that gave none may not, so the run
	// says it for the child, whatever the child calls itself, and fails (finish).
	noAccount := unaccounted != "" && run.findingsAccount == nil
	if unaccounted != "" && !noAccount && *record.Complete {
		return fmt.Errorf("the summary calls the run complete, and its findings account has %s", unaccounted)
	}
	run.invocation.summary.Gaps.NoFindingsAccount = noAccount
	if run.findingsAccount != nil {
		run.invocation.summary.Gaps.FindingsUnaccounted = run.findingsAccount.Unaccounted
	}
	// The files nothing checked are named on the line whatever else fell short: a phase that did not run is a gap of
	// its own, and with it alone the line read as if every file had reached the phases that did (#1hva1ya).
	if !*record.Complete && namedGaps {
		run.invocation.summary.Gaps.Unread = contractUncheckedFiles(run.filesWithoutRecord, len(run.unreadable))
	}
	if (!*record.Complete || noAccount) && run.report.checkedEveryRequestedPhase() {
		switch {
		case uncheckedGaps:
			run.report.incompleteBeyondPhases = "the notes above name the files nothing checked"
		case run.notJudged:
			run.report.incompleteBeyondPhases = notJudgedSentence
		case namedGaps:
			run.report.incompleteBeyondPhases = notWrittenSentence
		case run.censusMissedTheLoad() != "":
			run.report.incompleteBeyondPhases = run.censusMissedTheLoad()
			run.invocation.summary.Gaps.CensusMissed = run.censusMissed
		case unaccounted != "":
			run.report.incompleteBeyondPhases = unaccounted
		default:
			run.report.incompleteBeyondPhases = run.language.programName() +
				" reported that it fell short without a record saying where"
			run.invocation.summary.Gaps.Unread = run.language.programName() + " fell short without saying where"
		}
	}
	run.invocation.summary.Gaps.NotWritten = run.notWritten
	// Whatever the run's completeness, which they never move: the child calls a run that withheld them complete.
	run.invocation.summary.Gaps.WithheldInDependencyCgo = run.withheldInDependencyCgo
	run.invocation.summary.Gaps.WithheldDependencyCgoDeclarations = run.withheldDependencyCgoDeclarations
	// Whatever the run's completeness too: every file was checked, and what fell short is a file go may have written.
	run.invocation.summary.Gaps.UnguardedWorkspaceSums = record.UnguardedWorkspaceSums
	for _, sums := range record.UnguardedWorkspaceSums {
		printInvocation(
			run.invocation,
			accountOutput(run.invocation, run.out),
			"  go list may have rewritten %s\n",
			sums,
		)
	}
	// Neither a gap nor a failure, and so whatever the run's completeness: go list's listing is exact, and only the
	// time moves. The invocation's, as the headers line is, since it is of the binary and the go command, never the
	// tree.
	run.invocation.summary.GoVersionsDiffer = record.GoVersionsDiffer
	if record.GoVersionsDiffer != nil {
		printInvocation(run.invocation, accountOutput(run.invocation, run.out), "  listing: %s\n",
			strings.TrimPrefix(record.GoVersionsDiffer.segment(), "⚠ "))
	}
	// Nor is the sweep of the findings store a gap or a failure: it removes only what no run reads.
	run.invocation.summary.StoreSweep = record.StoreSweep
	if record.StoreSweep != nil {
		printInvocation(run.invocation, accountOutput(run.invocation, run.out), "  store sweep: %s\n",
			record.StoreSweep.account())
	}

	// How many placed packages the child judged, said beside the files it checked and cached, which are the host's
	// alone, and never more than it names (#qabzp0w).
	if record.PlacedPackagesChecked < 0 || record.PlacedPackagesChecked > len(record.PlacedPackages) {
		return fmt.Errorf("the summary counts %d placed packages checked of the %d it names",
			record.PlacedPackagesChecked, len(record.PlacedPackages))
	}
	if len(record.PlacedPackages) > 0 {
		run.invocation.summary.PlacedPackages = &placedPackagesUse{Checked: record.PlacedPackagesChecked}
	}

	expectedExit := 0
	if run.findings > 0 || !*record.Complete {
		expectedExit = 1
	}
	if *record.ExitCode != expectedExit {
		return fmt.Errorf("the summary says exit %d, and %d findings in a run complete=%t means exit %d",
			*record.ExitCode, run.findings, *record.Complete, expectedExit)
	}

	run.summary = record
	run.writeExcluded()
	if run.project == nil {
		run.report.graphNotBuilt = true
	}
	if run.duplicatesUnanswered != "" {
		writeDuplicatesReport(run.invocation, run.out, duplicate_functions.Report{Floor: duplicate_functions.Floor,
			NotRun: run.duplicatesUnanswered})
	}
	writeRunEnd(run.invocation, run.report, run.out)
	return nil
}

// finish decides the run's exit code once the child has exited, from what it wrote and how it ended.
//
// Every path that is not a validated summary, or a listing mode's expected ending, is a failure that
// says nothing was checked. There is no path through here where a run that did not finish prints
// green.
func (run *contractRun) finish(childExit int, ended string) (int, error) {
	if childExit == 2 {
		// The child's own sentence is already on stderr, passed through untouched.
		return 1, fmt.Errorf("%s did not run, so nothing was checked", run.language.programName())
	}

	switch run.mode {
	case contractModeVersion:
		if childExit != 0 || run.provenance == nil {
			return 1, fmt.Errorf("%s %s without stating its version", run.language.programName(), ended)
		}
		fmt.Fprintln(run.out, versionReport(run.invocation))
		for _, line := range run.language.VersionLines(run.provenance, run.swiftSourceCommit) {
			fmt.Fprintln(run.out, line)
		}
		return 0, nil

	case contractModeRules, contractModeRulesEnabled:
		if childExit != 0 || run.provenance == nil {
			return 1, fmt.Errorf("%s %s before listing its rules", run.language.programName(), ended)
		}
		sort.Slice(run.rules, func(first, second int) bool { return run.rules[first].Name < run.rules[second].Name })
		for _, listed := range run.rules {
			if run.mode == contractModeRulesEnabled {
				fmt.Fprintf(run.out, "%s\t%s\n", listed.Name, listed.Severity)
			} else {
				fmt.Fprintln(run.out, listed.Name)
			}
		}
		return 0, nil
	}

	if run.summary == nil {
		run.writeUnfinished(fmt.Sprintf("%s %s before finishing", run.language.programName(), ended))
		return 1, fmt.Errorf("%s %s without a summary, so nothing was checked", run.language.programName(), ended)
	}
	if childExit != *run.summary.ExitCode {
		return 1, fmt.Errorf("%s %s, and its summary said it would exit %d",
			run.language.programName(), ended, *run.summary.ExitCode)
	}
	// The child calls a run whose every file was excluded clean, since it found nothing; the driver fails it,
	// since it checked nothing (#08cv2mp).
	if *run.summary.ExitCode == 0 && run.invocation.summary.Gaps.nothingChecked() {
		return 1, nil
	}
	// Nor does a child that gave no account of its findings know the driver fails the run for it (#p34jyy2).
	if *run.summary.ExitCode == 0 && run.invocation.summary.Gaps.NoFindingsAccount {
		return 1, nil
	}
	return *run.summary.ExitCode, nil
}

// censusMissedTheLoad is why a run is never complete when the child's types record names files its load reached that
// its census never counted (#yyv7nr2, #hd5bsqh): the census and the load read one tree, so no count of the run
// accounts for those files, and a run that checked none of them would read as one that checked everything. Empty
// when the record names none.
func (run *contractRun) censusMissedTheLoad() string {
	if len(run.censusMissed) == 0 {
		return ""
	}
	return fmt.Sprintf("its load reached %s in the %s that its census never counted, %s in %s first",
		counted(len(run.censusMissed), "file", "files"), run.language.Container, run.censusMissed[0].File,
		run.censusMissed[0].Package)
}

// countExcludedWhenNothingChecked fills the summary's reasons for a run that checked none of its files: each file
// the project record excluded, by its reason and the rule that decided it, and the files of ours a narrowing left
// out of scope. A file the run of a project below this one accounts for is that run's, as writeExcluded leaves it,
// and a file that was never a source to check, a Swift package's manifest, is no reason (NotSourceReasons).
// The package's files, filesInPackage, are the fact the run fails on, and a file of them no reason counts is named as
// unrecorded. A run that checked something keeps no reasons, and a project with no file of its language has none to
// keep, so both read as they did (#08cv2mp).
func (run *contractRun) countExcludedWhenNothingChecked() {
	if !run.invocation.summary.Gaps.NothingToCheck || run.project == nil {
		return
	}
	for _, excluded := range run.project.Excluded {
		if len(run.yieldedDirectories) > 0 && yieldsFile(run.yieldedDirectories, resolvedPath(excluded.File)) {
			continue
		}
		if run.language.NotSourceReasons[excluded.Reason] {
			continue
		}
		// The package's files count Go files, so assembly left out is no part of them.
		if filepath.Ext(excluded.File) == ".s" {
			continue
		}
		run.invocation.summary.Gaps.addExcluded(excluded.Reason, excluded.Source, 1)
	}
	if outOfScope := run.project.FilesOurs - run.project.FilesInScope; outOfScope > 0 {
		run.invocation.summary.Gaps.addExcluded(outsideNamedPaths, "", outOfScope)
	}
	run.invocation.summary.Gaps.SourceFiles = run.project.FilesInPackage
	run.invocation.summary.Gaps.countUnrecorded()
}

// writeUnfinished prints the phase line for a run that stopped early, every phase the child never
// recorded marked not reached, so the last line a reader sees is never a clean bill of health. An opt-in
// phase nobody asked for was deprived of nothing by the stop, so it is recorded skipped, as a TypeScript
// run's bail records it (pipelineReport.markRemainingNotReachedFor), and never names itself as a phase that
// would have run.
func (run *contractRun) writeUnfinished(reason string) {
	if run.mode != contractModeCheck || run.summary != nil {
		return
	}
	for ; run.nextPhase < len(phaseOrder); run.nextPhase++ {
		name := phaseOrder[run.nextPhase]
		if optInPhases[name] && !run.requested[name] {
			run.report.record(name, outcomeSkipped, 0, "not requested")
			continue
		}
		run.report.record(name, outcomeNotReached, 0, reason)
	}
	if run.project == nil {
		run.report.graphNotBuilt = true
	}
	writeRunEnd(run.invocation, run.report, run.out)
}

// contractUncheckedFiles says, for the footer, how many files nothing checked and why, since the notes naming
// them are --verbose's. A crashed file is counted apart, as the footer's own marker. Empty when the only
// gaps were crashes.
func contractUncheckedFiles(withoutRecord, unreadable int) string {
	total := withoutRecord + unreadable
	if total == 0 {
		return ""
	}
	var kinds []string
	if withoutRecord > 0 {
		kinds = append(kinds, fmt.Sprintf("%d with no compiler record", withoutRecord))
	}
	if unreadable > 0 {
		kinds = append(kinds, fmt.Sprintf("%d unreadable", unreadable))
	}
	return fmt.Sprintf("%s nothing checked: %s", counted(total, "file", "files"), strings.Join(kinds, ", "))
}
