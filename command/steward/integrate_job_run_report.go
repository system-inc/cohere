package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The integrate job's report line (#x7va6ps, #rfthhkg, agreed with Loom's API): what the job ran, said once at the end
// of every job that got as far as its steps, green or red, as `integrate-job: report <base64 of JSON>`, which Loom
// reads for the pull request's comments. Schema 1 is
// `{schema, packages: {run, replayed, failed}, tests: {passed, failed}, firstFailure}`:
//   - packages counts every package that ended in the tests' script, its -race run's among them, by run: a package
//     run plainly and under -race is two. replayed is those that replayed `(cached)`, failed those that failed. Under
//     schema 2 it counts the plain run's alone, and the -race run's are race's own. Each run is read part by part, a
//     go test at a time (packagesCounted), so a package split into shards is one package, replayed only when every
//     shard of it replayed and failed when any failed: a shard that replayed never counts a package whose other shard
//     ran as replayed (#mcmxn9v).
//   - tests counts each top-level test once, by package and name, across both runs: failed when any run of it failed,
//     passed otherwise. A subtest is its parent's.
//   - firstFailure is null on a job that passed. On a red tests step it is the first top-level test that failed, in
//     the stream's order, the plain run's before the -race run's, with its file and line where its output names one;
//     or a package that failed with no test failing, a build that failed. On a job that refused anywhere else it is
//     left out, since no test failed and the job didn't pass.
//
// Loom reads it strictly: exactly those keys, whole numbers, and each text within its bound (reportTextBounds), the
// whole at most reportBytesMost's. A part the job never reached, the tests' counts when it refused before them, is left
// out, as the reader allows.
//
// Schema 2 adds steps, each step's seconds, race, the -race run's packages run and replayed, and measured, how the
// measure ended (Measured, MainsBinary or NotQuiet), and its packages are the plain run's alone (the should on #121).
// Loom's reader takes it as well as schema 1 (system_cohere, #rfthhkg).
//
// Schema 3 adds machine, what the job ran on, read at its start (readReportMachine), for the machine line on the pull
// request's comment (#2s5ymaj). Loom's reader has taken it since loom d20504c4 (Nov 30), so the job says 3
// (#kj8m9x4).
//
// Schema 5 adds verify, the checks step's seconds by its parts (#f2dnhaz, its shape Loom's API's on
// #2s5ymaj): vet, ruleCpu, docsData, build, the self-check's own build of cohere, isolation, selfCheck and format.
// selfCheck is `{wall, projects}`: wall the self-check's run of cohere as the job measured it, its build apart, and
// projects each project's seconds by its label, `.` the root's, as cohere's own summaries say them. cohere runs its
// projects side by side, so the projects overlap and may sum past wall, and past Verify itself; wall is the share of
// Verify, and the projects say where inside it the time went. format, the format-only run's seconds, is one of those
// side by side runs too, inside wall. steps.checks stays the whole, so a schema 3 reader loses nothing. A part the job
// didn't run here, a check the tree lacks, the isolation of a change that touches no rule, the documentation replayed
// or a stand-in cohere it built none of, is left out, never said as 0. Schema 4 said the projects flat, as though they
// were shares of Verify (the Go Square's must on #377); no job says it.
//
// Schema 6 adds testParts, the tests step by its parts, and testRuns, every package run that ran
// (#kv2qe2s, integrate_job_run_test_runs.go), and names verify's docsData part documentation (#27bc2tr). Loom refuses
// docsData under schema 6 and documentation under 5, so the job says 6 only once Loom's reader takes it.
//
// Schema 7 says why a red is red (#20xf3gz, integrate_job_run_report_failures.go): failedStep, `{step, check}`, the
// step that refused by its name in steps and, when it was the checks, the check by its name in verify, `{step:
// "none"}` on a red that recorded none; failures, the package runs that failed, `{package, part, tests, testsMore}`,
// the tests step's parts and a check's own go test alike, and failuresMore, those it doesn't name, left out when 0;
// and lines in firstFailure, its own `<file>.go:<line>: <message>` lines. On a red checks step the first failure is
// the check's first failing test, and tests and packages count a check's failing tests and packages beside the tests
// step's. Loom's reader takes schema 7 as a closed grammar and refuses a key or a word it doesn't know, and the job
// says 7 since that reader takes it (#20xf3gz).

// integrateJobReportSchema is the schema the report says.
const integrateJobReportSchema = 7

// reportBytesMost is the most bytes the report's JSON may hold under schema before Loom refuses it: 256 KiB from
// schema 7, so reportTestRunsMost test runs fit beside its failures, and 64 KiB before it, which Loom's schema 6
// reader holds a report to.
func reportBytesMost(schema int) int {
	if schema >= 7 {
		return 256 * 1024
	}
	return 64 * 1024
}

// reportTextBounds are the most characters Loom takes of each of a failure's texts, line each of schema 7's lines. A
// text is cut to that many bytes, at a character's edge, so it holds no more characters than its bound in any
// counting.
var reportTextBounds = struct{ packageName, test, file, message, line int }{300, 300, 400, 4000, 400}

// reportSteps are the steps schema 2's report gives seconds for, in the order Loom's table draws them. The job runs
// its checks twice, those that read nothing the tests leave before the tests and the rest after them (#1j7qd09), and
// the report's checks is the seconds of both.
var reportSteps = []string{"preflight", "copy", "build", "tests", "checks", "measure"}

