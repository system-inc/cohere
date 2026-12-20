//go:build darwin || linux

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/steward-go/source/gotest"
)

// testsPhasesSaid is every phase the fixture's tests step enters, in the order its lines come: each but the build of
// the whole tree readers, which the fixture's module holds none of.
var testsPhasesSaid = []string{"listing", "whole tree keys", "forecast", "tree walks", "hold", "script", "release",
	"reading the run", "test logs", "why", "proof", testsRestPhase}

// The tests step says where its time went (#8p2wqhg): each phase on a line of its own with its seconds, the rest
// last, and how long after the script's own end its run returned, in whole seconds. The script's end is cut from the
// output before anything reads it, so no line of the job's says it.
func TestTheTestsStepSaysWhereItsTimeWent(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.ended", "")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	// A phase is plain words, so the step's own line, `tests go test of the module ...`, is none.
	phaseLine := regexp.MustCompile(`(?m)^` + integrateJobAccount + `tests ([a-z ]+) [0-9]+\.[0-9]s$`)
	said := []string{}
	for _, match := range phaseLine.FindAllStringSubmatch(ran.errors, -1) {
		said = append(said, match[1])
	}
	if !slices.Equal(said, testsPhasesSaid) {
		test.Errorf("the tests step's phases are said as %q, want %q:\n%s", said, testsPhasesSaid, ran.errors)
	}
	afterLine := regexp.MustCompile(`(?m)^` + integrateJobAccount + `tests after the script's end [0-9]+s$`)
	if !afterLine.MatchString(ran.errors) {
		test.Errorf("the account doesn't say how long after the script's end its run returned:\n%s", ran.errors)
	}
	if strings.Contains(ran.output+ran.errors, boxScriptEndedMarker) {
		test.Errorf("the script's end reached a line of the job's:\n%s\n%s", ran.output, ran.errors)
	}
}

// testsClock is a clock a test moves by hand, for testsPhases.
type testsClock struct{ moment time.Time }

func (clock *testsClock) now() time.Time { return clock.moment }

func (clock *testsClock) pass(seconds float64) {
	clock.moment = clock.moment.Add(time.Duration(seconds * float64(time.Second)))
}

