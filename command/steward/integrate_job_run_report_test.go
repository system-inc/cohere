//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// integrateJobFixtureChip is the chip the integrate job fixture's stand-in for the machine's reads says.
const integrateJobFixtureChip = "Fixture Chip 1"

// schemaTwoReport is the report as Loom's reader takes schema 2 (LandReportLine.ts in loom): exactly these keys, so a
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

// schemaThreeReport is the report as Loom's reader takes schema 3: schema 2's keys and machine.
type schemaThreeReport struct {
	schemaTwoReport
	Machine *reportMachine `json:"machine"`
}

// schemaSixReport is the report as Loom's reader takes schema 6: schema 3's keys, verify, whose keys are exactly its
// own and selfCheck's exactly wall and projects, so a strict decode refuses any other inside them too, schema 4's flat
// selfCheck and schema 5's docsData among them, and testParts and testRuns, each held to its own keys the same way.
type schemaSixReport struct {
	schemaThreeReport
	Verify *struct {
		Vet           *float64 `json:"vet"`
		RuleCpu       *float64 `json:"ruleCpu"`
		Documentation *float64 `json:"documentation"`
		Build         *float64 `json:"build"`
		Isolation     *float64 `json:"isolation"`
		SelfCheck     *struct {
			Wall     *float64           `json:"wall"`
			Projects map[string]float64 `json:"projects"`
		} `json:"selfCheck"`
		Format *float64 `json:"format"`
	} `json:"verify"`
	TestParts *struct {
		Plain  *float64 `json:"plain"`
		Shards *float64 `json:"shards"`
		Race   *float64 `json:"race"`
		Box    *float64 `json:"box"`
		Beside *bool    `json:"beside"`
	} `json:"testParts"`
	TestRuns []struct {
		Package string  `json:"package"`
		Seconds float64 `json:"seconds"`
		Shard   *struct {
			Index int `json:"index"`
			Of    int `json:"of"`
		} `json:"shard"`
		Race        *bool  `json:"race"`
		Why         string `json:"why"`
		SlowestTest *struct {
			Name    string  `json:"name"`
			Seconds float64 `json:"seconds"`
		} `json:"slowestTest"`
	} `json:"testRuns"`
}

// verifyKeys are the keys schema 6's verify may hold, fixed by Loom's reader, and loomProjectPattern,
// loomRunPackagePattern, loomRunTestPattern and loomWhyPattern the names that reader takes for selfCheck's projects, a
// test run's package and slowest test, and a run's why, with loomMachinePaths, which none of a run's texts may hold,
// all written out here rather than read from the job's own, so the report is held to the reader's own
// (IntegrateLandings.ts and HousePaths.ts in loom's system_loom_api/test-breakdown, #kv2qe2s).
var (
	verifyKeys            = []string{"build", "documentation", "format", "isolation", "ruleCpu", "selfCheck", "vet"}
	loomProjectPattern    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)
	loomRunPackagePattern = regexp.MustCompile(`^(?:\.|[A-Za-z0-9_][A-Za-z0-9_./-]{0,99})$`)
	loomRunTestPattern    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,99}$`)
	loomWhyPattern        = regexp.MustCompile(`^[A-Za-z0-9 _.,/()'":;-]{1,200}$`)
	loomMachinePaths      = []string{"/Users/", "/home/ahra", "/opt/loom"}
)

// loomTakes says whether Loom's reader takes text by pattern: it fits, and holds no machine path.
func loomTakes(pattern *regexp.Regexp, text string) bool {
	return pattern.MatchString(text) && !slices.ContainsFunc(loomMachinePaths, func(mark string) bool {
		return strings.Contains(text, mark)
	})
}

// readVerifyKeys is the keys report's verify says, sorted, nil when it says no verify.
func readVerifyKeys(test *testing.T, keys map[string]json.RawMessage) []string {
	test.Helper()
	said, found := keys["verify"]
	if !found {
		return nil
	}
	verify := map[string]json.RawMessage{}
	if unmarshalError := json.Unmarshal(said, &verify); unmarshalError != nil {
		test.Fatalf("the report's verify is no object: %v\n%s", unmarshalError, said)
	}
	return slices.Sorted(maps.Keys(verify))
}

// readReportLine reads the one report line errors holds as Loom does: exactly one, base64 that encodes back to itself,
// the schema the job says, and held to that schema's contract (readReportContents). It returns the report and its keys
// as said, so a test can tell a null firstFailure from one left out.
func readReportLine(test *testing.T, errors string) (schemaSixReport, map[string]json.RawMessage) {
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
	report, keys, refusal := readReportContents(contents)
	if refusal != nil {
		test.Fatalf("Loom's reader refuses the report: %v\n%s", refusal, contents)
	}
	if report.Schema != integrateJobReportSchema {
		test.Errorf("the report says schema %d, want %d", report.Schema, integrateJobReportSchema)
	}
	return report, keys
}

