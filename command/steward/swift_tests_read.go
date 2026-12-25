package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
)

// What the integrate job's Swift tests say ran (integrate_job_run_swift_tests.go), read from swift test's own output.

// Swift Testing's and XCTest's own lines: Swift Testing's summary of a run that passed, `Test run with N tests in M
// suites passed`, singular for one, and its line of a test that failed or recorded an issue, `✘ Test "<name>" failed`,
// the name a display name in quotes or a function's own; XCTest's count, `Executed N tests, with F failures`, or, when
// any skipped, `with S tests skipped and F failures`, its last the whole run's, and its line of a failing test,
// `error: -[<Suite> <test>] :`.
//
// And each one's line of a test that skipped itself: Swift Testing's `➜ Test <name> skipped.`, or `skipped: "<why>"`
// with a reason, one for each test of a suite that skipped, and XCTest's `Test Case '-[<Suite> <test>]' skipped (`.
// Both counts hold the tests that skipped.
var (
	swiftTestingPassed  = regexp.MustCompile(`Test run with (\d+) tests? (?:in (\d+) suites? )?passed`)
	swiftTestingFailing = regexp.MustCompile(`✘ Test ("[^"]*"|[^\s"]+) (?:failed|recorded an issue)`)
	swiftTestingSkipped = regexp.MustCompile(`^\S+ Test (.+?) skipped(?:\.$|: ")`)
	xcTestExecuted      = regexp.MustCompile(
		`Executed (\d+) tests?, with (?:\d+ tests? skipped and )?(\d+) failures?`,
	)
	xcTestFailing = regexp.MustCompile(`error: -\[(\S+ \S+)\] :`)
	xcTestSkipped = regexp.MustCompile(`^Test Case '-\[(\S+ \S+)\]' skipped \(`)
)

// swiftTestsRead is what swift test's output says ran: Swift Testing's tests and suites from its passing summary, and
// XCTest's tests from its last count, each 0 when it said none, and the names of those among them that skipped
// themselves, in byte order, since each framework counts a skipped test among its tests.
type swiftTestsRead struct {
	tests   int
	suites  int
	xcTests int
	skipped []string
}

// ran is how many tests ran, those that skipped themselves left out.
func (read swiftTestsRead) ran() int {
	return read.tests + read.xcTests - len(read.skipped)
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
		if named := swiftTestingSkipped.FindStringSubmatch(line); named != nil {
			read.skipped = append(read.skipped, named[1])
		} else if named := xcTestSkipped.FindStringSubmatch(line); named != nil {
			read.skipped = append(read.skipped, named[1])
		}
	}
	slices.Sort(read.skipped)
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

// swiftTestsSkippedNamed is the most skipped tests said by name, the rest counted, so a suite that skips whole still
// leaves a landing's message one line to read.
const swiftTestsSkippedNamed = 10

