package driver

import (
	"fmt"
	"sort"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

func (run *contractRun) acceptTypes(record *contractTypesRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a types record in a %s run", run.mode)
	}
	if record.Diagnostics != run.findingsInPhase {
		return fmt.Errorf(
			"the types record counts %d diagnostics and %d finding records came with it",
			record.Diagnostics,
			run.findingsInPhase,
		)
	}
	elapsed := time.Duration(record.ElapsedMilliseconds) * time.Millisecond
	// The invocation's, as a TypeScript run's types line is, since it carries what this run spent.
	printInvocation(
		run.invocation,
		accountOutput(run.invocation, run.out),
		"types: %d diagnostics over %d files in %s\n",
		record.Diagnostics,
		record.Files,
		round(elapsed),
	)

	// The compiler checks the whole module whatever the scope, so a scoped run's types line covers more
	// than the scope does. Said, so the larger number does not read as a scope that leaked.
	if run.project != nil && record.Files != run.project.FilesInScope {
		fmt.Fprintf(
			accountOutput(run.invocation, run.out),
			"  types: covered the whole %s, not only the %d files in scope\n",
			run.language.Container,
			run.project.FilesInScope,
		)
	}
	for _, file := range record.FilesWithoutRecord {
		fmt.Fprintf(
			accountOutput(run.invocation, run.out),
			"  types: no compiler record for %s, so its diagnostics are unknown\n",
			file,
		)
	}
	run.filesWithoutRecord += len(record.FilesWithoutRecord)
	run.censusMissed = record.CensusMissed
	// The compiler examined every file it left a record for, at most the files in scope, since it checks the whole
	// container whatever the scope. A file with no record it did not examine (#1hva1ya).
	examined := max(record.Files-len(record.FilesWithoutRecord), 0)
	if run.project != nil {
		examined = min(examined, run.project.FilesInScope)
	}
	run.invocation.summary.FilesChecked = max(run.invocation.summary.FilesChecked, examined)

	// Said, so a cold run that took the toolchain's SDK index units never reads like one that indexed them: in the
	// account `--verbose` prints and in `--json`'s summary, never in the default line, as #f6pqraj ruled.
	if seed := record.SdkIndexSeed; seed != nil {
		if seed.Hit {
			fmt.Fprintf(
				accountOutput(run.invocation, run.out),
				"  types: SDK index units from the toolchain seed %s\n",
				seed.Key,
			)
		} else {
			fmt.Fprintf(accountOutput(run.invocation, run.out),
				"  types: no toolchain seed %s held the SDK's index units, so they were indexed afresh\n", seed.Key)
		}
		run.invocation.summary.Swift = &swiftSummary{SdkIndexSeed: seed}
	}

	// Said once the lint record says how many builds ran at once under it (sayGoMemory).
	run.goMemory = record.Memory
	// The invocation's too: a binary whose go/build is not the child's copy reads the same listing at more CPU, and
	// a reader timing a run needs to know which binary it timed (#fnsk1jv).
	if record.HeadersUnshared != "" {
		run.invocation.summary.HeadersUnshared = record.HeadersUnshared
		printInvocation(
			run.invocation,
			accountOutput(run.invocation, run.out),
			"  headers: not shared, %s\n",
			record.HeadersUnshared,
		)
	}

	// Said, so a run that withheld what no cgo tool could settle never reads like one with nothing to withhold:
	// counted under the types line, then each file by name, since a withheld file nobody can find is half said.
	if withheld := withheldCgoSentence(
		record.WithheldInDependencyCgo,
		record.WithheldDependencyCgoDeclarations,
	); withheld != "" {
		fmt.Fprintf(accountOutput(run.invocation, run.out), "  types: %s\n", withheld)
	}
	for _, file := range record.WithheldInDependencyCgo {
		fmt.Fprintf(accountOutput(run.invocation, run.out), "  types: withheld %s in %s (package %s)\n",
			counted(file.Errors, "type error", "type errors"), file.File, file.Package)
	}
	run.withheldInDependencyCgo = append(run.withheldInDependencyCgo, record.WithheldInDependencyCgo...)
	translated := record.CgoTranslation.Packages > 0 || record.CgoTranslation.Milliseconds > 0
	run.cgoTranslated = run.cgoTranslated || translated
	run.withheldDependencyCgoDeclarations += record.WithheldDependencyCgoDeclarations
	streams.Show(run.out)
	return nil
}

