//go:build unix

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

// schemaTwoReport is the report as Zach's reader takes schema 2 (LandReportLine.ts in loom): exactly these keys, so a
// strict decode refuses any other.
type schemaTwoReport struct {
	Schema   int `json:"schema"`
	Packages *struct {
		Run      int `json:"run"`
		Replayed int `json:"replayed"`
		Failed   int `json:"failed"`
	} `json:"packages"`
	Tests *struct {
		Passed int `json:"passed"`
		Failed int `json:"failed"`
	} `json:"tests"`
	FirstFailure *reportFailure     `json:"firstFailure"`
	Steps        map[string]float64 `json:"steps"`
	Race         *struct {
		Run      int `json:"run"`
		Replayed int `json:"replayed"`
	} `json:"race"`
	Measured string `json:"measured"`
}

// readReportLine reads the one report line errors holds as Zach does: exactly one, base64 that encodes back to itself,
// at most reportBytesMost bytes, and schema 2's keys alone. It returns the report and its keys as said, so a test can
// tell a null firstFailure from one left out.
func readReportLine(test *testing.T, errors string) (schemaTwoReport, map[string]json.RawMessage) {
	test.Helper()
	values := []string{}
	for _, line := range strings.Split(errors, "\n") {
		if value, found := strings.CutPrefix(line, integrateJobMarker+"report "); found {
			values = append(values, value)
		}
	}
	if len(values) != 1 {
		test.Fatalf("the job said %d report lines, want 1:\n%s", len(values), errors)
	}
	contents, decodeError := base64.StdEncoding.DecodeString(values[0])
	if decodeError != nil || base64.StdEncoding.EncodeToString(contents) != values[0] {
		test.Fatalf("the report line isn't base64 that encodes back to itself: %v\n%s", decodeError, values[0])
	}
	if len(contents) > reportBytesMost {
		test.Fatalf("the report is %d bytes, past the %d Zach takes", len(contents), reportBytesMost)
	}
	report := schemaTwoReport{}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if strictError := decoder.Decode(&report); strictError != nil {
		test.Fatalf("the report isn't schema 2 alone: %v\n%s", strictError, contents)
	}
	keys := map[string]json.RawMessage{}
	if unmarshalError := json.Unmarshal(contents, &keys); unmarshalError != nil {
		test.Fatal(unmarshalError)
	}
	if report.Schema != 2 {
		test.Errorf("the report says schema %d, want 2", report.Schema)
	}
	return report, keys
}

// reportStream is a `go test -json` stream of the events given, one a line.
func reportStream(events ...string) []byte {
	return []byte(strings.Join(events, "\n") + "\n")
}

