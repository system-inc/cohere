//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// testPartsSteps is a tests' script output of only its steps, each `<step> <seconds>[ beside]`, with boxRaceMarker
// where one is "race marker".
func testPartsSteps(steps ...string) []byte {
	lines := []string{}
	for _, step := range steps {
		if step == "race marker" {
			lines = append(lines, boxRaceMarker)
			continue
		}
		lines = append(lines, boxStepMarker+step)
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// partSeconds says a part's seconds, or "none" when it was left out.
func partSeconds(value *float64) string {
	if value == nil {
		return "none"
	}
	return fmt.Sprintf("%.1f", *value)
}

// The tests step's parts are read from the steps its box said: run at once, the plain job, the slowest sharded package
// and the slowest -race job each by its own seconds, and box the step less the stage's wall; run one after another,
// the shards and the -race jobs each summed, so the four add up to the step, and box never below 0. J-x4ca4ts's steps
// are the first case.
func TestTheTestPartsAreReadFromTheBoxsSteps(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name             string
		output           []byte
		testsSeconds     float64
		stepRan          bool
		want             string
		wantBeside, none bool
	}{
		{
			name: "at once, J-x4ca4ts's steps",
			output: testPartsSteps("toolchain 1", "modules 0", "tests 392 beside",
				"sharded:example.com/m/a 12 beside", "sharded:example.com/m/b 15 beside", "beside 393", "race marker",
				"race 192 beside", "race-sharded:example.com/m/b 18 beside", "race-runs 203 beside"),
			testsSeconds: 705.4, stepRan: true, want: "392.0 15.0 203.0 312.4", wantBeside: true,
		},
		{
			name: "one after another, adding up to the step",
			output: testPartsSteps("toolchain 1", "tests 100", "sharded:example.com/m/a 10",
				"sharded:example.com/m/b 20", "race marker", "race 30", "race-runs 40"),
			testsSeconds: 211, stepRan: true, want: "100.0 30.0 70.0 11.0",
		},
		{
			name:   "red before the -race run, the step's seconds unsaid",
			output: testPartsSteps("tests 50 beside", "beside 50"),
			want:   "50.0 none none none", wantBeside: true,
		},
		{
			name:         "at once with no stage wall said",
			output:       testPartsSteps("tests 40 beside", "sharded:example.com/m/a 30 beside"),
			testsSeconds: 60, stepRan: true, want: "40.0 30.0 none none", wantBeside: true,
		},
		{
			name:         "a step shorter than its jobs, as a rounding can make it",
			output:       testPartsSteps("tests 30", "race marker", "race 10"),
			testsSeconds: 39.6, stepRan: true, want: "30.0 none 10.0 0.0",
		},
		{name: "no test job's step", output: testPartsSteps("toolchain 1", "modules 0"), stepRan: true, none: true},
	} {
		parts := testPartsOfSteps(scriptTestsRun(row.output).steps, row.testsSeconds, row.stepRan)
		if row.none {
			if parts != nil {
				test.Errorf("%s: the parts are %+v, want none", row.name, *parts)
			}
			continue
		}
		if parts == nil {
			test.Errorf("%s: no parts read", row.name)
			continue
		}
		said := strings.Join([]string{partSeconds(parts.Plain), partSeconds(parts.Shards), partSeconds(parts.Race),
			partSeconds(parts.Box)}, " ")
		if said != row.want || parts.Beside != row.wantBeside {
			test.Errorf("%s: plain, shards, race and box read %s, beside %t, want %s, beside %t", row.name, said,
				parts.Beside, row.want, row.wantBeside)
		}
	}
}

// testRunsOutput is a tests' script output with a run of every kind a row reads: a replay, one with a note after its
// `(cached)`, a plain run with subtests, the module's own package, one outside the module, a shard, a package run in
// one shard, the -race run and a second -race part of one package. Its parts, by their place: the plain run 0, c's
// shard 1, e's one shard 2, the -race run 3, and b's second -race part 4, after the -race run's step line.
var testRunsOutput = strings.Join([]string{
	`{"Action":"output","Package":"example.com/m/a","Output":"ok  \texample.com/m/a\t(cached)\n"}`,
	`{"Action":"pass","Package":"example.com/m/a","Elapsed":0}`,
	`{"Action":"pass","Package":"example.com/m/b","Test":"TestOne","Elapsed":2}`,
	`{"Action":"pass","Package":"example.com/m/b","Test":"TestTwo/deep","Elapsed":4.5}`,
	`{"Action":"pass","Package":"example.com/m/b","Test":"TestTwo","Elapsed":3.5}`,
	`{"Action":"pass","Package":"example.com/m/b","Elapsed":5.04}`,
	`{"Action":"pass","Package":"example.com/m","Elapsed":0.2}`,
	`{"Action":"fail","Package":"other.org/x","Elapsed":1}`,
	`{"Action":"output","Package":"example.com/m/d","Output":"ok  \texample.com/m/d\t(cached)\t[no tests to run]\n"}`,
	`{"Action":"pass","Package":"example.com/m/d","Elapsed":0}`,
	boxShardMarker + "2 of 3 example.com/m/c TestThree",
	`{"Action":"pass","Package":"example.com/m/c","Test":"TestThree","Elapsed":6}`,
	`{"Action":"pass","Package":"example.com/m/c","Elapsed":7}`,
	boxShardMarker + "1 of 1 example.com/m/e TestFour",
	`{"Action":"pass","Package":"example.com/m/e","Elapsed":0.5}`,
	boxRaceMarker,
	`{"Action":"pass","Package":"example.com/m/b","Test":"TestOne","Elapsed":8}`,
	`{"Action":"pass","Package":"example.com/m/b","Elapsed":9}`,
	boxStepMarker + "race 9 beside",
	`{"Action":"pass","Package":"example.com/m/b","Elapsed":0.3}`,
}, "\n") + "\n"

// testRunsCauses are the causes sayWhy would keep for testRunsOutput's runs, by their parts' places.
var testRunsCauses = map[string]string{
	testRunKey("example.com/m/b", 0): "its test binary changed: its own code or a package it imports",
	testRunKey("example.com/m/c", 1): "it reads a/b.go, which changed since the last job",
	testRunKey("example.com/m/b", 3): "its test binary is new since the last job",
	testRunKey("example.com/m/b", 4): "the tests' environment changed since the last job, GOFLAGS",
}

// testRunsWant is testRunsOutput's rows as the report says them, slowest first.
const testRunsWant = `[{"package":"b","seconds":9,"race":true,"why":"its test binary is new since the last job",` +
	`"slowestTest":{"name":"TestOne","seconds":8}},` +
	`{"package":"c","seconds":7,"shard":{"index":2,"of":3},` +
	`"why":"it reads a/b.go, which changed since the last job","slowestTest":{"name":"TestThree","seconds":6}},` +
	`{"package":"b","seconds":5,"why":"its test binary changed: its own code or a package it imports",` +
	`"slowestTest":{"name":"TestTwo","seconds":3.5}},` +
	`{"package":"other.org/x","seconds":1},{"package":"e","seconds":0.5},` +
	`{"package":"b","seconds":0.3,"race":true,"why":"the tests' environment changed since the last job, GOFLAGS"},` +
	`{"package":".","seconds":0.2}]`

// Every package run that ran is a row, part by part, its package below the module, its shard and -race said (a shard
// of 1 of 1 as unsharded), its seconds its package's elapsed, its why sayWhy's for that run, two -race parts of one
// package each its own, and its slowest test the top-level test with the most elapsed, a subtest never; a replay is no
// row, `(cached)` with a note after it among them; and the rows come slowest first.
func TestTheTestRunsAreEveryRunThatRan(test *testing.T) {
	test.Parallel()
	leftOut := []string{}
	runs := testRunsOf(scriptTestsRun([]byte(testRunsOutput)).parts, "example.com/m", testRunsCauses,
		reportTestRunsMost(7),
		func(line string) { leftOut = append(leftOut, line) })
	said, marshalError := json.Marshal(runs)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	if string(said) != testRunsWant {
		test.Errorf("the runs read\n%s\nwant\n%s", said, testRunsWant)
	}
	if len(leftOut) != 0 {
		test.Errorf("runs were left out: %q", leftOut)
	}
}

// The report says testParts and testRuns from schema 6 alone, read from the job's own tests' output, its step's
// seconds, the causes sayWhy kept and the module the copied tree's go.mod declares.
func TestTheReportSaysTheTestPartsAndRunsFromSchemaSix(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	if writeError := os.WriteFile(
		filepath.Join(tree, "go.mod"),
		[]byte("module example.com/m\n"),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	// The two step lines before the runs are parts of their own (testParts), so each run's part is two places on.
	causes := map[string]string{}
	for key, cause := range testRunsCauses {
		importPath, place, _ := strings.Cut(key, "\x00")
		// Ignored: testRunKey writes the place as a whole number.
		number, _ := strconv.Atoi(place)
		causes[testRunKey(importPath, number+2)] = cause
	}
	var account bytes.Buffer
	job := &integrateJobRun{tree: tree, account: bufio.NewWriter(&account), rerunCauses: causes,
		stepSeconds: map[string]float64{"tests": 30},
		testOutput:  append(testPartsSteps("tests 20 beside", "beside 21"), testRunsOutput...),
		errorStream: discarded()}
	report := job.report(0, 6)
	said, marshalError := json.Marshal(report.TestRuns)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	if report.TestParts == nil || partSeconds(report.TestParts.Plain) != "20.0" ||
		partSeconds(report.TestParts.Race) != "9.0" || partSeconds(report.TestParts.Box) != "9.0" ||
		!report.TestParts.Beside || string(said) != testRunsWant {
		test.Errorf("schema 6's parts read %+v and its runs %s", report.TestParts, said)
	}
	if earlier := job.report(0, 5); earlier.TestParts != nil || earlier.TestRuns != nil {
		test.Errorf("a schema 5 report says schema 6's parts or runs: %+v", earlier)
	}
}

// A run whose package Loom doesn't take, by its own pattern or for a machine path in it, is left out and said, a
// slowest test Loom doesn't take is left out of its row, and past reportTestRunsMost's the fastest are left out.
func TestTheTestRunsLeaveOutWhatLoomRefuses(test *testing.T) {
	test.Parallel()
	refused := []string{
		"example.com/m/a b",
		"/abs/p",
		"-x",
		"example.com/m/.hidden",
		"example.com/m/internal/opt/loom/p",
		// Each machine path of Loom's list, here and in the whys below, made from the test reader's own copy of the
		// list (loomMachinePaths), so no test names a home directory.
		"example.com/m/internal" + loomMachinePaths[0] + "p",
		loomMachinePaths[1] + "/y",
	}
	lines := []string{}
	for _, importPath := range refused {
		lines = append(lines, fmt.Sprintf(`{"Action":"pass","Package":%q,"Elapsed":1}`, importPath))
	}
	lines = append(lines, `{"Action":"pass","Package":"example.com/m/q","Test":"-TestRoot","Elapsed":1}`,
		`{"Action":"pass","Package":"example.com/m/q","Elapsed":0.5}`)
	most := reportTestRunsMost(7)
	for index := range most + 2 {
		lines = append(lines, fmt.Sprintf(`{"Action":"pass","Package":"example.com/m/p%d","Elapsed":%d}`, index,
			index+1))
	}
	leftOut := []string{}
	runs := testRunsOf(scriptTestsRun([]byte(strings.Join(lines, "\n")+"\n")).parts, "example.com/m", nil, most,
		func(line string) { leftOut = append(leftOut, line) })
	if len(runs) != most || runs[0].Package != fmt.Sprintf("p%d", most+1) || runs[len(runs)-1].Package != "p2" {
		test.Errorf("%d runs kept, from %v to %v, want the slowest %d", len(runs), runs[0], runs[len(runs)-1], most)
	}
	if len(leftOut) != len(refused)+1 || !strings.Contains(leftOut[len(refused)],
		fmt.Sprintf("the 3 fastest of %d", most+3)) {
		test.Errorf("what was left out is said as %q", leftOut)
	}
	for index, importPath := range refused {
		if index < len(leftOut) && !strings.Contains(leftOut[index], importPath) {
			test.Errorf("left out %d is said as %q, want it to name %s", index, leftOut[index], importPath)
		}
	}
	short := testRunsOf(scriptTestsRun([]byte(lines[len(refused)]+"\n"+lines[len(refused)+1]+"\n")).parts,
		"example.com/m", nil, most,
		func(string) {
			// What was left out is said in the test above: this one reads the row alone.
		})
	if len(short) != 1 || short[0].Package != "q" || short[0].SlowestTest != nil {
		test.Errorf("the run with a slowest test Loom refuses reads %+v, want q with no slowest test", short)
	}
}

// A why is a cause Loom takes: cut at a word past reportWhyMost, and left out when it holds a link, a machine path or a
// character outside the pattern.
func TestARunsWhyIsOneLoomTakes(test *testing.T) {
	test.Parallel()
	long := "its test binary is the last job's, so an input it reads changed: it reads " +
		strings.Repeat("internal/go_language/load/file.go, ", 10)
	for cause, want := range map[string]string{
		"its test binary is new since the last job":                 "its test binary is new since the last job",
		"it reads  a.go,\nwhich changed":                            "it reads a.go, which changed",
		"see https://example.com":                                   "",
		"it reads " + loomMachinePaths[0] + "x/p.go, which changed": "",
		"it reads " + loomMachinePaths[1] + "/p.go, which changed":  "",
		"it reads /opt/loom/z, which changed":                       "",
		"the tests' environment changed since, GOFLAGS=x":           "",
		"": "",
	} {
		if got := reportWhy(cause); got != want {
			test.Errorf("the why of %q is %q, want %q", cause, got, want)
		}
	}
	cut := reportWhy(long)
	if len(cut) > reportWhyMost || !strings.HasSuffix(cut, "...") || !loomWhyPattern.MatchString(cut) ||
		!strings.HasPrefix(long, strings.TrimSuffix(cut, "...")) {
		test.Errorf("the long why is cut to %q (%d characters)", cut, len(cut))
	}
}

// A red job's report of reportTestRunsMost's runs at their widest, each why all quotes, which JSON escapes, beside a
// failure whose message is at its bound and all escapes, still fits what Loom takes: the runs past the slowest ten
// lose their why and slowest test before the message is cut or a run is left out, and the caller's runs are left as
// they were.
func TestTheTestRunsFitWhatLoomTakes(test *testing.T) {
	test.Parallel()
	message := strings.Repeat("\x01", reportTextBounds.message)
	report := integrateJobReport{Schema: integrateJobReportSchema,
		FirstFailure: reportFirstFailure{Said: true, Failure: &reportFailure{Package: "a", Message: message}}}
	most := reportTestRunsMost(integrateJobReportSchema)
	for index := range most {
		report.TestRuns = append(report.TestRuns, reportTestRun{
			Package: fmt.Sprintf("%03d", index) + strings.Repeat("p", 97), Seconds: float64(1000 - index),
			Shard: &reportShard{Index: 2, Of: 3}, Race: true, Why: strings.Repeat(`"`, reportWhyMost),
			SlowestTest: &reportSlowestTest{Name: strings.Repeat("T", 100), Seconds: 1},
		})
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	read, _ := readReportLine(test, integrateJobMarker+"report "+line)
	if len(read.TestRuns) != most || read.FirstFailure == nil ||
		read.FirstFailure.Message != message {
		test.Fatalf("%d runs are said and the message reads whole %t, want every run and the whole message",
			len(read.TestRuns), read.FirstFailure != nil && read.FirstFailure.Message == message)
	}
	for index, run := range read.TestRuns {
		if detailed := run.Why != "" && run.SlowestTest != nil; detailed != (index < reportTestRunsDetailed) {
			test.Errorf("run %d says its why and slowest test %t", index, detailed)
		}
	}
	if len(report.TestRuns) != most || report.TestRuns[most-1].Why == "" {
		test.Errorf("cutting the line cut the caller's runs")
	}
}

// Runs whose own texts carry the line past what Loom takes, with nothing left to strip or cut, are left out fastest
// first until it fits, the slowest kept.
func TestTheFastestRunsAreLeftOutLastToFit(test *testing.T) {
	test.Parallel()
	report := integrateJobReport{Schema: integrateJobReportSchema}
	for index := range reportTestRunsDetailed {
		report.TestRuns = append(report.TestRuns, reportTestRun{Package: fmt.Sprintf("p%d", index),
			Seconds: float64(100 - index), Why: strings.Repeat("w", reportBytesMost(integrateJobReportSchema)/8)})
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	contents, decodeError := base64.StdEncoding.DecodeString(line)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	var read integrateJobReport
	if unmarshalError := json.Unmarshal(contents, &read); unmarshalError != nil {
		test.Fatal(unmarshalError)
	}
	if len(contents) > reportBytesMost(integrateJobReportSchema) ||
		len(read.TestRuns) == 0 ||
		len(read.TestRuns) >= reportTestRunsDetailed ||
		read.TestRuns[0].Package != "p0" ||
		!slices.IsSortedFunc(read.TestRuns, func(first reportTestRun,
			second reportTestRun) int {
			return int(second.Seconds - first.Seconds)
		}) {
		test.Errorf("%d bytes hold %d runs, want under %d bytes and the slowest few", len(contents),
			len(read.TestRuns), reportBytesMost(integrateJobReportSchema))
	}
}
