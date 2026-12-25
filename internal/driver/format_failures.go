package driver

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/format/printing"
)

// formatterRuleName is what a formatter's crash names where a rule's names its rule, as every finding of the
// formatter's does.
const formatterRuleName = "format"

// reportFormatFailures says each file the formatter failed on in a run that checks more than formatting, returning how
// many findings it added. A run of formatting alone says them itself (reportFormatOnly).
//
// A formatter that broke is cohere's bug, so the file joins the run's crashes, which nameFixCrashes names at its end
// and which fail it (#rekp998). A file whose format options were refused is the project's to fix, so it's a finding
// with the refusal's own words. A file that doesn't parse, or that the fix phase couldn't read, waits for the types
// phase, which may report it first (reportUnparsed).
//
// Mutates: invocation the crashes wait on it for the run's end, the unparsed files for the types phase's, and the
// findings join its summary's
func reportFormatFailures(
	invocation *cohereInvocation,
	out *bufio.Writer,
	summary edit.Summary,
	formatter fileFormatter,
) int {
	if formatter == nil {
		// The run was asked not to format, so what a formatter would have read is not its to say.
		return 0
	}
	for _, fileName := range summary.FilesFailed {
		invocation.unparsed = append(invocation.unparsed, unparsedFile(formatter, fileName, notProcessedReason))
	}
	var refused []uncheckedFile
	held := 0
	for _, file := range summary.NotTransformed {
		printTransformHolds(invocation, out, file)
		held += len(file.Holds)
		if isUnreadSkip(file.Reason) {
			invocation.unparsed = append(invocation.unparsed, unparsedFile(formatter, file.FileName, file.Reason))
		}
		if file.Outcome != edit.NotTransformedFailed {
			continue
		}
		if _, optionsError := formatter.OptionsFingerprint(file.FileName); optionsError != nil {
			refused = append(refused, uncheckedFile{FileName: file.FileName, Reason: optionsError.Error()})
			continue
		}
		invocation.fixCrashes = append(invocation.fixCrashes, runCrash{
			Path:       filepath.Clean(file.FileName),
			Rule:       formatterRuleName,
			Cause:      formatFailureCause(file),
			Formatting: true,
		})
	}
	printUnchecked(invocation, out, refused)
	invocation.summary.Findings += held + len(refused)
	return held + len(refused)
}

// printTransformHolds reports what a file wasn't formatted for, each where it stands.
func printTransformHolds(invocation *cohereInvocation, out *bufio.Writer, file edit.NotTransformedFile) {
	for _, hold := range file.Holds {
		printFinding(invocation, out, runFinding{
			Path:      file.FileName,
			Line:      hold.Line,
			Column:    hold.Column,
			Severity:  "error",
			Rule:      "format",
			MessageId: "parted",
			Message:   hold.Words,
		}, fmt.Sprintf("%s:%d:%d - %s [format/parted]\n", file.FileName, hold.Line, hold.Column, hold.Words))
	}
}

// formatFailureCause is why the formatter failed on file, without the words that say only that it did and without the
// file's own name, so one defect met on many files reads as one cause (writeCrashGroups).
func formatFailureCause(file edit.NotTransformedFile) string {
	cause := file.Reason
	if inner, isWrapped := strings.CutPrefix(cause, edit.ReasonTransformFailed+" ("); isWrapped {
		cause = strings.TrimSuffix(inner, ")")
	}
	return strings.TrimPrefix(cause, fmt.Sprintf("formatting %s: ", file.FileName))
}

// unparsedFile is a file the run could not read, at the line where its parser stopped and with that parser's words.
// The fix phase's summary keeps neither, so the formatter is asked about the file once more, which only a broken file
// costs. Where it now has another answer, the file having been saved since, or none, the file is said with reason.
func unparsedFile(formatter fileFormatter, fileName string, reason string) uncheckedFile {
	unparsed := uncheckedFile{FileName: fileName, Reason: reason}
	text, readError := os.ReadFile(fileName)
	if readError != nil {
		return unparsed
	}
	_, formatError := formatter.Format(fileName, string(text))
	if failure, isSyntax := printing.SyntaxFailureOf(formatError); isSyntax {
		words, _, _ := strings.Cut(failure.Reason, "\n")
		unparsed.Reason = "it doesn't parse: " + strings.TrimSuffix(words, ":")
		unparsed.Line, unparsed.Column = failure.Line, failure.Column
	}
	var freed native.FreedDirectiveError
	if errors.As(formatError, &freed) {
		unparsed.Reason = freed.Error()
		unparsed.Line, unparsed.Column = freed.Line, freed.Column
	}
	return unparsed
}

// reportUnparsed says each file the run could not parse that the types phase didn't report, as a finding, returning how
// many it added (#5cpafvg). Only the formatter reads a stylesheet, a YAML or GraphQL file, or a JSON file
// nothing imports, so without this a broken one ended green. typeErrorFiles are the files the types phase reported in,
// none when it didn't run.
//
// Mutates: invocation the findings join its summary's, and no unparsed file waits any longer
func reportUnparsed(invocation *cohereInvocation, out *bufio.Writer, typeErrorFiles map[string]bool) int {
	isReported := map[string]bool{}
	for fileName := range typeErrorFiles {
		isReported[filepath.Clean(fileName)] = true
	}
	unreported := slices.DeleteFunc(invocation.unparsed, func(file uncheckedFile) bool {
		return isReported[filepath.Clean(file.FileName)]
	})
	invocation.unparsed = nil
	slices.SortFunc(unreported, func(first uncheckedFile, second uncheckedFile) int {
		return strings.Compare(first.FileName, second.FileName)
	})
	printUnchecked(invocation, out, unreported)
	invocation.summary.Findings += len(unreported)
	return len(unreported)
}
