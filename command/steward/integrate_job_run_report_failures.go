package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Schema 7 of the integrate job's report (#20xf3gz) says why a red is red, so its comment never reads "0 tests failed"
// over a check that failed some: failedStep, the step that refused and the check when it was the checks step; failures,
// every package run that failed, the tests step's parts and a check's own go test alike, each with its failing tests;
// and firstFailure's lines, the first failure's own `<file>.go:<line>: <message>` lines. A check's failing tests and
// packages count in tests and packages as a test step's do, so a red never reads 0 failed when a test failed anywhere.
// A red whose failing step names no failing test names what the step found instead (stepFailure): a self-check cohere's
// findings, a vet its first place, and any other step its own last lines (stepTail), led by its refusal when a step
// outside the tests and the checks said one, so a red always says more than how long it ran (#550, #629). Loom's reader
// takes schema 7 as a closed grammar, refusing the whole report for any other word, so each word here is one of its
// own.

// reportFailedStep is the step of a red job that refused, by its name in steps, and the check, by its name in verify,
// or, for one verify has no part for, the name its output is kept by (checkVerifyName), when that step is the checks:
// the step one of reportSteps, and the check one of reportFailedChecks. A red that recorded none says
// reportNoFailedStep.
type reportFailedStep struct {
	Step  string `json:"step"`
	Check string `json:"check,omitempty"`
}

// reportFailedChecks are the checks schema 7's failedStep names (checkVerifyName), the words Loom's reader takes: every
// check the job runs, the types for Linux and the Swift package's tests among them, though verify has no part for
// either's seconds. The reader refuses the whole report for any other word, so a check whose name isn't here yet is
// said as the checks step alone, `{step: "checks"}` (checkEnded).
var reportFailedChecks = []string{"vet", "ruleCpu", "isolation", "documentation", "selfCheck", "linuxTypes",
	"swiftTests"}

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
// past its 300 characters, is counted rather than named, as is one holding `://` or a machine path.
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

