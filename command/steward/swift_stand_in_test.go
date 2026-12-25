package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// swiftStandInVariable, in the environment of this package's test binary started under the name swift, tree-child or
// tree-grandchild, makes the binary that program's stand-in instead of running its tests (TestMain), the stand-in its
// value names. A test that asks for swift installs this binary under the name (linkThisTestBinary) and sets the
// variable, so it starts no program but its own: no shell, cat, sleep, touch or kill.
const swiftStandInVariable = "COHERE_DEV_SWIFT_STAND_IN"

// swiftStandInKind is which swift the test binary stands in for.
type swiftStandInKind string

const (
	// swiftStandInTests is the integrate job's Swift tests' swift (swiftStandInRun).
	swiftStandInTests swiftStandInKind = "Tests"
	// swiftStandInTree is a swift whose processes the sampler reads (swiftStandInTreeRun).
	swiftStandInTree swiftStandInKind = "Tree"
	// swiftStandInMarking is the Swift tests' swift that also marks when it ran (swiftStandInRun).
	swiftStandInMarking swiftStandInKind = "Marking"
)

// swiftStandInSetting is the environment entry that makes the test binary named swift the stand-in kind names.
func swiftStandInSetting(kind swiftStandInKind) string {
	return swiftStandInVariable + "=" + string(kind)
}

// swiftStandInSleep is how long the marking swift, with `swift.sleeps`, waits for an interrupt before it goes on.
const swiftStandInSleep = 60 * time.Second

// swiftTreeGrandchildLife is how long tree-grandchild lives: eight of the sampler's reads, so a loaded box still reads
// it alive.
const swiftTreeGrandchildLife = 2 * time.Second

// servedSwiftStandIn is TestMain's check for a stand-in: when swiftStandInVariable is set and the binary was started
// as swift, tree-child or tree-grandchild, it runs as that stand-in and returns its exit code and true. A package run
// sets no such variable and names its binary none of those, so it returns false and runs the tests.
func servedSwiftStandIn() (int, bool) {
	kind, set := os.LookupEnv(swiftStandInVariable)
	if !set {
		return 0, false
	}
	replies := os.Getenv("INTEGRATE_JOB_REPLIES")
	switch name := filepath.Base(os.Args[0]); {
	case name == "swift" && (kind == string(swiftStandInTests) || kind == string(swiftStandInMarking)):
		return swiftStandInRun(replies, os.Args[1:], kind == string(swiftStandInMarking)), true
	case name == "swift" && kind == string(swiftStandInTree):
		return swiftStandInTreeRun(replies), true
	case name == "tree-child" && kind == string(swiftStandInTree):
		return swiftStandInTreeChild(replies, "tree-grandchild", "the child ended\n"), true
	case name == "tree-grandchild" && kind == string(swiftStandInTree):
		time.Sleep(swiftTreeGrandchildLife)
		return swiftStandInPrinted("the grandchild ended\n"), true
	}
	return 0, false
}

