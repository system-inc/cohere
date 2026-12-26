//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

// askedNamedWorktree is a steward worktree that runs beside the test: what it said so far, and its end.
type askedNamedWorktree struct {
	fixture *repositoryFixture
	command *exec.Cmd
	output  string
	errors  string
}

// asksForWorktree starts steward worktree with arguments in the fixture's repository, and doesn't wait for it.
func asksForWorktree(fixture *repositoryFixture, arguments ...string) *askedNamedWorktree {
	fixture.test.Helper()
	folder := fixture.test.TempDir()
	asked := &askedNamedWorktree{fixture: fixture, output: filepath.Join(folder, "output"),
		errors: filepath.Join(folder, "errors")}
	output, outputError := os.Create(asked.output)
	errorStream, errorsError := os.Create(asked.errors)
	if createError := errors.Join(outputError, errorsError); createError != nil {
		fixture.test.Fatal(createError)
	}
	asked.command = exec.Command(fixture.wrapper, append([]string{"worktree"}, arguments...)...)
	asked.command.Dir, asked.command.Env = fixture.repository, fixture.environment
	asked.command.Stdout, asked.command.Stderr = output, errorStream
	fixture.waitsForDeleter()
	startError := asked.command.Start()
	// The steward started holds files of its own by now.
	if closeError := errors.Join(startError, output.Close(), errorStream.Close()); closeError != nil {
		fixture.test.Fatal(closeError)
	}
	fixture.test.Cleanup(func() {
		if asked.command.ProcessState == nil {
			// Ignored: a test that stopped before it waited for this one has failed, and a killed process waits as an
			// error.
			_ = errors.Join(asked.command.Process.Kill(), asked.command.Wait())
		}
	})
	return asked
}

// said is what it wrote on standard error so far.
func (asked *askedNamedWorktree) said() string {
	asked.fixture.test.Helper()
	contents, readError := os.ReadFile(asked.errors)
	if readError != nil {
		asked.fixture.test.Fatal(readError)
	}
	return string(contents)
}

// printed is what it wrote on standard output so far.
func (asked *askedNamedWorktree) printed() string {
	asked.fixture.test.Helper()
	contents, readError := os.ReadFile(asked.output)
	if readError != nil {
		asked.fixture.test.Fatal(readError)
	}
	return string(contents)
}

// ends waits for it to end, and returns what it printed on each stream and its exit code.
func (asked *askedNamedWorktree) ends() (string, string, int) {
	asked.fixture.test.Helper()
	runError := asked.command.Wait()
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		asked.fixture.test.Fatalf("running steward worktree: %v", runError)
	}
	return asked.printed(), asked.said(), asked.command.ProcessState.ExitCode()
}
