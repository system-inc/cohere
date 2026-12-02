package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// Schema 7 of the integrate job's report (#20xf3gz, Kirk's ask after #491's red, J-z0z413p, whose comment read "0
// tests failed" when its checks' unit isolation had failed eleven fixtures) says why a red is red: failedStep, the
// step that refused and the check when it was the checks step; failures, every package run that failed, the tests
// step's parts and a check's own go test alike, each with its failing tests; and firstFailure's lines, the first
// failure's own `<file>.go:<line>: <message>` lines. A check's failing tests and packages count in tests and packages
// as a test step's do, so a red never reads 0 failed when a test failed anywhere, and a red whose failing step names
// no failure at all says that step's own last lines (stepTail), so a red always says why (#550). Loom's reader takes
// schema 7 as a closed grammar, refusing the whole report for any other word, so each word here is one of its own.

// reportFailedStep is the step of a red job that refused, by its name in steps, and the check, by its name in verify,
// when that step is the checks: the step one of reportSteps, and the check one of vet, ruleCpu, isolation,
// documentation and selfCheck. A red that recorded none says reportNoFailedStep.
type reportFailedStep struct {
	Step  string `json:"step"`
	Check string `json:"check,omitempty"`
}

// reportFailedChecks are the checks schema 7's failedStep names by their name in verify, the words Loom's reader takes
// (LandReportLine.ts's failedChecks). The Swift package's tests have no part in verify and no word there, so a red in
// them is said as the checks step alone, `{step: "checks"}`, which the reader takes, and never as a check it would
// refuse the whole report for.
var reportFailedChecks = []string{"vet", "ruleCpu", "isolation", "documentation", "selfCheck"}

// reportNoFailedStep is failedStep's step on a red that recorded no step. Loom says its own sentence for it, so the
// record holds no words of the job's; the job's account says them (sayReport).
const reportNoFailedStep = "none"

// reportPackageFailure is one package run that failed as schema 7's failures says it: the package by its path below
// the module (reportFailurePackagePattern); the part it failed in, `plain`, `shard <n> of <m>`, `race` or
// `whole-tree-race` for the tests step's (testPartWord), or the check's name in verify for a check's own go test; its
// failing tests, top level and subtests, in the order they failed, at most reportFailureTestsMost; and testsMore, how
// many more failed.
type reportPackageFailure struct {
	Package   string   `json:"package"`
	Part      string   `json:"part"`
	Tests     []string `json:"tests"`
	TestsMore int      `json:"testsMore"`
}

// reportFailureTestsMost is the most tests a failure names, reportFailureLinesMost the most lines firstFailure's
// lines holds, and reportFailuresMost the most package runs failures holds, the first kept and the rest counted in
// failuresMore.
const (
	reportFailureTestsMost = 20
	reportFailureLinesMost = 30
	reportFailuresMost     = 20
)

// reportFailurePackagePattern is a failure's package as Loom's schema 7 reader takes it: a path below the module, or
// `.`, the module's own package, as testRuns names it. reportFailureTestPattern is a failing test's name as it takes
// one: Go's own subtest spelling, spaces already `_`, with the punctuation real names carry, and none that would break
// a table cell or a code span (a backtick, `|`, `<`, `>`, brackets, `*`, quotes, a backslash); a name outside it, or
// past its 300 characters, is counted rather than named, as is one holding `://` or a house path.
// reportShardPartPattern is a plain shard's part as testParts names it, `shard <n> of <m>`, Loom's own spelling.
var (
	reportFailurePackagePattern = regexp.MustCompile(`^(?:\.|[A-Za-z0-9_][A-Za-z0-9_./-]{0,99})$`)
	reportFailureTestPattern    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./(){},:+=#@%~-]{0,299}$`)
	reportShardPartPattern      = regexp.MustCompile(`^shard [1-9][0-9]{0,3} of [1-9][0-9]{0,3}$`)
)

// failingRun is a package run that failed as the readers below find it: its import path, its part as failures names
// it, whether it ran in the -race run, and its failing tests in the order they failed.
type failingRun struct {
	importPath string
	part       string
	race       bool
	tests      []string
}