// reportFailure is a failure as the report says it: its package, and its test, file and line where it has them.
// Schema 7's lines are said beside them (reportFirstFailure).
type reportFailure struct {
	Package string `json:"package"`
	Test    string `json:"test,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

// reportRun is what one `go test -json` stream of the tests' script said, for the report: the packages that ended,
// replayed and failed, each top-level test by package and name and whether it failed, its first failure and that
// failure's lines naming where it failed (reportFailureLines) with how many of them held a machine path and were left
// out, each race the race detector reported in it, its failed tests whose output says a program was killed
// (saysProgramKilled), and why it was read only in part, nil when it was read whole.
type reportRun struct {
	ended, replayed, failed    int
	tests                      map[string]bool
	testOrder                  []string
	first                      *reportFailure
	firstLines                 []string
	firstLinesWithMachinePaths int
	races                      []raceReport
	killed                     []string
	unread                     error
}

// raceReport is one report of the race detector in a run's stream: the package and top-level test whose output
// test2json gave it to, the test empty when it was the package's own, and its text, from raceReportStart to the rule
// that ends it.
type raceReport struct {
	packageName, test, text string
}

// raceDetected is what testing says of a race, `race detected during execution of test` on a test that raced and
// `race detected outside of test execution` on its package: the whole of what the failure's own output says of the race
// when test2json gave the race detector's report to another test running beside it or to the package (#j8jzzv7).
const raceDetected = "race detected"

// raceLinesSaid is how many lines of a race report the account prints, so a report of deep stacks can't fill the log.
const raceLinesSaid = 60

// reportSaidNothing is a failure's message when its output says nothing past go's own framing.
const reportSaidNothing = "it failed, and said nothing of why"

// reportFailureLocation is a line of a test's output naming where it failed, `<file>.go:<line>: `, as `testing`
// prints it, indented under the test, or `<file>.go:<line>:<column>: `, as the compiler and go vet print one.
var reportFailureLocation = regexp.MustCompile(`^\s*([A-Za-z0-9_./-]+\.go):([0-9]+):(?:[0-9]+:)? `)

// readReportRunOf reads parts, one run's go tests in order on either road (testParts, libraryTestParts), for the
// report, its packages counted part by part (packagesCounted) and its tests, first failure and race reports read
// part after part, in the order the run's own stream holds them. Parts read only in part, unread saying why, a line
// past the reader's buffer, are said in the run's unread, so nothing of them reads as clean.
func readReportRunOf(parts []testPart, unread error) reportRun {
	run := reportRun{tests: map[string]bool{}}
	counts := packagesCounted(parts, unread)
	run.ended, run.replayed, run.failed, run.unread = counts.ended, counts.replayed, counts.failed, counts.unread
	// Each top-level test's output and each package's own, by key, until it ends, so a failure's message is its own.
	testOutput, packageOutput := map[string][]string{}, map[string][]string{}
	// racing is each package whose race report the stream is inside, by the report's index in races, from its
	// opening line to the rule that ends it: a report's lines are the race's, never its test's as well.
	racing := map[string]int{}
	streams := [][]byte{}
	for _, part := range parts {
		streams = append(streams, part.Stream)
	}
	scanner := bufio.NewScanner(bytes.NewReader(bytes.Join(streams, nil)))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event testEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" {
			continue
		}
		topLevel, _, _ := strings.Cut(event.Test, "/")
		if event.Action == "output" {
			text := strings.TrimSpace(event.Output)
			index, reading := racing[event.Package]
			switch {
			case text == raceReportStart:
				racing[event.Package] = len(run.races)
				run.races = append(run.races, raceReport{packageName: event.Package, test: topLevel,
					text: event.Output})
				continue
			case reading && text == raceReportEnd:
				delete(racing, event.Package)
				continue
			case reading:
				run.races[index].text += event.Output
				continue
			}
		}
		if event.Test == "" {
			switch event.Action {
			case "output":
				packageOutput[event.Package] = append(packageOutput[event.Package], event.Output)
			case "pass", "fail":
				// A package that ends failed before any test of the stream failed is a build that failed, or a binary
				// that died outside its tests: a failing test's own end always comes before its package's.
				if event.Action == "fail" && run.first == nil {
					run.first = &reportFailure{Package: event.Package,
						Message: reportMessage(packageOutput[event.Package])}
					run.firstLines, run.firstLinesWithMachinePaths = reportFailureLines(packageOutput[event.Package])
					raced := strings.Contains(run.first.Message, raceDetected)
					run.first.Message = raceLed(run.first.Message, raceOf(run.races, event.Package, "", raced))
				}
			}
			continue
		}
		key := event.Package + " " + topLevel
		switch {
		case event.Action == "output":
			testOutput[key] = append(testOutput[key], event.Output)
		case (event.Action == "pass" || event.Action == "fail" || event.Action == "skip") && event.Test == topLevel:
			if _, seen := run.tests[key]; !seen {
				run.testOrder = append(run.testOrder, key)
			}
			run.tests[key] = run.tests[key] || event.Action == "fail"
			if event.Action != "fail" {
				continue
			}
			if saysProgramKilled(testOutput[key]) {
				run.killed = append(run.killed, key)
			}
			if run.first == nil {
				run.first = testFailure(event.Package, topLevel, testOutput[key])
				run.firstLines, run.firstLinesWithMachinePaths = reportFailureLines(testOutput[key])
				raced := strings.Contains(run.first.Message, raceDetected)
				run.first.Message = raceLed(run.first.Message, raceOf(run.races, event.Package, topLevel, raced))
			}
		}
	}
	run.unread = errors.Join(run.unread, scanner.Err())
	return run
}

// raceOf is the race report of races, a run's so far, that a failure of test in packageName ran into, test empty for
// the package's own failure: the first the stream gave its own output, or, for a test testing failed for a race
// (raced) whose report test2json gave another test or the package, the first its package reported. It is nil when
// there is none, and a test that failed for another reason never takes a race beside it as its own.
func raceOf(races []raceReport, packageName string, test string, raced bool) *raceReport {
	for index, race := range races {
		if race.packageName == packageName && race.test == test {
			return &races[index]
		}
	}
	if !raced {
		return nil
	}
	for index, race := range races {
		if race.packageName == packageName {
			return &races[index]
		}
	}
	return nil
}

// raceLed is message led by race's report, so a failure the race detector caused names its race, its first lines
// kept first when the report's bound cuts the message (reportLine), and message alone when there is no race. A message
// that said nothing past the race is the race alone.
func raceLed(message string, race *raceReport) string {
	if race == nil {
		return message
	}
	led := strings.TrimRight(race.text, "\n")
	if message == reportSaidNothing {
		return led
	}
	return led + "\n" + message
}

// testFailure is the failure of test in packageName, its message its output, and its file and line the first line of
// it that names one.
func testFailure(packageName string, test string, output []string) *reportFailure {
	failure := &reportFailure{Package: packageName, Test: test, Message: reportMessage(output)}
	for _, line := range output {
		if found := reportFailureLocation.FindStringSubmatch(line); found != nil {
			// Ignored: the pattern holds only digits, and a line number past an int names no line.
			number, _ := strconv.Atoi(found[2])
			if number >= 1 {
				failure.File, failure.Line = found[1], number
			}
			break
		}
	}
	return failure
}

// reportMessage is a failure's output as its message: every line but go's and test2json's own framing, `=== RUN` and
// its kin, `--- FAIL` and `--- PASS` headers, the package's `FAIL` and `ok` lines, and the rule that opens a race
// report, whose report leads the message (raceLed), each trimmed of its end and of the indent testing gives a test's
// lines.
func reportMessage(output []string) string {
	lines := []string{}
	for _, chunk := range output {
		for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			switch {
			case trimmed == "", trimmed == "FAIL", trimmed == "PASS", trimmed == raceReportEnd,
				strings.HasPrefix(trimmed, "=== "), strings.HasPrefix(trimmed, "--- "),
				strings.HasPrefix(trimmed, "FAIL\t"), strings.HasPrefix(trimmed, "ok  \t"):
				continue
			}
			// testing indents a test's own lines by four spaces under its name, which says nothing in a message.
			lines = append(lines, strings.TrimRight(strings.TrimPrefix(line, "    "), " \t"))
		}
	}
	if len(lines) == 0 {
		return reportSaidNothing
	}
	return strings.Join(lines, "\n")
}

// withoutMachinePaths is text with each line holding a machine path left out (holdsMachinePath), as each of a run's
// texts is, and how many were: a failure's message is a public comment's text, and test output names home directories.
func withoutMachinePaths(text string) (string, int) {
	lines, withMachinePaths := []string{}, 0
	for _, line := range strings.Split(text, "\n") {
		if holdsMachinePath(line) {
			withMachinePaths++
			continue
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), withMachinePaths
}

// machinePathNote is the line that leads a failure's message when lines holding a machine path were left out of it,
// withMachinePaths of its own and linesWithMachinePaths of its lines, so a reader knows the message is short of them;
// empty when none was.
func machinePathNote(withMachinePaths int, linesWithMachinePaths int) string {
	said := []string{}
	if withMachinePaths > 0 {
		said = append(said, strconv.Itoa(withMachinePaths)+" of this message's lines")
	}
	if linesWithMachinePaths > 0 {
		said = append(said, strconv.Itoa(linesWithMachinePaths)+" of its lines naming where it failed")
	}
	if len(said) == 0 {
		return ""
	}
	return "(left out for holding a machine path: " + strings.Join(said, " and ") + ")"
}

// cutText is text cut to at most most bytes, at a character's edge.
func cutText(text string, most int) string {
	if len(text) <= most {
		return text
	}
	cut := text[:most]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

// reportPackages, reportTests and reportRace are the report's counts, each key as Loom reads it.
type (
	reportPackages struct {
		Run      int `json:"run"`
		Replayed int `json:"replayed"`
		Failed   int `json:"failed"`
	}
	reportTests struct {
		Passed int `json:"passed"`
		Failed int `json:"failed"`
	}
	reportRace struct {
		Run      int `json:"run"`
		Replayed int `json:"replayed"`
	}
)

// integrateJobReport is the report as Loom reads it, schema 1's keys and each later schema's beside them, each left
// out under a schema before its own.
type integrateJobReport struct {
	Schema       int                    `json:"schema"`
	Packages     *reportPackages        `json:"packages,omitempty"`
	Tests        *reportTests           `json:"tests,omitempty"`
	FirstFailure reportFirstFailure     `json:"firstFailure,omitzero"`
	Steps        map[string]float64     `json:"steps,omitempty"`
	Race         *reportRace            `json:"race,omitempty"`
	Measured     string                 `json:"measured,omitempty"`
	Machine      *reportMachine         `json:"machine,omitempty"`
	Verify       *reportVerify          `json:"verify,omitempty"`
	TestParts    *reportTestParts       `json:"testParts,omitempty"`
	TestRuns     []reportTestRun        `json:"testRuns,omitempty"`
	FailedStep   *reportFailedStep      `json:"failedStep,omitempty"`
	Failures     []reportPackageFailure `json:"failures,omitempty"`
	FailuresMore int                    `json:"failuresMore,omitempty"`
	// races is each race the -race run reported, and testsUnread why the tests' output was read only in part, nil
	// when it was read whole: the account says them (sayReport), and the line never does.
	races       []raceReport
	testsUnread error
}

// reportVerify is the checks step by its parts as schema 6 says it: `{vet, ruleCpu, documentation, build, isolation,
// selfCheck, format}`, each a part's seconds to a tenth (schema 5 named documentation docsData, and no job says 5 now).
// A part's seconds are a pointer, since one that ran in under a twentieth of a second is said as 0, and one that
// never ran is left out.
type reportVerify struct {
	Vet           *float64         `json:"vet,omitempty"`
	RuleCpu       *float64         `json:"ruleCpu,omitempty"`
	Documentation *float64         `json:"documentation,omitempty"`
	Build         *float64         `json:"build,omitempty"`
	Isolation     *float64         `json:"isolation,omitempty"`
	SelfCheck     *reportSelfCheck `json:"selfCheck,omitempty"`
	Format        *float64         `json:"format,omitempty"`
}

// reportSelfCheck is the self-check's run of cohere as schema 5 says it: wall, its seconds as the job measured them,
// and projects, each project's own seconds by its label, side by side inside wall. It is nil, never empty, when the
// self-check said neither.
type reportSelfCheck struct {
	Wall     *float64           `json:"wall,omitempty"`
	Projects map[string]float64 `json:"projects,omitempty"`
}

// verifyTimed says whether verify holds any part of the checks step, so a job that timed none says no verify.
func verifyTimed(verify reportVerify) bool {
	return verify.Vet != nil || verify.RuleCpu != nil || verify.Documentation != nil || verify.Build != nil ||
		verify.Isolation != nil || verify.SelfCheck != nil || verify.Format != nil
}

// reportSeconds is elapsed as the report says a part the job timed itself, in seconds to a tenth, as its steps are.
func reportSeconds(elapsed time.Duration) *float64 {
	seconds := elapsed.Round(100 * time.Millisecond).Seconds()
	return &seconds
}

// reportProjectsMost is the most projects selfCheck holds, and reportProjectPattern a project's name Loom takes: one
// outside it refuses the whole line, so a label that doesn't fit is left out.
const reportProjectsMost = 8

var reportProjectPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

// cohereFormatLanguage is the language cohere's `--json` summary names for a format-only run (formatSummaryLanguage in
// command/cohere): its seconds are format's, never a project's, whatever its label, `. (Formats)` beside another
// project at the root, or a directory's alone where no other project is.
const cohereFormatLanguage = "Format"

// cohereSummarySeconds is the part of a `cohere --json` summary verify reads. cohere always writes a summary's seconds
// (summaryJson in command/cohere), so a summary that left them out reads as 0, which it took.
type cohereSummarySeconds struct {
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	Language string  `json:"language"`
	Seconds  float64 `json:"seconds"`
}

// reportTenths is seconds to a tenth, as the report says a summary's, and whether they are a time at all, not below
// 0. JSON carries no NaN and no infinity, so a negative is the one no time a summary can say.
func reportTenths(seconds float64) (float64, bool) {
	if seconds < 0 {
		return 0, false
	}
	return math.Round(seconds*10) / 10, true
}

// verifySelfCheck keeps what the self-check's cohere, ran, left for schema 5's verify: its build's seconds as build,
// its run's as selfCheck's wall, and from its records, its `--json` lines, each summary's seconds by its label, `.` the
// root's, under selfCheck's projects, and every format-only run's under format. A summary whose seconds are no time
// is left out, and so is a label outside reportProjectPattern; past reportProjectsMost projects the slowest are kept.
// The account says each left out, so a project missing from the comment is seen in the log, on a line opening
// `verify`, never `report`, the report line's own word, which Loom reads once.
func (job *integrateJobRun) verifySelfCheck(ran cohereRan) {
	if ran.build != nil {
		job.verify.Build = reportSeconds(*ran.build)
	}
	selfCheck := reportSelfCheck{}
	if ran.wall != nil {
		selfCheck.Wall = reportSeconds(*ran.wall)
	}
	projects := map[string]float64{}
	order := []string{}
	formatSeconds, formatted := 0.0, false
	scanner := bufio.NewScanner(bytes.NewReader(ran.records))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var summary cohereSummarySeconds
		if json.Unmarshal(scanner.Bytes(), &summary) != nil || summary.Kind != "summary" {
			continue
		}
		label := summary.Label
		if label == "" {
			label = "."
		}
		if _, isTime := reportTenths(summary.Seconds); !isTime {
			job.say("verify leaves out %q: its seconds, %v, are no time", label, summary.Seconds)
			continue
		}
		if summary.Language == cohereFormatLanguage {
			formatSeconds, formatted = formatSeconds+summary.Seconds, true
			continue
		}
		if !reportProjectPattern.MatchString(label) {
			job.say("verify leaves out %q: its label is no name Loom takes, %s", label, reportProjectPattern)
			continue
		}
		if _, seen := projects[label]; !seen {
			order = append(order, label)
		}
		projects[label] += summary.Seconds
	}
	if scanError := scanner.Err(); scanError != nil {
		// A summary past the line that stopped the read is unread, so what was read before it would say less than
		// ran: the projects and format are left out, as a part never read is.
		job.say("verify leaves out selfCheck's projects and format: cohere's records are unread past a line: %v",
			scanError)
		projects, order, formatted = map[string]float64{}, nil, false
	}
	if len(order) > reportProjectsMost {
		// The slowest are kept, since the comment is read for where the seconds went; a tie keeps the run's order.
		slices.SortStableFunc(order, func(first string, second string) int {
			return cmp.Compare(projects[second], projects[first])
		})
		for _, label := range order[reportProjectsMost:] {
			job.say("verify leaves out %q, %.1fs: selfCheck holds the slowest %d projects", label,
				projects[label], reportProjectsMost)
			delete(projects, label)
		}
	}
	for label, seconds := range projects {
		// Ignored: each was a time, and a sum of times is one.
		projects[label], _ = reportTenths(seconds)
	}
	if len(projects) > 0 {
		selfCheck.Projects = projects
	}
	if selfCheck.Wall != nil || selfCheck.Projects != nil {
		job.verify.SelfCheck = &selfCheck
	}
	if formatted {
		// Ignored: as the projects' are.
		format, _ := reportTenths(formatSeconds)
		job.verify.Format = &format
	}
}

// reportMachine is the machine the job ran on as schema 3 says it: `{model, chip, cores, memoryBytes, os, osVersion,
// go, swift, load}`. The pull request's comment that shows it is public, so no free text reaches it: each field is
// said only when what was read fits its pattern or its fixed words, and one that couldn't be read, or doesn't fit, is
// left out, never guessed.
type reportMachine struct {
	Model       string `json:"model,omitempty"`
	Chip        string `json:"chip,omitempty"`
	Cores       int    `json:"cores,omitempty"`
	MemoryBytes int64  `json:"memoryBytes,omitempty"`
	Os          string `json:"os,omitempty"`
	OsVersion   string `json:"osVersion,omitempty"`
	Go          string `json:"go,omitempty"`
	Swift       string `json:"swift,omitempty"`
	// Load is a pointer, since a load of 0 is a load read and is said.
	Load *float64 `json:"load,omitempty"`
}

// machineModels and machineSystems are the only words model and os say, by the platform the job runs on: a platform
// with none says neither.
var (
	machineModels  = map[string]string{"darwin": "Mac", "linux": "Linux"}
	machineSystems = map[string]string{"darwin": "macOS", "linux": "Linux"}
)

// The patterns each read text of the machine fits before the report says it: the chip's brand, the system's version,
// a toolchain's version without go's "go", and the one-minute load as sysctl prints it.
var (
	machineChipPattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ()+-]{0,63}$`)
	machineOsVersionPattern   = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}$`)
	machineToolVersionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)
	machineLoadPattern        = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	// machineSwiftVersion finds the version `swift --version` names, Apple's `Apple Swift version 6.1 (...)` and
	// swift.org's `Swift version 6.0.3 (...)` alike, the version then held to machineToolVersionPattern.
	machineSwiftVersion = regexp.MustCompile(`(?:^|\s)Swift version (\S+)`)
)