// partsFailures reads every package run of parts, the tests' go tests in order on either road (testParts,
// libraryTestParts), that failed, in the streams' order, each with the tests that failed in it, subtests among them,
// as their fail events came, and its part named by testPartWord, so both roads say the same words to Loom.
func partsFailures(parts []testPart) []failingRun {
	failing := []failingRun{}
	for _, part := range parts {
		tests := map[string][]string{}
		scanner := bufio.NewScanner(bytes.NewReader(part.Stream))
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
// check's name its part; each top-level test that failed, by its package and name as the report's counts key a test,
// and those whose output says a program was killed (saysProgramKilled); and the first failure, nil when none failed,
// with its lines naming where it failed (reportFailureLines) and how many of those held a machine path and were left
// out.
type checkRead struct {
	failing                    []failingRun
	failedTests                []string
	killed                     []string
	first                      *reportFailure
	firstLines                 []string
	firstLinesWithMachinePaths int
	// unnamedPackages are packages that failed in a check no part of failures can name, the Swift tests', counted in
	// packages and failuresMore.
	unnamedPackages []string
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
		read.killed = append(read.killed, one.killed...)
		if read.first == nil {
			read.first, read.firstLines = one.first, one.firstLines
			read.firstLinesWithMachinePaths = one.firstLinesWithMachinePaths
		}
	}
	// The Swift tests run last among the checks, and print Swift Testing's and XCTest's lines, not go test's.
	if output, ran := job.checkOutputs["swiftTests"]; ran {
		swift := readSwiftCheckFailures(output, job.tree)
		read.failedTests = append(read.failedTests, swift.failedTests...)
		read.unnamedPackages = append(read.unnamedPackages, swift.unnamedPackages...)
		if read.first == nil {
			read.first, read.firstLines = swift.first, swift.firstLines
			read.firstLinesWithMachinePaths = swift.firstLinesWithMachinePaths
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
				if saysProgramKilled(testOutput[test]) {
					read.killed = append(read.killed, importPath+" "+test)
				}
			}
			if read.first == nil {
				// A package that failed with no test failing is a build that failed, or a binary that died outside its
				// tests, as the tests step reads one.
				read.first = &reportFailure{Package: importPath, Message: reportMessage(packageOutput)}
				read.firstLines, read.firstLinesWithMachinePaths = reportFailureLines(packageOutput)
				if len(read.firstLines) == 0 {
					read.firstLines, read.firstLinesWithMachinePaths = reportTailLines(packageOutput)
				}
				if firstTest != "" {
					read.first = testFailure(importPath, firstTest, testOutput[firstTest])
					read.firstLines, read.firstLinesWithMachinePaths = reportFailureLines(testOutput[firstTest])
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
// are kept, and a line holding a machine path is left out, as each of a run's texts is (holdsMachinePath), and counted.
func reportFailureLines(output []string) ([]string, int) {
	lines, withMachinePaths := []string{}, 0
	for _, chunk := range output {
		for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
			if len(lines) == reportFailureLinesMost {
				return lines, withMachinePaths
			}
			if !reportFailureLocation.MatchString(line) {
				continue
			}
			if holdsMachinePath(line) {
				withMachinePaths++
				continue
			}
			lines = append(lines, cutText(strings.TrimSpace(line), reportTextBounds.line))
		}
	}
	return lines, withMachinePaths
}

// reportTailLines are the last lines of output, what a step or a check printed and said, at most
// reportFailureLinesMost, in order: the job's own account lines, which the log holds, a `go test -json` event or a
// record of cohere's, which the report reads apart, and blank lines left out, each trimmed and cut to
// reportTextBounds.line, and a line holding a machine path left out and counted, as reportFailureLines leaves one out.
func reportTailLines(output []string) ([]string, int) {
	kept := []string{}
	for _, chunk := range output {
		for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, integrateJobAccount) ||
				strings.HasPrefix(trimmed, integrateJobMarker) || strings.HasPrefix(trimmed, "{") {
				continue
			}
			kept = append(kept, trimmed)
		}
	}
	// Read from the end, so the lines left out for a machine path are those among the last, the ones the tail held.
	lines, withMachinePaths := []string{}, 0
	for index := len(kept) - 1; index >= 0 && len(lines) < reportFailureLinesMost; index-- {
		if holdsMachinePath(kept[index]) {
			withMachinePaths++
			continue
		}
		lines = append(lines, cutText(kept[index], reportTextBounds.line))
	}
	slices.Reverse(lines)
	return lines, withMachinePaths
}

// stepFailure is the first failure of a red whose failing step, failed, named no failing test, with its lines and how
// many of those held a machine path: a self-check's findings (selfCheckFailure) and go vet's first place (vetFailure)
// where they name them, and else the step's own last lines (stepTail). A check a process held the output of past its
// wait refused for that alone, whatever it printed, so stepTail says it.
func (job *integrateJobRun) stepFailure(failed reportFailedStep) (*reportFailure, []string, int) {
	if failed.Check != "" && failed.Check == job.heldCheck {
		return job.stepTail(failed)
	}
	switch failed.Check {
	case "selfCheck":
		if failure, lines, withMachinePaths := job.selfCheckFailure(); failure != nil {
			return failure, lines, withMachinePaths
		}
	case "vet":
		if failure, lines, withMachinePaths := job.vetFailure(); failure != nil {
			return failure, lines, withMachinePaths
		}
	}
	return job.stepTail(failed)
}

// stepTail is the first failure of a red whose failing step, failed, named no failure: its message the step's own
// refusal when it is a step outside the tests and the checks that said one (stepRefusal), and else the step, and its
// check when it is the checks, named; and its lines the last lines it printed and said (reportTailLines), with how many
// of those held a machine path. A check's are what it kept (checkOutputs); the tests step's are its script's output and
// then what the step said of itself; any other step's what it said of itself (stepOutputs). A check a process held the
// output of past its wait says so (checkHeldSentence). Its package is empty, since no package failed.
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
	switch {
	case failed.Check != "" && failed.Check == job.heldCheck:
		message = checkHeldSentence(failed.Check, checkOutputWait)
	case failed.Step != "tests" && failed.Step != "checks":
		if refusal := stepRefusal(output); refusal != "" {
			message = refusal
		}
	}
	lines, withMachinePaths := reportTailLines([]string{string(output)})
	return &reportFailure{Message: message}, lines, withMachinePaths
}

// stepRefusalPrefix opens each line a step says of itself on the job's errors stream, its refusal among them.
const stepRefusalPrefix = "steward: "

// stepRefusal is the sentence a step refused with: the last line of output, what the step said of itself, that opens
// with stepRefusalPrefix, the prefix dropped, its words joined by single spaces. A public comment never says a machine
// path (holdsMachinePath), and a refusal often names one, a store or a tree the job copied, so each word holding one
// is said as `…/` and its last element (machinePathWord) and the rest of the sentence is kept: a pin no store holds
// still says which store it looked in. It is empty when the step said none, and when a machine path is left even so.
func stepRefusal(output []byte) string {
	lines := strings.Split(string(output), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		refusal, said := strings.CutPrefix(strings.TrimSpace(lines[index]), stepRefusalPrefix)
		if !said {
			continue
		}
		words := strings.Fields(refusal)
		for place, word := range words {
			if holdsMachinePath(word) {
				words[place] = machinePathWord(word)
			}
		}
		if sentence := strings.Join(words, " "); !holdsMachinePath(sentence) {
			return sentence
		}
		return ""
	}
	return ""
}

// machinePathWord is word, a word of a sentence holding a machine path, as `…/` and its last element, what follows the
// last slash past any that end it, so `/opt/loom-mirrors/history/TypeScript.git/objects` reads `…/objects` and the
// punctuation after it stays.
func machinePathWord(word string) string {
	trimmed := strings.TrimRight(word, "/")
	return "…/" + trimmed[strings.LastIndex(trimmed, "/")+1:]
}

// selfCheckFailure is the first failure of a self-check that refused for cohere's findings, read from the records its
// run printed (selfCheckRecords), the format-only run's among them, each finding a `{"kind":"finding"}` record naming
// its absolute path. Its package is empty, since cohere names none; its file and line are the first finding's, the
// file relative to the job's tree (findingFile) and left out with its line when it lies outside it; its message is
// how many cohere found and the first in cohere's own words; and its lines are one per finding,
// `<file>:<line>:<column>: <rule>: <message>`, each cut to reportTextBounds.line, at most reportFailureLinesMost, the
// rest said and counted, and a line holding a machine path left out and counted, as reportFailureLines leaves one out.
// Each line, and the message for the first finding, ends saying whose line it is (mergeChangedLines), a finding about
// its file whole (wholeFileRules) by whether the merge changed the file. It is nil when the records hold no finding, a
// self-check refused for a gap or a cohere that never ran, which stepTail says.
func (job *integrateJobRun) selfCheckFailure() (*reportFailure, []string, int) {
	findings := []cohereRecord{}
	scanner := bufio.NewScanner(bytes.NewReader(job.selfCheckRecords))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var record cohereRecord
		if json.Unmarshal(scanner.Bytes(), &record) != nil || record.Kind != "finding" {
			continue
		}
		findings = append(findings, record)
	}
	if scanError := scanner.Err(); scanError != nil {
		// The findings past the line that stopped the read are unread, so the count says fewer than cohere found.
		job.say("firstFailure counts cohere's findings up to a line it couldn't read: %v", scanError)
	}
	if len(findings) == 0 {
		return nil, nil, 0
	}
	counted := strconv.Itoa(len(findings)) + " findings"
	if len(findings) == 1 {
		counted = "1 finding"
	}
	changed := job.mergeChangedLines()
	first := findingFile(job.tree, findings[0].Path)
	failure := &reportFailure{Message: endedWith(fmt.Sprintf("cohere on the tree found %s; the first is %s: %s",
		counted, findings[0].Rule, findings[0].Message),
		changed.messageEnd(first, findings[0].Line, slices.Contains(wholeFileRules, findings[0].Rule)),
		reportTextBounds.message)}
	if first != "" {
		failure.File = cutText(first, reportTextBounds.file)
		if findings[0].Line >= 1 {
			failure.Line = findings[0].Line
		}
	}
	lines, withMachinePaths := []string{}, 0
	for index, finding := range findings {
		if len(lines) == reportFailureLinesMost {
			job.say("firstFailure's lines leave out the last %d of cohere's %d findings: the report holds the first %d",
				len(findings)-index, len(findings), reportFailureLinesMost)
			break
		}
		// One line each, a message's own lines joined, since Loom's reader takes no line holding a newline.
		line := fmt.Sprintf("%s: %s", finding.Rule, strings.Join(strings.Fields(finding.Message), " "))
		file := findingFile(job.tree, finding.Path)
		switch {
		case file != "":
			line = fmt.Sprintf("%s:%d:%d: %s", file, finding.Line, finding.Column, line)
		case finding.Path != "":
			// A path outside the tree is said as cohere gave it, so one under a machine path is left out below.
			line = fmt.Sprintf("%s:%d:%d: %s", finding.Path, finding.Line, finding.Column, line)
		}
		if holdsMachinePath(line) {
			withMachinePaths++
			continue
		}
		lines = append(lines, endedWith(line,
			changed.lineEnd(file, finding.Line, slices.Contains(wholeFileRules, finding.Rule)), reportTextBounds.line))
	}
	return failure, lines, withMachinePaths
}