// testPartWord is the word schema 7's failures names a part of the tests step by, Loom's own: `whole-tree-race` for
// the whole tree readers' own -race job, by the step that printed it, `race` for any other -race part, its shards
// among them, `shard <n> of <m>` for a shard of the plain run, its own place, and `plain` for the rest. The whole tree
// readers' plain job is `plain`: its readers are tests of the module's plain run, taken into a go test of their own
// only so each is keyed by what it reads (#zwaj870), and Loom's grammar has no word for it. A shard whose place
// doesn't read as one is `plain` as well, never a word Loom refuses.
func testPartWord(part testPart) string {
	switch {
	case part.step == "whole-tree-race":
		return "whole-tree-race"
	case strings.HasPrefix(part.name, "-race"):
		return "race"
	case reportShardPartPattern.MatchString(part.name):
		return part.name
	}
	return "plain"
}

// readPartFailures reads every package run of output, the tests' script's, that failed, part by part (testParts), in
// the stream's order, each with the tests that failed in it, subtests among them, as their fail events came.
func readPartFailures(output []byte) []failingRun {
	// Ignored: the report reads failures only from output its counts read whole, through this same reader, so it never
	// fails here.
	parts, _ := testParts(output)
	failing := []failingRun{}
	for _, part := range parts {
		tests := map[string][]string{}
		scanner := bufio.NewScanner(bytes.NewReader(part.stream))
		scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for scanner.Scan() {
			var event testEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" || event.Action != "fail" {
				continue
			}
			if event.Test != "" {
				tests[event.Package] = append(tests[event.Package], event.Test)
				continue
			}
			failing = append(failing, failingRun{importPath: event.Package, part: testPartWord(part),
				race: strings.HasPrefix(part.name, "-race"), tests: tests[event.Package]})
		}
	}
	return failing
}

// checkRead is what the checks' own go tests printed, read for the report: each package run that failed, the
// check's name its part; each top-level test that failed, by its package and name as the report's counts key a test;
// and the first failure, nil when none failed, with its lines naming where it failed (reportFailureLines) and how
// many of those held a house path and were left out.
type checkRead struct {
	failing          []failingRun
	failedTests      []string
	first            *reportFailure
	firstLines       []string
	firstLinesHoused int
}

// reportCheckNames are the checks that run a go test, by their names in verify, in the order the checks step runs
// them: the order their failures are said in.
var reportCheckNames = []string{"ruleCpu", "isolation", "documentation"}

// readChecks reads what each check that ran a go test printed (checkOutputs), in the checks step's order.
func (job *integrateJobRun) readChecks() checkRead {
	read := checkRead{}
	for _, check := range reportCheckNames {
		output, ran := job.checkOutputs[check]
		if !ran {
			continue
		}
		one := readCheckFailures(output, check)
		read.failing = append(read.failing, one.failing...)
		read.failedTests = append(read.failedTests, one.failedTests...)
		if read.first == nil {
			read.first, read.firstLines, read.firstLinesHoused = one.first, one.firstLines, one.firstLinesHoused
		}
	}
	return read
}