// machineSysctl is the sysctl the machine's reads run, by its whole path: an integrate job in Shackler's sandbox may be
// handed a path without the sbin directories (#5wj23dd).
const machineSysctl = "/usr/sbin/sysctl"

// machineSwVers is macOS's sw_vers, which says the system's version.
const machineSwVers = "/usr/bin/sw_vers"

// machineReadBound is how long one read of the machine may run before it is stopped and its field left out, so a
// command that hangs costs the job seconds and never its report.
const machineReadBound = 5 * time.Second

// machineRunner runs one read of the machine, the command name handed arguments, with environment beside the job's
// own, and returns what it printed to its output, or why it failed.
type machineRunner func(name string, environment []string, arguments ...string) ([]byte, error)

// boundedMachineRunner runs each command itself for at most bound, its standard input empty, and stops it after.
func boundedMachineRunner(bound time.Duration) machineRunner {
	return func(name string, environment []string, arguments ...string) ([]byte, error) {
		bounded, cancel := context.WithTimeout(context.Background(), bound)
		defer cancel()
		command := exec.CommandContext(bounded, name, arguments...)
		command.Env = append(os.Environ(), environment...)
		// A child the command left holding its output would keep the read waiting past its bound once it is stopped.
		command.WaitDelay = time.Second
		return command.Output()
	}
}