// withheldCgoSentence counts what a Go run withheld because no cgo tool ran, in one clause, or is empty when it
// withheld nothing: the type errors and the files they are in, then the declarations given without bodies or
// initial values, each said only when there are some.
func withheldCgoSentence(files []withheldCgoFile, declarations int) string {
	typeErrors := 0
	for _, file := range files {
		typeErrors += file.Errors
	}
	const reason = ", since no cgo tool ran"
	switch {
	case len(files) > 0 && declarations > 0:
		return fmt.Sprintf("withheld %s in %s of dependencies with cgo, and %s given without bodies or initial values",
			counted(typeErrors, "type error", "type errors"), counted(len(files), "file", "files"),
			counted(declarations, "of their declarations was", "of their declarations were")) + reason
	case len(files) > 0:
		return fmt.Sprintf("withheld %s in %s of dependencies with cgo",
			counted(typeErrors, "type error", "type errors"), counted(len(files), "file", "files")) + reason
	case declarations > 0:
		verb := "were"
		if declarations == 1 {
			verb = "was"
		}
		return fmt.Sprintf("%s of dependencies with cgo %s given without bodies or initial values",
			counted(declarations, "declaration", "declarations"), verb) + reason
	}
	return ""
}

func (run *contractRun) acceptLint(record *contractLintRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a lint record in a %s run", run.mode)
	}
	if record.Findings+record.TypeErrors != run.findingsInPhase {
		return fmt.Errorf(
			"the lint record counts %d findings and %d type errors of other builds, and %d finding records came with it",
			record.Findings,
			record.TypeErrors,
			run.findingsInPhase,
		)
	}

	if accountError := run.acceptFindingsAccount(record); accountError != nil {
		return accountError
	}

	walkCost := fmt.Sprintf("in %s", round(time.Duration(record.ElapsedMilliseconds)*time.Millisecond))
	if record.ReusedFrom != "" {
		walkCost = fmt.Sprintf(
			"walked by the %s phase (nothing was rewritten, so its findings still hold)",
			record.ReusedFrom,
		)
	}
	// The dash is escaped, not changed: it is the TypeScript run's lint line, which internal/differential finds
	// by it. See writeLintReport. The invocation's, as that line is, since it carries what this run spent.
	printInvocation(run.invocation, accountOutput(run.invocation, run.out),
		"lint: %d findings \u2014 %d rules over %d files, %d nodes visited, %s\n",
		record.Findings, record.RulesRun, record.FilesWalked, record.NodesVisited, walkCost)
	// The invocation's, as the lint line above is: what this run's cache did, which a replay of it did not do.
	if record.Cache != nil {
		printInvocation(run.invocation, accountOutput(run.invocation, run.out), "  lint: %s\n", record.Cache.line())
		run.invocation.summary.PackageCache = record.Cache
	}
	// The tree's, unlike the cache's line: the builds are what the verdict was merged from, so a replay that repeats
	// the verdict says them too, from the run that checked them.
	for _, build := range record.Builds {
		printProvenance(run.invocation, accountOutput(run.invocation, run.out), "  lint: %s\n", build.line())
	}
	run.invocation.summary.Builds = record.Builds
	run.invocation.summary.BuildsAtOnce = record.BuildsAtOnce
	run.sayGoMemory(record.BuildsAtOnce, record.MemoryLimitRaisedTo)
	run.invocation.summary.BuildsWidthLiveBytes = record.BuildsWidthLiveBytes
	run.invocation.summary.BuildsWidthFromHostLive = record.BuildsWidthFromHostLive
	for _, build := range record.Builds {
		for _, file := range build.NotLinted {
			if run.notLinted == nil {
				run.notLinted = map[string]string{}
			}
			run.notLinted[file] = build.NotLintedReason
		}
	}
	run.invocation.summary.Rules = record.RulesRun
	run.invocation.summary.FilesInScope, run.invocation.summary.FilesChecked = record.FilesWalked, record.FilesWalked
	// The files the child's cache answered for, which no rule ran on this run, split from the checked ones as a
	// TypeScript run's are (#q5bqgkx). A child that says nothing of it leaves every walked file checked.
	if record.FilesReplayed != nil {
		replayed := *record.FilesReplayed
		if replayed < 0 || replayed > record.FilesWalked {
			return fmt.Errorf("the lint record replays %d files of the %d it walked", replayed, record.FilesWalked)
		}
		run.invocation.summary.FilesCached, run.invocation.summary.Cache.FilesReplayed = replayed, replayed
		run.invocation.summary.FilesChecked -= replayed
	}
	run.invocation.summary.Nodes = record.NodesVisited
	run.invocation.summary.Gaps.CrashedFiles += len(record.Crashes)

	// The same coverage block a TypeScript run prints, from the same writer, so one fact reads the same
	// whichever child states it: one counted line whose terms add up, crashes in full, and each rule
	// named once behind --coverage.
	summary, classifyContractCoverageError := classifyContractCoverage(record, run.language)
	if classifyContractCoverageError != nil {
		return classifyContractCoverageError
	}
	writeCoverage(accountOutput(run.invocation, run.out), summary, run.details)
	run.crashes += len(record.Crashes)
	// Named for the human view and `--json` as a TypeScript run's are, from the same crashes the coverage notes
	// named, so every view says the child's words, and appended as the count is added to, so the list stays as
	// long as the count.
	run.invocation.summary.Gaps.Crashes = append(run.invocation.summary.Gaps.Crashes, summary.Crashes...)
	printCrashGroups(run.invocation, run.out, summary.Crashes)
	notJudged, notJudgedError := notJudgedFiles(record, run.language)
	if notJudgedError != nil {
		return notJudgedError
	}
	run.notJudged = len(notJudged) > 0
	run.invocation.summary.Gaps.NotJudged = notJudged
	printNotJudged(run.invocation, run.out, notJudged)

	if record.ConfigurationNote != "" {
		fmt.Fprintf(accountOutput(run.invocation, run.out), "  %s\n", record.ConfigurationNote)
	}
	// What one of our own rules found in a file it does not judge, said so a withheld finding is never invisible
	// (#gqy2c8a): counted in the footer, by rule here and in `--json`. A child that sends neither count says nothing.
	if record.WithheldAsGenerated != nil || record.WithheldAsCopied != nil {
		withheld := newWithheldFindings(record.WithheldAsGenerated, record.WithheldAsCopied)
		run.invocation.summary.Withheld = withheld
		for _, line := range withheld.accountLines() {
			fmt.Fprintf(accountOutput(run.invocation, run.out), "  lint: %s\n", line)
		}
	}
	run.writeExcluded()
	streams.Show(run.out)
	return nil
}

