package driver

import (
	"fmt"
	"strconv"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// testCheckersVariable is the instrument testCheckerCount reads.
const testCheckersVariable = "COHERE_TEST_CHECKERS"

// testForeignCheckersVariable has a run walk every file on a checker other than its own (program.walkQueue).
const testForeignCheckersVariable = "COHERE_TEST_FOREIGN_CHECKERS"

// testCheckerCount is how many checkers the run's graphs are built with under the COHERE_TEST_CHECKERS instrument,
// read from the run's own environment, and zero, the build's default of one per core, without it or for a value that
// is no count. The foreign checker test compares one checker against several, which a process's `GOMAXPROCS` decided
// for a run as a binary and cannot for several runs in one process at once.
func testCheckerCount(invocation *cohereInvocation) int {
	// Ignored: a value that is no number is no count, which the build reads as its default.
	count, _ := strconv.Atoi(invocation.environmentValue(testCheckersVariable))
	return max(count, 0)
}

// reportTestCheckers says, under the COHERE_TEST_CHECKERS instrument, how many checkers the walk's graph was built
// with, so a test can tell the instrument took effect: a count stuck at the build's default says one number whatever
// it is given.
func reportTestCheckers(invocation *cohereInvocation, graph *program.Graph) {
	if invocation.environmentValue(testCheckersVariable) != "" {
		fmt.Fprintf(invocation.streams.errors, "checkers: %d, under %s\n", graph.Workers(), testCheckersVariable)
		showWarning(invocation)
	}
}

// reportForeignCheckers says, under the COHERE_TEST_FOREIGN_CHECKERS instrument, how many files a walk put on
// a checker other than their own, so a test comparing the two runs can tell the instrument took effect.
func reportForeignCheckers(invocation *cohereInvocation, graph *program.Graph, walked program.Result, files int) {
	if graph.WalkOnForeignCheckers {
		fmt.Fprintf(
			invocation.streams.errors,
			"foreign checkers: %d of %d files walked on a checker other than their own\n",
			walked.FilesOnForeignCheckers,
			files,
		)
		showWarning(invocation)
	}
}

// setTestInstruments sets what a test asks of the first program's checkers through the environment: every file walked
// on a checker other than its own (program.walkQueue), and a checker that panics on the file named
// (program.Graph.CheckerCrashesOn).
//
// Mutates: graph its walks do as the test asks
func setTestInstruments(invocation *cohereInvocation, graph *program.Graph) {
	graph.WalkOnForeignCheckers = invocation.environmentValue(testForeignCheckersVariable) != ""
	graph.CheckerCrashesOn = invocation.environmentValue(testCheckerCrashVariable)
}
