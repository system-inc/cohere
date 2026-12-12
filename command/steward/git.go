package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// exitCodeOf is the exit code runError, a command's, says, saying on streams.Errors an error that is no exit.
func exitCodeOf(runError error) int {
	return exitCodeSaying(runError, streams.Errors)
}

// exitCodeSaying is exitCodeOf saying on errorStream, for a check beside the job's steps, which says nothing on a
// stream of the package's.
func exitCodeSaying(runError error, errorStream *bufio.Writer) int {
	var exited *exec.ExitError
	if errors.As(runError, &exited) {
		return exited.ExitCode()
	}
	fmt.Fprintf(errorStream, "steward: %v\n", runError)
	return 1
}

// gitReader runs git in a directory, the working directory when it is empty, and returns its trimmed output, as
// gitOutput does. A function that reads git takes one, so a run hands it gitOutput and a test hands it recorded answers
// (recordedGit), starting no git.
type gitReader func(directory string, arguments ...string) (string, error)

// gitOutput runs git in a directory, the working directory when it is empty, and returns its trimmed output.
func gitOutput(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, outputError := command.Output()
	if outputError != nil {
		return strings.TrimSpace(string(output)), fmt.Errorf(
			"git %s: %w: %s",
			strings.Join(arguments, " "),
			outputError,
			strings.TrimSpace(standardError.String()),
		)
	}
	return strings.TrimSpace(string(output)), nil
}

// gitCombined runs git in a directory and returns everything it printed.
func gitCombined(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	output, outputError := command.CombinedOutput()
	return strings.TrimSpace(string(output)), outputError
}

func shortCommit(commit string) string {
	if len(commit) > 8 {
		return commit[:8]
	}
	return commit
}
