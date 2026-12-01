package front_door

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/command_line/streams"
)

const openReportVariable = "COHERE_OPEN_REPORT"

// launchEditor is injected into report.open by tests. No shell interprets source file names.
func launchEditor(invocation *cohereInvocation, paths []string) error {
	editor, lookPathError := invocation.lookPath("code")
	if lookPathError != nil {
		return fmt.Errorf("code is not on PATH")
	}
	command := exec.Command(editor, append([]string{"--"}, paths...)...)
	placeChild(command, invocation.childEnvironment(), invocation.workingDirectory)
	command.Stdout = invocation.streams.errorsFile
	command.Stderr = invocation.streams.errorsFile
	// The editor's launcher writes to the terminal itself, so what this run said first is delivered first.
	streams.Show(invocation.streams.output)
	streams.Show(invocation.streams.errors)
	return command.Run()
}

// finishOpen runs before the dispatcher gets its verdict. An editor failure never changes it.
//
// Mutates: invocation the run's open report is finished once, here
func finishOpen(invocation *cohereInvocation) {
	report := invocation.open
	if report == nil {
		return
	}
	invocation.open = nil
	if path := invocation.environmentValue(openReportVariable); path != "" {
		contents, reportError := json.Marshal(report)
		if reportError == nil {
			reportError = os.WriteFile(path, contents, 0o600)
		}
		if reportError != nil {
			fmt.Fprintf(
				invocation.streams.errors,
				"cohere: %s\n",
				sentence.FromError(fmt.Errorf("returning files to open: %w", reportError)),
			)
		}
		return
	}
	report.open(invocation.streams.errors, func(paths []string) error { return launchEditor(invocation, paths) })
}

func readOpenReport(path string) *openReport {
	report := &openReport{}
	contents, readError := os.ReadFile(path)
	if readError == nil {
		if json.Unmarshal(contents, report) != nil {
			return &openReport{}
		}
	}
	return report
}