// Each stretch goes to the phase entered before it, a phase entered again adds to what it held, the phase in force
// when the lines are read ends then, and the rest comes last, whenever it was first entered.
func TestEachStretchOfTheTestsStepGoesToItsPhase(test *testing.T) {
	test.Parallel()
	clock := &testsClock{moment: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	phases := &testsPhases{now: clock.now, spent: map[string]time.Duration{}}
	phases.enter("listing")
	clock.pass(2)
	phases.enter(testsRestPhase)
	clock.pass(0.5)
	phases.enter("script")
	clock.pass(100)
	if returned := phases.enter("reading the run"); !returned.Equal(clock.moment) {
		test.Errorf("entering a phase returned %v, not the moment it read, %v", returned, clock.moment)
	}
	clock.pass(1.25)
	phases.enter(testsRestPhase)
	clock.pass(0.25)
	phases.enter("reading the run")
	clock.pass(3)
	want := []string{"listing 2.0s", "script 100.0s", "reading the run 4.2s", "the rest 0.8s"}
	if lines := phases.lines(); !slices.Equal(lines, want) {
		test.Errorf("the phases read %q, want %q", lines, want)
	}
}

// The script's end is cut from its output, wherever its last line of it lies, leaving every other byte as it was, and
// the moment it says is read; a line that doesn't read is still cut, and output without one is left whole. The
// account says the seconds between it and the run's return, never fewer than none, or that the script said no end.
func TestTheScriptsEndIsCutFromItsOutput(test *testing.T) {
	test.Parallel()
	run := "steward-gate: step tests 3\n" + `{"Action":"pass","Package":"example.com/m/a","Elapsed":1}` + "\n"
	for _, row := range []struct {
		name, output, want string
		ended              int64
		read               bool
	}{
		{"last", run + boxScriptEndedMarker + "1765000000\n", run, 1765000000, true},
		{"last with no newline", run + boxScriptEndedMarker + "1765000000", run, 1765000000, true},
		{"alone", boxScriptEndedMarker + "1765000000\n", "", 1765000000, true},
		{"a line after it", run + boxScriptEndedMarker + "1765000000\nlate\n", run + "late\n", 1765000000, true},
		{"not a number", run + boxScriptEndedMarker + "soon\n", run, 0, false},
		{"none", run, run, 0, false},
	} {
		cut, ended, read := cutScriptEnd([]byte(row.output))
		if string(cut) != row.want || ended != row.ended || read != row.read {
			test.Errorf("%s: cut to %q, ended %d, read %t; want %q, %d, %t", row.name, cut, ended, read, row.want,
				row.ended, row.read)
		}
	}
	ended := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	marked := []byte(run + boxScriptEndedMarker + fmt.Sprint(ended.Unix()) + "\n")
	for _, row := range []struct {
		name     string
		output   []byte
		returned time.Time
		want     string
	}{
		{"returned later", marked, ended.Add(7500 * time.Millisecond), "tests after the script's end 7s"},
		{"a clock behind", marked, ended.Add(-time.Second), "tests after the script's end 0s"},
		{"no end", []byte(run), ended, "tests after the script's end unread: the script said no end"},
	} {
		cut, said := afterScriptEnd(row.output, row.returned)
		if string(cut) != run || said != row.want {
			test.Errorf("%s: read on %q and said %q, want %q and %q", row.name, cut, said, run, row.want)
		}
	}
}

// seriesRun is a tests' script's output run one after another, as Shackler's integrate jobs print it, with withSteps
// its steps before-parts, race-shard-rows and after-parts and its end, which the script now says.
func seriesRun(withSteps bool) []byte {
	added := func(lines ...string) []string {
		if withSteps {
			return lines
		}
		return nil
	}
	work := func(name string) string {
		return `{"Action":"build-output","Output":"WORK=/scratch/temporary/` + name + `\n"}`
	}
	return []byte(strings.Join(slices.Concat(
		[]string{
			boxModulesMarker + "the box's installed modules at /opt/loom-tools/gomod-cohere, offline",
			boxMarker + "0123abcd on darwin/arm64",
			boxStepMarker + "toolchain 1",
			boxStepMarker + "modules 0",
			boxEnvironmentMarker + "PATH /usr/bin:/bin",
			boxSeriesMarker + "the test jobs run one after another, as the integrate job's forecast asks",
		},
		added(boxStepMarker+"before-parts 1", boxStepMarker+"race-shard-rows 1"),
		[]string{
			work("go-build1"),
			`{"Action":"pass","Package":"example.com/m/a","Test":"TestA","Elapsed":2}`,
			`{"Action":"pass","Package":"example.com/m/a","Elapsed":3}`,
			`{"Action":"output","Package":"example.com/m/d","Output":"ok  \texample.com/m/d\t(cached)\n"}`,
			`{"Action":"pass","Package":"example.com/m/d","Elapsed":0}`,
			boxStepMarker + "tests 20",
			boxShardListingMarker + "example.com/m/c TestC",
			work("go-build2"),
			boxShardMarker + "1 of 1 example.com/m/c TestC",
			`{"Action":"pass","Package":"example.com/m/c","Test":"TestC","Elapsed":6}`,
			`{"Action":"pass","Package":"example.com/m/c","Elapsed":7}`,
			boxStepMarker + "sharded:example.com/m/c 8",
			boxApartMarker,
			work("go-build3"),
			`{"Action":"pass","Package":"example.com/m/w","Test":"TestTree","Elapsed":4}`,
			`{"Action":"pass","Package":"example.com/m/w","Elapsed":4}`,
			boxStepMarker + "whole-tree 5",
			boxRaceMarker,
			work("go-build4"),
			`{"Action":"pass","Package":"example.com/m/a","Test":"TestA","Elapsed":9}`,
			`{"Action":"pass","Package":"example.com/m/a","Elapsed":9.5}`,
			boxStepMarker + "race 10",
			work("go-build5"),
			`{"Action":"pass","Package":"example.com/m/b","Test":"TestB","Elapsed":1.5}`,
			`{"Action":"pass","Package":"example.com/m/b","Elapsed":1.5}`,
			boxStepMarker + "race-runs 2",
		},
		added(boxStepMarker+"after-parts 1", boxScriptEndedMarker+"1765000000"),
	), "\n") + "\n")
}

// causesByPart is a cause for each package that ran in each part of output, by its place among the parts, as sayWhy
// keeps them, each naming the part's name and step, so a run whose part is named otherwise says another why.
func causesByPart(test *testing.T, output []byte) map[string]string {
	test.Helper()
	parts, partsError := testParts(output)
	if partsError != nil {
		test.Fatal(partsError)
	}
	causes := map[string]string{}
	for place, part := range parts {
		ran, ranError := gotest.RanPackages(part.Stream)
		if ranError != nil {
			test.Fatal(ranError)
		}
		for _, importPath := range ran {
			causes[testRunKey(importPath, place)] = fmt.Sprintf("ran in part (%s) of step (%s)", part.name, part.step)
		}
	}
	return causes
}

// partsRead is each part of output that holds a work directory or an event, by its name, its step, its work
// directory and its events, the lines a reader of the parts reads.
func partsRead(test *testing.T, output []byte) []string {
	test.Helper()
	parts, partsError := testParts(output)
	if partsError != nil {
		test.Fatal(partsError)
	}
	read := []string{}
	for _, part := range parts {
		events := []string{}
		for line := range strings.SplitSeq(string(part.Stream), "\n") {
			if strings.HasPrefix(line, "{") {
				events = append(events, line)
			}
		}
		if part.Work == "" && len(events) == 0 {
			continue
		}
		read = append(read, fmt.Sprintf("%q %q %q %q", part.name, part.step, part.Work, events))
	}
	return read
}

// The steps the script says before its parts, between them and after them, and its end once the job cuts it, leave the
// tests' parts as they were (#8p2wqhg): each part holding a work directory or an event has the name, the step, the
// work directory and the events it had, the report's testParts read the same, and the whole report, its runs and each
// run's why among them, is byte for byte the one the same run made before it said them.
func TestTheScriptsNewStepsLeaveThePartsAndTheReportAsTheyWere(test *testing.T) {
	test.Parallel()
	before := seriesRun(false)
	after, ended, read := cutScriptEnd(seriesRun(true))
	if !read || ended != 1765000000 {
		test.Fatalf("the run's end read %d, %t", ended, read)
	}
	if was, now := partsRead(test, before), partsRead(test, after); !slices.Equal(was, now) {
		test.Errorf("the parts read\n%s\nwant\n%s", strings.Join(now, "\n"), strings.Join(was, "\n"))
	}
	tree := test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/m\n")
	reported := func(output []byte) string {
		var account bytes.Buffer
		job := &integrateJobRun{tree: tree, account: bufio.NewWriter(&account), errorStream: discarded(),
			rerunCauses: causesByPart(test, output), stepSeconds: map[string]float64{"tests": 60}, testOutput: output}
		said, marshalError := json.Marshal(job.report(0, integrateJobReportSchema))
		if marshalError != nil {
			test.Fatal(marshalError)
		}
		return string(said)
	}
	was, now := reported(before), reported(after)
	if was != now {
		test.Errorf("the report with the new steps is\n%s\nwant the one before them\n%s", now, was)
	}
	if !strings.Contains(was, `"testParts":{"plain":20,"shards":8,"race":12,"box":20}`) ||
		!strings.Contains(was, `"why":"ran in part () of step (tests)"`) {
		test.Errorf("the report reads no parts or runs to compare:\n%s", was)
	}
	// The run read as a box's verdict, its end left in, reads as it did but for the steps it says.
	commit := "0123abcd"
	races := []string{"./example.com/m/a"}
	wasVerdict, wasUnavailable := readBoxRun(before, nil, "Shackler", commit, races)
	nowVerdict, nowUnavailable := readBoxRun(seriesRun(true), nil, "Shackler", commit, races)
	if wasUnavailable != "" || nowUnavailable != "" || nowVerdict.race == nil ||
		!slices.Equal(wasVerdict.packagesReported, nowVerdict.packagesReported) ||
		!slices.Equal(wasVerdict.race.packagesReported, nowVerdict.race.packagesReported) ||
		!slices.Contains(nowVerdict.steps, "before-parts 1s") ||
		!slices.Contains(nowVerdict.race.steps, "after-parts 1s") {
		test.Errorf("the run with its end reads %+v (%q), want %+v (%q) and its new steps", nowVerdict,
			nowUnavailable, wasVerdict, wasUnavailable)
	}
}

// The script, run one after another as an integrate job runs it, says its steps before its parts, between them and
// after them, and says last when it ended, its exit kept: 0 when its tests pass, and a red's when the module fails.
func TestTheGatesScriptSaysTheStepsAroundItsPartsAndItsEnd(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name  string
		fails bool
	}{{"passing", false}, {"the module red", true}} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(redGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"TMPDIR="+test.TempDir(), "integrateJob=1")
			if row.fails {
				environment = append(environment, "GATE_MODULE_FAILS=1")
			}
			script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
				"shift 5\nbesideAsked=off\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			// The driver's token is a row of the shard table, so its row is looked for with go list.
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, "./internal/driver,./internal/go_language@AtOnce", "./...")
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			output, gateError := gate.CombinedOutput()
			said := string(output)
			if (gateError != nil) != row.fails {
				test.Fatalf("the gate ended %v, want it failed %t:\n%s", gateError, row.fails, said)
			}
			steps := regexp.MustCompile(`(?m)^` + boxStepMarker + `(before-parts|race-shard-rows|after-parts) [0-9]+$`)
			found := []string{}
			for _, match := range steps.FindAllStringSubmatch(said, -1) {
				found = append(found, match[1])
			}
			if want := []string{"before-parts", "race-shard-rows", "after-parts"}; !slices.Equal(found, want) {
				test.Errorf("the script says the steps %q, want %q:\n%s", found, want, said)
			}
			lines := strings.Split(strings.TrimRight(said, "\n"), "\n")
			if last := lines[len(lines)-1]; !regexp.MustCompile(
				`^` + boxScriptEndedMarker + `[0-9]+$`).MatchString(last) {
				test.Errorf("the script's last line is %q, not its end:\n%s", last, said)
			}
			// The steps it says name no part of its own: the parts and the report's testParts read as they would
			// without them.
			cut, _, _ := cutScriptEnd(output)
			without := regexp.MustCompile(`(?m)^`+boxStepMarker+`(before-parts|race-shard-rows|after-parts) [0-9]+\n`).
				ReplaceAll(cut, nil)
			if was, now := partsRead(test, without), partsRead(test, cut); !slices.Equal(was, now) {
				test.Errorf("the parts read\n%s\nwant\n%s", strings.Join(now, "\n"), strings.Join(was, "\n"))
			}
			was, wasError := json.Marshal(testPartsOfSteps(scriptTestsRun(without).steps, 30, true))
			now, nowError := json.Marshal(testPartsOfSteps(scriptTestsRun(cut).steps, 30, true))
			if wasError != nil || nowError != nil || string(was) != string(now) {
				test.Errorf("the report's parts read %s, want %s (%v, %v)", now, was, nowError, wasError)
			}
		})
	}
}