// machineGo is the go the integrate job's tests run, the gate's pinned toolchain (macBoxGoroot), whose digest the gate
// checks before any of it runs: never the first go on the job's own path, which no test runs.
var machineGo = filepath.Join(macBoxGoroot, "bin", "go")

// machineSwift is the swift the integrate job's tests find, the first executable `swift` in the directories the
// tests' path names, in its order (sharedBoxPathLine with the job's git first, withIntegrateJobGit), git being the
// directory of the git the job runs. It is empty when none of them holds one.
func machineSwift(git string) string {
	directories := append([]string{git, filepath.Join(macBoxGoroot, "bin"), filepath.Join(macBoxNode, "bin")},
		strings.Split(sharedBoxSystemPath, ":")...)
	for _, directory := range directories {
		swift := filepath.Join(directory, "swift")
		if information, statError := os.Stat(swift); statError == nil && information.Mode().IsRegular() &&
			information.Mode().Perm()&0o111 != 0 {
			return swift
		}
	}
	return ""
}

// readReportMachine reads the machine on operatingSystem, each field by its own command through run: the chip, cores
// and memory by sysctl, the system's version by sw_vers on a Mac, go's version by machineGo, swift's by swift, the
// swift machineSwift found or empty for none, and the one-minute load (oneMinuteLoad). A field whose command failed,
// or whose text doesn't fit its pattern, is left out. It is nil when nothing of the machine was read.
func readReportMachine(operatingSystem string, run machineRunner, swift string) *reportMachine {
	machine := reportMachine{Model: machineModels[operatingSystem], Os: machineSystems[operatingSystem]}
	// said is what a command printed, trimmed, empty when it failed.
	said := func(name string, environment []string, arguments ...string) string {
		output, runError := run(name, environment, arguments...)
		if runError != nil {
			return ""
		}
		return strings.TrimSpace(string(output))
	}
	if chip := said(machineSysctl, nil, "-n", "machdep.cpu.brand_string"); machineChipPattern.MatchString(chip) {
		machine.Chip = chip
	}
	// Ignored: a count that isn't a whole number is no count, and the bound below leaves it out.
	if cores, _ := strconv.Atoi(said(machineSysctl, nil, "-n", "hw.ncpu")); cores > 0 {
		machine.Cores = cores
	}
	// Ignored: as the cores are.
	if memory, _ := strconv.ParseInt(said(machineSysctl, nil, "-n", "hw.memsize"), 10, 64); memory > 0 {
		machine.MemoryBytes = memory
	}
	if operatingSystem == "darwin" {
		if version := said(machineSwVers, nil, "-productVersion"); machineOsVersionPattern.MatchString(version) {
			machine.OsVersion = version
		}
	}
	// The tests' own settings, so go says its own version and never switches to the one a go.mod names.
	goSaid := strings.Fields(said(machineGo, []string{"GOTOOLCHAIN=local", "GOENV=off"}, "version"))
	if len(goSaid) >= 3 && goSaid[0] == "go" && goSaid[1] == "version" && strings.HasPrefix(goSaid[2], "go") &&
		machineToolVersionPattern.MatchString(strings.TrimPrefix(goSaid[2], "go")) {
		machine.Go = strings.TrimPrefix(goSaid[2], "go")
	}
	if swift != "" {
		if found := machineSwiftVersion.FindStringSubmatch(said(swift, nil, "--version")); found != nil &&
			machineToolVersionPattern.MatchString(found[1]) {
			machine.Swift = found[1]
		}
	}
	if load := oneMinuteLoad(run); machineLoadPattern.MatchString(load) {
		// Ignored: the pattern holds only digits and one point, which always parse.
		value, _ := strconv.ParseFloat(load, 64)
		rounded := math.Round(value*100) / 100
		machine.Load = &rounded
	}
	if machine == (reportMachine{}) {
		return nil
	}
	return &machine
}

