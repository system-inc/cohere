//go:build unix

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/steward-go/source/gotest"
)

// The tests of the Tests step's two roads (integrate_job_run_tests_through_library.go): the gate's script with the
// switch unset, and the library's test run with it set, in the job's copied tree, its account the script road's own.

// testsGoStandIn writes a go for the library's test run to find (integrateJobTestsGoVariable): it writes where it ran
// and its arguments, a call a line, to calls, answers `version` as the pinned toolchain would, and answers a go test
// with a passing test and a passing package for every package it is handed but fails, the one whose test, and so the
// package, it fails, saying why, and then exits 1, as go test does. It returns its path.
func testsGoStandIn(test *testing.T, calls string, fails string) string {
	test.Helper()
	goPath := filepath.Join(test.TempDir(), "go")
	standIn := "#!/bin/sh\necho \"$(pwd -P) $*\" >> " + shellQuoted(calls) + "\n" +
		"if [ \"$1\" = version ]; then echo 'go version go1.27.5 stand-in'; exit 0; fi\n" +
		"skip=''; failed=0\n" +
		"for argument in \"$@\"; do\n" +
		"  if [ -n \"$skip\" ]; then skip=''; continue; fi\n" +
		"  case \"$argument\" in\n" +
		"  test) ;;\n" +
		"  -timeout|-run|-exec) skip=1 ;;\n" +
		"  -*) ;;\n" +
		"  " + shellQuoted(fails) + ")\n" +
		"     echo '{\"Action\":\"run\",\"Package\":\"'\"$argument\"'\",\"Test\":\"TestStandIn\"}'\n" +
		// printf, never echo, which a POSIX sh reads the output's `\n` in as a line break.
		"     printf '%s\\n' '{\"Action\":\"output\",\"Package\":\"'\"$argument\"'\",\"Test\":\"TestStandIn\"," +
		"\"Output\":\"    stand_in_test.go:3: planted: it fails\\n\"}'\n" +
		"     echo '{\"Action\":\"fail\",\"Package\":\"'\"$argument\"'\",\"Test\":\"TestStandIn\",\"Elapsed\":0}'\n" +
		"     echo '{\"Action\":\"fail\",\"Package\":\"'\"$argument\"'\",\"Elapsed\":0}'; failed=1 ;;\n" +
		"  *) echo '{\"Action\":\"run\",\"Package\":\"'\"$argument\"'\",\"Test\":\"TestStandIn\"}'\n" +
		"     echo '{\"Action\":\"pass\",\"Package\":\"'\"$argument\"'\",\"Test\":\"TestStandIn\",\"Elapsed\":0}'\n" +
		"     echo '{\"Action\":\"pass\",\"Package\":\"'\"$argument\"'\",\"Elapsed\":0}' ;;\n" +
		"  esac\n" +
		"done\n" +
		"exit \"$failed\"\n"
	if writeError := executable_testing.WriteFile(goPath, []byte(standIn), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	return goPath
}

// testsGoCalls are the calls the stand-in go wrote, each `<where it ran> <arguments>`, none when it never ran.
func testsGoCalls(test *testing.T, calls string) []string {
	test.Helper()
	written := strings.TrimSpace(string(readMaybeMissing(test, calls)))
	if written == "" {
		return nil
	}
	return strings.Split(written, "\n")
}

// A gated reader the module's run would open the gate of is named, by its package and with its gate, only when its
// package is among the run's: one keyed this job runs apart with its gate, and one not listed reads its gate in no run,
// so neither is named.
func TestOnlyAListedGatedReaderWhoseGateOpensIsNamed(test *testing.T) {
	test.Parallel()
	readers := []whole_tree_readers.Reader{
		{Directory: "internal/listed", Gate: "COHERE_LISTED_TREE_TESTS"},
		{Directory: "internal/keyed", Gate: "COHERE_KEYED_TREE_TESTS"},
		{Directory: "internal/unlisted", Gate: "COHERE_UNLISTED_TREE_TESTS"},
		{Directory: "internal/ungated"},
	}
	keyed := map[string]whole_tree_readers.Reader{"example.com/m/internal/keyed": readers[1]}
	listed := testsGatesListed(readers, keyed, []string{"example.com/m/internal/listed",
		"example.com/m/internal/keyed", "example.com/m/internal/ungated"})
	if want := map[string]string{"example.com/m/internal/listed": "COHERE_LISTED_TREE_TESTS"}; !maps.Equal(listed,
		want) {
		test.Errorf("the gated readers named are %q, want %q", listed, want)
	}
}

// Under the runner's go-test verb the library's road says, in the script road's one line, what the account's own go
// runs unrecorded: the uncarried packages among the listing, as the script road says them, and each test job run
// Uncarried, by its name and packages; a job the verb carries isn't named, and with neither the line is empty.
func TestTheLibrarysUnrecordedLineNamesItsUncarriedJobs(test *testing.T) {
	test.Parallel()
	jobs := []gotest.TestJob{{Name: "whole-tree", Packages: []string{"example.com/m/reader"}, Uncarried: true},
		{Name: "carried", Packages: []string{"example.com/m/carried"}}}
	said := testsUnrecordedSaid([]string{goTestVerbSwiftPackage}, jobs)
	if !strings.HasPrefix(said, goTestVerbUnrecordedSaid([]string{goTestVerbSwiftPackage})+"; ") ||
		!strings.HasSuffix(said, "; the whole-tree job, example.com/m/reader, since the verb carries none of its "+
			"flags or variables") || strings.Contains(said, "carried job") {
		test.Errorf("the library's unrecorded line is %q", said)
	}
	if alone := testsUnrecordedSaid([]string{"example.com/m/other"}, jobs[:1]); alone !=
		goTestVerbUnrecordedOpening+"the whole-tree job, example.com/m/reader, since the verb carries none of its "+
			"flags or variables" {
		test.Errorf("with no uncarried package the line is %q", alone)
	}
	if none := testsUnrecordedSaid([]string{"example.com/m/other"}, jobs[1:]); none != "" {
		test.Errorf("with nothing unrecorded the line is %q, want none", none)
	}
}

// With the switch unset the tests run the gate's script, as they always have: the stand-in bash is handed the tests'
// script, and no go the library would find runs.
func TestWithTheSwitchUnsetTheTestsRunTheScript(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	calls := filepath.Join(test.TempDir(), "calls")
	ran := fixture.integrateJob(fixture.merged(), integrateJobTestsGoVariable+"="+testsGoStandIn(test, calls, ""))
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d, want 0:\n%s", ran.exit, ran.errors)
	}
	if fixture.arguments("tests") == nil {
		test.Errorf("the tests' script never ran:\n%s", ran.errors)
	}
	if said := testsGoCalls(test, calls); len(said) > 0 {
		test.Errorf("the library's go ran with the switch unset: %q", said)
	}
	if strings.Contains(ran.errors, testsThroughLibraryTree) {
		test.Errorf("with the switch unset the job ran tools in %s:\n%s", testsThroughLibraryTree, ran.errors)
	}
}

