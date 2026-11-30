//go:build unix

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// integrateJobFixtureChip is the chip the integrate job fixture's stand-in for the machine's reads says.
const integrateJobFixtureChip = "Fixture Chip 1"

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

// schemaThreeReport is the report as Zach's reader takes schema 3: schema 2's keys and machine.
type schemaThreeReport struct {
	schemaTwoReport
	Machine *reportMachine `json:"machine"`
}

// readReportLine reads the one report line errors holds as Zach does: exactly one, base64 that encodes back to itself,
// at most reportBytesMost bytes, the schema the job says, and that schema's keys alone, machine only from schema 3. It
// returns the report and its keys as said, so a test can tell a null firstFailure from one left out.
func readReportLine(test *testing.T, errors string) (schemaThreeReport, map[string]json.RawMessage) {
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
	report := schemaThreeReport{}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if strictError := decoder.Decode(&report); strictError != nil {
		test.Fatalf("the report holds a key no schema Zach reads takes: %v\n%s", strictError, contents)
	}
	keys := map[string]json.RawMessage{}
	if unmarshalError := json.Unmarshal(contents, &keys); unmarshalError != nil {
		test.Fatal(unmarshalError)
	}
	if report.Schema != integrateJobReportSchema {
		test.Errorf("the report says schema %d, want %d", report.Schema, integrateJobReportSchema)
	}
	if _, said := keys["machine"]; said && report.Schema < 3 {
		test.Errorf("a schema %d report says schema 3's machine:\n%s", report.Schema, contents)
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
	line, lineError := job.reportLine(1, integrateJobReportSchema)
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
	// The machine is read at the job's start through the fixture's stand-in, and said from schema 3 alone.
	if _, said := keys["machine"]; said != (integrateJobReportSchema >= 3) ||
		(said && (report.Machine == nil || report.Machine.Chip != integrateJobFixtureChip)) {
		test.Errorf("the green job's report at schema %d says the machine %s, want it from schema 3 alone, its chip %q",
			integrateJobReportSchema, keys["machine"], integrateJobFixtureChip)
	}
	// And the log says the machine as it was read whatever the schema, so Shackler's reads are seen before the flip.
	if !strings.Contains(ran.errors, integrateJobMarker+`machine {"model":`) ||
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

// The report says the machine from schema 3 alone: under schema 2 its key is left out, and under 3 the line Zach reads
// holds the machine as it was read, every other key as schema 2's.
func TestTheReportSaysTheMachineFromSchemaThree(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{
		machine:     readReportMachine("darwin", machineStandIn(machineAnswers()), ""),
		stepSeconds: map[string]float64{"preflight": 1.2},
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
	line, lineError := job.reportLine(0, 3)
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
		test.Fatalf("the schema 3 report holds a key Zach's reader doesn't take: %v\n%s", strictError, contents)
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
