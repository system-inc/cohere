package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// swiftTestsUnfinishedLines is text's lines stamped a second apart from began, the stamps stampedOutput would give
// lines that arrived one a second.
func swiftTestsUnfinishedLines(text string, began time.Time) []stampedLine {
	lines := []stampedLine{}
	for index, said := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		lines = append(lines, stampedLine{text: said, started: began.Add(time.Duration(index) * time.Second)})
	}
	return lines
}

// swiftTestsUnfinishedWords is the words of each unfinished test, in order.
func swiftTestsUnfinishedWords(open []unfinishedSwiftTest) []string {
	words := []string{}
	for _, test := range open {
		words = append(words, test.words)
	}
	return words
}

// J-jnqnqh5's real output, read whole, leaves no test unfinished, and cut short leaves each test and case that
// started before the cut and ended after it: a parameterized test's cases print no end at swift test's usual
// verbosity, so they end with their test (#4yek22e).
func TestTheUnfinishedSwiftTestsAreThoseStartedAndNotEndedInARealRun(test *testing.T) {
	test.Parallel()
	recorded, readError := os.ReadFile(filepath.Join("testdata", "swift_tests_red.txt"))
	if readError != nil {
		test.Fatal(readError)
	}
	lines := swiftTestsUnfinishedLines(string(recorded), time.Unix(1_000, 0))
	for _, row := range []struct {
		name string
		read int
		want []string
	}{
		{"the whole run", len(lines), []string{}},
		{"cut after the second case started", 46, []string{"Test everyDiagnosticKindMatchesTheBuild()",
			"Test anXcodeTargetWithItsToolchainSettingsOnIsClean(spelling:)",
			`Test case passing 1 argument spelling → "build settings" to ` +
				"anXcodeTargetWithItsToolchainSettingsOnIsClean(spelling:)",
			`Test case passing 1 argument spelling → "flags" to ` +
				"anXcodeTargetWithItsToolchainSettingsOnIsClean(spelling:)"}},
		{"cut after the cases' test ended", 48, []string{"Test everyDiagnosticKindMatchesTheBuild()"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if got := swiftTestsUnfinishedWords(unfinishedSwiftTests(lines[:row.read])); !slices.Equal(got, row.want) {
				test.Errorf("the unfinished tests of the first %d lines are %q, want %q", row.read, got, row.want)
			}
		})
	}
}

// XCTest's tests end passed, failed or skipped, a Swift Testing test's recorded issue is no end, a case printed with
// its own end at a raised verbosity ends there, and the run's own start is never a test (#4yek22e).
func TestTheUnfinishedSwiftTestsReadEachKindOfEnd(test *testing.T) {
	test.Parallel()
	began := time.Unix(1_000, 0)
	lines := swiftTestsUnfinishedLines("◇ Test run started.\n"+
		"Test Case '-[Alpha.AlphaTests testPasses]' started.\n"+
		"Test Case '-[Alpha.AlphaTests testFails]' started.\n"+
		"Test Case '-[Alpha.AlphaTests testSkips]' started.\n"+
		"Test Case '-[Alpha.AlphaTests testHangs]' started.\n"+
		"Test Case '-[Alpha.AlphaTests testPasses]' passed (0.001 seconds).\n"+
		"Test Case '-[Alpha.AlphaTests testFails]' failed (0.002 seconds).\n"+
		"Test Case '-[Alpha.AlphaTests testSkips]' skipped (0.000 seconds).\n"+
		"◇ Test anIssueGoesOn() started.\n"+
		"✘ Test anIssueGoesOn() recorded an issue at AlphaTests.swift:3:5: Expectation failed: 1 == 2\n"+
		"◇ Test aCaseEnds(value:) started.\n"+
		"◇ Test case passing 1 argument value → 1 to aCaseEnds(value:) started.\n"+
		"◇ Test case passing 1 argument value → 2 to aCaseEnds(value:) started.\n"+
		"✔ Test case passing 1 argument value → 1 to aCaseEnds(value:) passed after 0.001 seconds.\n"+
		"◇ Test \"a display name\" started.\n"+
		"✘ Test \"a display name\" failed after 0.003 seconds with 1 issue.\n", began)
	open := unfinishedSwiftTests(lines)
	want := []string{"Test Case '-[Alpha.AlphaTests testHangs]'", "Test anIssueGoesOn()", "Test aCaseEnds(value:)",
		"Test case passing 1 argument value → 2 to aCaseEnds(value:)"}
	if got := swiftTestsUnfinishedWords(open); !slices.Equal(got, want) {
		test.Fatalf("the unfinished tests are %q, want %q", got, want)
	}
	if !open[0].started.Equal(began.Add(4 * time.Second)) {
		test.Errorf("testHangs started at %s, want its start line's stamp, %s", open[0].started,
			began.Add(4*time.Second))
	}
}
