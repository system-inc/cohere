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

// testCheckedFirstVariable has a run say how many files its walks checked for their rules alone
// (program.Result.FilesCheckedFirst).
const testCheckedFirstVariable = "COHERE_TEST_CHECKED_FIRST"

// testCheckerCount is how many checkers the run's graphs are built with under the COHERE_TEST_CHECKERS instrument,
// read from the run's own environment, and zero, the build's default, without it or for a value that is no count. The
// foreign checker test compares one checker against several.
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
//
// Under COHERE_TEST_CHECKED_FIRST it also says how many files the walk checked for its rules alone.
func reportForeignCheckers(invocation *cohereInvocation, graph *program.Graph, walked program.Result, files int) {
	if invocation.environmentValue(testCheckedFirstVariable) != "" {
		fmt.Fprintf(invocation.streams.errors, "checked first: %d of %d files, for the rules\n",
			walked.FilesCheckedFirst, files)
		showWarning(invocation)
	}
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
