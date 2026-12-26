package driver

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/edit"
)

func (run *contractRun) acceptFinding(record *contractFindingRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a finding record in a %s run", run.mode)
	}
	if record.File == "" || record.Line < 1 || record.Column < 1 {
		return fmt.Errorf(
			"a finding with no position (file %q, line %d, column %d)",
			record.File,
			record.Line,
			record.Column,
		)
	}
	run.findings++
	run.findingsInPhase++
	// A compiler finding is a type error, as the TypeScript run counts its own; the rest are findings.
	// The contract spells the severities error and warning; the view spells a warning warn, as the settings do.
	severity := "error"
	if record.Severity == "warning" {
		severity = "warn"
	}
	rule, messageId := record.Rule, record.MessageId
	if record.Source == "compiler" {
		run.invocation.summary.TypeErrors++
		if rule != "" {
			rule = "#" + rule
		} else {
			rule = run.language.CompilerLabel
		}
	} else {
		run.invocation.summary.Findings++
	}
	printFindingOffering(run.invocation, run.out,
		runFinding{
			Path:      record.File,
			Line:      record.Line,
			Column:    record.Column,
			Severity:  severity,
			Rule:      rule,
			MessageId: messageId,
			Message:   singleLineDescription(record.Message),
		},
		contractSuggestions(record, run.language.DropsByteOrderMark),
		contractFindingLine(record)+"\n")
	return nil
}

// contractFindingLine is one finding as one line, in the shape the TypeScript printers use.
//
// A compiler finding reads like tsc's `file:line:col - error TS2322: message`, with the compiler's group
// where the code goes, as swiftc writes its warning groups. A rule or format finding reads like a
// TypeScript rule finding, `[rule/messageId]` at the end. Newlines in the message are collapsed, for the
// reason printRuleDiagnostic gives.
func contractFindingLine(record *contractFindingRecord) string {
	position := fmt.Sprintf("%s:%d:%d", record.File, record.Line, record.Column)
	message := singleLineDescription(record.Message)
	if record.Source == "compiler" {
		line := fmt.Sprintf("%s - %s: %s", position, record.Severity, message)
		if record.Rule != "" {
			line += fmt.Sprintf(" [#%s]", record.Rule)
		}
		return line
	}
	return fmt.Sprintf("%s - %s [%s/%s]", position, message, record.Rule, record.MessageId)
}

// unusedPlace refuses an --unused report record anywhere but between the lint phase record and the
// unused one, where the contract puts the report.
func (run *contractRun) unusedPlace(kind string) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("an %s record in a %s run", kind, run.mode)
	}
	if run.nextPhase >= len(phaseOrder) || phaseOrder[run.nextPhase] != phaseUnused {
		return fmt.Errorf("an %s record outside the unused phase, which comes after lint", kind)
	}
	return nil
}

func (run *contractRun) acceptUnused(record *contractUnusedRecord) error {
	if unusedPlaceError := run.unusedPlace("unused"); unusedPlaceError != nil {
		return unusedPlaceError
	}
	if record.File == "" || record.Line < 1 || record.Column < 1 || record.Rule == "" || record.Subject == "" {
		return fmt.Errorf(
			"an unused record missing its file, position, rule or subject (file %q, line %d, column %d, rule %q)",
			record.File,
			record.Line,
			record.Column,
			record.Rule,
		)
	}
	run.unusedPending = append(run.unusedPending, *record)
	return nil
}

// acceptUnusedCoverage prints one rule's section of the report: its items, counted and sorted, then what
// it looked at and what it could not.
func (run *contractRun) acceptUnusedCoverage(record *contractUnusedCoverageRecord) error {
	if unusedPlaceError := run.unusedPlace("unusedCoverage"); unusedPlaceError != nil {
		return unusedPlaceError
	}
	if record.Rule == "" || record.Found == nil {
		return fmt.Errorf("an unusedCoverage record missing its rule or found count")
	}
	items := []contractUnusedRecord{}
	for _, pending := range run.unusedPending {
		if pending.Rule == record.Rule {
			items = append(items, pending)
		}
	}
	if len(items) != len(run.unusedPending) {
		return fmt.Errorf("unused records of another rule arrived before the coverage record for %s", record.Rule)
	}
	if *record.Found != len(items) {
		return fmt.Errorf(
			"the unusedCoverage record for %s counts %d found and %d unused records came with it",
			record.Rule,
			*record.Found,
			len(items),
		)
	}
	run.unusedPending = nil
	run.unusedCoverage++

	// The dashes here and in the items below are escaped, not changed: the report is in the TypeScript unused report's
	// shape (internal/typescript_language/unused_exports/report.go, documentation/contract/Contract.md), so the two
	// print the same bytes.
	if !run.unusedHeadingPrinted {
		run.unusedHeadingPrinted = true
		fmt.Fprintf(run.out, "\nunused: a report, not a gate \u2014 nothing here fails a build\n")
	}
	// File, line, then column, so two items on one line print in the same order on every run.
	sort.SliceStable(items, func(first, second int) bool {
		if items[first].File != items[second].File {
			return items[first].File < items[second].File
		}
		if items[first].Line != items[second].Line {
			return items[first].Line < items[second].Line
		}
		return items[first].Column < items[second].Column
	})
	if len(items) > 0 {
		fmt.Fprintf(run.out, "\n  %s \u2014 %d\n", swiftUnusedSection(record.Rule), len(items))
		for _, item := range items {
			fmt.Fprintf(run.out, "    %s:%d:%d \u2014 %s\n", item.File, item.Line, item.Column, item.Subject)
		}
	}
	fmt.Fprintf(
		run.out,
		"  looked at %d files and %d %s (%s)\n",
		record.FilesChecked,
		record.Checked,
		swiftUnusedNoun(record.Rule),
		record.Rule,
	)
	for _, reason := range sortedKeys(record.FilesNotChecked) {
		fmt.Fprintf(
			run.out,
			"  not checked for unused %s: %d files (%s)\n",
			swiftUnusedNoun(record.Rule),
			record.FilesNotChecked[reason],
			reason,
		)
	}
	for _, reason := range sortedKeys(record.Skipped) {
		fmt.Fprintf(
			run.out,
			"  never reported: %d %s (%s)\n",
			record.Skipped[reason],
			swiftUnusedNoun(record.Rule),
			reason,
		)
	}
	return nil
}

