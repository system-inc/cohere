package driver

import (
	"bufio"
	"fmt"

	"github.com/system-inc/cohere/internal/edit"
)

// `--format-only`: the fix phase narrowed to formatting, for the commit gate (#5eww5r8).
//
// The gate's question is one: would formatting change any file, in this repository or the nested
// repositories it reads? `--no-fix --format-all` answered it only beside the type and lint phases, so its
// exit was 1 on any lint finding, and www, which carries ten known ones, could not use it as a format gate
// at all. Gates scraped two human lines instead, which a rewording would have read as a confident 0.
//
// So the exit under `--no-fix --format-only` is formatting's alone. A file formatting would change is a
// finding, root and nested alike. So is a file the formatter could not read, because a gate that passes
// over a file nobody checked is the failure this exists to prevent: a walk that failed, a file that does
// not parse, a printer that broke or never settled. Skips that are not about the file, such as one
// outside the named paths or of a type the formatter does not handle, are not findings: those files
// were never the run's to check.

// uncheckedFile is a file a format-only run could not check, and why.
type uncheckedFile struct {
	FileName string
	Reason   string
	// Line and Column are where in the file its parser stopped, both counted from 1, or zero where nothing says.
	Line   int
	Column int
}

// notProcessedReason is why nothing is known of the formatting of a file the fix phase could not process at all.
const notProcessedReason = "the file could not be processed, so the formatter never read it"

// reportFormatOnly prints the files a format-only run could not check, each a finding, and sets its summary's counts
// from its format scope, returning how many findings it added.
//
// Mutates: invocation a format-only run's findings and file counts are its summary's
func reportFormatOnly(
	invocation *cohereInvocation,
	out *bufio.Writer,
	fixSummary edit.Summary,
	scope formatScope,
	recordUniverse []string,
	formatter fileFormatter,
) int {
	unchecked := formatOnlyUnchecked(fixSummary, scope)
	for index, file := range unchecked {
		if file.Reason == unparseableSkipReason || file.Reason == notProcessedReason {
			unchecked[index] = unparsedFile(formatter, file.FileName, file.Reason)
		}
	}
	printUnchecked(invocation, out, unchecked)
	invocation.summary.Findings += len(unchecked)
	invocation.summary.FilesInScope, invocation.summary.FilesChecked, invocation.summary.FilesCached =
		formatOnlyCounts(scope, recordUniverse)
	return len(unchecked)
}

// formatOnlyCounts is what a format-only run accounts for, since it builds no program to count: in scope, every file
// its format scope was drawn from, the record's whole universe when a record narrowed it; checked, those it formatted
// this run; cached, those the format record vouched for. The run's summary said 0 in scope while it formatted 1,137
// (#vyjvz9k).
func formatOnlyCounts(scope formatScope, recordUniverse []string) (inScope int, checked int, cached int) {
	inScope = len(scope.FileNames)
	if recordUniverse != nil {
		inScope = len(recordUniverse)
	}
	return inScope, len(scope.FileNames), inScope - len(scope.FileNames)
}

// formatOnlyUnchecked is every file the fix phase could not check for formatting, from its summary and its
// scope, sorted by name.
func formatOnlyUnchecked(summary edit.Summary, scope formatScope) []uncheckedFile {
	unchecked := []uncheckedFile{}
	if scope.failure != nil {
		// No file to name: the walk that would have named them failed, which is the finding.
		unchecked = append(
			unchecked,
			uncheckedFile{Reason: fmt.Sprintf("the format walk failed, so no file was checked: %v", scope.failure)},
		)
	}
	for _, file := range summary.NotTransformed {
		if file.Outcome == edit.NotTransformedFailed || file.Reason == unparseableSkipReason {
			unchecked = append(unchecked, uncheckedFile{FileName: file.FileName, Reason: file.Reason})
		}
	}
	// A file the child could not process at all never reached the formatter, and one whose formatted text
	// did not parse was refused. Either way nothing about its formatting is known.
	for _, fileName := range summary.FilesFailed {
		unchecked = append(unchecked, uncheckedFile{
			FileName: fileName,
			Reason:   notProcessedReason,
		})
	}
	for _, refused := range summary.FilesRefused {
		unchecked = append(unchecked, uncheckedFile{FileName: refused.FileName, Reason: edit.ReasonParseFailure})
	}
	return unchecked
}

// nestedUnchecked is the nested check's unreadable files, in the same shape, naming their repository.
func nestedUnchecked(check nestedDriftCheck) []uncheckedFile {
	unchecked := make([]uncheckedFile, 0, len(check.Unchecked))
	for _, file := range check.Unchecked {
		unchecked = append(unchecked, uncheckedFile{
			FileName: file.FileName,
			Reason:   fmt.Sprintf("in nested repository %s, %s", file.Repository, file.Reason),
		})
	}
	return unchecked
}

// printUnchecked reports each file as a finding, in the shape every other finding prints.
func printUnchecked(invocation *cohereInvocation, out *bufio.Writer, unchecked []uncheckedFile) {
	for _, file := range unchecked {
		if file.FileName == "" {
			printFinding(invocation, out,
				runFinding{
					Severity:  "error",
					Rule:      "format",
					MessageId: "unchecked",
					Message:   "the formatter could not check this run: " + file.Reason,
				},
				fmt.Sprintf("cohere: the formatter could not check this run: %s [format/unchecked]\n", file.Reason))
			continue
		}
		line, column := max(file.Line, 1), max(file.Column, 1)
		printFinding(invocation, out,
			runFinding{
				Path:      file.FileName,
				Line:      line,
				Column:    column,
				Severity:  "error",
				Rule:      "format",
				MessageId: "unchecked",
				Message:   "the formatter could not check this file: " + file.Reason,
			},
			fmt.Sprintf(
				"%s:%d:%d - the formatter could not check this file: %s [format/unchecked]\n",
				file.FileName,
				line,
				column,
				file.Reason,
			))
	}
}