// report is the report of a job that exited code, as schema says it, for job's report line.
func (job *integrateJobRun) report(code int, schema int) integrateJobReport {
	report := integrateJobReport{Schema: schema}
	// linesWithMachinePaths is how many of the first failure's lines held a machine path and were left out of them.
	linesWithMachinePaths := 0
	var runs []reportRun
	raced := false
	tests := job.testsRead()
	if tests != nil {
		runs, raced = []reportRun{readReportRunOf(tests.plain, tests.plainUnread)}, tests.raced
		if raced {
			runs = append(runs, readReportRunOf(tests.race, tests.raceUnread))
			report.races = runs[1].races
		}
		for _, run := range runs {
			report.testsUnread = errors.Join(report.testsUnread, run.unread)
		}
	}
	// From 7: what each check's own go test printed, read for its failures, which count and name as the tests step's
	// do, and the tests step's failing package runs, from output read whole, as the counts are.
	checks, partFailures := checkRead{}, []failingRun{}
	if schema >= 7 {
		checks = job.readChecks()
		if runs != nil && report.testsUnread == nil {
			partFailures = partsFailures(tests.parts)
		}
	}
	// Output read only in part reads as tests the job never reached, its counts and its failure left out, so a stream
	// cut short is never said as the tests it held.
	if runs != nil && report.testsUnread == nil {
		report.Packages, report.Tests = &reportPackages{}, &reportTests{}
		// Schema 2 says the -race run's packages as race, so its packages are the plain run's alone.
		counted := runs
		if schema >= 2 {
			counted = runs[:1]
		}
		for _, run := range counted {
			report.Packages.Run += run.ended
			report.Packages.Replayed += run.replayed
			report.Packages.Failed += run.failed
		}
		// From 7, failed counts each package that failed anywhere once: in any part of the tests step, its -race run's
		// among them, or in a check's go test (the Go Square's ruling on #550).
		if schema >= 7 {
			failedPackages := map[string]bool{}
			for _, failing := range slices.Concat(partFailures, checks.failing) {
				failedPackages[failing.importPath] = true
			}
			for _, unnamed := range checks.unnamedPackages {
				failedPackages[unnamed] = true
			}
			report.Packages.Failed = len(failedPackages)
		}
		// Each test once across both runs and the checks' go tests, failed when any run of it failed.
		failedAnywhere := map[string]bool{}
		orders := [][]string{}
		for _, run := range runs {
			for key, failed := range run.tests {
				failedAnywhere[key] = failedAnywhere[key] || failed
			}
			orders = append(orders, run.testOrder)
		}
		for _, key := range checks.failedTests {
			failedAnywhere[key] = true
		}
		orders = append(orders, checks.failedTests)
		seen := map[string]bool{}
		for _, order := range orders {
			for _, key := range order {
				if seen[key] {
					continue
				}
				seen[key] = true
				if failedAnywhere[key] {
					report.Tests.Failed++
				} else {
					report.Tests.Passed++
				}
			}
		}
		if code != 0 {
			for _, run := range runs {
				if run.first != nil {
					report.FirstFailure = reportFirstFailure{Said: true, Failure: run.first, Lines: run.firstLines}
					linesWithMachinePaths = run.firstLinesWithMachinePaths
					break
				}
			}
		}
		if schema >= 2 && raced {
			report.Race = &reportRace{Run: runs[1].ended, Replayed: runs[1].replayed}
		}
	}
	// From 7: a red whose tests named no failure, a red check, names the check's first failing test; and a red whose
	// failing step names none names what that step found, a self-check's findings or go vet's first place, or else
	// says its own last lines, so a red always says why (#550, stepFailure).
	if schema >= 7 && code != 0 && !report.FirstFailure.Said && checks.first != nil {
		report.FirstFailure = reportFirstFailure{Said: true, Failure: checks.first, Lines: checks.firstLines}
		linesWithMachinePaths = checks.firstLinesWithMachinePaths
	}
	if schema >= 7 && code != 0 && !report.FirstFailure.Said && job.failedStep != nil {
		failure, lines, withMachinePaths := job.stepFailure(*job.failedStep)
		report.FirstFailure = reportFirstFailure{Said: true, Failure: failure, Lines: lines}
		linesWithMachinePaths = withMachinePaths
	}
	if schema < 7 {
		report.FirstFailure.Lines, linesWithMachinePaths = nil, 0
	} else if report.FirstFailure.Failure != nil {
		// First, since it says where to look before the lines that say what failed.
		killed := slices.Clone(checks.killed)
		for _, run := range runs {
			killed = append(killed, run.killed...)
		}
		lines := slices.Concat(programsKilled(killed, modulePath(job.tree, "")), report.FirstFailure.Lines)
		report.FirstFailure.Lines = lines[:min(len(lines), reportFailureLinesMost)]
	}
	// A message is a public comment's text, so a line of it holding a machine path is left out, at every schema, and
	// the message says how many were, with the lines left out of its lines.
	if failure := report.FirstFailure.Failure; failure != nil {
		message, withMachinePaths := withoutMachinePaths(failure.Message)
		if note := machinePathNote(withMachinePaths, linesWithMachinePaths); note != "" {
			message = note + "\n" + message
		}
		failure.Message = message
	}
	if code == 0 {
		report.FirstFailure = reportFirstFailure{Said: true}
	}
	if schema >= 7 && code != 0 {
		report.FailedStep = job.failedStepOf()
		// Root's red whole tree readers on the runner's verb road come first, as their ask came before any test.
		report.Failures, report.FailuresMore = job.reportFailures(slices.Concat(job.wholeTreeAskFailing, partFailures,
			checks.failing))
		// A package that failed where no part names it, the Swift tests, is counted rather than named: Loom's reader
		// refuses the whole report for a part it has no word for.
		if len(checks.unnamedPackages) > 0 {
			report.FailuresMore += len(checks.unnamedPackages)
			job.say("failures count %s without naming it: Loom's reader has no part for the Swift tests",
				strings.Join(checks.unnamedPackages, ", "))
		}
	}
	if schema >= 2 {
		for _, step := range reportSteps {
			if seconds, ran := job.stepSeconds[step]; ran {
				if report.Steps == nil {
					report.Steps = map[string]float64{}
				}
				report.Steps[step] = seconds
			}
		}
		report.Measured = job.measuredAs
	}
	if schema >= 3 {
		report.Machine = job.machineOf()
	}
	// From 5 alone: schema 4's flat selfCheck is no shape this verify says.
	if schema >= 5 && verifyTimed(job.verify) {
		verify := job.verify
		report.Verify = &verify
	}
	// From 6: the tests step's parts and its package runs, read from the output that was read whole, as the counts are.
	if schema >= 6 && runs != nil && report.testsUnread == nil {
		testsSeconds, stepRan := job.stepSeconds["tests"]
		report.TestParts = testPartsOfSteps(tests.steps, testsSeconds, stepRan)
		report.TestRuns = testRunsOf(tests.parts, modulePath(job.tree, ""), job.rerunCauses,
			reportTestRunsMost(schema), func(line string) { job.say("%s", line) })
	}
	return report
}