// findingFile is path, a finding's, which cohere names absolute, slash-separated below tree, the job's, read against
// tree as given and by its real path (treeRelative): the absolute path names the machine the job ran in. It is empty
// when path lies outside tree, or names no file, as a finding of the whole run doesn't.
func findingFile(tree string, path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	relative, below := treeRelative(nil, tree, path)
	if !below || relative == "." {
		return ""
	}
	return filepath.ToSlash(relative)
}

// vetTypeErrorPrefix opens go vet's line for a package that failed to type-check, `vet: <file>.go:<line>:<column>:
// <message>`, under the package's `# <import path>` line, as go 1.27 prints one; an analyzer's finding is the place
// line alone, under no header.
const vetTypeErrorPrefix = "vet: "

// vetFailure is the first failure of a vet check that refused, read from what it printed (checkOutputs): its package,
// file, line and message from the first line naming a place (reportFailureLocation), `vet: ` dropped, and its lines
// every such line (reportFailureLines). go vet names each file relative to the directory it ran in, the job's tree, so
// the package is the file's directory there, `.` at the root, the package's path below the tree's module as
// reportFailures names one. A place line holding a machine path is never the first, as reportFailureLines leaves it
// out. Each line, and the message, ends saying whose line it is (mergeChangedLines). It is nil when vet named no place,
// a vet that never reached its analyzers, which stepTail says.
func (job *integrateJobRun) vetFailure() (*reportFailure, []string, int) {
	output := strings.Split(string(job.checkOutputs["vet"]), "\n")
	for index, line := range output {
		output[index] = strings.TrimPrefix(line, vetTypeErrorPrefix)
	}
	for _, line := range output {
		found := reportFailureLocation.FindStringSubmatch(line)
		if found == nil || holdsMachinePath(line) {
			continue
		}
		failure := &reportFailure{Package: filepath.ToSlash(filepath.Dir(found[1])), File: found[1]}
		// Ignored: the pattern holds only digits, and a line number past an int names no line.
		if number, _ := strconv.Atoi(found[2]); number >= 1 {
			failure.Line = number
		}
		// Each of go vet's places names a line, never a file whole, so each is judged by its line.
		changed := job.mergeChangedLines()
		failure.Message = endedWith(strings.TrimSpace(line[len(found[0]):]),
			changed.messageEnd(failure.File, failure.Line, false), reportTextBounds.message)
		lines, withMachinePaths := reportFailureLines(output)
		for index, place := range lines {
			if placed := reportFailureLocation.FindStringSubmatch(place); placed != nil {
				// Ignored: as the first place's line is.
				number, _ := strconv.Atoi(placed[2])
				lines[index] = endedWith(place, changed.lineEnd(placed[1], number, false), reportTextBounds.line)
			}
		}
		return failure, lines, withMachinePaths
	}
	return nil, nil, 0
}