// swiftStandInRun is the Swift tests' swift: it appends its arguments, joined by spaces, to `swift.calls` and keeps
// them one a line in `swift.arguments` and its environment, one variable a line, in `swift.environment`, prints
// `swift.reply` and exits `swift.exit`, 0 when there is none. Marking, it
// first writes `swift.before-tests-ended` when the Go tests had not yet written `tests.ended`, and writes
// `swift.started` once it runs; with `swift.sleeps` it waits swiftStandInSleep first, writing `swift.interrupted` and
// exiting 130 when it is interrupted, and `swift.slept` when the wait ran out.
func swiftStandInRun(replies string, arguments []string, marking bool) int {
	if marking {
		if _, statError := os.Stat(filepath.Join(replies, "tests.ended")); errors.Is(statError, fs.ErrNotExist) {
			if touchError := touched(filepath.Join(replies, "swift.before-tests-ended")); touchError != nil {
				return swiftStandInFailed(touchError)
			}
		}
	}
	calls, openError := os.OpenFile(filepath.Join(replies, "swift.calls"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if openError != nil {
		return swiftStandInFailed(openError)
	}
	_, callsError := calls.WriteString(strings.Join(arguments, " ") + "\n")
	if closeError := calls.Close(); callsError == nil {
		callsError = closeError
	}
	if callsError != nil {
		return swiftStandInFailed(callsError)
	}
	// One a line, and a lone newline for none, as printf '%s\n' writes them.
	lines := "\n"
	if len(arguments) > 0 {
		lines = strings.Join(arguments, "\n") + "\n"
	}
	if writeError := os.WriteFile(filepath.Join(replies, "swift.arguments"), []byte(lines), 0o644); writeError != nil {
		return swiftStandInFailed(writeError)
	}
	if writeError := os.WriteFile(filepath.Join(replies, "swift.environment"),
		[]byte(strings.Join(os.Environ(), "\n")+"\n"), 0o644); writeError != nil {
		return swiftStandInFailed(writeError)
	}
	if marking {
		if code, interrupted := swiftStandInMarked(replies); interrupted {
			return code
		}
	}
	reply, replyError := os.ReadFile(filepath.Join(replies, "swift.reply"))
	if replyError != nil && !errors.Is(replyError, fs.ErrNotExist) {
		return swiftStandInFailed(replyError)
	}
	if code := swiftStandInPrinted(string(reply)); code != 0 {
		return code
	}
	exit, exitError := os.ReadFile(filepath.Join(replies, "swift.exit"))
	if errors.Is(exitError, fs.ErrNotExist) {
		return 0
	}
	if exitError != nil {
		return swiftStandInFailed(exitError)
	}
	code, parseError := strconv.Atoi(strings.TrimSpace(string(exit)))
	if parseError != nil {
		return swiftStandInFailed(parseError)
	}
	return code
}

// swiftStandInMarked writes the marking swift's `swift.started`, after waiting out `swift.sleeps` when it is there,
// and returns the code to exit and true when it ended there, interrupted or failing.
func swiftStandInMarked(replies string) (int, bool) {
	if _, statError := os.Stat(filepath.Join(replies, "swift.sleeps")); statError != nil {
		if touchError := touched(filepath.Join(replies, "swift.started")); touchError != nil {
			return swiftStandInFailed(touchError), true
		}
		return 0, false
	}
	// Caught before `swift.started` is written, so an interrupt the moment a test sees it is never missed.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	if touchError := touched(filepath.Join(replies, "swift.started")); touchError != nil {
		return swiftStandInFailed(touchError), true
	}
	select {
	case <-interrupts:
		if touchError := touched(filepath.Join(replies, "swift.interrupted")); touchError != nil {
			return swiftStandInFailed(touchError), true
		}
		return 130, true
	case <-time.After(swiftStandInSleep):
	}
	if touchError := touched(filepath.Join(replies, "swift.slept")); touchError != nil {
		return swiftStandInFailed(touchError), true
	}
	return 0, false
}

// swiftStandInTreeRun is a swift whose processes the sampler reads: it runs tree-child, which runs tree-grandchild,
// each this binary under that name in the replies directory, then prints `swift.reply` and exits 1. Each waits on the
// child it started, so each stays a process of its own and the sampler reads three pids in a chain.
func swiftStandInTreeRun(replies string) int {
	if code := swiftStandInTreeChild(replies, "tree-child", ""); code != 0 {
		return code
	}
	reply, replyError := os.ReadFile(filepath.Join(replies, "swift.reply"))
	if replyError != nil {
		return swiftStandInFailed(replyError)
	}
	if code := swiftStandInPrinted(string(reply)); code != 0 {
		return code
	}
	return 1
}

// swiftStandInTreeChild runs this binary as the program named child in the replies directory, on this process's
// streams and environment, waits for it, then prints after. A child that ends with an error is said on standard error
// and the stand-in goes on, as a shell line does.
func swiftStandInTreeChild(replies string, child string, after string) int {
	program := exec.Command(filepath.Join(replies, child))
	program.Stdout, program.Stderr = os.Stdout, os.Stderr
	if runError := program.Run(); runError != nil {
		// Ignored: standard error is where this would be said, so a failed write has nowhere else to go.
		_, _ = fmt.Fprintf(os.Stderr, "the swift stand-in's %s ended: %v\n", child, runError)
	}
	return swiftStandInPrinted(after)
}

// swiftStandInPrinted writes text to standard output, returning 0, or 2 when the write fails.
func swiftStandInPrinted(text string) int {
	if _, writeError := os.Stdout.WriteString(text); writeError != nil {
		return swiftStandInFailed(writeError)
	}
	return 0
}

// swiftStandInFailed says on standard error what the stand-in couldn't do and returns 2, the code it exits with.
func swiftStandInFailed(failure error) int {
	// Ignored: standard error is where this would be said, so a failed write has nowhere else to go.
	_, _ = fmt.Fprintf(os.Stderr, "the swift stand-in failed: %v\n", failure)
	return 2
}

// touched makes path an empty file when it isn't one already, and leaves one that is as it is, as touch does.
func touched(path string) error {
	file, openError := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o644)
	if openError != nil {
		return openError
	}
	return file.Close()
}

// linkThisTestBinary puts a link at path to this test binary, so a program started there is this binary under path's
// name (servedSwiftStandIn), in place of whatever was there.
func linkThisTestBinary(test *testing.T, path string) {
	test.Helper()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	if removeError := os.Remove(path); removeError != nil && !errors.Is(removeError, fs.ErrNotExist) {
		test.Fatal(removeError)
	}
	if linkError := os.Symlink(executable, path); linkError != nil {
		test.Fatal(linkError)
	}
}
