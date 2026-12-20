package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The tests swift test started and never ended by its bound (#4yek22e): the stacks read at the bound say which frame
// is blocked, and this list, printed ahead of the processes under swift, names the test.

// A test's start and its end, as swift test prints them (testdata/swift_tests_red.txt): Swift Testing's `◇ Test
// <name> started.`, its parameterized test's case, `◇ Test case passing <arguments> to <name> started.`, each led by
// its symbol, and XCTest's `Test Case '-[<Suite> <test>]' started.`, which XCTest on Linux follows with ` at <time>`.
// What follows a test's own words in its end: Swift Testing's `passed after`, `failed after` or `was cancelled after`,
// a parameterized test's led by `with <N> test cases`, and XCTest's `passed (`, `failed (` or `skipped (`. A `recorded
// an issue` line of a test that goes on running is not an end.
var (
	swiftTestingStarted = regexp.MustCompile(`^\S+ (Test .+) started\.$`)
	xcTestStarted       = regexp.MustCompile(`^(Test Case '[^']+') started\b`)
	swiftTestEnding     = regexp.MustCompile(`^(?:(?:with \d+ test cases? )?(?:passed|failed|was cancelled) after |` +
		`(?:passed|failed|skipped) \()`)
)

// swiftTestingRun is Swift Testing's start of the whole run, `◇ Test run started.`, which ends only with the run.
const swiftTestingRun = "Test run"

// swiftTestingCase leads a parameterized test's case, which ends with its own end line, printed only at a raised
// verbosity, or with its test's.
const swiftTestingCase = "Test case passing "

// unfinishedSwiftTest is a test that printed a start and no end: its own words, as its start line spells them, and when
// that line began.
type unfinishedSwiftTest struct {
	words   string
	started time.Time
}

// unfinishedSwiftTests is each test lines says started and doesn't say ended, earliest first.
func unfinishedSwiftTests(lines []stampedLine) []unfinishedSwiftTest {
	open := []unfinishedSwiftTest{}
	for _, line := range lines {
		if started := xcTestStarted.FindStringSubmatch(line.text); started != nil {
			open = append(open, unfinishedSwiftTest{words: started[1], started: line.started})
			continue
		}
		if started := swiftTestingStarted.FindStringSubmatch(line.text); started != nil {
			if started[1] != swiftTestingRun {
				open = append(open, unfinishedSwiftTest{words: started[1], started: line.started})
			}
			continue
		}
		// Swift Testing leads a line with its symbol and XCTest with its own words, so either may hold an end.
		_, afterSymbol, _ := strings.Cut(line.text, " ")
		for index, test := range open {
			if !endsSwiftTest(line.text, test.words) && !endsSwiftTest(afterSymbol, test.words) {
				continue
			}
			open = slices.Delete(open, index, index+1)
			// A test's end is its cases' too, since they print no end of their own at swift test's usual verbosity.
			if !strings.HasPrefix(test.words, swiftTestingCase) {
				name := strings.TrimPrefix(test.words, "Test ")
				open = slices.DeleteFunc(open, func(other unfinishedSwiftTest) bool {
					return strings.HasPrefix(other.words, swiftTestingCase) &&
						strings.HasSuffix(other.words, " to "+name)
				})
			}
			break
		}
	}
	return open
}

// endsSwiftTest says whether text is the end of the test whose words are words: those words, then one of
// swiftTestEnding's.
func endsSwiftTest(text string, words string) bool {
	rest, found := strings.CutPrefix(text, words+" ")
	return found && swiftTestEnding.MatchString(rest)
}

// swiftTestsAfterLines is what a refusal of the Swift tests writes after swift test's own lines: when bounded's
// deadline passed, the tests output says started and never ended, each with the time from its start line to the
// deadline, or a line saying none was, then the table of the processes under swift, sampled.
func swiftTestsAfterLines(bounded context.Context, output *stampedOutput, sampled *processTree) string {
	table := sampled.table(swiftTreeShown)
	deadline, bound := bounded.Deadline()
	if !bound || !errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return table
	}
	open := unfinishedSwiftTests(output.lines())
	if len(open) == 0 {
		return "steward: every test swift test started had ended by its bound, so none was running as it passed\n" +
			table
	}
	counted := "1 test"
	if len(open) > 1 {
		counted = fmt.Sprintf("%d tests", len(open))
	}
	lines := []string{fmt.Sprintf("steward: %s swift test started had not ended at its bound, each with the time "+
		"from its start line to the bound, earliest first:", counted)}
	for _, test := range open {
		lines = append(lines, fmt.Sprintf("  %s  %s", integrateJobSeconds(deadline.Sub(test.started)), test.words))
	}
	return strings.Join(append(lines, table), "\n")
}
