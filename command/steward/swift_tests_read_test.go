//go:build unix

package main

import (
	"slices"
	"strings"
	"testing"
)

// swiftTestsSkipping is swift test's own output over a package of one Swift Testing test that runs and six that skip,
// two for their suite's reason, beside an XCTest case with a test that runs and one that skips, as Monkee's Swift 6
// printed it (J-d0q1vr8), its paths and times cut.
const swiftTestsSkipping = "Test Suite 'All tests' started at 2026-12-24 19:47:10.235.\n" +
	"Test Case '-[AlphaTests.GammaTests testRuns]' started.\n" +
	"Test Case '-[AlphaTests.GammaTests testRuns]' passed (0.001 seconds).\n" +
	"Test Case '-[AlphaTests.GammaTests testSkips]' started.\n" +
	"AlphaTests.swift:18: -[AlphaTests.GammaTests testSkips] : Test skipped - not here\n" +
	"Test Case '-[AlphaTests.GammaTests testSkips]' skipped (0.000 seconds).\n" +
	"\t Executed 2 tests, with 1 test skipped and 0 failures (0 unexpected) in 0.001 (0.003) seconds\n" +
	"◇ Test run started.\n◇ Suite AlphaTests started.\n" +
	"➜ Suite BetaTests skipped: \"the whole suite\"\n➜ Test two() skipped: \"the whole suite\"\n" +
	"◇ Test runs() started.\n➜ Test parameterized(value:) skipped: \"no arguments\"\n" +
	"➜ Test one() skipped: \"the whole suite\"\n➜ Test \"a name in words\" skipped: \"not today\"\n" +
	"➜ Test skipsWithAReason() skipped: \"no sandbox inside this one\"\n➜ Test skipsWithNone() skipped.\n" +
	"✔ Test runs() passed after 0.001 seconds.\n✔ Suite AlphaTests passed after 0.001 seconds.\n" +
	"✔ Test run with 7 tests in 2 suites passed after 0.001 seconds.\n"

// swiftTestsAllSkipping is a run whose one test skipped itself, which Swift Testing counts and says passed.
const swiftTestsAllSkipping = "◇ Test run started.\n➜ Test alone() skipped: \"not here\"\n" +
	"✔ Test run with 1 test in 0 suites passed after 0.001 seconds.\n"

// What swift test's output says ran holds the tests that skipped themselves, named, and counts them out of those that
// ran: each framework's own total counts them in, and XCTest words its total differently once one skipped.
func TestTheSwiftTestsReadNamesTheTestsThatSkipped(test *testing.T) {
	test.Parallel()
	read, failing := readSwiftTests(swiftTestsSkipping)
	want := []string{`"a name in words"`, "AlphaTests.GammaTests testSkips", "one()", "parameterized(value:)",
		"skipsWithAReason()", "skipsWithNone()", "two()"}
	if read.tests != 7 || read.suites != 2 || read.xcTests != 2 || !slices.Equal(read.skipped, want) || failing != "" {
		test.Errorf("the output read as %+v, its first failing test %q, want 7 tests, 2 suites, 2 XCTest tests and "+
			"the skipped %q", read, failing, want)
	}
	if read.ran() != 2 {
		test.Errorf("%d tests ran, want 2", read.ran())
	}
	if said, want := read.said(), "7 tests in 2 suites and 2 XCTest tests, 7 of them skipped: "+
		strings.Join(want, ", "); said != want {
		test.Errorf("the run is said as %q, want %q", said, want)
	}
	many := swiftTestsRead{tests: 40, suites: 3, skipped: slices.Repeat([]string{"skips()"}, 12)}
	if said := many.said(); !strings.HasSuffix(said, "skips() and 2 more") ||
		strings.Count(said, "skips()") != swiftTestsSkippedNamed {
		test.Errorf("12 skipped tests are said as %q, want %d named and 2 counted", said, swiftTestsSkippedNamed)
	}
	if plain, _ := readSwiftTests(swiftTestsPassing); plain.said() != "1240 tests in 110 suites" {
		test.Errorf("a run that skipped nothing is said as %q", plain.said())
	}
}
