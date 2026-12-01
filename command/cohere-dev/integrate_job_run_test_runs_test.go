//go:build unix

package main

import (
	"encoding/json"
	"fmt"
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
// the -race jobs summed and box the step less every job. J-x4ca4ts's steps are the first case.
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
			name: "one after another",
			output: testPartsSteps("toolchain 1", "tests 100", "sharded:example.com/m/a 10",
				"sharded:example.com/m/b 20", "race marker", "race 30", "race-runs 40"),
			testsSeconds: 211, stepRan: true, want: "100.0 20.0 70.0 11.0",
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
		{name: "no test job's step", output: testPartsSteps("toolchain 1", "modules 0"), stepRan: true, none: true},
	} {
		parts := readTestParts(row.output, row.testsSeconds, row.stepRan)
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

// Every package run that ran is a row, part by part, its package below the module, its shard and -race said, its
// seconds its package's elapsed, its why sayWhy's for that run and its slowest test the top-level test with the most
// elapsed, a subtest never; a replay is no row; and the rows come slowest first.
func TestTheTestRunsAreEveryRunThatRan(test *testing.T) {
	test.Parallel()
	lines := []string{
		`{"Action":"output","Package":"example.com/m/a","Output":"ok  \texample.com/m/a\t(cached)\n"}`,
		`{"Action":"pass","Package":"example.com/m/a","Elapsed":0}`,
		`{"Action":"pass","Package":"example.com/m/b","Test":"TestOne","Elapsed":2}`,
		`{"Action":"pass","Package":"example.com/m/b","Test":"TestTwo/deep","Elapsed":4.5}`,
		`{"Action":"pass","Package":"example.com/m/b","Test":"TestTwo","Elapsed":3.5}`,
		`{"Action":"pass","Package":"example.com/m/b","Elapsed":5.04}`,
		`{"Action":"pass","Package":"example.com/m","Elapsed":0.2}`,
		`{"Action":"fail","Package":"other.org/x","Elapsed":1}`,
		boxShardMarker + "2 of 3 example.com/m/c TestThree",
		`{"Action":"pass","Package":"example.com/m/c","Test":"TestThree","Elapsed":6}`,
		`{"Action":"pass","Package":"example.com/m/c","Elapsed":7}`,
		boxRaceMarker,
		`{"Action":"pass","Package":"example.com/m/b","Test":"TestOne","Elapsed":8}`,
		`{"Action":"pass","Package":"example.com/m/b","Elapsed":9}`,
	}
	causes := map[string]string{
		testRunKey("example.com/m/b", ""):             "its test binary changed: its own code or a package it imports",
		testRunKey("example.com/m/b", "-race"):        "its test binary is new since the last job",
		testRunKey("example.com/m/c", "shard 2 of 3"): "it reads a/b.go, which changed since the last job",
	}
	leftOut := []string{}
	runs := readTestRuns([]byte(strings.Join(lines, "\n")+"\n"), "example.com/m", causes,
		func(line string) { leftOut = append(leftOut, line) })
	said, marshalError := json.Marshal(runs)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	want := `[{"package":"b","seconds":9,"race":true,"why":"its test binary is new since the last job",` +
		`"slowestTest":{"name":"TestOne","seconds":8}},` +
		`{"package":"c","seconds":7,"shard":{"index":2,"of":3},` +
		`"why":"it reads a/b.go, which changed since the last job","slowestTest":{"name":"TestThree","seconds":6}},` +
		`{"package":"b","seconds":5,"why":"its test binary changed: its own code or a package it imports",` +
		`"slowestTest":{"name":"TestTwo","seconds":3.5}},` +
		`{"package":"other.org/x","seconds":1},{"package":".","seconds":0.2}]`
	if string(said) != want {
		test.Errorf("the runs read\n%s\nwant\n%s", said, want)
	}
	if len(leftOut) != 0 {
		test.Errorf("runs were left out: %q", leftOut)
	}
}

// A run whose package Zach doesn't take is left out and said, and past reportTestRunsMost the fastest are left out.
func TestTheTestRunsLeaveOutWhatZachRefuses(test *testing.T) {
	test.Parallel()
	lines := []string{`{"Action":"pass","Package":"example.com/m/a b","Elapsed":1}`}
	for index := range reportTestRunsMost + 2 {
		lines = append(lines, fmt.Sprintf(`{"Action":"pass","Package":"example.com/m/p%d","Elapsed":%d}`, index,
			index+1))
	}
	leftOut := []string{}
	runs := readTestRuns([]byte(strings.Join(lines, "\n")+"\n"), "example.com/m", nil,
		func(line string) { leftOut = append(leftOut, line) })
	if len(runs) != reportTestRunsMost || runs[0].Package != fmt.Sprintf("p%d", reportTestRunsMost+1) ||
		runs[len(runs)-1].Package != "p2" {
		test.Errorf("%d runs kept, from %v to %v, want the slowest %d", len(runs), runs[0], runs[len(runs)-1],
			reportTestRunsMost)
	}
	if len(leftOut) != 2 || !strings.Contains(leftOut[0], "example.com/m/a b") ||
		!strings.Contains(leftOut[1], "the 2 fastest of 102") {
		test.Errorf("what was left out is said as %q", leftOut)
	}
}

// A why is a cause Zach takes: cut at a word past reportWhyMost, and left out when it holds a link or a character
// outside the pattern.
func TestARunsWhyIsOneZachTakes(test *testing.T) {
	test.Parallel()
	long := "its test binary is the last job's, so an input it reads changed: it reads " +
		strings.Repeat("internal/go_language/load/file.go, ", 10)
	for cause, want := range map[string]string{
		"its test binary is new since the last job":       "its test binary is new since the last job",
		"it reads  a.go,\nwhich changed":                  "it reads a.go, which changed",
		"see https://example.com":                         "",
		"the tests' environment changed since, GOFLAGS=x": "",
		"": "",
	} {
		if got := reportWhy(cause); got != want {
			test.Errorf("the why of %q is %q, want %q", cause, got, want)
		}
	}
	cut := reportWhy(long)
	if len(cut) > reportWhyMost || !strings.HasSuffix(cut, "...") || !zachWhyPattern.MatchString(cut) ||
		!strings.HasPrefix(long, strings.TrimSuffix(cut, "...")) {
		test.Errorf("the long why is cut to %q (%d characters)", cut, len(cut))
	}
}

// A red job's report of reportTestRunsMost runs at their widest, beside a failure whose message is at its bound and
// all escapes, still fits what Zach takes: the runs past the slowest ten lose their why and slowest test before the
// message is cut or a run is left out, and the caller's runs are left as they were.
func TestTheTestRunsFitWhatZachTakes(test *testing.T) {
	test.Parallel()
	message := strings.Repeat("\x01", reportTextBounds.message)
	report := integrateJobReport{Schema: integrateJobReportSchema,
		FirstFailure: reportFirstFailure{Said: true, Failure: &reportFailure{Package: "a", Message: message}}}
	for index := range reportTestRunsMost {
		report.TestRuns = append(report.TestRuns, reportTestRun{
			Package: fmt.Sprintf("%03d", index) + strings.Repeat("p", 97), Seconds: float64(1000 - index),
			Shard: &reportShard{Index: 2, Of: 3}, Race: true, Why: strings.Repeat("w", reportWhyMost),
			SlowestTest: &reportSlowestTest{Name: strings.Repeat("T", 100), Seconds: 1},
		})
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	read, _ := readReportLine(test, integrateJobMarker+"report "+line)
	if len(read.TestRuns) != reportTestRunsMost || read.FirstFailure == nil ||
		read.FirstFailure.Message != message {
		test.Fatalf("%d runs are said and the message reads whole %t, want every run and the whole message",
			len(read.TestRuns), read.FirstFailure != nil && read.FirstFailure.Message == message)
	}
	for index, run := range read.TestRuns {
		if detailed := run.Why != "" && run.SlowestTest != nil; detailed != (index < reportTestRunsDetailed) {
			test.Errorf("run %d says its why and slowest test %t", index, detailed)
		}
	}
	if len(report.TestRuns) != reportTestRunsMost || report.TestRuns[reportTestRunsMost-1].Why == "" {
		test.Errorf("cutting the line cut the caller's runs")
	}
}