// classifyContractCoverage puts every rule the lint record accounts for into exactly one category.
//
// The record names its silent rules and only counts the rest: rulesRun is every rule, of which
// rulesWatchedAndQuiet listened and reported nothing and rulesSilent listened to no file, so what
// remains found something. A silent rule is described by why it was silent when the record says (not
// configured, or off by the config), and otherwise by the one sentence the record can back: the child
// reports one silent set where the TypeScript walk can tell "offered nothing" from "declined
// everything", so it claims neither.
//
// A record whose parts add up to more than its whole is refused, for the reason every count stated
// twice is compared: the counted line would print arithmetic nobody can vouch for.
//
// Each crash carries the child's own sentence and language's name for the child, so it reads as that child's
// report and never as a panic of cohere's (see runCrash.message).
func classifyContractCoverage(record *contractLintRecord, language contractLanguage) (coverageSummary, error) {
	notConfigured := make(map[string]bool, len(record.RulesNotConfigured))
	for _, name := range record.RulesNotConfigured {
		notConfigured[name] = true
	}

	silent := append([]string(nil), record.RulesSilent...)
	sort.Strings(silent)
	isSilent := make(map[string]bool, len(silent))
	summary := coverageSummary{Unnamed: map[coverageCategory]int{}}
	for _, name := range silent {
		if isSilent[name] {
			return coverageSummary{}, fmt.Errorf("the lint record names rule %s as silent twice", name)
		}
		isSilent[name] = true
		entry := ruleCoverageEntry{Name: name}
		switch {
		case notConfigured[name]:
			entry.Category = coverageNotConfigured
		case record.RulesScopedOff[name] > 0:
			entry.Category = coverageOffByTheConfiguration
			entry.Details = []string{fmt.Sprintf("%d files", record.RulesScopedOff[name])}
			// Why it is off, from the settings that said so, as a TypeScript run prints it.
			if reason := record.OffReasons[name]; reason != "" {
				entry.Details = append(entry.Details, "off: "+reason)
			} else if record.OffReasons != nil {
				entry.OffWithoutReason = true
			}
		default:
			entry.Category = coverageListenedToNothing
		}
		summary.Entries = append(summary.Entries, entry)
	}

	found := record.RulesRun - record.RulesWatchedAndQuiet - len(silent)
	if record.RulesWatchedAndQuiet < 0 || found < 0 {
		return coverageSummary{}, fmt.Errorf(
			"the lint record counts %d rules run, and %d watched and quiet plus %d silent is more than that",
			record.RulesRun,
			record.RulesWatchedAndQuiet,
			len(silent),
		)
	}
	summary.Unnamed[coverageRanAndFoundNothing] = record.RulesWatchedAndQuiet
	summary.Unnamed[coverageFoundSomething] = found

	// A rule the record places among the counted ones and also names as off, or unconfigured, for some
	// files ran on the rest. Its category is the counted one; the partial fact is said once, by name.
	for name, files := range record.RulesScopedOff {
		if !isSilent[name] {
			summary.PartialFacts = append(
				summary.PartialFacts,
				fmt.Sprintf("%s is off by the config for %d files and ran on the rest", name, files),
			)
		}
	}
	for name := range notConfigured {
		if !isSilent[name] {
			summary.PartialFacts = append(
				summary.PartialFacts,
				fmt.Sprintf("%s is not in the config for some files and ran on the rest", name),
			)
		}
	}
	sort.Strings(summary.PartialFacts)

	for _, crash := range record.Crashes {
		summary.Crashes = append(
			summary.Crashes,
			runCrash{Path: crash.File, Cause: crash.Error, Language: language.Name},
		)
	}
	summary.sortEntries()
	return summary, nil
}