// readReportContents reads a report's JSON as Loom's reader does, or says why that reader refuses it: at most
// reportBytesMost's bytes for its schema, its schema's keys alone, schema 7's held to Loom's schema 7 grammar
// (schemaSevenRefusal), machine only from schema 3 and verify only from
// schema 5, every second of verify at least 0, and selfCheck's projects at most reportProjectsMost, each named as
// loomProjectPattern takes. JSON carries no NaN and no infinity, so a second below 0 is the one bad time a line can
// hold.
func readReportContents(contents []byte) (schemaSixReport, map[string]json.RawMessage, error) {
	report := schemaSixReport{}
	said := struct {
		Schema int `json:"schema"`
	}{}
	if unmarshalError := json.Unmarshal(contents, &said); unmarshalError != nil {
		return report, nil, unmarshalError
	}
	if said.Schema >= 7 {
		// Schema 7 is read as Loom's schema 7 reader reads it (schemaSevenReport, schemaSevenRefusal), and handed back
		// as the schema 6 view every caller reads, its first failure without the lines schema 7 adds.
		seven := schemaSevenReport{}
		decoder := json.NewDecoder(bytes.NewReader(contents))
		decoder.DisallowUnknownFields()
		if strictError := decoder.Decode(&seven); strictError != nil {
			return report, nil, fmt.Errorf("the report holds a key no schema Loom reads takes: %w", strictError)
		}
		if refusal := schemaSevenRefusal(seven); refusal != nil {
			return report, nil, refusal
		}
		report = seven.schemaSixReport
		if seven.FirstFailure != nil {
			first := seven.FirstFailure.reportFailure
			report.FirstFailure = &first
		}
	} else {
		decoder := json.NewDecoder(bytes.NewReader(contents))
		decoder.DisallowUnknownFields()
		if strictError := decoder.Decode(&report); strictError != nil {
			return report, nil, fmt.Errorf("the report holds a key no schema Loom reads takes: %w", strictError)
		}
	}
	if len(contents) > reportBytesMost(report.Schema) {
		return report, nil, fmt.Errorf("the report is %d bytes, past the %d Loom takes", len(contents),
			reportBytesMost(report.Schema))
	}
	keys := map[string]json.RawMessage{}
	if unmarshalError := json.Unmarshal(contents, &keys); unmarshalError != nil {
		return report, nil, unmarshalError
	}
	if _, said := keys["machine"]; said && report.Schema < 3 {
		return report, keys, fmt.Errorf("a schema %d report says schema 3's machine", report.Schema)
	}
	if refusal := testRunsRefusal(report, keys); refusal != nil {
		return report, keys, refusal
	}
	verify := report.Verify
	if verify == nil {
		return report, keys, nil
	}
	if report.Schema < 5 {
		return report, keys, fmt.Errorf("a schema %d report says schema 5's verify", report.Schema)
	}
	seconds := map[string]*float64{"vet": verify.Vet, "ruleCpu": verify.RuleCpu, "documentation": verify.Documentation,
		"build": verify.Build, "isolation": verify.Isolation, "format": verify.Format}
	if verify.SelfCheck != nil {
		seconds["selfCheck.wall"] = verify.SelfCheck.Wall
		if len(verify.SelfCheck.Projects) > reportProjectsMost {
			return report, keys, fmt.Errorf("selfCheck holds %d projects, past the %d Loom takes",
				len(verify.SelfCheck.Projects), reportProjectsMost)
		}
		for name, projectSeconds := range verify.SelfCheck.Projects {
			if !loomProjectPattern.MatchString(name) {
				return report, keys, fmt.Errorf("selfCheck names the project %q, which Loom refuses", name)
			}
			seconds["selfCheck.projects."+name] = &projectSeconds
		}
	}
	for part, value := range seconds {
		if value != nil && *value < 0 {
			return report, keys, fmt.Errorf("verify's %s is %v seconds, below 0", part, *value)
		}
	}
	return report, keys, nil
}

// testRunsRefusal is why Loom's reader refuses report's testParts or testRuns, nil when it takes them: each only from
// schema 6, every second at least 0, at most reportTestRunsMost's runs for its schema, each a package and slowest test
// Loom's patterns take, a why its pattern takes holding no link, a shard from 1 of at least 2, and race only ever
// true.
func testRunsRefusal(report schemaSixReport, keys map[string]json.RawMessage) error {
	_, partsSaid := keys["testParts"]
	_, runsSaid := keys["testRuns"]
	if (partsSaid || runsSaid) && report.Schema < 6 {
		return fmt.Errorf("a schema %d report says schema 6's testParts or testRuns", report.Schema)
	}
	if parts := report.TestParts; parts != nil {
		for name, value := range map[string]*float64{"plain": parts.Plain, "shards": parts.Shards,
			"race": parts.Race, "box": parts.Box} {
			if value != nil && *value < 0 {
				return fmt.Errorf("testParts' %s is %v seconds, below 0", name, *value)
			}
		}
		if parts.Beside != nil && !*parts.Beside {
			return errors.New("testParts says beside false, which is said by leaving it out")
		}
	}
	if len(report.TestRuns) > reportTestRunsMost(report.Schema) {
		return fmt.Errorf("testRuns holds %d runs, past the %d Loom takes", len(report.TestRuns),
			reportTestRunsMost(report.Schema))
	}
	for _, run := range report.TestRuns {
		switch {
		case !loomTakes(loomRunPackagePattern, run.Package):
			return fmt.Errorf("a test run names the package %q, which Loom refuses", run.Package)
		case run.Seconds < 0:
			return fmt.Errorf("the test run of %s is %v seconds, below 0", run.Package, run.Seconds)
		case run.Shard != nil && (run.Shard.Index < 1 || run.Shard.Of < 2 || run.Shard.Of > 1000 ||
			run.Shard.Index > run.Shard.Of):
			return fmt.Errorf("the test run of %s says shard %+v", run.Package, *run.Shard)
		case run.Race != nil && !*run.Race:
			return fmt.Errorf("the test run of %s says race false, which is said by leaving it out", run.Package)
		case run.Why != "" && (!loomTakes(loomWhyPattern, run.Why) || strings.Contains(run.Why, "://")):
			return fmt.Errorf("the test run of %s says a why Loom refuses: %q", run.Package, run.Why)
		case run.SlowestTest != nil && (!loomTakes(loomRunTestPattern, run.SlowestTest.Name) ||
			run.SlowestTest.Seconds < 0):
			return fmt.Errorf("the test run of %s says a slowest test Loom refuses: %+v", run.Package,
				*run.SlowestTest)
		}
	}
	return nil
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
		stepSeconds: map[string]float64{"preflight": 1.2, "tests": 30.5}, measuredAs: "MainsBinary",
		errorStream: discarded()}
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
	), errorStream: discarded()}
	wantBuild := reportFailure{Package: "d", Message: "# d\nd.go:3:2: undefined: missing"}
	if failure := built.report(1, 1).FirstFailure.Failure; failure == nil || *failure != wantBuild {
		test.Errorf("a build that failed is %#v, want %#v", failure, wantBuild)
	}
}