// The report counts both runs of the tests' script as the schema means them: every package that ended in either run,
// replayed and failed among them; each top-level test once, failed when any run of it failed, a subtest its parent's;
// and the first failure in the stream's order, its file and line from the line testing names them on, its message the
// test's own lines with go's framing out. A package that failed with no test failing, a build that failed, is the
// failure when it comes first. Schema 2's keys are said only under schema 2.
func TestTheReportCountsBothRunsAsTheSchemaMeansThem(test *testing.T) {
	test.Parallel()
	plain := reportStream(
		`{"Action":"output","Package":"a","Output":"ok  \ta\t(cached)\n"}`,
		`{"Action":"run","Package":"a","Test":"TestOne"}`,
		`{"Action":"pass","Package":"a","Test":"TestOne/sub"}`,
		`{"Action":"pass","Package":"a","Test":"TestOne"}`,
		`{"Action":"pass","Package":"a","Elapsed":0.1}`,
		`{"Action":"output","Package":"b","Test":"TestTwo","Output":"=== RUN   TestTwo\n"}`,
		`{"Action":"output","Package":"b","Test":"TestTwo","Output":"    b_test.go:12: want 3, got 4\n"}`,
		`{"Action":"output","Package":"b","Test":"TestTwo","Output":"--- FAIL: TestTwo (0.00s)\n"}`,
		`{"Action":"fail","Package":"b","Test":"TestTwo"}`,
		`{"Action":"output","Package":"b","Output":"FAIL\tb\t0.1s\n"}`,
		`{"Action":"fail","Package":"b","Elapsed":0.1}`,
	)
	race := reportStream(
		`{"Action":"pass","Package":"a","Test":"TestOne"}`,
		`{"Action":"pass","Package":"a","Elapsed":0.2}`,
		`{"Action":"fail","Package":"c","Test":"TestRace"}`,
		`{"Action":"fail","Package":"c","Elapsed":0.2}`,
	)
	job := &integrateJobRun{testOutput: append(append(plain, []byte(boxRaceMarker+"\n")...), race...),
		stepSeconds: map[string]float64{"preflight": 1.2, "tests": 30.5}, measuredAs: "MainsBinary"}
	report := job.report(1, 1)
	if report.Packages == nil || *report.Packages != (reportPackages{Run: 4, Replayed: 1, Failed: 2}) {
		test.Errorf("the report's packages are %+v, want 4 run, 1 replayed, 2 failed", report.Packages)
	}
	if report.Tests == nil || *report.Tests != (reportTests{Passed: 1, Failed: 2}) {
		test.Errorf("the report's tests are %+v, want 1 passed and 2 failed", report.Tests)
	}
	want := reportFailure{Package: "b", Test: "TestTwo", File: "b_test.go", Line: 12,
		Message: "b_test.go:12: want 3, got 4"}
	if failure := report.FirstFailure.Failure; failure == nil || *failure != want {
		test.Errorf("the report's first failure is %#v, want %#v", failure, want)
	}
	if report.Steps != nil || report.Race != nil || report.Measured != "" {
		test.Errorf("a schema 1 report says schema 2's keys: %+v", report)
	}
	second := job.report(1, 2)
	if second.Packages == nil || *second.Packages != (reportPackages{Run: 2, Replayed: 1, Failed: 1}) {
		test.Errorf("schema 2's packages are %+v, want the plain run's alone, 2 run, 1 replayed, 1 failed",
			second.Packages)
	}
	if second.Race == nil || *second.Race != (reportRace{Run: 2}) {
		test.Errorf("schema 2's race is %+v, want 2 run and none replayed", second.Race)
	}
	if len(second.Steps) != 2 || second.Steps["preflight"] != 1.2 || second.Steps["tests"] != 30.5 {
		test.Errorf("schema 2's steps are %v, want preflight's and tests' seconds alone", second.Steps)
	}
	if second.Measured != "MainsBinary" {
		test.Errorf("schema 2's measured is %q, want MainsBinary", second.Measured)
	}
	built := &integrateJobRun{testOutput: reportStream(
		`{"Action":"output","Package":"d","Output":"# d\n"}`,
		`{"Action":"output","Package":"d","Output":"d.go:3:2: undefined: missing\n"}`,
		`{"Action":"output","Package":"d","Output":"FAIL\td [build failed]\n"}`,
		`{"Action":"fail","Package":"d","Elapsed":0}`,
	)}
	wantBuild := reportFailure{Package: "d", Message: "# d\nd.go:3:2: undefined: missing"}
	if failure := built.report(1, 1).FirstFailure.Failure; failure == nil || *failure != wantBuild {
		test.Errorf("a build that failed is %#v, want %#v", failure, wantBuild)
	}
}

