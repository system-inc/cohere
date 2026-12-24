package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// submitBoxTestRun is one go test.
type submitBoxTestRun struct {
	// tagged is the row it runs, nil for the run of every package, and selected each test only the row's tag builds.
	tagged     *tagged_tests.Row
	selected   []string
	command    *exec.Cmd
	output     bytes.Buffer
	startError error
	// isEnded is whether the run was waited for as it started, and endError how it ended then.
	isEnded  bool
	endError error
}

// end waits for the run and returns its verdict and whether it passed.
//
// Mutates: said what failed in the run and each test that skipped itself is written to it
func (run *submitBoxTestRun) end(said *strings.Builder) (boxVerdict, bool) {
	runError := run.startError
	if run.isEnded {
		runError = run.endError
	} else if runError == nil {
		runError = run.command.Wait()
	}
	verdict := readTestJson(run.output.Bytes())
	reasons := skipReasons(verdict)
	for _, skipped := range testsNamed(verdict.skipped) {
		fmt.Fprintf(said, "skipped itself: %s: %s\n", skipped, reasons[skipped])
	}
	isPassed := submitBoxTestsPassed(verdict, runError)
	if isPassed {
		// A tagged run whose tests were never built says ok too.
		for _, name := range run.unended() {
			isPassed = false
			fmt.Fprintf(said, "FAIL %s (%s) never ran under its tag %s\n", name, run.tagged.Directory,
				run.tagged.Tag)
		}
		return verdict, isPassed
	}
	if verdict.unread != nil {
		fmt.Fprintf(said, "the tests' output couldn't be read whole: %v\n", verdict.unread)
	}
	for _, failed := range verdict.failedTests {
		fmt.Fprintf(said, "FAIL %s\n%s", failed, strings.Join(verdict.failedOutput[failed], ""))
	}
	for _, failed := range verdict.packagesFailed {
		fmt.Fprintf(said, "FAIL %s\n%s%s", failed, strings.Join(verdict.failedOutput[failed+" "], ""),
			strings.Join(verdict.timeouts[failed], ""))
	}
	// A package that didn't build says why outside any event, so what isn't one is said too.
	for line := range bytes.Lines(run.output.Bytes()) {
		if !bytes.HasPrefix(line, []byte("{")) {
			fmt.Fprintf(said, "%s", line)
		}
	}
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		fmt.Fprintf(said, "FAIL go test didn't run: %v\n", runError)
	}
	return verdict, false
}

// unended are the tests the run selected that never ended in it.
func (run *submitBoxTestRun) unended() []string {
	ended := map[string]bool{}
	for line := range bytes.Lines(run.output.Bytes()) {
		var event testEvent
		if json.Unmarshal(line, &event) == nil && (event.Action == "pass" || event.Action == "skip") {
			ended[event.Test] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(run.selected), func(name string) bool { return ended[name] })
}