// A failure whose message's escapes would carry the report past what Loom takes is cut until the report fits, and its
// texts are cut to their bounds, so the line is never refused for its size.
func TestTheReportFitsWhatLoomTakes(test *testing.T) {
	test.Parallel()
	message := strings.Repeat("\x01", 4*reportBytesMost(integrateJobReportSchema))
	output := `{"Action":"output","Package":"a","Test":"TestBig","Output":` + jsonText(message) + `}`
	job := &integrateJobRun{testOutput: reportStream(output, `{"Action":"fail","Package":"a","Test":"TestBig"}`,
		`{"Action":"fail","Package":"a","Elapsed":1}`), errorStream: discarded()}
	// Verify at its widest, every part and as many projects as it holds, each name as long as Loom takes.
	widest := 1234567.8
	job.verify = reportVerify{Vet: &widest, RuleCpu: &widest, Documentation: &widest, Build: &widest,
		Isolation: &widest, Format: &widest, SelfCheck: &reportSelfCheck{Wall: &widest, Projects: map[string]float64{}}}
	for project := range reportProjectsMost {
		job.verify.SelfCheck.Projects[strings.Repeat(string(rune('a'+project)), 40)] = widest
	}
	line, lineError := reportLine(job.report(1, integrateJobReportSchema))
	if lineError != nil {
		test.Fatal(lineError)
	}
	report, _ := readReportLine(test, integrateJobMarker+"report "+line)
	if report.FirstFailure == nil || report.FirstFailure.Test != "TestBig" ||
		len(report.FirstFailure.Message) > reportTextBounds.message {
		test.Errorf("the oversized failure reads %#v", report.FirstFailure)
	}
	if report.Verify == nil || report.Verify.SelfCheck == nil ||
		len(report.Verify.SelfCheck.Projects) != reportProjectsMost {
		test.Errorf("the oversized report's verify reads %+v, want every part said", report.Verify)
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

// Every job that reaches its steps says one report line Loom reads: a green one its packages and tests with a null
// first failure; a red test its counts and that test, by package, name and message; and one that refused before its
// tests ran no counts and no first failure, since it neither passed nor had a test fail.
func TestAnIntegrateJobSaysItsReportGreenOrRed(test *testing.T) {
	test.Parallel()
	green := newIntegrateJobFixture(test)
	green.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	// A clean summary as cohere writes one, its seconds said, after the fixture's own cohere, so this is the one run.
	cohere := writeCohereStandIn(test, `{"kind":"summary","schemaVersion":1,"label":".","language":"Go",`+
		`"verdict":"pass","seconds":0.25,"typeErrors":0,"findings":0,"gaps":{}}`, 0)
	ran := green.integrateJob(green.merged(), gateCohereVariable+"="+cohere)
	if ran.exit != 0 {
		test.Fatalf("the green job exited %d:\n%s", ran.exit, ran.errors)
	}
	report, keys := readReportLine(test, ran.errors)
	if report.Packages == nil || report.Packages.Run == 0 || report.Packages.Failed != 0 || report.Tests == nil ||
		report.Tests.Failed != 0 || string(keys["firstFailure"]) != "null" {
		test.Errorf("the green job's report reads %#v, firstFailure %s", report, keys["firstFailure"])
	}
	// Every step a green job ran says its seconds, the build between the copy and the tests (#kyrtfvq) and the
	// measurement last (#1j7qd09), each a key Loom's reader takes.
	wantSteps := []string{"preflight", "copy", "build", "tests", "checks", "measure"}
	if steps := slices.Sorted(maps.Keys(report.Steps)); !slices.Equal(steps, slices.Sorted(slices.Values(
		wantSteps))) || !slices.Equal(reportSteps, wantSteps) {
		test.Errorf("the green job's report says the steps %q in the order %q, want %q", steps, reportSteps,
			wantSteps)
	}
	// The machine is read at the job's start through the fixture's stand-in, and said from schema 3 alone.
	if _, said := keys["machine"]; said != (integrateJobReportSchema >= 3) ||
		(said && (report.Machine == nil || report.Machine.Chip != integrateJobFixtureChip)) {
		test.Errorf("the green job's report at schema %d says the machine %s, want it from schema 3 alone, its chip %q",
			integrateJobReportSchema, keys["machine"], integrateJobFixtureChip)
	}
	// The fixture's tree holds no rule CPU budget, no documentation generator and no rule the change touches, and its
	// cohere is a stand-in, built by nothing, with no format run, so verify says vet and the self-check alone: what
	// didn't run is left out, never said as 0.
	if verify := readVerifyKeys(test, keys); !slices.Equal(verify, []string{"selfCheck", "vet"}) {
		test.Errorf("the green job's verify says %q, want vet and selfCheck alone:\n%s", verify, keys["verify"])
	} else if selfCheck := report.Verify.SelfCheck; selfCheck == nil || selfCheck.Wall == nil ||
		!maps.Equal(selfCheck.Projects, map[string]float64{".": 0.3}) {
		test.Errorf("the green job's selfCheck says %s, want its wall and the root's 0.3", keys["verify"])
	}
	// And the log says the machine as it was read whatever the schema, so Shackler's reads are seen before the flip.
	if !strings.Contains(ran.errors, integrateJobAccount+`machine {"model":`) ||
		!strings.Contains(ran.errors, `"chip":"`+integrateJobFixtureChip+`"`) {
		test.Errorf("the green job's log doesn't say the machine it read:\n%s", ran.errors)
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
	// A merge whose Swift package has no installed set is refused in cohere's own preflight, before the tests.
	early := newIntegrateJobFixture(test)
	early.withSwiftPackage(false)
	ran = early.integrateJob(early.merged())
	if ran.exit != 1 {
		test.Fatalf("the early refusal exited %d:\n%s", ran.exit, ran.errors)
	}
	refused, keys := readReportLine(test, ran.errors)
	for _, key := range []string{"packages", "tests", "race"} {
		if _, said := keys[key]; said {
			test.Errorf("a job that refused before its tests says %s: %v", key, keys)
		}
	}
	// Schema 7 says why a red is red wherever it refused (stepTail): the step, and a first failure whose lines are what
	// the step said.
	if string(keys["failedStep"]) != `{"step":"preflight"}` || refused.FirstFailure == nil ||
		refused.FirstFailure.Package != "" {
		test.Errorf("a job that refused in its preflight says failedStep %s and firstFailure %#v, want the preflight "+
			"and its own lines", keys["failedStep"], refused.FirstFailure)
	}
	if _, preflight := refused.Steps["preflight"]; !preflight {
		test.Errorf("a job that refused in its preflight says no preflight seconds: %v", keys)
	}
}

// writeMachineStandIn writes the integrate job fixture's stand-in for the machine's reads (integrateJobMachineVariable)
// in directory and returns its path: it answers integrateJobFixtureChip for the chip and fails every other read, so no
// job reads the machine it runs on, and a report that says the machine shows it was read through the stand-in.
func writeMachineStandIn(test *testing.T, directory string) string {
	test.Helper()
	machine := filepath.Join(directory, "machine")
	if writeError := executable_testing.WriteFile(machine, []byte("#!/bin/sh\ncase \"$*\" in\n"+
		"*machdep.cpu.brand_string*) echo '"+integrateJobFixtureChip+"' ;;\n*) exit 1 ;;\nesac\n"),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return machine
}

// machineGoCommand is how the stand-in keys go's version: with the tests' toolchain settings, so a go run without them
// reads as no go.
var machineGoCommand = "GOTOOLCHAIN=local GOENV=off " + machineGo + " version"

// machineTestSwift is the swift the machine's tests hand readReportMachine, which only the stand-in runs.
const machineTestSwift = "/stand-in/bin/swift"

// machineAnswers are what a Mac's commands print for each of the machine's reads, by the environment it was handed,
// the command and its arguments joined by spaces: Shackler's own words, the load past two decimals so the report
// rounds it.
func machineAnswers() map[string]string {
	return map[string]string{
		machineSysctl + " -n machdep.cpu.brand_string": "Apple M3 Max\n",
		machineSysctl + " -n hw.ncpu":                  "16\n",
		machineSysctl + " -n hw.memsize":               "137438953472\n",
		machineSysctl + " -n vm.loadavg":               "{ 3.126 2.90 2.71 }\n",
		machineSwVers + " -productVersion":             "27.2.1\n",
		machineGoCommand:                               "go version go1.27.1 darwin/arm64\n",
		machineTestSwift + " --version": "swift-driver version: 1.168.6 Apple Swift version 6.4.2 " +
			"(swiftlang-6.4.2.1.9 clang-2100.4.1.1)\nTarget: arm64-apple-macosx27.2.0\n",
	}
}

// machineStandIn is a runner that answers each command from answers, by the environment it was handed, the command
// and its arguments joined by spaces, and fails one it holds no answer for.
func machineStandIn(answers map[string]string) machineRunner {
	return func(name string, environment []string, arguments ...string) ([]byte, error) {
		command := strings.Join(append(append(slices.Clone(environment), name), arguments...), " ")
		answer, answered := answers[command]
		if !answered {
			return nil, errors.New("no such command: " + command)
		}
		return []byte(answer), nil
	}
}

// machineJson is machine as the report says it.
func machineJson(test *testing.T, machine *reportMachine) string {
	test.Helper()
	contents, marshalError := json.Marshal(machine)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	return string(contents)
}

// The machine is read whole from its commands, each field by its own, as schema 3 says it, its load rounded to two
// decimals; go is the gate's pinned toolchain, run with the tests' own settings so it never switches to another. A
// machine whose sysctl fails and that has no swift leaves exactly those fields out, never an empty or a zero one, and a
// load of zero is a load read and said.
func TestTheMachineIsReadFromItsOwnCommands(test *testing.T) {
	test.Parallel()
	machine := readReportMachine("darwin", machineStandIn(machineAnswers()), machineTestSwift)
	want := `{"model":"Mac","chip":"Apple M3 Max","cores":16,"memoryBytes":137438953472,"os":"macOS",` +
		`"osVersion":"27.2.1","go":"1.27.1","swift":"6.4.2","load":3.13}`
	if said := machineJson(test, machine); said != want {
		test.Errorf("the machine reads %s, want %s", said, want)
	}
	answers := machineAnswers()
	for command := range answers {
		if strings.HasPrefix(command, machineSysctl+" ") {
			delete(answers, command)
		}
	}
	missing := readReportMachine("darwin", machineStandIn(answers), "")
	wantMissing := `{"model":"Mac","os":"macOS","osVersion":"27.2.1","go":"1.27.1"}`
	if said := machineJson(test, missing); said != wantMissing {
		test.Errorf("a machine whose sysctl fails and with no swift reads %s, want %s", said, wantMissing)
	}
	idle := machineAnswers()
	idle[machineSysctl+" -n vm.loadavg"] = "{ 0.00 0.01 0.05 }\n"
	if said := machineJson(test, readReportMachine("darwin", machineStandIn(idle),
		machineTestSwift)); !strings.HasSuffix(said, `"load":0}`) {
		test.Errorf("a machine at a load of zero reads %s, want its load said as 0", said)
	}
	if nothing := readReportMachine("plan9", machineStandIn(map[string]string{}),
		""); nothing != nil {
		test.Errorf("a machine nothing of which was read is %+v, want none said", nothing)
	}
}

// A command that prints junk leaves its field out, every other said as read: a newline or a quote in the chip, or a
// chip past 64 characters, a system's version that isn't one, a go or a swift that isn't a release, counts that aren't
// a positive whole number, and a load that isn't a non-negative number.
func TestTheMachineLeavesOutWhatDoesntFitItsPattern(test *testing.T) {
	test.Parallel()
	for _, junk := range []struct {
		command, answer, field string
	}{
		{machineSysctl + " -n machdep.cpu.brand_string", "Apple M3\nMax", "chip"},
		{machineSysctl + " -n machdep.cpu.brand_string", `Apple "M3" Max`, "chip"},
		{machineSysctl + " -n machdep.cpu.brand_string", strings.Repeat("M", 500), "chip"},
		{machineSysctl + " -n machdep.cpu.brand_string", "<b>Apple</b>", "chip"},
		{machineSysctl + " -n hw.ncpu", "sixteen", "cores"},
		{machineSysctl + " -n hw.ncpu", "-16", "cores"},
		{machineSysctl + " -n hw.memsize", "0", "memoryBytes"},
		{machineSwVers + " -productVersion", "27.2.1\nBuildVersion: 25A1", "osVersion"},
		{machineSwVers + " -productVersion", "macOS 27", "osVersion"},
		{machineGoCommand, "go version devel go1.28-abcdef darwin/arm64", "go"},
		{machineGoCommand, "go version go1.28rc1 darwin/arm64", "go"},
		{machineGoCommand, "go version 1.27.1 darwin/arm64", "go"},
		{machineTestSwift + " --version", "Apple Swift version 6.4-dev (LLVM abc)", "swift"},
		{machineTestSwift + " --version", `Apple Swift version 6"; (x)`, "swift"},
		{machineSysctl + " -n vm.loadavg", "{ -1.00 0.5 0.5 }", "load"},
		{machineSysctl + " -n vm.loadavg", "{ NaN 0.5 0.5 }", "load"},
		{machineSysctl + " -n vm.loadavg", "{ 0x1p2 0.5 0.5 }", "load"},
	} {
		answers := machineAnswers()
		answers[junk.command] = junk.answer
		said := map[string]json.RawMessage{}
		if unmarshalError := json.Unmarshal([]byte(machineJson(test, readReportMachine("darwin",
			machineStandIn(answers), machineTestSwift))), &said); unmarshalError != nil {
			test.Fatal(unmarshalError)
		}
		if value, found := said[junk.field]; found {
			test.Errorf("%s answering %q says %s %s, want it left out", junk.command, junk.answer, junk.field, value)
		}
		if len(said) != 8 {
			test.Errorf("%s answering %q says %d fields, want the other 8: %v", junk.command, junk.answer, len(said),
				slices.Sorted(maps.Keys(said)))
		}
	}
}

// The report says the machine from schema 3 alone: under schema 2 its key is left out, and under 3 the line Loom reads
// holds the machine as it was read, every other key as schema 2's.
func TestTheReportSaysTheMachineFromSchemaThree(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{
		machine:     readReportMachine("darwin", machineStandIn(machineAnswers()), ""),
		stepSeconds: map[string]float64{"preflight": 1.2},
		errorStream: discarded(),
	}
	for _, schema := range []int{1, 2} {
		contents, marshalError := json.Marshal(job.report(0, schema))
		if marshalError != nil {
			test.Fatal(marshalError)
		}
		if strings.Contains(string(contents), `"machine"`) {
			test.Errorf("a schema %d report says the machine: %s", schema, contents)
		}
	}
	line, lineError := reportLine(job.report(0, 3))
	if lineError != nil {
		test.Fatal(lineError)
	}
	contents, decodeError := base64.StdEncoding.DecodeString(line)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	report := schemaThreeReport{}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if strictError := decoder.Decode(&report); strictError != nil {
		test.Fatalf("the schema 3 report holds a key Loom's reader doesn't take: %v\n%s", strictError, contents)
	}
	keys := map[string]json.RawMessage{}
	if unmarshalError := json.Unmarshal(contents, &keys); unmarshalError != nil {
		test.Fatal(unmarshalError)
	}
	want := `{"model":"Mac","chip":"Apple M3 Max","cores":16,"memoryBytes":137438953472,"os":"macOS",` +
		`"osVersion":"27.2.1","go":"1.27.1","load":3.13}`
	if report.Schema != 3 || string(keys["machine"]) != want || report.Steps["preflight"] != 1.2 {
		test.Errorf("the schema 3 report reads %s, want schema 3, preflight's seconds and the machine %s", contents,
			want)
	}
}

// The swift the machine says is the one the tests find, the first executable on their path, the job's git's directory
// first: a swift there that can't run is passed over.
func TestTheMachinesSwiftIsTheOneTheTestsFind(test *testing.T) {
	test.Parallel()
	git := test.TempDir()
	swift := filepath.Join(git, "swift")
	if writeError := os.WriteFile(swift, []byte("#!/bin/sh\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	// Whatever this machine's own path holds after it is the machine's, so only the passed-over swift is held.
	if found := machineSwift(git); found == swift {
		test.Errorf("a swift that can't run was found at %s", found)
	}
	if chmodError := os.Chmod(swift, 0o755); chmodError != nil {
		test.Fatal(chmodError)
	}
	if found := machineSwift(git); found != swift {
		test.Errorf("the swift found is %q, want the one in the git's directory, %s", found, swift)
	}
}

// A read of the machine that hangs is stopped at its bound and fails, so its field is left out and the job goes on.
func TestAMachineReadThatHangsIsStopped(test *testing.T) {
	test.Parallel()
	// exec, so the command stopped is the sleep itself and nothing of the test outlives it.
	output, runError := boundedMachineRunner(100*time.Millisecond)("/bin/sh", nil, "-c", "exec sleep 30")
	// A sleep left to run out its 30 seconds ends with no error, so the failure is the bound's, read without a clock.
	if runError == nil || len(output) != 0 {
		test.Errorf("a read that hangs said %q and failed with %v, want it stopped", output, runError)
	}
}

// coherePartsSummaries are the summaries cohere printed on its own tree at 678af6a8, trimmed to what the self-check
// reads: the Go workspace at the root, the format-only run beside it, and the Swift package.
const coherePartsSummaries = `{"kind":"summary","schemaVersion":1,"label":".","language":"Go","verdict":"pass",` +
	`"seconds":20.6422265,"typeErrors":0,"findings":0,"gaps":{}}
{"kind":"summary","schemaVersion":1,"label":". (Formats)","language":"Format","verdict":"pass",` +
	`"seconds":0.808212833,"typeErrors":0,"findings":0,"gaps":{}}
{"kind":"summary","schemaVersion":1,"label":"swift_language","language":"Swift","verdict":"pass",` +
	`"seconds":56.723043625,"typeErrors":0,"findings":0,"gaps":{}}
`

// writeCohereStandIn writes a stand-in for the self-check's cohere and returns its path: it sleeps seconds, then prints
// records, as cohere prints its own after its projects have run. The records are a file of their own, never a here
// document: the stand-in runs in the copied tree before the tests (#1j7qd09), and Apple's bash 3.2 writes a here
// document's temporary file in /tmp, /var/tmp or /var/folders, else in the directory it runs in, so under Shackler's
// sandbox, which denies all three, it wrote and removed one at the tree's root and moved the root off its stamp
// (J-rfxaa9w). The real cohere, a Go binary, writes nothing there.
func writeCohereStandIn(test *testing.T, records string, seconds int) string {
	test.Helper()
	directory := test.TempDir()
	cohere, printed := filepath.Join(directory, "cohere"), filepath.Join(directory, "records")
	if writeError := os.WriteFile(printed, []byte(records+"\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeError := executable_testing.WriteFile(cohere, []byte(fmt.Sprintf("#!/bin/sh\nsleep %d\ncat %s\n",
		seconds, shellQuoted(printed))), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return cohere
}

// A job that ran every part of its checks says each in verify, exactly the keys Loom's reader takes, and its parts
// share out the checks step: vet, the rule CPU budget, the documentation, the isolation and the self-check's wall, each
// as the job timed it, sum to no more than steps.checks, each part rounded to a tenth as the step is. The projects run
// side by side inside the wall, here 0.9 s each in a run of one second, so they sum past it and are no share of it,
// and the format-only run's seconds are format's, never a project's, inside the wall as every project's are, so format
// is held under the wall rather than added beside it. The build is the stand-in's, built by nothing, so it is left out.
func TestTheReportSaysEachPartOfVerifyTheJobRan(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	// The isolation test's package sits in go_language, a race token's package, which the gate's listing must find,
	// and the change adds a rule with a fixture, so the isolation runs.
	fixture.commitOn(fixture.worktree("a"), map[string]string{
		ruleCpuCheck:                                                       "package registry\n",
		documentationGenerator + "/main.go":                                "package main\n\nfunc main() {}\n",
		unitIsolationFile:                                                  "package check\n",
		"internal/go_language/go_language.go":                              "package go_language\n",
		"internal/go_language/rules/gamma/analyzer.go":                     "package gamma\n",
		"internal/go_language/rules/gamma/testdata/src/flagged/flagged.go": "package flagged\n",
	}, "check: every part of verify")
	cohere := writeCohereStandIn(test, `{"kind":"summary","label":".","language":"Go","verdict":"pass","seconds":0.9}
{"kind":"summary","label":". (Formats)","language":"Format","verdict":"pass","seconds":0.8}
{"kind":"summary","label":"swift_language","language":"Swift","verdict":"pass","seconds":0.9}`, 1)
	// After the fixture's own, so this cohere is the one the job runs.
	ran := fixture.integrateJob(fixture.merged(), gateCohereVariable+"="+cohere)
	if ran.exit != 0 {
		test.Fatalf("the job exited %d:\n%s", ran.exit, ran.errors)
	}
	report, keys := readReportLine(test, ran.errors)
	want := slices.DeleteFunc(slices.Clone(verifyKeys), func(key string) bool { return key == "build" })
	if verify := readVerifyKeys(test, keys); !slices.Equal(verify, want) {
		test.Fatalf("the job's verify says %q, want exactly %q:\n%s", verify, want, keys["verify"])
	}
	verify := report.Verify
	if verify.SelfCheck == nil || verify.SelfCheck.Wall == nil {
		test.Fatalf("the job's selfCheck says no wall: %s", keys["verify"])
	}
	shares := []float64{*verify.Vet, *verify.RuleCpu, *verify.Documentation, *verify.Isolation, *verify.SelfCheck.Wall}
	sum := 0.0
	for _, share := range shares {
		sum += share
	}
	// Each share and the whole are rounded to a tenth, so each may read up to a twentieth past its own.
	if roundings := 0.05 * float64(len(shares)+1); sum > report.Steps["checks"]+roundings {
		test.Errorf("verify's shares sum to %.2f s, past the checks step's whole %v and its roundings' %.2f: %s", sum,
			report.Steps["checks"], roundings, keys["verify"])
	}
	if *verify.SelfCheck.Wall < 1 || *verify.Format > *verify.SelfCheck.Wall {
		test.Errorf("selfCheck's wall is %v s and format %v s, want the run's second or more, format inside it",
			*verify.SelfCheck.Wall, *verify.Format)
	}
	if wantProjects := map[string]float64{".": 0.9, "swift_language": 0.9}; !maps.Equal(verify.SelfCheck.Projects,
		wantProjects) || *verify.Format != 0.8 {
		test.Errorf("selfCheck's projects are %v and format %v, want %v and the format-only run's 0.8",
			verify.SelfCheck.Projects, *verify.Format, wantProjects)
	}
}

// Loom's reader holds a schema 6 line to its contract, and so does the one these tests read with: the whole of verify
// is taken, and a line whose verify holds schema 4's flat selfCheck, schema 5's docsData, a key of no part, a second
// below 0, a ninth project or a name outside the pattern is refused whole.
func TestTheReportReaderHoldsSchemaSixToItsContract(test *testing.T) {
	test.Parallel()
	whole := `{"vet":3.1,"ruleCpu":2.4,"documentation":0.6,"build":4,"isolation":1.2,` +
		`"selfCheck":{"wall":58.1,"projects":{".":20.6,"swift_language":56.7}},"format":0.8}`
	if _, keys, refusal := readReportContents([]byte(`{"schema":6,"verify":` + whole + `}`)); refusal != nil ||
		!slices.Equal(readVerifyKeys(test, keys), verifyKeys) {
		test.Errorf("Loom's own schema 6 verify is refused (%v) or reads %q", refusal, readVerifyKeys(test, keys))
	}
	nine := map[string]float64{}
	for project := range reportProjectsMost + 1 {
		nine[fmt.Sprintf("project%d", project)] = 1
	}
	for name, verify := range map[string]string{
		"a flat selfCheck":         `{"selfCheck":{".":20.6,"swift_language":56.7}}`,
		"a key of no part":         `{"vet":1,"cache":0.4}`,
		"schema 5's docsData":      `{"docsData":0.6}`,
		"a key inside selfCheck":   `{"selfCheck":{"wall":1,"build":1}}`,
		"a second below 0":         `{"isolation":-0.1}`,
		"a project below 0":        `{"selfCheck":{"projects":{".":-1}}}`,
		"a ninth project":          `{"selfCheck":{"projects":` + jsonObject(test, nine) + `}}`,
		"a name outside the shape": `{"selfCheck":{"projects":{"apps/web":1}}}`,
	} {
		if _, _, refusal := readReportContents([]byte(`{"schema":6,"verify":` + verify + `}`)); refusal == nil {
			test.Errorf("a line with %s is taken, want it refused: %s", name, verify)
		}
	}
	if _, _, refusal := readReportContents([]byte(`{"schema":4,"verify":` + whole + `}`)); refusal == nil {
		test.Error("a schema 4 line holding schema 5's verify is taken, want it refused")
	}
}

// jsonObject is values as a JSON object.
func jsonObject(test *testing.T, values map[string]float64) string {
	test.Helper()
	contents, marshalError := json.Marshal(values)
	if marshalError != nil {
		test.Fatal(marshalError)
	}
	return string(contents)
}

// verifyReadOf is what verifySelfCheck keeps of ran, and the account it said while reading it.
func verifyReadOf(test *testing.T, ran cohereRan) (reportVerify, string) {
	test.Helper()
	var account bytes.Buffer
	job := &integrateJobRun{account: bufio.NewWriter(&account), errorStream: discarded()}
	job.verifySelfCheck(ran)
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	return job.verify, account.String()
}

// The self-check's parts are read from what its cohere left: its build and its run's wall as the job timed them, to a
// tenth, and each project from cohere's own summaries. A format-only run's seconds are format's whatever its label,
// `. (Formats)` or a directory's alone, as a crashed format child's stand-in summary carries its language too, summed
// when there are several; a label Loom's reader would refuse, or seconds that are no time, is left out, and the account
// names each. A report under schema 4 says none of it, and a cohere that never ran leaves no selfCheck at all.
func TestVerifyReadsEachProjectFromCoheresSummaries(test *testing.T) {
	test.Parallel()
	build, wall := 4040*time.Millisecond, 58060*time.Millisecond
	verify, account := verifyReadOf(test, cohereRan{build: &build, wall: &wall, records: []byte(coherePartsSummaries +
		`{"kind":"summary","label":"documentation","language":"Format","verdict":"fail","seconds":1.25,` +
		`"error":"the Formats run did not finish"}` + "\n" +
		`{"kind":"summary","label":"apps/web","language":"TypeScript","seconds":3}` + "\n" +
		`{"kind":"summary","label":". (folders)","seconds":0.1}` + "\n" +
		`{"kind":"summary","label":"backwards","language":"Go","seconds":-1}` + "\n" +
		`{"kind":"finding","path":"a.go","seconds":9}` + "\n" +
		`{"kind":"summary","language":"Go","seconds":0.04}` + "\n")})
	if verify.SelfCheck == nil || verify.SelfCheck.Wall == nil || *verify.SelfCheck.Wall != 58.1 ||
		verify.Build == nil || *verify.Build != 4 {
		test.Errorf("selfCheck is %+v and build %v, want the wall's 58.1 and the build's 4", verify.SelfCheck,
			verify.Build)
	} else if want := map[string]float64{".": 20.7, "swift_language": 56.7}; !maps.Equal(verify.SelfCheck.Projects,
		want) {
		test.Errorf("selfCheck's projects are %v, want %v: the root's two runs summed, the format runs and the left "+
			"out apart", verify.SelfCheck.Projects, want)
	}
	if verify.Format == nil || *verify.Format != 2.1 {
		test.Errorf("format is %v, want both format-only runs' 0.81 and 1.25 summed to 2.1", verify.Format)
	}
	if verify.Vet != nil || verify.RuleCpu != nil || verify.Documentation != nil || verify.Isolation != nil {
		test.Errorf("the self-check said %+v, want no other part", verify)
	}
	for _, want := range []string{
		`verify leaves out "apps/web": its label is no name Loom takes`,
		`verify leaves out ". (folders)": its label is no name Loom takes`,
		`verify leaves out "backwards": its seconds, -1, are no time`,
	} {
		if !strings.Contains(account, integrateJobAccount+want) {
			test.Errorf("the account lacks %q:\n%s", want, account)
		}
	}
	if strings.Contains(account, `"documentation"`) || strings.Contains(account, `"swift_language"`) {
		test.Errorf("the account says a run that was kept was left out:\n%s", account)
	}
	job := &integrateJobRun{verify: verify, errorStream: discarded()}
	if job.report(0, 4).Verify != nil {
		test.Error("a schema 4 report says schema 5's verify")
	}
	if said := job.report(0, 5).Verify; said == nil || said.SelfCheck != verify.SelfCheck {
		test.Errorf("a schema 5 report says the verify %+v, want %+v", said, verify)
	}
	if (&integrateJobRun{errorStream: discarded()}).report(0, 5).Verify != nil {
		test.Error("a job that timed no part says a verify")
	}
	if never, _ := verifyReadOf(test, cohereRan{}); verifyTimed(never) {
		test.Errorf("a cohere that never ran left the verify %+v, want nothing said", never)
	}
}

// Past reportProjectsMost projects, selfCheck keeps the slowest, a tie in the run's order, and the account names each
// left out with its seconds. The tied run is fourteen projects, past the twelve Go's sort orders by insertion, which
// keeps equals in order by itself, its ten ties first and its four slowest last: an unstable sort keeps tie0, tie5,
// tie6 and tie7 of the ties, so only a stable one keeps the first four.
func TestVerifyKeepsTheSlowestEightProjects(test *testing.T) {
	test.Parallel()
	records := ""
	want := map[string]float64{}
	for index, seconds := range []float64{5, 1, 9, 0.5, 7, 3, 1, 8, 2} {
		name := fmt.Sprintf("project%d", index)
		records += fmt.Sprintf(`{"kind":"summary","label":%q,"language":"Go","seconds":%v}`, name, seconds) + "\n"
		want[name] = seconds
	}
	delete(want, "project3")
	verify, account := verifyReadOf(test, cohereRan{records: []byte(records)})
	if verify.SelfCheck == nil || !maps.Equal(verify.SelfCheck.Projects, want) {
		test.Errorf("selfCheck is %+v, want the slowest eight, %v", verify.SelfCheck, want)
	}
	if wantSaid := integrateJobAccount + `verify leaves out "project3", 0.5s: selfCheck holds the slowest 8 ` +
		"projects\n"; account != wantSaid {
		test.Errorf("the account says %q, want %q", account, wantSaid)
	}
	tied, wantTied := "", map[string]float64{}
	for index := range 14 {
		seconds := map[bool]float64{true: 2, false: 9}[index < 10]
		tied += fmt.Sprintf(`{"kind":"summary","label":"tie%d","language":"Go","seconds":%v}`, index, seconds) + "\n"
		if index < 4 || index >= 10 {
			wantTied[fmt.Sprintf("tie%d", index)] = seconds
		}
	}
	verify, account = verifyReadOf(test, cohereRan{records: []byte(tied)})
	if verify.SelfCheck == nil || !maps.Equal(verify.SelfCheck.Projects, wantTied) ||
		strings.Count(account, "verify leaves out") != 14-reportProjectsMost {
		test.Errorf("fourteen projects, ten tied, kept %+v and said %q, want the four slowest and the first four "+
			"ties, %v, and the rest said", verify.SelfCheck, account, wantTied)
	}
}