// failedStepOf is the step a red job recorded refusing, or reportNoFailedStep when it recorded none.
func (job *integrateJobRun) failedStepOf() *reportFailedStep {
	if job.failedStep == nil {
		return &reportFailedStep{Step: reportNoFailedStep}
	}
	failedStep := *job.failedStep
	return &failedStep
}

// machineOf is what the job runs on, waiting for the read beside the steps the first time it is asked.
func (job *integrateJobRun) machineOf() *reportMachine {
	if job.machineRead != nil {
		job.machine = <-job.machineRead
		job.machineRead = nil
	}
	return job.machine
}

// sayReport says the report of a job that exited code on one line, `integrate-job: report <base64 of its JSON>`
// (reportLine), after the -race run's first race (sayRace) and why the tests' output was read only in part, when it
// was, each read in the report's one pass over the tests' output.
func (job *integrateJobRun) sayReport(code int) {
	// The machine as it was read, in the job's log whatever the schema, so Shackler's own reads are seen before the
	// report's schema says them (#rfthhkg).
	if machine := job.machineOf(); machine != nil {
		if said, marshalError := json.Marshal(machine); marshalError == nil {
			job.say("machine %s", said)
		}
	}
	report := job.report(code, integrateJobReportSchema)
	job.sayRace(report.races)
	if report.testsUnread != nil {
		job.say("report tests unread, so its packages, tests and first failure are left out: %v", report.testsUnread)
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		job.say("report unsaid: %v", lineError)
		return
	}
	job.sayMarker("report %s", line)
}

