package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The integrate job's report line (#x7va6ps, #rfthhkg, agreed with Loom's API): what the job ran, said once at the end
// of every job that got as far as its steps, green or red, as `land-job: report <base64 of JSON>`, which Zach reads for
// the pull request's comments (LandReportLine.ts in loom). Schema 1 is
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
// Zach reads it strictly: exactly those keys, whole numbers, and each text within its bound (reportTextBounds), the
// whole at most reportBytesMost. A part the job never reached, the tests' counts when it refused before them, is left
// out, as the reader allows.
//
// Schema 2 adds steps, each step's seconds, race, the -race run's packages run and replayed, and measured, how the
// measure ended (Measured, MainsBinary or NotQuiet), and its packages are the plain run's alone (the should on #121).
// Zach's reader takes either schema, so the job says 2 (system_cohere, #rfthhkg).

// integrateJobReportSchema is the schema the report says.
const integrateJobReportSchema = 2

// reportBytesMost is the most bytes the report's JSON may hold before Zach refuses it (LandReportLineBytesMost).
const reportBytesMost = 16 * 1024

// reportTextBounds are the most characters Zach takes of each of a failure's texts. A text is cut to that many bytes,
// at a character's edge, so it holds no more characters than its bound in any counting.
var reportTextBounds = struct{ packageName, test, file, message int }{300, 300, 400, 4000}

// reportSteps are the steps schema 2's report gives seconds for, in the order the job runs them.
var reportSteps = []string{"preflight", "lay", "build", "measure", "tests", "checks"}

// reportFailure is a failure as the report says it: its package, and its test, file and line where it has them.
type reportFailure struct {
	Package string `json:"package"`
	Test    string `json:"test,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Message string `json:"message"`
}

// reportRun is what one `go test -json` stream of the tests' script said, for the report: the packages that ended,
// replayed and failed, each top-level test by package and name and whether it failed, and its first failure.
type reportRun struct {
	ended, replayed, failed int
	tests                   map[string]bool
	testOrder               []string
	first                   *reportFailure
}

// reportFailureLocation is a line of a test's output naming where it failed, `<file>.go:<line>: `, as `testing`
// prints it, indented under the test.
var reportFailureLocation = regexp.MustCompile(`^\s*([A-Za-z0-9_./-]+\.go):([0-9]+): `)

// readReportRun reads stream, the tests' script's `go test -json` for one run, for the report, its packages counted
// part by part (packagesCounted) and its tests and first failure in the stream's order.
func readReportRun(stream []byte) reportRun {
	run := reportRun{tests: map[string]bool{}}
	counts := packagesCounted(stream)
	run.ended, run.replayed, run.failed = counts.ended, counts.replayed, counts.failed
	// Each top-level test's output and each package's own, by key, until it ends, so a failure's message is its own.
	testOutput, packageOutput := map[string][]string{}, map[string][]string{}
	scanner := bufio.NewScanner(bytes.NewReader(stream))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event testEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" {
			continue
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
				}
			}
			continue
		}
		topLevel, _, _ := strings.Cut(event.Test, "/")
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
			if run.first == nil {
				run.first = testFailure(event.Package, topLevel, testOutput[key])
			}
		}
	}
	return run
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
// its kin, `--- FAIL` and `--- PASS` headers, and the package's `FAIL` and `ok` lines, each trimmed of its end and of
// the indent testing gives a test's lines.
func reportMessage(output []string) string {
	lines := []string{}
	for _, chunk := range output {
		for _, line := range strings.Split(strings.TrimRight(chunk, "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			switch {
			case trimmed == "", trimmed == "FAIL", trimmed == "PASS",
				strings.HasPrefix(trimmed, "=== "), strings.HasPrefix(trimmed, "--- "),
				strings.HasPrefix(trimmed, "FAIL\t"), strings.HasPrefix(trimmed, "ok  \t"):
				continue
			}
			// testing indents a test's own lines by four spaces under its name, which says nothing in a message.
			lines = append(lines, strings.TrimRight(strings.TrimPrefix(line, "    "), " \t"))
		}
	}
	if len(lines) == 0 {
		return "it failed, and said nothing of why"
	}
	return strings.Join(lines, "\n")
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

// reportPackages, reportTests and reportRace are the report's counts, each key as Zach reads it.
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

// integrateJobReport is the report as Zach reads it, schema 1's keys and schema 2's beside them, each of schema 2's
// left out under schema 1.
type integrateJobReport struct {
	Schema       int                `json:"schema"`
	Packages     *reportPackages    `json:"packages,omitempty"`
	Tests        *reportTests       `json:"tests,omitempty"`
	FirstFailure reportFirstFailure `json:"firstFailure,omitzero"`
	Steps        map[string]float64 `json:"steps,omitempty"`
	Race         *reportRace        `json:"race,omitempty"`
	Measured     string             `json:"measured,omitempty"`
}

// report is the report of a job that exited code, as schema says it, for job's report line.
func (job *integrateJobRun) report(code int, schema int) integrateJobReport {
	report := integrateJobReport{Schema: schema}
	if job.testOutput != nil {
		plain, race, raced := bytes.Cut(job.testOutput, []byte("\n"+boxRaceMarker+"\n"))
		runs := []reportRun{readReportRun(plain)}
		if raced {
			runs = append(runs, readReportRun(race))
		}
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
		// Each test once across both runs, failed when any run of it failed.
		failedAnywhere := map[string]bool{}
		for _, run := range runs {
			for key, failed := range run.tests {
				failedAnywhere[key] = failedAnywhere[key] || failed
			}
		}
		seen := map[string]bool{}
		for _, run := range runs {
			for _, key := range run.testOrder {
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
					report.FirstFailure = reportFirstFailure{Said: true, Failure: run.first}
					break
				}
			}
		}
		if schema >= 2 && raced {
			report.Race = &reportRace{Run: runs[1].ended, Replayed: runs[1].replayed}
		}
	}
	if code == 0 {
		report.FirstFailure = reportFirstFailure{Said: true}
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
	return report
}

// sayReport says the report of a job that exited code on one line, `land-job: report <base64 of its JSON>`
// (reportLine).
func (job *integrateJobRun) sayReport(code int) {
	line, lineError := job.reportLine(code)
	if lineError != nil {
		job.say("report unsaid: %v", lineError)
		return
	}
	job.say("report %s", line)
}

// reportLine is the report of a job that exited code, its JSON in base64, as its line says it. A failure's texts are
// cut to their bounds, and a message whose escapes would carry the whole past reportBytesMost is cut by half until it
// fits, so the line is never one Zach refuses for its size.
func (job *integrateJobRun) reportLine(code int) (string, error) {
	report := job.report(code, integrateJobReportSchema)
	failure := report.FirstFailure.Failure
	if failure != nil {
		failure.Package = cutText(failure.Package, reportTextBounds.packageName)
		failure.Test = cutText(failure.Test, reportTextBounds.test)
		failure.File = cutText(failure.File, reportTextBounds.file)
		failure.Message = cutText(failure.Message, reportTextBounds.message)
	}
	for {
		contents, marshalError := json.Marshal(report)
		if marshalError != nil {
			return "", marshalError
		}
		if len(contents) <= reportBytesMost || failure == nil || failure.Message == "" {
			return base64.StdEncoding.EncodeToString(contents), nil
		}
		failure.Message = cutText(failure.Message, len(failure.Message)/2)
	}
}