// swiftUnusedWords holds each known rule's heading and the noun for what it judges, in the TypeScript
// report's words. A rule not listed here prints under its own id and counts "items", so a new rule never
// reads under another rule's heading.
var swiftUnusedWords = map[string]struct{ section, noun string }{
	"cohere-swift/correctness-no-unused-import":      {"imports nothing uses", "imports"},
	"cohere-swift/correctness-no-unused-declaration": {"declarations nothing uses", "declarations"},
}

// swiftUnusedSection is the heading of one rule's items.
func swiftUnusedSection(rule string) string {
	if words, known := swiftUnusedWords[rule]; known {
		return words.section
	}
	return rule
}

// swiftUnusedNoun names what a rule judges, for its coverage line.
func swiftUnusedNoun(rule string) string {
	if words, known := swiftUnusedWords[rule]; known {
		return words.noun
	}
	return "items"
}

func sortedKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (run *contractRun) acceptFix(record *contractFixRecord) error {
	if run.mode != contractModeCheck {
		return fmt.Errorf("a fix record in a %s run", run.mode)
	}
	// The child's numbers fed to the summary the TypeScript run prints, so the line and its rules
	// (the refusal breakdown beside the refusal count, formatting counted apart from fixes) are the
	// ones edit.Summary already keeps.
	summary := edit.Summary{
		FilesConsidered:       record.FilesConsidered,
		FilesChanged:          record.FilesRewritten,
		FixesApplied:          record.FixesApplied,
		FixesRefused:          record.FixesRefused,
		RefusalsByReason:      record.RefusalsByReason,
		FilesTransformed:      record.FilesReformatted,
		FilesTransformSkipped: record.FilesNotFormatted,
		TransformSkipReasons:  record.NotFormattedReasons,
	}
	// True of the tree and produced by a phase, as a TypeScript run's fix line is, so a replay says which run they
	// came from (see provenanceTag).
	printProvenance(run.invocation, accountOutput(run.invocation, run.out), "%s\n", summary.String())
	printProvenance(run.invocation, accountOutput(run.invocation, run.out), "format scope: %s\n", record.FormatScope)
	run.filesRewritten += record.FilesRewritten
	// The gap a TypeScript run without a formatter names, said in the same marker: the fix line above counts every
	// file a `.swift-format` kept from formatting with the child's reason, and the footer says formatting was not
	// checked, as it does for a `--no-format` run.
	if record.FormattingNotChecked != "" {
		run.invocation.summary.Gaps.FormattingNotChecked = true
	}
	// Each by name with where it really is, as the files nothing checked are named, since a gap nobody can find is
	// half a gap. The footer counts them.
	if record.NotWritten != nil {
		for _, file := range *record.NotWritten {
			fmt.Fprintf(accountOutput(run.invocation, run.out), "  not written: %s → %s\n", file.File, file.RealPath)
		}
		run.notWritten = append(run.notWritten, *record.NotWritten...)
	}

	// A child from before the list sends none, and the run then states the counts alone: the footer
	// leaves out a cohered count it was not given, rather than print a zero it does not know.
	if record.ChangedFiles == nil {
		streams.Show(run.out)
		return nil
	}
	changed, changedFilesError := run.changedFiles(*record.ChangedFiles, record.FilesRewritten)
	if changedFilesError != nil {
		return changedFilesError
	}
	run.invocation.summary.Changed = changed
	printChangedFiles(run.invocation, run.out, changed)
	streams.Show(run.out)
	return nil
}

// changedFiles turns the fix record's list into the summary's, each path relative to the project root as a
// TypeScript run's are. It refuses a list whose length differs from the count the record states, a file
// named twice, and a file that neither a fix nor the formatter changed, since "N cohered" must be the list.
func (run *contractRun) changedFiles(files []contractChangedFile, rewritten int) ([]changedFile, error) {
	if len(files) != rewritten {
		return nil, fmt.Errorf("the fix record counts %d files rewritten and lists %d", rewritten, len(files))
	}
	root := ""
	if run.project != nil {
		root = run.project.Root
	}
	seen := map[string]bool{}
	changed := make([]changedFile, 0, len(files))
	for _, file := range files {
		if seen[file.File] {
			return nil, fmt.Errorf("the fix record lists %s twice", file.File)
		}
		seen[file.File] = true
		if len(file.FixedBy) == 0 && !file.Formatted {
			return nil, fmt.Errorf("the fix record lists %s as rewritten by no fix and not by the formatter", file.File)
		}
		path := file.File
		if relative, relativePathError := filepath.Rel(
			root,
			file.File,
		); root != "" && relativePathError == nil && !strings.HasPrefix(relative, "..") {
			path = relative
		}
		changed = append(changed, changedFile{
			Path:      path,
			Fixed:     len(file.FixedBy) > 0,
			Formatted: file.Formatted,
			FixedBy:   file.FixedBy,
		})
	}
	return changed, nil
}
