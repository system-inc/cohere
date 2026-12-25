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

// submitBoxTestRun is one go test, or one package's shards.
type submitBoxTestRun struct {
	// isSharded is whether it runs one package in shards (submitMacShards).
	isSharded bool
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
	// Shards that all passed say nothing of a test none of them ran. One that failed ran short of its tests, so what is
	// missing beside a failure is only its trace.
	isCovered := len(verdict.shardGaps) == 0
	if !isCovered && !verdict.failed() {
		for _, gap := range verdict.shardGaps {
			fmt.Fprintf(said, "FAIL %s, so the shards didn't run each listed test exactly once\n", gap)
		}
	}
	isPassed := submitBoxTestsPassed(verdict, runError) && isCovered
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
		// A shard's markers hold the name of every test, hundreds of them, and say nothing of what failed.
		if !bytes.HasPrefix(line, []byte("{")) && !bytes.HasPrefix(line, []byte(boxShardListingMarker)) &&
			!bytes.HasPrefix(line, []byte(boxShardMarker)) {
			fmt.Fprintf(said, "%s", line)
		}
	}
	killed := []string{}
	for _, failed := range verdict.failedTests {
		if saysProgramKilled(verdict.failedOutput[failed]) {
			killed = append(killed, failed)
		}
	}
	for _, line := range programsKilled(killed, "") {
		fmt.Fprintln(said, line)
	}
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		fmt.Fprintf(said, "FAIL go test didn't run: %v\n", runError)
	}
	return verdict, false
}

// parts is verdict, the run's, as what ended apart in it: each shard's own verdict where the package ran in shards, and
// otherwise verdict alone. A package's one result can't say that one shard failed otherwise than another.
func (run *submitBoxTestRun) parts(verdict boxVerdict) []boxVerdict {
	shards := bytes.Split(run.output.Bytes(), []byte("\n"+boxShardMarker))
	if !run.isSharded || len(shards) == 1 {
		return []boxVerdict{verdict}
	}
	parts := []boxVerdict{}
	for _, shard := range shards[1:] {
		parts = append(parts, readTestJson(shard))
	}
	return parts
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