// excludedNamedLimit is how many excluded files of one reason are named before they are counted, for the
// reasons nobody expects checked. A gap's files are always named.
const excludedNamedLimit = 5

// writeExcluded says which files the project record left out, once, under the lint line when
// there is one and above the phase line when there is not: a file nobody checked is a coverage fact
// whether or not lint got to run.
//
// Grouped by reason, and counted past a handful. A package with a vendored library can print over a
// hundred lines of `vendored under Vendor/` between the lint line and the verdict, which buries the two
// lines a reader must act on under a hundred that all say one thing. A few files are named, because one
// file left out for a surprising reason is the case worth seeing; a hundred for the same reason are one
// fact.
//
// A file under a directory this run yields is left out, whatever its reason: the run of the Swift project
// there accounts for it, so the root's notes don't name an app's or a tool's files as checked by nothing. What
// remains, for a reason other than the ones the run's language says nobody expects checked, is the run's gap:
// listed for the footer and `--json`, and named here file by file however many share a reason, since the limit is
// for one fact said a hundred times and each file of a gap is one to act on. A language that names no such reasons
// keeps no gap (see contractLanguage.ExpectedExclusionReasons).
//
// A file another build checked was checked, so its line leads with the reason that says by which build, in place
// of "not checked": `checked by the freebsd/arm64 build: …/memory_other.go`, in a Go run of every build (#72n9mq0).
func (run *contractRun) writeExcluded() {
	if run.excludedPrinted || run.project == nil {
		return
	}
	run.excludedPrinted = true

	filesByReason := map[string][]string{}
	reasons := []string{}
	add := func(file string, reason string) {
		if _, seen := filesByReason[reason]; !seen {
			reasons = append(reasons, reason)
		}
		filesByReason[reason] = append(filesByReason[reason], file)
	}
	var gap []uncheckedContractFile
	gapReasons := map[string]bool{}
	for _, excluded := range run.project.Excluded {
		// Resolved, since the child standardizes its paths as Foundation spells them, `/tmp` where this
		// process may hold `/private/tmp`, and the yielded directories are resolved too.
		if len(run.yieldedDirectories) > 0 && yieldsFile(run.yieldedDirectories, resolvedPath(excluded.File)) {
			continue
		}
		reason := excluded.Reason
		why, compiledUnlinted := run.notLinted[excluded.File]
		if compiledUnlinted && run.language.checkedElsewhere(reason) {
			// The project record said another build checks it before any build ran; the lint record says no rule
			// ran on it, so it is a file not checked, with why.
			reason = "not linted: " + why
		}
		add(excluded.File, reason)
		if kind, ignored := project.IgnoredKindOf(reason); ignored {
			if kind == "" {
				kind = "none"
			}
			if run.invocation.summary.ExcludedByIgnorePatterns == nil {
				run.invocation.summary.ExcludedByIgnorePatterns = map[string]int{}
			}
			run.invocation.summary.ExcludedByIgnorePatterns[kind]++
		}
		if run.language.ExpectedExclusionReasons != nil && !run.language.expectsExcluded(reason) {
			gap = append(gap, uncheckedContractFile{File: excluded.File, Reason: reason, Language: run.language.Name})
			gapReasons[reason] = true
		}
	}
	run.invocation.summary.Gaps.Unchecked = gap
	run.countExcludedWhenNothingChecked()
	// A file the child could not read is printed the way an excluded file is, because to a reader it is
	// the same fact: a file nothing checked, and why.
	for _, unreadable := range run.unreadable {
		add(unreadable.File, "could not be read: "+unreadable.Error)
	}
	sort.Strings(reasons)
	for _, reason := range reasons {
		files := filesByReason[reason]
		if run.language.checkedElsewhere(reason) {
			if len(files) > excludedNamedLimit {
				fmt.Fprintf(accountOutput(run.invocation, run.out), "  %s: %d files\n", reason, len(files))
				continue
			}
			for _, file := range files {
				fmt.Fprintf(accountOutput(run.invocation, run.out), "  %s: %s\n", reason, file)
			}
			continue
		}
		if len(files) > excludedNamedLimit && !gapReasons[reason] {
			fmt.Fprintf(accountOutput(run.invocation, run.out), "  not checked: %d files (%s)\n", len(files), reason)
			continue
		}
		for _, file := range files {
			fmt.Fprintf(accountOutput(run.invocation, run.out), "  not checked: %s (%s)\n", file, reason)
		}
	}
}
