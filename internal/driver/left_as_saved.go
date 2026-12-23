package driver

import (
	"bufio"
	"fmt"
	"os"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
)

// reportLeftAsSaved prints a finding for each file a run that writes left as somebody saved it while the run worked on
// it (edit.FileResult.LeftAsSaved), counts it in the summary, and returns how many there were (#8x4e32d).
//
// A finding, so the run fails and every view names the file: its fixes and its format did not land, and a run that
// exited 0 over it would read as a tree that is finished.
//
// Mutates: invocation each finding is counted in the run's summary
func reportLeftAsSaved(invocation *cohereInvocation, out *bufio.Writer, fileNames []string) int {
	const message = "somebody saved this file while this run was fixing it, so it was left as they saved it, without " +
		"this run's changes; run cohere again"
	for _, fileName := range fileNames {
		printFinding(invocation, out,
			runFinding{
				Path:      fileName,
				Line:      1,
				Column:    1,
				Severity:  "error",
				Rule:      "fix",
				MessageId: "left-as-saved",
				Message:   message,
			},
			fmt.Sprintf("%s:1:1 - %s [fix/left-as-saved]\n", fileName, message))
	}
	invocation.summary.Findings += len(fileNames)
	if len(fileNames) > 0 {
		// Said of a moment that is over: the next run may find the file still, and fixes it.
		declineRunCache(invocation, "a file was saved while the run was fixing it")
	}
	return len(fileNames)
}

// savedDuringFormat is transform with a test instrument in it: the file COHERE_TEST_SAVE_DURING_FORMAT names gains a
// line each time it is formatted, as if somebody saved it then, after the run read it and before the run writes it. See
// TestAFileSavedUnderEveryWriteIsLeftAsSavedAndFailsTheRun. Without the variable it is transform itself.
func savedDuringFormat(invocation *cohereInvocation, transform edit.Transform) edit.Transform {
	saved := invocation.environmentValue("COHERE_TEST_SAVE_DURING_FORMAT")
	if saved == "" {
		return transform
	}
	return func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		formatted, transformError := transform(fileName, text, parsed)
		if fileName != saved || transformError != nil {
			return formatted, transformError
		}
		file, openError := os.OpenFile(saved, os.O_APPEND|os.O_WRONLY, 0)
		if openError != nil {
			return "", fmt.Errorf("saving %s as a test asked: %w", saved, openError)
		}
		_, writeError := file.WriteString(saveDuringFormatLine)
		if closeError := file.Close(); writeError == nil {
			writeError = closeError
		}
		return formatted, writeError
	}
}

// saveDuringFormatLine is the line each save of savedDuringFormat appends, blank so it is valid in every language.
const saveDuringFormatLine = "\n"
