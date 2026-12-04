package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// What the integrate job's Swift tests say ran (integrate_job_run_swift_tests.go), read from swift test's own output.

// Swift Testing's and XCTest's own lines: Swift Testing's summary of a run that passed, `Test run with N tests in M
// suites passed`, singular for one, and its line of a test that failed or recorded an issue, `✘ Test "<name>" failed`,
// the name a display name in quotes or a function's own; XCTest's count, `Executed N tests, with F failures`, its last
// the whole run's, and its line of a failing test, `error: -[<Suite> <test>] :`.
var (
	swiftTestingPassed  = regexp.MustCompile(`Test run with (\d+) tests? (?:in (\d+) suites? )?passed`)
	swiftTestingFailing = regexp.MustCompile(`✘ Test ("[^"]*"|[^\s"]+) (?:failed|recorded an issue)`)
	xcTestExecuted      = regexp.MustCompile(`Executed (\d+) tests?, with (\d+) failures?`)
	xcTestFailing       = regexp.MustCompile(`error: -\[(\S+ \S+)\] :`)
)

// swiftTestsRead is what swift test's output says ran: Swift Testing's tests and suites from its passing summary, and
// XCTest's tests from its last count, each 0 when it said none.
type swiftTestsRead struct {
	tests   int
	suites  int
	xcTests int
}

// readSwiftTests reads what swift test's output says passed, and the first failing test it names, empty when it names
// none.
func readSwiftTests(output string) (swiftTestsRead, string) {
	read := swiftTestsRead{}
	if passed := swiftTestingPassed.FindStringSubmatch(output); passed != nil {
		// Ignored: the pattern holds digits alone.
		read.tests, _ = strconv.Atoi(passed[1])
		// Ignored: the pattern holds digits alone, and an empty count is a run with no suites.
		read.suites, _ = strconv.Atoi(passed[2])
	}
	// The whole run's count is the last, and one that failed vouches for none of its tests.
	if counts := xcTestExecuted.FindAllStringSubmatch(output, -1); len(counts) > 0 && counts[len(counts)-1][2] == "0" {
		// Ignored: the pattern holds digits alone.
		read.xcTests, _ = strconv.Atoi(counts[len(counts)-1][1])
	}
	failing := ""
	for _, line := range strings.Split(output, "\n") {
		if named := swiftTestingFailing.FindStringSubmatch(line); named != nil {
			failing = named[1]
			break
		}
		if named := xcTestFailing.FindStringSubmatch(line); named != nil {
			failing = named[1]
			break
		}
	}
	return read, failing
}

// said is what the account and the landing say ran: Swift Testing's tests in their suites, and XCTest's beside them
// when it ran any.
func (read swiftTestsRead) said() string {
	said := fmt.Sprintf("%d tests in %d suites", read.tests, read.suites)
	if read.xcTests > 0 {
		said += fmt.Sprintf(" and %d XCTest tests", read.xcTests)
	}
	return said
}

// swiftTestsIssuesShown is the most lines of issues a refusal prints, so a run whose every test failed still ends.
const swiftTestsIssuesShown = 400

// swiftTestsIssues is every issue swift test's output records, each whole, in order: Swift Testing's `✘ Test <name>
// recorded an issue at <file>:<line>:<column>: <what>` with the lines after it that carry it on, which begin with `↳`
// or with a space, and XCTest's `error: -[<Suite> <test>] :` lines. A refusal prints them before the output's last
// lines, which a long suite's issues come well before: J-gsymqk8's 7 issues in XcodeProjectPipelineTests were each
// recorded minutes before the run ended, and its last 60 lines named none of them (#gcnmps2). At most
// swiftTestsIssuesShown lines, the rest counted.
func swiftTestsIssues(output string) []string {
	issues := []string{}
	carrying := false
	held := 0
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "✘ Test ") && strings.Contains(line, " recorded an issue"),
			xcTestFailing.MatchString(line):
			carrying = true
		case carrying && (strings.HasPrefix(line, "↳") || strings.HasPrefix(line, " ")):
		default:
			carrying = false
			continue
		}
		held++
		if len(issues) < swiftTestsIssuesShown {
			issues = append(issues, line)
		}
	}
	if left := held - len(issues); left > 0 {
		issues = append(issues, fmt.Sprintf("and %d lines more", left))
	}
	return issues
}
