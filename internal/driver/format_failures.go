package driver

import (
	"bufio"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/edit"
)

// formatterRuleName is what a formatter's crash names where a rule's names its rule, as every finding of the
// formatter's does.
const formatterRuleName = "format"

// reportFormatFailures says each file the formatter failed on in a run that checks more than formatting, returning how
// many findings it added. A run of formatting alone says them itself (reportFormatOnly).
//
// A formatter that broke is cohere's bug, so the file joins the run's crashes, which nameFixCrashes names at its end
// and which fail it (#rekp998). A file whose format options were refused is the project's to fix, so it's a finding
// with the refusal's own words. A file that doesn't parse is neither: the formatter skips it, and the types phase
// reports it.
//
// Mutates: invocation the crashes wait on it for the run's end, and the findings join its summary's
func reportFormatFailures(
	invocation *cohereInvocation,
	out *bufio.Writer,
	summary edit.Summary,
	formatter fileFormatter,
) int {
	var refused []uncheckedFile
	for _, file := range summary.NotTransformed {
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
	invocation.summary.Findings += len(refused)
	return len(refused)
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
