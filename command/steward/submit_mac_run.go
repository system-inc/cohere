package main

import (
	"fmt"
	"maps"
	"os"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
	"github.com/system-inc/steward-go/source/gotest"
)

// What a Mac runs for submit (submit_mac.go), at the root of a tree of the merge: go test of the packages it is given,
// those with a row in boxShardTable in shards, and of each tagged_tests row of theirs. It says its verdict as a box
// does (submitBoxMarker).

// submitOnMacFlag, first after submit, runs the tests of the packages named after the merge on the tree in the working
// directory.
const submitOnMacFlag = "--on-mac"

// submitMacTestsMost is how long one test binary may run on a Mac, under the job's ceiling (submitMacPlace), so a test
// that hangs is named by go rather than stopped with the job.
const submitMacTestsMost = "12m"

// submitMacFull is what a program says of a disk with no room left. A Mac's jobs share a volume, and a full one fails
// whatever writes next.
const submitMacFull = "no space left on device"

// submitOnMac tests the packages arguments names after the merge, and returns 0 when all pass, 1 when one fails and
// submitBoxNoVerdict when the tree isn't that merge. Loom lays a Mac's tree with no git of its own and names its commit
// in integrateJobCommitVariable, so that is what is asked.
func submitOnMac(arguments []string) int {
	if len(arguments) < 2 {
		return submitBoxRefused("submit " + submitOnMacFlag + " takes the merge and the packages to test")
	}
	merge, packages := arguments[0], arguments[1:]
	tree, directoryError := os.Getwd()
	if directoryError != nil {
		return submitBoxRefused(directoryError.Error())
	}
	if held := os.Getenv(integrateJobCommitVariable); held != merge {
		return submitBoxRefused(fmt.Sprintf("%s says the tree is of %q and not of the merge %s",
			integrateJobCommitVariable, held, merge))
	}
	shards, shardsError := shardRows(boxShardTable)
	if shardsError != nil {
		return submitBoxRefused(shardsError.Error())
	}
	testing := startSubmitMacTests(tree, packages, preflightOnlyGoEnvironment(os.Environ()), tagged_tests.Rows, shards)
	var said strings.Builder
	code, note, skips := submitMacEnd(testing, &said)
	fmt.Fprint(streams.Output, said.String())
	if code != 0 && strings.Contains(said.String(), submitMacFull) {
		return submitBoxRefused("the Mac's disk filled while the tests ran, so what failed says nothing of the change")
	}
	if code == submitBoxNoVerdict {
		return submitBoxRefused(note)
	}
	verdict := "passed, "
	if code != 0 {
		verdict = "failed, in its words above, "
	}
	fmt.Fprintf(streams.Output, "%sthe tests of %s: %s%s\n", submitBoxMarker, strings.Join(packages, ", "), verdict,
		note)
	for _, skip := range skips {
		fmt.Fprintf(streams.Output, "%s%s\n", submitBoxMarker, skip)
	}
	if code == 0 {
		fmt.Fprintln(streams.Output, submitBoxPassed(merge))
	}
	return code
}

// startSubmitMacTests starts go test of packages, folders of tree, each of them that has a row in shards in its shards
// (submitMacShards), and of the tests that each of rows in one of them holds behind its tag.
//
// They run under -short. What that leaves out takes minutes to build, cohere-swift and the binaries of other platforms,
// and each such test says so as it skips, which is said with the verdict. The integrate job runs them. One run goes
// at a time: the plain and the tagged tests of internal/driver together filled a Mac's volume, and a package in shards
// takes every core, internal/go_language's one process 730 s beside another package and 418 s alone on a Mac of 12.
func startSubmitMacTests(tree string, packages []string, environment []string,
	rows []tagged_tests.Row, shards []gotest.ShardRow,
) *submitBoxTests {
	testing := &submitBoxTests{tree: tree, started: time.Now(), environment: environment, inTurn: true,
		common: []string{"-short", "-timeout", submitMacTestsMost},
		rows: slices.DeleteFunc(slices.Clone(rows), func(row tagged_tests.Row) bool {
			return !slices.Contains(packages, row.Directory)
		})}
	patterns := []string{}
	module := modulePath(tree, "")
	for _, folder := range packages {
		index := slices.IndexFunc(shards, func(row gotest.ShardRow) bool {
			return row.Package == path.Join(module, folder)
		})
		if index < 0 {
			patterns = append(patterns, "./"+folder)
			continue
		}
		testing.sharded = append(testing.sharded, shards[index])
	}
	testing.start(patterns)
	return testing
}

// submitMacShards is the script that runs row's package in shards on a Mac of cores cores, exiting 1 when one of them
// fails: the landing's own block (sharedBoxShards), so a test is dealt and a pin is held here as there, and the block's
// markers, which readTestJson holds the shards to the listing by. The block names a landing's time for a test binary,
// and a shard has a Mac's here. Its count flag, which it hands every go test it starts, carries -short. It runs nothing
// beside the shards, so they share the cores.
func submitMacShards(row gotest.ShardRow, cores int) string {
	pins := []string{}
	for _, pin := range row.Pins {
		pins = append(pins, pin.String())
	}
	return "set -euo pipefail\nsharded=" + shellQuoted(row.Package) + "\nshardsAsked=" + strconv.Itoa(row.Shards) +
		"\nshardPins=" + shellQuoted(strings.Join(pins, " ")) + "\nboxCores=" + strconv.Itoa(cores) +
		"\ncountFlag=-short\ntestsFailed=0\n" +
		strings.ReplaceAll(sharedBoxShards, "-timeout "+sharedBoxTestTimeout+" ", "-timeout "+submitMacTestsMost+" ") +
		"exit \"$testsFailed\"\n"
}

