package main

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// What a Mac runs for submit (submit_mac.go), at the root of a tree of the merge: go test of the packages it is given,
// and of each tagged_tests row of theirs. It says its verdict as a box does (submitBoxMarker).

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
	testing := startSubmitMacTests(tree, packages, preflightOnlyGoEnvironment(os.Environ()), tagged_tests.Rows)
	var said strings.Builder
	code, note, skips := submitMacEnd(testing, &said)
	fmt.Fprint(streams.Output, said.String())
	if code != 0 && strings.Contains(said.String(), submitMacFull) {
		return submitBoxRefused("the Mac's disk filled while the tests ran, so what failed says nothing of the change")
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

// startSubmitMacTests starts go test of packages, folders of tree, and of the tests that each of rows in one of them
// holds behind its tag.
//
// They run under -short. What that leaves out takes minutes to build, cohere-swift and the binaries of other platforms,
// and each such test says so as it skips, which is said with the verdict. The integrate job runs them. One go test runs
// at a time: the plain and the tagged tests of internal/driver together filled a Mac's volume.
func startSubmitMacTests(tree string, packages []string, environment []string,
	rows []tagged_tests.Row,
) *submitBoxTests {
	testing := &submitBoxTests{tree: tree, started: time.Now(), environment: environment, inTurn: true,
		common: []string{"-short", "-timeout", submitMacTestsMost},
		rows: slices.DeleteFunc(slices.Clone(rows), func(row tagged_tests.Row) bool {
			return !slices.Contains(packages, row.Directory)
		})}
	patterns := []string{}
	for _, folder := range packages {
		patterns = append(patterns, "./"+folder)
	}
	testing.start(patterns)
	return testing
}

// submitMacEnd waits for testing's tests and returns their exit code, their note, and what skipped itself with each
// test's own reason, a line for each reason, so none of them reads as a pass. A red's note names each test that failed.
//
// Mutates: said what failed is written to it whole
func submitMacEnd(testing *submitBoxTests, said *strings.Builder) (int, string, []string) {
	packages, failed, isRed, reasons := 0, []string{}, false, map[string][]string{}
	for _, run := range testing.runs {
		verdict, passed := run.end(said)
		packages += len(verdict.packageSeconds)
		if !passed {
			isRed = true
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