// said is what the account and the landing say ran: Swift Testing's tests in their suites, XCTest's beside them when
// it ran any, and, when any of them skipped itself, how many did and which.
func (read swiftTestsRead) said() string {
	said := fmt.Sprintf("%d tests in %d suites", read.tests, read.suites)
	if read.xcTests > 0 {
		said += fmt.Sprintf(" and %d XCTest tests", read.xcTests)
	}
	if len(read.skipped) > 0 {
		named := read.skipped[:min(swiftTestsSkippedNamed, len(read.skipped))]
		said += fmt.Sprintf(", %d of them skipped: %s", len(read.skipped), strings.Join(named, ", "))
		if left := len(read.skipped) - len(named); left > 0 {
			said += fmt.Sprintf(" and %d more", left)
		}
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

// Swift Testing's issue, `✘ Test <name> recorded an issue at <file>:<line>:<column>: <what>`, its name a function's
// own or a display name in quotes, and its plain failure, `✘ Test <name> failed`; XCTest's failure,
// `<file>:<line>: error: -[<Suite> <test>] : <what>`, its place left out when XCTest has none.
var (
	swiftTestingIssue  = regexp.MustCompile(`^✘ Test ("[^"]*"|\S+) recorded an issue at (\S+?):(\d+):(?:\d+:)? (.*)$`)
	swiftTestingFailed = regexp.MustCompile(`^✘ Test ("[^"]*"|\S+) failed`)
	xcTestFailure      = regexp.MustCompile(`^(?:(\S+?):(\d+): )?error: -\[(\S+) (\S+)\] :\s?(.*)$`)
)

// swiftReportTestName is a Swift test's name as the report names a test: its quotes taken off a display name, and its
// spaces `_`, as Go's own subtest names spell them.
func swiftReportTestName(name string) string {
	return strings.ReplaceAll(strings.Trim(name, `"`), " ", "_")
}

// readSwiftCheckFailures reads output, what the Swift tests check printed (its refusal, the issues swift test recorded
// and its last lines, swiftTests), for the report (#20xf3gz): each failing test once, in the order its first line names
// it, by swift_tests_read_paths.Package and its name, as the report's counts key a test; swift_tests_read_paths.Package
// as a package that failed, which no part of failures names, since Loom's reader has no part for the Swift tests; and
// the first issue as the first failure, its file, line and message, with its lines, the issue's own and those that
// carry it on, each one holding a machine path left out and counted. J-jnqnqh5's two issues in
// aScriptsVerdictIsKeptAndMissesAfterAnEdit() were said as "0 tests failed", since the report read only the checks' go
// tests. A Swift check that printed no issue gives nothing, and the red is said by its step's own lines (stepFailure).
// // Every path is said relative to tree, the job's tree: XCTest names a failure's file by its absolute path, Swift
// Testing by its base name, and a comment is public, so a path under tree loses tree's part, and a first failure's file
// outside it, or holding a machine path, is left out of its file and counted with the lines left out (the Go Square's
// review of #720).
func readSwiftCheckFailures(output []byte, tree string) checkRead {
	read := checkRead{}
	seen := map[string]bool{}
	carrying := false
	for _, said := range strings.Split(string(output), "\n") {
		line := said
		if tree != "" {
			line = strings.ReplaceAll(said, filepath.Clean(tree)+string(filepath.Separator), "")
		}
		name, file, number, message := "", "", "", ""
		if found := swiftTestingIssue.FindStringSubmatch(line); found != nil {
			name, file, number, message = found[1], found[2], found[3], found[4]
		} else if found := xcTestFailure.FindStringSubmatch(line); found != nil {
			name, file, number, message = found[3]+"."+found[4], found[1], found[2], found[5]
		} else if found := swiftTestingFailed.FindStringSubmatch(line); found != nil {
			name = found[1]
		}
		if name == "" {
			// The lines after an issue that carry it on belong to the first failure while it is the one being read.
			if carrying && (strings.HasPrefix(line, "↳") || strings.HasPrefix(line, " ")) {
				read.firstLines, read.firstLinesWithMachinePaths = appendFailureLine(
					read.firstLines,
					read.firstLinesWithMachinePaths,
					line,
				)
				read.first.Message += "\n" + strings.TrimSpace(line)
				continue
			}
			carrying = false
			continue
		}
		carrying = false
		test := swiftReportTestName(name)
		if !seen[test] {
			seen[test] = true
			read.failedTests = append(read.failedTests, swift_tests_read_paths.Package+" "+test)
		}
		if read.first != nil || message == "" {
			continue
		}
		read.first = &reportFailure{Package: swift_tests_read_paths.Package, Test: test, File: file, Message: message}
		// Ignored: the pattern holds digits alone, and a line number past an int names no line.
		if lineNumber, _ := strconv.Atoi(number); lineNumber >= 1 {
			read.first.Line = lineNumber
		}
		if filepath.IsAbs(file) || holdsMachinePath(file) {
			// Its line names the same path, so it goes with it.
			read.first.File, read.firstLinesWithMachinePaths = "", 1
		} else {
			read.firstLines, read.firstLinesWithMachinePaths = appendFailureLine(nil, 0, line)
		}
		carrying = true
	}
	if len(read.failedTests) > 0 {
		read.unnamedPackages = []string{swift_tests_read_paths.Package}
	}
	return read
}

// appendFailureLine adds line to a failure's lines, trimmed of its end, unless it holds a machine path, which is
// counted in withMachinePaths instead, or the lines already hold reportFailureLinesMost.
func appendFailureLine(lines []string, withMachinePaths int, line string) ([]string, int) {
	if holdsMachinePath(line) {
		return lines, withMachinePaths + 1
	}
	if len(lines) == reportFailureLinesMost {
		return lines, withMachinePaths
	}
	return append(lines, strings.TrimRight(line, " \t")), withMachinePaths
}