// readCheckFailures reads output, the text a check's go test printed, plain or under -v, as testing and go test print
// it: each `--- FAIL: <test> (<seconds>)`, a subtest's indented under its parent's, is a failing test, each line under
// a top-level test's result or after a -v `=== ` line naming it is that test's own, and the package's `FAIL\t<package>`
// line after them names the package they failed in. A failure is read as testFailure reads a test's output from
// `go test -json`, so its file, line, message and lines are the tests step's own reading. A package that failed with
// no test failing, a build that failed or a test binary that timed out, is read from every line it printed, since a
// timeout's panic is printed under the test it stopped; its lines are the last of them when none names where it
// failed. check is the check's name in verify, each failure's part.
func readCheckFailures(output []byte, check string) checkRead {
	read := checkRead{}
	// What the package now ending printed: its failing tests and top-level tests, each top-level test's lines, its
	// first failing top-level test, every line it printed, and the test the lines now read are of.
	failedTests, failedTopLevel := []string{}, []string{}
	testOutput, packageOutput := map[string][]string{}, []string{}
	firstTest, current := "", ""
	ended := func() {
		failedTests, failedTopLevel = []string{}, []string{}
		testOutput, packageOutput = map[string][]string{}, []string{}
		firstTest, current = "", ""
	}
	for _, line := range strings.Split(string(output), "\n") {
		packageOutput = append(packageOutput, line)
		trimmed := strings.TrimLeft(line, " ")
		switch {
		case strings.HasPrefix(line, "=== "):
			// `=== RUN`, `=== CONT`, `=== NAME` and `=== PAUSE` name the test -v's lines after them are of.
			current = ""
			if fields := strings.Fields(line); len(fields) >= 3 {
				current, _, _ = strings.Cut(fields[2], "/")
			}
			continue
		case strings.HasPrefix(trimmed, "--- "):
			name := testResultName(trimmed)
			topLevel, _, _ := strings.Cut(name, "/")
			// A top-level result opens its test's lines, indented under it, in a run without -v.
			if trimmed == line {
				current = topLevel
			}
			if !strings.HasPrefix(trimmed, "--- FAIL: ") {
				continue
			}
			failedTests = append(failedTests, name)
			if trimmed == line {
				failedTopLevel = append(failedTopLevel, topLevel)
				if firstTest == "" {
					firstTest = topLevel
				}
			}
			continue
		case strings.HasPrefix(line, "FAIL\t"):
			fields := strings.Fields(strings.TrimPrefix(line, "FAIL\t"))
			if len(fields) == 0 {
				continue
			}
			importPath := fields[0]
			read.failing = append(read.failing, failingRun{importPath: importPath, part: check, tests: failedTests})
			for _, test := range failedTopLevel {
				read.failedTests = append(read.failedTests, importPath+" "+test)
			}
			if read.first == nil {
				// A package that failed with no test failing is a build that failed, or a binary that died outside its
				// tests, as the tests step reads one.
				read.first = &reportFailure{Package: importPath, Message: reportMessage(packageOutput)}
				read.firstLines, read.firstLinesHoused = reportFailureLines(packageOutput)
				if len(read.firstLines) == 0 {
					read.firstLines, read.firstLinesHoused = reportTailLines(packageOutput)
				}
				if firstTest != "" {
					read.first = testFailure(importPath, firstTest, testOutput[firstTest])
					read.firstLines, read.firstLinesHoused = reportFailureLines(testOutput[firstTest])
				}
			}
			ended()
			continue
		case strings.HasPrefix(line, "ok  \t"):
			ended()
			continue
		}
		if current != "" {
			testOutput[current] = append(testOutput[current], line)
		}
	}
	return read
}

// testResultName is the test a result line names, trimmed, `--- FAIL: <test> (<seconds>)`: the words after its colon,
// up to the last parenthesis, since a subtest's name may hold its own.
func testResultName(trimmed string) string {
	_, name, _ := strings.Cut(trimmed, ": ")
	if open := strings.LastIndex(name, " ("); open >= 0 {
		name = name[:open]
	}
	return name
}

// reportFailureLines are the lines of output, a failure's, that name where it failed, `<file>.go:<line>: <message>`
// or a compiler's and go vet's `<file>.go:<line>:<column>: <message>` (reportFailureLocation), in order: schema 7's
// firstFailure.lines. Each is trimmed of its indent and cut to reportTextBounds.line, at most reportFailureLinesMost
// are kept, and a line holding a house path is left out, as each of a run's texts is (holdsHousePath), and counted.
func reportFailureLines(output []string) ([]string, int) {
	lines, housed := []string{}, 0
	for _, chunk := range output {
		for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
			if len(lines) == reportFailureLinesMost {
				return lines, housed
			}
			if !reportFailureLocation.MatchString(line) {
				continue
			}
			if holdsHousePath(line) {
				housed++
				continue
			}
			lines = append(lines, cutText(strings.TrimSpace(line), reportTextBounds.line))
		}
	}
	return lines, housed
}