// A failure whose message's escapes would carry the report past what Zach takes is cut until the report fits, and its
// texts are cut to their bounds, so the line is never refused for its size.
func TestTheReportFitsWhatZachTakes(test *testing.T) {
	test.Parallel()
	message := strings.Repeat("\x01", 4*reportBytesMost)
	output := `{"Action":"output","Package":"a","Test":"TestBig","Output":` + jsonText(message) + `}`
	job := &integrateJobRun{testOutput: reportStream(output, `{"Action":"fail","Package":"a","Test":"TestBig"}`,
		`{"Action":"fail","Package":"a","Elapsed":1}`)}
	line, lineError := job.reportLine(1)
	if lineError != nil {
		test.Fatal(lineError)
	}
	report, _ := readReportLine(test, integrateJobMarker+"report "+line)
	if report.FirstFailure == nil || report.FirstFailure.Test != "TestBig" ||
		len(report.FirstFailure.Message) > reportTextBounds.message {
		test.Errorf("the oversized failure reads %#v", report.FirstFailure)
	}
}

// jsonText is text as a JSON string.
func jsonText(text string) string {
	contents, marshalError := json.Marshal(text)
	if marshalError != nil {
		panic(marshalError)
	}
	return string(contents)
}

// Every job that reaches its steps says one report line Zach reads: a green one its packages and tests with a null
// first failure; a red test its counts and that test, by package, name and message; and one that refused before its
// tests ran no counts and no first failure, since it neither passed nor had a test fail.
func TestAnIntegrateJobSaysItsReportGreenOrRed(test *testing.T) {
	test.Parallel()
	green := newIntegrateJobFixture(test)
	green.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := green.integrateJob(green.merged())
	if ran.exit != 0 {
		test.Fatalf("the green job exited %d:\n%s", ran.exit, ran.errors)
	}
	report, keys := readReportLine(test, ran.errors)
	if report.Packages == nil || report.Packages.Run == 0 || report.Packages.Failed != 0 || report.Tests == nil ||
		report.Tests.Failed != 0 || string(keys["firstFailure"]) != "null" {
		test.Errorf("the green job's report reads %#v, firstFailure %s", report, keys["firstFailure"])
	}
	// Every step a green job ran says its seconds, the build between the lay and the measurement (#kyrtfvq), each a
	// key Zach's reader takes.
	wantSteps := []string{"preflight", "lay", "build", "measure", "tests", "checks"}
	if steps := slices.Sorted(maps.Keys(report.Steps)); !slices.Equal(steps, slices.Sorted(slices.Values(
		wantSteps))) || !slices.Equal(reportSteps, wantSteps) {
		test.Errorf("the green job's report says the steps %q in the order %q, want %q", steps, reportSteps,
			wantSteps)
	}
	red := newIntegrateJobFixture(test)
	red.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	red.reply("tests.fails", "example.com/fixture/alpha")
	ran = red.integrateJob(red.merged())
	if ran.exit != 1 {
		test.Fatalf("the red job exited %d:\n%s", ran.exit, ran.errors)
	}
	report, _ = readReportLine(test, ran.errors)
	want := reportFailure{
		Package: "example.com/fixture/alpha",
		Test:    "TestPlantedFailure",
		Message: "planted: it fails",
	}
	if report.FirstFailure == nil || *report.FirstFailure != want || report.Packages == nil ||
		report.Packages.Failed != 1 || report.Tests == nil || report.Tests.Failed != 1 {
		test.Errorf("the red job's report reads %#v, failure %#v, want %#v", report, report.FirstFailure, want)
	}
	early := newIntegrateJobFixture(test)
	ran = early.integrateJob(early.merged(), integrateJobCommitVariable+"="+early.git(early.worktree("b"),
		"rev-parse", "HEAD"))
	if ran.exit != 1 {
		test.Fatalf("the early refusal exited %d:\n%s", ran.exit, ran.errors)
	}
	refused, keys := readReportLine(test, ran.errors)
	for _, key := range []string{"packages", "tests", "firstFailure", "race"} {
		if _, said := keys[key]; said {
			test.Errorf("a job that refused before its tests says %s: %v", key, keys)
		}
	}
	if _, preflight := refused.Steps["preflight"]; !preflight {
		test.Errorf("a job that refused in its preflight says no preflight seconds: %v", keys)
	}
}