// sayRace says the first race report of races, the -race run's, on the account, naming its package and test, a line
// each up to raceLinesSaid and how many more it cut: a red -race run said only that a package failed and testing's
// `race detected` line, so nobody could name the race (#j8jzzv7). It says nothing when the run reported no race.
func (job *integrateJobRun) sayRace(races []raceReport) {
	if len(races) == 0 {
		return
	}
	where := "outside any test"
	if races[0].test != "" {
		where = "in " + races[0].test
	}
	job.say("race %s %s, the first of %d races the -race run reported:", races[0].packageName, where, len(races))
	lines := strings.Split(strings.TrimRight(races[0].text, "\n"), "\n")
	for index, line := range lines {
		if index == raceLinesSaid {
			job.say("race cut at %d lines, %d more", raceLinesSaid, len(lines)-raceLinesSaid)
			break
		}
		// Trimmed whole, so a report's blank line says `race` alone, never with a space after it.
		job.say("%s", strings.TrimRight("race "+line, " \t\r"))
	}
}

// reportLine is report, a job's as a schema says it, its JSON in base64, as its line says it. A failure's texts are
// cut to their bounds, and while the whole is past reportBytesMost's it is made smaller until it fits, so the line is
// never one Loom refuses for its size: first the test runs past the slowest reportTestRunsDetailed lose their why and
// slowest test, then a failure's message is cut by half, then the runs are left out, fastest first, the slowest
// reportTestRunsDetailed last, and then schema 7's failures past the first, the last first, each counted in
// failuresMore. Loom reads a list shorter than the runs counted as cut, so a run left out is never read as a replay.
func reportLine(report integrateJobReport) (string, error) {
	failure := report.FirstFailure.Failure
	if failure != nil {
		failure.Package = cutText(failure.Package, reportTextBounds.packageName)
		failure.Test = cutText(failure.Test, reportTextBounds.test)
		failure.File = cutText(failure.File, reportTextBounds.file)
		failure.Message = cutText(failure.Message, reportTextBounds.message)
	}
	// The runs and the failures are the report's own copies, so cutting them leaves the caller's as they were.
	report.TestRuns = slices.Clone(report.TestRuns)
	report.Failures = slices.Clone(report.Failures)
	detailed := len(report.TestRuns)
	for {
		contents, marshalError := json.Marshal(report)
		if marshalError != nil {
			return "", marshalError
		}
		switch {
		case len(contents) <= reportBytesMost(report.Schema):
			return base64.StdEncoding.EncodeToString(contents), nil
		case detailed > reportTestRunsDetailed:
			detailed = reportTestRunsDetailed
			for index := detailed; index < len(report.TestRuns); index++ {
				report.TestRuns[index].Why, report.TestRuns[index].SlowestTest = "", nil
			}
		case failure != nil && failure.Message != "":
			failure.Message = cutText(failure.Message, len(failure.Message)/2)
		case len(report.TestRuns) > 0:
			report.TestRuns = report.TestRuns[:len(report.TestRuns)-1]
		case len(report.Failures) > 1:
			report.Failures = report.Failures[:len(report.Failures)-1]
			report.FailuresMore++
		default:
			return base64.StdEncoding.EncodeToString(contents), nil
		}
	}
}