// submitMacRunning is a line go prints of a test its limit found running: the test, and for how long.
var submitMacRunning = regexp.MustCompile(`^\t\t(\S+ \([0-9a-z.]+\))$`)

// submitMacRunningMost is how many of them are said of a package.
const submitMacRunningMost = 3

// submitMacOutOfTime is each package of a run that failed by go's limit alone, with what was running when it came, or
// nil when anything else failed in the run. The limit says nothing against a change: on a Mac that tests nearly every
// package at once, two that pass alone met it (#hma1e7q). What was running tells a hang, which may be the change's own.
func submitMacOutOfTime(verdict boxVerdict) []string {
	if len(verdict.failedTests) > 0 || verdict.unread != nil {
		return nil
	}
	stopped := []string{}
	for _, importPath := range verdict.packagesFailed {
		if len(verdict.timeouts[importPath]) == 0 {
			return nil
		}
		running := []string{}
		for _, line := range verdict.timeouts[importPath] {
			if found := submitMacRunning.FindStringSubmatch(strings.TrimRight(line, "\n")); found != nil {
				running = append(running, found[1])
			}
		}
		more := ""
		if len(running) > submitMacRunningMost {
			more = fmt.Sprintf(" and %d more", len(running)-submitMacRunningMost)
			running = running[:submitMacRunningMost]
		}
		stopped = append(stopped, importPath+" while "+strings.Join(running, ", ")+more+" ran")
	}
	return stopped
}

// submitMacRunOutOfTime is submitMacOutOfTime of run, whose verdict is verdict: each part of it that didn't pass must
// have failed by go's limit alone, a shard among them, or it is nil.
func submitMacRunOutOfTime(run *submitBoxTestRun, verdict boxVerdict) []string {
	stopped := []string{}
	for _, part := range run.parts(verdict) {
		if submitBoxTestsPassed(part, nil) {
			continue
		}
		outOfTime := submitMacOutOfTime(part)
		if len(outOfTime) == 0 {
			return nil
		}
		stopped = append(stopped, outOfTime...)
	}
	return stopped
}

// submitMacEnd waits for testing's tests and returns their exit code, their note, and what skipped itself with each
// test's own reason, a line for each reason, so none of them reads as a pass. A red's note names each test that failed,
// and submitBoxNoVerdict's each package go's limit stopped, when nothing else failed.
//
// Mutates: said what failed is written to it whole
func submitMacEnd(testing *submitBoxTests, said *strings.Builder) (int, string, []string) {
	packages, failed, isRed, reasons := 0, []string{}, false, map[string][]string{}
	stopped := []string{}
	for _, run := range testing.runs {
		verdict, passed := run.end(said)
		packages += len(verdict.packageSeconds)
		if !passed {
			outOfTime := submitMacRunOutOfTime(run, verdict)
			stopped = append(stopped, outOfTime...)
			isRed = isRed || len(outOfTime) == 0
			failed = append(failed, verdict.failedTests...)
		}
		for name, reason := range skipReasons(verdict) {
			reasons[reason] = append(reasons[reason], name)
		}
	}
	skips := []string{}
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		slices.Sort(reasons[reason])
		skips = append(skips, "not run there, skipped by the test itself, "+strings.Join(reasons[reason], ", ")+": "+
			reason)
	}
	if isRed {
		if len(failed) == 0 {
			return 1, "with no test named", skips
		}
		return 1, strings.Join(failed, ", "), skips
	}
	if len(stopped) > 0 {
		return submitBoxNoVerdict, "go's limit of " + submitMacTestsMost + " stopped " + strings.Join(stopped, ", ") +
			", so they weren't judged, and nothing else failed", skips
	}
	return 0, fmt.Sprintf("%d test binaries on %s/%s in %s", packages, runtime.GOOS, runtime.GOARCH,
		submitSeconds(time.Since(testing.started))), skips
}

// skipSaid is the line go test prints of what a test logged or skipped with: its file, its line and its words.
var skipSaid = regexp.MustCompile(`^\s*[^\s:]+\.go:\d+: (.*)$`)

// skipReasons is why each test of verdict that skipped itself did, in its own words, the last it said, by the test's
// name and package. A test no gate runs (needs.OptIn) is among them.
func skipReasons(verdict boxVerdict) map[string]string {
	reasons := map[string]string{}
	for _, skipped := range []map[string][]string{verdict.skipped, verdict.optIn} {
		for importPath, names := range skipped {
			for _, name := range names {
				reason := "it says no reason"
				for _, line := range verdict.failedOutput[importPath+" "+name] {
					if found := skipSaid.FindStringSubmatch(strings.TrimRight(line, "\n")); found != nil {
						reason = found[1]
					}
				}
				reasons[name+" ("+importPath+")"] = reason
			}
		}
	}
	return reasons
}