// reportFailures is failing as schema 7's failures says it, in order, and failuresMore, how many failing runs it
// doesn't name: each package named below the job's module, a package Loom doesn't take left out, said and counted,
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
			job.say("failures leave out %s %s: its name is no package Loom takes, %s, or holds a machine path",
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
// within reportFailureTestPattern, holding no `://` and no machine path.
func reportFailureNamesTest(test string) bool {
	return reportFailureTestPattern.MatchString(test) && !strings.Contains(test, "://") && !holdsMachinePath(test)
}

// mergeChangedLines are the lines the job's merge changes (readChangedLines), so a red's line says whether this pull
// request changed it or not. Loom's reader holds no field for it, so it rides
// in the texts the reader takes. They are nil, and no line says either, for a fill, which judges main's own tip and
// changes nothing of its own, for a job with no merge, and when the diff can't be read, which the account says.
func (job *integrateJobRun) mergeChangedLines() changedLines {
	if job.options.Fill || job.merge == "" {
		return nil
	}
	changed, readError := readChangedLines(job.repository, job.merge)
	if readError != nil {
		job.say("firstFailure says no line's change or main: %v", readError)
		return nil
	}
	return changed
}

// endedWith is text cut so that, with end after it, it holds at most most bytes: the cut takes text's own end, a
// finding's message, and never end.
func endedWith(text string, end string, most int) string {
	return cutText(text, max(most-len(end), 0)) + end
}
