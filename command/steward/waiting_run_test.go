package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitingRun is a steward run a test started to wait in line, with what it says going to a file of its own, so
// the test can read that it waits while it still does, rather than sleep long enough to guess it does.
type waitingRun struct {
	output  string
	process *os.Process
	// ended closes once the run has ended, and waitError holds how, written before the close.
	ended     chan struct{}
	waitError error
}

// startWaitingRun starts the binary at path with arguments in environment, with what it says going to a file of its
// own.
func startWaitingRun(test *testing.T, environment []string, path string, arguments ...string) (*waitingRun, error) {
	test.Helper()
	run := &waitingRun{output: filepath.Join(test.TempDir(), "output"), ended: make(chan struct{})}
	file, createError := os.Create(run.output)
	if createError != nil {
		return nil, createError
	}
	command := exec.Command(path, arguments...)
	command.Env, command.Stdout, command.Stderr = environment, file, file
	startError := command.Start()
	// The child writes through its own copy of the descriptor, so this one closes once the child has it.
	if closeError := file.Close(); closeError != nil && startError == nil {
		test.Error(closeError)
	}
	if startError != nil {
		return nil, startError
	}
	run.process = command.Process
	go func() {
		run.waitError = command.Wait()
		close(run.ended)
	}()
	// A test that fails before it ends the run leaves nothing running: its own child, stopped through the handle Start
	// gave, never a pid read from anywhere, and waited for, so no run waits in a line that is never freed after the
	// test is gone.
	test.Cleanup(func() {
		select {
		case <-run.ended:
		default:
			// Ignored: a child that ended between the look and the kill has nothing left to stop.
			_ = command.Process.Kill()
			<-run.ended
		}
	})
	return run, nil
}

// waitsInLine returns once the run has said its place in line, which a run prints only after it found every slot
// held, and reports whether it did: false is a run that ended without saying so. waiterBound only keeps a run that
// neither waits nor ends from hanging the test.
func (run *waitingRun) waitsInLine(test *testing.T) bool {
	test.Helper()
	deadline := time.After(waiterBound)
	for {
		if strings.Contains(run.said(test), " in line of ") {
			return true
		}
		select {
		case <-run.ended:
			return strings.Contains(run.said(test), " in line of ")
		case <-deadline:
			return false
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// said is everything the run has said so far.
func (run *waitingRun) said(test *testing.T) string {
	test.Helper()
	return string(readMaybeMissing(test, run.output))
}

// end waits for the run to end and returns how it ended, or that it hadn't within waiterBound.
func (run *waitingRun) end() error {
	return run.endWithin(waiterBound)
}

// endWithin waits for the run to end and returns how it ended, or that it hadn't within bound, so a run that waits
// forever fails its test in the test's own words rather than holding the whole package to go test's timeout.
func (run *waitingRun) endWithin(bound time.Duration) error {
	select {
	case <-run.ended:
		return run.waitError
	case <-time.After(bound):
		return fmt.Errorf("not at all: it still waited after %s", bound)
	}
}