// With the switch set the tests run through the library in the job's copied tree: the go it finds, the stand-in in
// place of the pinned toolchain's, says its version and runs each package and the -race run, all in the tree, the
// gate's script never runs its tests, and the account after them is the script road's own, read from what the library
// ran: the packages that ran, the verdict's lines, and the report's test parts and runs, the -race run's among them.
func TestWithTheSwitchSetTheTestsRunThroughTheLibraryInTheJobsTree(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	calls := filepath.Join(test.TempDir(), "calls")
	standIn := testsGoStandIn(test, calls, "")
	ran := fixture.integrateJob(fixture.merged(), integrateJobTestsGoVariable+"="+standIn,
		testsThroughLibraryVariable+"=1")
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d, want 0:\n%s", ran.exit, ran.errors)
	}
	if fixture.stepFailed(ran, "Tests") || fixture.arguments("tests") != nil {
		test.Errorf("the Tests step refused, or the tests' script ran:\n%s", ran.errors)
	}
	report, _ := readReportLine(test, ran.errors)
	runs := []string{}
	for _, run := range report.TestRuns {
		runs = append(runs, fmt.Sprintf("%s race=%v", run.Package, run.Race != nil && *run.Race))
	}
	if !slices.Contains(runs, "alpha race=false") || !slices.Contains(runs, "internal/driver race=true") ||
		report.TestParts == nil || report.TestParts.Plain == nil || report.TestParts.Race == nil {
		test.Errorf("the report's test runs are %q and its parts %+v, want the module's run and the -race run's",
			runs, report.TestParts)
	}
	tree := resolvedPath(filepath.Join(fixture.home, integrateJobScratch, "tree"))
	said := testsGoCalls(test, calls)
	tested := []string{}
	for _, call := range said {
		where, arguments, _ := strings.Cut(call, " ")
		if where != tree {
			test.Errorf("the library's go ran in %s, not the job's tree %s: %s", where, tree, arguments)
		}
		if strings.HasPrefix(arguments, "test ") {
			tested = append(tested, arguments)
		}
	}
	if len(said) == 0 || said[0] != tree+" version" {
		test.Errorf("the library's go wasn't asked its version first: %q", said)
	}
	if !slices.ContainsFunc(tested, func(arguments string) bool {
		return strings.Contains(arguments, " -timeout "+sharedBoxTestTimeout+" ") &&
			strings.Contains(arguments, " -count=1 ") &&
			strings.Contains(arguments, " -work ") && strings.Contains(arguments+" ", " example.com/fixture/alpha ")
	}) || !slices.ContainsFunc(tested, func(arguments string) bool {
		return strings.Contains(arguments, " -race ") &&
			strings.Contains(arguments+" ", " example.com/fixture/internal/driver ")
	}) {
		test.Errorf("the library's go tests aren't the module's run and the -race run: %q", tested)
	}
	for _, want := range []string{
		"tests go " + standIn + ", go version go1.27.5 stand-in",
		"Tests runs its tools in " + testsThroughLibraryTree,
		"packages tests 3 ran, 0 replayed (cached)",
		"packages -race 1 ran, 0 replayed (cached)",
		integrateJobBox() + "'s tests on " + runtime.GOOS + "/" + runtime.GOARCH + " passed, 4 packages",
		integrateJobBox() + "'s -race run passed, 2 packages",
	} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the job's log doesn't say %q:\n%s", want, ran.errors)
		}
	}
}