// reportTailLines are the last lines of output, what a step or a check printed and said, at most
// reportFailureLinesMost, in order: the job's own account lines, which the log holds, a `go test -json` event or a
// record of cohere's, which the report reads apart, and blank lines left out, each trimmed and cut to
// reportTextBounds.line, and a line holding a house path left out and counted, as reportFailureLines leaves one out.
func reportTailLines(output []string) ([]string, int) {
	kept := []string{}
	for _, chunk := range output {
		for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, integrateJobMarker) || strings.HasPrefix(trimmed, "{") {
				continue
			}
			kept = append(kept, trimmed)
		}
	}
	// Read from the end, so the lines left out for a house path are those among the last, the ones the tail held.
	lines, housed := []string{}, 0
	for index := len(kept) - 1; index >= 0 && len(lines) < reportFailureLinesMost; index-- {
		if holdsHousePath(kept[index]) {
			housed++
			continue
		}
		lines = append(lines, cutText(kept[index], reportTextBounds.line))
	}
	slices.Reverse(lines)
	return lines, housed
}

// stepTail is the first failure of a red whose failing step, failed, named no failure: the step, and its check when it
// is the checks, named in its message, and its lines the last lines it printed and said (reportTailLines), with how
// many of those held a house path. A check's are what it kept (checkOutputs); the tests step's are its script's
// output and then what the step said of itself; any other step's what it said of itself (stepOutputs). A check a
// process held the output of past its wait says so (checkHeldSentence). Its package is empty, since no package failed.
func (job *integrateJobRun) stepTail(failed reportFailedStep) (*reportFailure, []string, int) {
	output := job.stepOutputs[failed.Step]
	named := "the " + failed.Step + " step"
	switch {
	case failed.Check != "":
		output = job.checkOutputs[failed.Check]
		named = "the " + failed.Check + " check of the checks step"
	case failed.Step == "tests":
		output = slices.Concat(job.testOutput, []byte("\n"), job.stepOutputs["tests"])
	}
	message := named + " refused and named no failing test; its last lines say why"
	if failed.Check != "" && failed.Check == job.heldCheck {
		message = checkHeldSentence(failed.Check, checkOutputWait)
	}
	lines, housed := reportTailLines([]string{string(output)})
	return &reportFailure{Message: message}, lines, housed
}

// reportFailures is failing as schema 7's failures says it, in order, and failuresMore, how many failing runs it
// doesn't name: each package named below the job's module, a package Zach doesn't take left out, said and counted,
// as testRuns leaves one out (reportFailurePackagePattern), its tests at most reportFailureTestsMost, a test whose name
// Loom doesn't take (reportFailureNamesTest) counted in testsMore rather than named, and at most
// reportFailuresMost runs, the rest said and counted. It is nil when nothing failed.
func (job *integrateJobRun) reportFailures(failing []failingRun) ([]reportPackageFailure, int) {
	if len(failing) == 0 {
		return nil, 0
	}
	module := modulePath(job.tree, "")
	failures, more := []reportPackageFailure{}, 0
	for index, run := range failing {
		if len(failures) == reportFailuresMost {
			job.say("failures leave out the last %d of %d failing package runs: the report holds the first %d",
				len(failing)-index, len(failing), reportFailuresMost)
			more += len(failing) - index
			break
		}
		named := belowModule(run.importPath, module)
		if !reportTakes(reportFailurePackagePattern, named) {
			job.say("failures leave out %s %s: its name is no package Zach takes, %s, or holds a house path",
				run.importPath, run.part, reportFailurePackagePattern)
			more++
			continue
		}
		failure := reportPackageFailure{Package: named, Part: run.part, Tests: []string{}}
		for _, test := range run.tests {
			if len(failure.Tests) == reportFailureTestsMost || !reportFailureNamesTest(test) {
				failure.TestsMore++
				continue
			}
			failure.Tests = append(failure.Tests, test)
		}
		failures = append(failures, failure)
	}
	return failures, more
}

// reportFailureNamesTest reports whether a failure may name test, a failing test's name, as Loom's reader takes one:
// within reportFailureTestPattern, holding no `://` and no house path.
func reportFailureNamesTest(test string) bool {
	return reportFailureTestPattern.MatchString(test) && !strings.Contains(test, "://") && !holdsHousePath(test)
}