// With the switch set, a red test ends the Tests step red: the go the library finds fails the module's one test, and
// the job refuses, naming the box's red, the failing test by its package and its own words, and integrates nothing.
func TestWithTheSwitchSetARedTestEndsTheTestsStepRedNamingIt(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	calls := filepath.Join(test.TempDir(), "calls")
	ran := fixture.integrateJob(fixture.merged(), integrateJobTestsGoVariable+"="+testsGoStandIn(test, calls,
		"example.com/fixture/alpha"), testsThroughLibraryVariable+"=1")
	if ran.exit == 0 || ran.integrated != "" || !fixture.stepFailed(ran, "Tests") {
		test.Fatalf("the integrate job exited %d, its last line %q, want the Tests step red:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	for _, want := range []string{
		integrateJobBox() + "'s tests on " + runtime.GOOS + "/" + runtime.GOARCH + " failed",
		"example.com/fixture/alpha TestStandIn",
		"planted: it fails",
	} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the job's log doesn't say %q:\n%s", want, ran.errors)
		}
	}
}

// The library's road runs none of the script's refusals of the toolchain, node and module cache itself: the Build
// step runs the same script in its build mode first, which refuses them, and the Tests step never runs after a Build
// that refused. With the switch set, a build that refuses for a toolchain that isn't the pinned one leaves the Tests
// step skipped and the go the library would find unrun.
func TestWithTheSwitchSetARefusedBuildLeavesTheTestsUnrun(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("build.run", sharedBoxRefusedMarker+"the Go toolchain at /stand-in/go digests to abc, not the "+
		"pinned def\n")
	fixture.reply("build.exit", "1")
	calls := filepath.Join(test.TempDir(), "calls")
	ran := fixture.integrateJob(fixture.merged(), integrateJobTestsGoVariable+"="+testsGoStandIn(test, calls, ""),
		testsThroughLibraryVariable+"=1")
	if ran.exit == 0 || ran.integrated != "" || !fixture.stepFailed(ran, "Build") ||
		!fixture.stepSkipped(ran, "Tests") {
		test.Fatalf("the integrate job exited %d, its last line %q, want Build red and Tests skipped:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	if !strings.Contains(ran.errors, "so no test ran: the Go toolchain at /stand-in/go digests to abc") {
		test.Errorf("the job's log doesn't name the build's refusal:\n%s", ran.errors)
	}
	if said := testsGoCalls(test, calls); len(said) > 0 {
		test.Errorf("the library's go ran after a refused build: %q", said)
	}
}

// On the script's road the account says the plain run's timeline whatever the script printed, no output at all among
// it, as a script that never started leaves, before it refuses the run as no verdict; on the library's road, whose go
// tests have no plain run's stream, it says none.
// Not parallel: the account's refusal goes through verdictLine, which writes to the package-wide streams.
func TestTheScriptsRoadSaysItsTimelineWhateverItPrinted(test *testing.T) {
	for _, library := range []bool{false, true} {
		var account bytes.Buffer
		job := &integrateJobRun{scratch: test.TempDir(), account: bufio.NewWriter(&account), errorStream: discarded()}
		job.readers = job.newWholeTreeStage()
		tests := scriptTestsRun(nil)
		if library {
			ran := libraryTestsRun(gotest.TestsRan{}, false, 0, map[string]string{})
			job.libraryRun, tests = &ran, ran
		}
		after := testsAfter{share: func(string) []string { return nil }, started: time.Now(),
			testWork: test.TempDir(), phases: newTestsPhases()}
		_, code := job.testsAccount(tests, boxVerdict{}, "planted: the run gave no verdict", after)
		job.awaitLeftovers()
		if flushError := job.account.Flush(); flushError != nil {
			test.Fatal(flushError)
		}
		said := strings.Contains(account.String(), "timeline tests no package result to time")
		if code != 1 || said == library {
			test.Errorf("through the library %v the account refused with %d and said the timeline %v, want 1 and %v:"+
				"\n%s", library, code, said, !library, account.String())
		}
	}
}
