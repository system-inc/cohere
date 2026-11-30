//go:build unix

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// A box's run is read from its marker and its `go test -json`: the commit and platform it names, each package that
// passed or failed, each failed test, and each skipped test by its whole name, a skipped subtest among them, since
// nothing runs it again. What a gap prints around the command is not JSON and is passed over.
func TestABoxsRunIsReadFromItsMarkerAndItsJson(test *testing.T) {
	test.Parallel()
	output := strings.Join([]string{
		"gap Sun2 claimed, running",
		boxMarker + "0123456789abcdef on darwin/arm64",
		`{"Action":"pass","Package":"example.com/one"}`,
		`{"Action":"skip","Package":"example.com/one","Test":"TestSkipsOnDarwin"}`,
		`{"Action":"skip","Package":"example.com/one","Test":"TestParent/a subtest"}`,
		`{"Action":"skip","Package":"example.com/two","Test":"TestSkipsOnDarwin"}`,
		// A package with no test files: a package-level skip, which skipped no test.
		`{"Action":"skip","Package":"example.com/three"}`,
		`{"Action":"output","Package":"example.com/two","Test":"TestBroken","Output":"broken here\n"}`,
		`{"Action":"fail","Package":"example.com/two","Test":"TestBroken"}`,
		`{"Action":"fail","Package":"example.com/two"}`,
		"exit 1",
	}, "\n")
	verdict := readTestJson([]byte(output))
	if verdict.commit != "0123456789abcdef" || verdict.operatingSystem != "darwin" || verdict.architecture != "arm64" {
		test.Errorf("the marker read as %q on %s/%s", verdict.commit, verdict.operatingSystem, verdict.architecture)
	}
	if verdict.packagesPassed != 1 || !reflect.DeepEqual(verdict.packagesFailed, []string{"example.com/two"}) ||
		!reflect.DeepEqual(verdict.failedTests, []string{"example.com/two TestBroken"}) || !verdict.failed() {
		test.Errorf("results read as %d passed, %v failed, tests %v", verdict.packagesPassed, verdict.packagesFailed,
			verdict.failedTests)
	}
	wantSkipped := map[string][]string{
		"example.com/one": {"TestSkipsOnDarwin", "TestParent/a subtest"},
		"example.com/two": {"TestSkipsOnDarwin"},
	}
	if !reflect.DeepEqual(verdict.skipped, wantSkipped) {
		test.Errorf("skips read as %v, want %v", verdict.skipped, wantSkipped)
	}
	if got := verdict.failedOutput["example.com/two TestBroken"]; !reflect.DeepEqual(got, []string{"broken here\n"}) {
		test.Errorf("the failed test's output read as %q", got)
	}
}

// A run says where its time went: each step the box said it ended, in order, and its slowest test binaries by the
// seconds of their pass or fail, slowest first and by name among equals, the rest left out past slowestPackagesShown.
func TestAGateRunSaysWhereItsTimeWent(test *testing.T) {
	test.Parallel()
	lines := []string{boxMarker + "0123456789abcdef on darwin/arm64", boxStepMarker + "toolchain 3",
		boxStepMarker + "modules 41"}
	for index := range slowestPackagesShown + 2 {
		lines = append(lines, fmt.Sprintf(`{"Action":"pass","Package":"example.com/p%02d","Elapsed":%d.5}`, index,
			index))
	}
	lines = append(lines, `{"Action":"fail","Package":"example.com/slow","Elapsed":484.2}`,
		`{"Action":"pass","Package":"example.com/tied","Elapsed":9.5}`, boxStepMarker+"tests 1862")
	want := "by step toolchain 3s, modules 41s, tests 31m2s; slowest test binaries example.com/slow 484.2s, " +
		"example.com/p09 9.5s, example.com/tied 9.5s, example.com/p08 8.5s, example.com/p07 7.5s, example.com/p06 " +
		"6.5s, example.com/p05 5.5s, example.com/p04 4.5s"
	if said := readTestJson([]byte(strings.Join(lines, "\n"))).timingReport(); said != want {
		test.Errorf("the run's timing reads\n%s\nwant\n%s", said, want)
	}
	if said := readTestJson([]byte(boxMarker + "0123456789abcdef on darwin/arm64")).timingReport(); said != "" {
		test.Errorf("a run that said no step and passed no package reads %q", said)
	}
}

// A package whose test binary hit go test's -timeout reads as failed with its timeout kept whole: the panic, the tests
// still running and every goroutine, though test2json gave that text to a test framed at the time, which never ended
// with a pass or a fail. The report prints it once, under the package, so a timeout names what it was waiting on.
func TestATimeoutIsReportedWithEveryGoroutine(test *testing.T) {
	test.Parallel()
	output := strings.Join([]string{
		boxMarker + "0123456789abcdef on darwin/arm64",
		`{"Action":"output","Package":"example.com/slow","Test":"TestQuick","Output":"--- PASS: TestQuick (0.01s)\n"}`,
		`{"Action":"pass","Package":"example.com/slow","Test":"TestQuick"}`,
		`{"Action":"output","Package":"example.com/slow","Test":"TestStuck","Output":"panic: test timed out after 30m0s\n"}`,
		`{"Action":"output","Package":"example.com/slow","Test":"TestStuck","Output":"\trunning tests:\n"}`,
		`{"Action":"output","Package":"example.com/slow","Test":"TestStuck","Output":"\t\tTestStuck (30m0s)\n"}`,
		`{"Action":"output","Package":"example.com/slow","Test":"TestStuck","Output":"goroutine 7 [chan receive, 29 minutes]:\n"}`,
		`{"Action":"output","Package":"example.com/slow","Output":"FAIL\texample.com/slow\t1800.301s\n"}`,
		`{"Action":"fail","Package":"example.com/slow"}`,
	}, "\n")
	verdict := readTestJson([]byte(output))
	if !reflect.DeepEqual(verdict.packagesFailed, []string{"example.com/slow"}) || len(verdict.failedTests) != 0 {
		test.Errorf("results read as %v failed, tests %v", verdict.packagesFailed, verdict.failedTests)
	}
	report := verdict.failureReport()
	for _, want := range []string{"panic: test timed out after 30m0s", "TestStuck (30m0s)",
		"goroutine 7 [chan receive, 29 minutes]:", "1800.301s"} {
		if strings.Count(report, want) != 1 {
			test.Errorf("the report holds %q %d times, want once:\n%s", want, strings.Count(report, want), report)
		}
	}
	if strings.Contains(report, "TestQuick") {
		test.Errorf("the report names a test that passed:\n%s", report)
	}
}

// Only gap's own refusal for a held box passes it over for the next: a Mac whose claim outlasted gap's wait on it, a
// box another hand's gap holds, or one a hand job holds. A gap that ran, with no error, is not held (it printed
// "cohere-dev: <nil>" on every landing Home took), and neither is another refusal or another failure, which are the
// box's word on the landing.
func TestOnlyAHeldBoxIsPassedOver(test *testing.T) {
	test.Parallel()
	refused, failed := exitedWith(test, gapRefusedExitCode), exitedWith(test, 1)
	for _, row := range []struct {
		name     string
		runError error
		output   string
		held     bool
	}{
		{"a gap that ran", nil, "gap Sun2 done", false},
		{"a Mac's claim held past the wait", refused, "gap Sun2 refused · Sun2 stayed held by system_loom for 125 " +
			"minutes; cohere's land gate didn't run", true},
		{"held by a hand job", refused, "gap Sun2 refused · Sun2 holds hand job 01M (mind, Running)", true},
		{"held by another gap", refused, "gap Sun2 refused · Sun2 is held by gap-123", true},
		{"refused for another reason", refused, "gap Sun2 refused · HTTP 403 no mind LOOM_MINDS lists", false},
		{"a run that failed", failed, "Sun2 is held by gap-123", false},
	} {
		if got := gapHeld(row.runError, []byte(row.output)); got != row.held {
			test.Errorf("%s read as held %t, want %t", row.name, got, row.held)
		}
	}
}

// A gate that skips far more tests than main's last landing says so, loudly: more than twice as many and at least
// skipJumpFloor more. 196 against 10 is the jump #3kpxrdt's two landings printed and passed over.
func TestAGateSaysWhenItsSkipsJump(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		now, before int
		jumps       bool
	}{
		{196, 10, true},
		{25, 0, true},
		{10, 10, false},
		{25, 10, false},
		{19, 0, false},
		{196, -1, false},
	} {
		if said := skipJump(row.now, row.before); (said != "") != row.jumps {
			test.Errorf("%d against %d reads %q, want a jump: %t", row.now, row.before, said, row.jumps)
		}
	}
}

// A test in a file Linux never compiles, by its name or by its build constraint, is found from the syntax, since a
// box on Linux cannot report a test that does not exist there; one Linux compiles, or only Linux does, is not.
func TestTheTestsLinuxNeverCompilesAreFoundFromTheSyntax(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for name, contents := range map[string]string{
		"go.mod":                          "module example.com/fixture\n\ngo 1.27\n",
		"alpha/alpha_darwin_test.go":      "package alpha\n\nimport \"testing\"\n\nfunc TestByName(test *testing.T) {}\n",
		"alpha/tagged_test.go":            "//go:build darwin\n\npackage alpha\n\nimport \"testing\"\n\nfunc TestByTag(test *testing.T) {}\n",
		"alpha/everywhere_test.go":        "package alpha\n\nimport \"testing\"\n\nfunc TestEverywhere(test *testing.T) {}\n",
		"alpha/linux_only_test.go":        "//go:build linux\n\npackage alpha\n\nimport \"testing\"\n\nfunc TestLinux(test *testing.T) {}\n",
		"alpha/testdata/x_darwin_test.go": "package x\n\nimport \"testing\"\n\nfunc TestFixture(test *testing.T) {}\n",
	} {
		writeFixtureFile(test, filepath.Join(root, name), contents)
	}
	found, foundError := testsNeverCompiledOn(root, []project.Module{{Directory: ".", Path: "example.com/fixture"}},
		"darwin", "arm64", "linux", "amd64")
	if foundError != nil {
		test.Fatal(foundError)
	}
	// The walk reads a directory's files in name order, so alpha_darwin_test.go comes before tagged_test.go.
	want := map[string][]string{"example.com/fixture/alpha": {"TestByName", "TestByTag"}}
	if !reflect.DeepEqual(found, want) {
		test.Errorf("found %v, want %v", found, want)
	}
	// The other way round, so the lander's platform is read from its arguments wherever this runs: a Linux lander
	// against a darwin box finds the Linux-only test.
	found, foundError = testsNeverCompiledOn(root, []project.Module{{Directory: ".", Path: "example.com/fixture"}},
		"linux", "amd64", "darwin", "arm64")
	if foundError != nil {
		test.Fatal(foundError)
	}
	if want := map[string][]string{"example.com/fixture/alpha": {"TestLinux"}}; !reflect.DeepEqual(found, want) {
		test.Errorf("a Linux lander against darwin found %v, want %v", found, want)
	}
	// The workspace leaves a lone root module's path empty, so its import path is read from its go.mod: named by
	// the directory alone, go test can't load the package (command/cohere [setup failed], Nov 12).
	found, foundError = testsNeverCompiledOn(root, []project.Module{{Directory: "."}}, "darwin", "arm64", "linux",
		"amd64")
	if foundError != nil {
		test.Fatal(foundError)
	}
	if _, named := found["example.com/fixture/alpha"]; !named {
		test.Errorf("a root module with no recorded path named its packages %v, want by example.com/fixture", found)
	}
}

// A box's run is read whole and said as the job's account says it (readBoxRun, verdictLine): what the box skipped and
// what Linux never compiles are named as run nowhere; a box's opt-in skips are named as opt-in; far more skips than
// main's last landing body counts, read through git, are said as a jump; a race on the box refuses the landing with its
// reports; and a box with no verdict, unreachable, answering about another tree, silent on its -race run or short of
// its shards' listing, refuses the landing.
// Not parallel: verdictLine writes the package-wide streams, which the test reads.
func TestABoxsVerdictIsReadWholeAndSaid(test *testing.T) {
	needs.Platform(test, "darwin", "its fixture's darwin-only test is one the box's Linux never compiles only when "+
		"the reader is darwin")
	for _, testCase := range []struct {
		name string
		box  func(commit string) string
		// mainBody is the body of main's last landing, as git answers it; empty, it counts no skips.
		mainBody string
		raced    bool
		// ended is how the run ended, empty for a run that exited 0.
		ended   string
		lands   bool
		inBody  []string
		refusal []string
	}{
		{
			// An opt-in skip is no gate's test, named as opt-in and never as run nowhere, and an opt-in subtest beside
			// a passing one too.
			name: "the box passes, with a skip and opt-in skips",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" + boxStepMarker + "modules 41\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha","Elapsed":12.5}` + "\n" +
					`{"Action":"output","Package":"example.com/fixture/alpha","Test":"TestPlantedCensus",` +
					`"Output":"    census_test.go:9: ` + needs.OptInPhrase + `COHERE_CENSUS set: a census\n"}` + "\n" +
					`{"Action":"skip","Package":"example.com/fixture/alpha","Test":"TestPlantedCensus"}` + "\n" +
					`{"Action":"output","Package":"example.com/fixture/alpha","Test":"TestPlantedRows/measured",` +
					`"Output":"    rows_test.go:9: ` + needs.OptInPhrase + `COHERE_ROWS set: a measure\n"}` + "\n" +
					`{"Action":"skip","Package":"example.com/fixture/alpha","Test":"TestPlantedRows/measured"}` + "\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha","Test":"TestPlantedRows/checked"}` + "\n" +
					`{"Action":"skip","Package":"example.com/fixture/alpha","Test":"TestPlantedLinuxSkip"}` + "\n"
			},
			lands: true,
			inBody: []string{"on the stand-in (linux/amd64, 1 packages, scratch box, shared " +
				"uid), 1 never compiled on linux/amd64 and run nowhere: TestPlantedDarwinOnly " +
				"(example.com/fixture/alpha), 1 skipped on the stand-in and run nowhere: TestPlantedLinuxSkip " +
				"(example.com/fixture/alpha); opt-in, which no gate runs: TestPlantedCensus " +
				"(example.com/fixture/alpha), TestPlantedRows/measured (example.com/fixture/alpha); its gate by step " +
				"modules 41s; slowest test binaries example.com/fixture/alpha 12.5s"},
		},
		{
			name: "the box skips far more than main's last landing did",
			box: func(commit string) string {
				said := boxMarker + commit + " on linux/amd64\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha"}` + "\n"
				for index := range 25 {
					said += fmt.Sprintf(`{"Action":"skip","Package":"example.com/fixture/alpha","Test":"TestSkip%02d"}`,
						index) + "\n"
				}
				return said
			},
			mainBody: "on Sun2 (linux/amd64, 1 packages, scratch box, shared uid), 2 skipped on Sun2 and run nowhere",
			lands:    true,
			inBody: []string{"; look before trusting this green: 25 tests skipped, against 2 at main's last landing, " +
				"so something this gate used to run ran nowhere"},
		},
		{
			name: "the box passes, and its race run passes",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha"}` + "\n" +
					`{"Action":"pass","Package":"example.com/fixture/internal/edit"}` + "\n" +
					boxRaceMarker + "\n" +
					`{"Action":"pass","Package":"example.com/fixture/internal/edit"}` + "\n"
			},
			raced: true,
			lands: true,
			inBody: []string{"on the stand-in (linux/amd64, 2 packages, scratch box, shared " +
				"uid), 1 of them again under -race"},
		},
		{
			name: "the box passes, and its race run finds a race",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha"}` + "\n" +
					boxRaceMarker + "\n" +
					// test2json gives the report to the test it was framing, here one that passed, as on a box.
					raceReportEvent("==================") + raceReportEvent("WARNING: DATA RACE") +
					raceReportEvent("Write at 0x00c000012345 by goroutine 8:") +
					raceReportEvent("  example.com/fixture/internal/edit.plantedWriter()") +
					raceReportEvent("==================") +
					`{"Action":"pass","Package":"example.com/fixture/internal/edit","Test":"TestFramedWhenPrinted"}` +
					"\n" +
					`{"Action":"fail","Package":"example.com/fixture/internal/edit","Test":"TestPlantedRace"}` + "\n" +
					`{"Action":"fail","Package":"example.com/fixture/internal/edit"}` + "\n"
			},
			raced: true,
			refusal: []string{"the stand-in's -race run on linux/amd64 failed", "TestPlantedRace", "1 races reported",
				"WARNING: DATA RACE", "edit.plantedWriter()"},
		},
		{
			// A refusal said in the -race half, as a -race shard's job says one, is the run's refusal, never a run
			// that ended with no test failing (#zhkwys7).
			name: "the box's -race run refuses",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha"}` + "\n" +
					boxRaceMarker + "\n" +
					sharedBoxRefusedMarker + "the -race shard's toolchain is not the pinned one\n"
			},
			raced: true,
			ended: "exit status 1",
			refusal: []string{"the stand-in refused to test this landing, so nothing landed: its -race run: " +
				"the -race shard's toolchain is not the pinned one"},
		},
		{
			name: "the box passes, and says nothing of its race run",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" +
					`{"Action":"pass","Package":"example.com/fixture/alpha"}` + "\n"
			},
			raced:   true,
			refusal: []string{"the stand-in's run said nothing of its -race run"},
		},
		{
			// A package run in shards reads as one, so a red shard refuses naming its failing test, said before the
			// test its shard never ended.
			name: "a shard fails a test",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" + plantedShards(
					`{"Action":"fail","Package":"example.com/fixture/alpha","Test":"TestPlantedShardFailure"}`,
					`{"Action":"fail","Package":"example.com/fixture/alpha","Elapsed":3}`)
			},
			refusal: []string{"the stand-in's tests on linux/amd64 failed, so nothing landed",
				"example.com/fixture/alpha TestPlantedShardFailure"},
		},
		{
			name: "a shard's JSON misses a listed test",
			box: func(commit string) string {
				return boxMarker + commit + " on linux/amd64\n" + plantedShards(
					`{"Action":"pass","Package":"example.com/fixture/alpha","Elapsed":3}`)
			},
			refusal: []string{
				"the stand-in's shards didn't run each listed test exactly once, so its verdict is none: " +
					"TestPlantedShardFailure (example.com/fixture/alpha) ended 0 times across its shards",
			},
		},
		{
			name: "the box is unreachable",
			box:  func(string) string { return "ssh: connect to host sun2: Connection refused\n" },
			refusal: []string{"the stand-in's run never said what it tested (ssh: connect to host sun2: Connection " +
				"refused, exit status 255)"},
		},
		{
			name:    "the box answers about another tree",
			box:     func(string) string { return boxMarker + strings.Repeat("f", 40) + " on linux/amd64\n" },
			refusal: []string{"the stand-in tested ffffffff"},
		},
	} {
		// Not parallel: verdictLine writes the package-wide streams, which the case reads.
		test.Run(testCase.name, func(test *testing.T) {
			worktreeA := test.TempDir()
			// A module whose one package has a test only a darwin reader compiles.
			writeFixtureFile(test, filepath.Join(worktreeA, "go.mod"), "module example.com/fixture\n\ngo 1.27\n")
			writeFixtureFile(test, filepath.Join(worktreeA, "alpha", "alpha_darwin_test.go"),
				"package alpha\n\nimport \"testing\"\n\nfunc TestPlantedDarwinOnly(test *testing.T) {}\n")
			if testCase.raced {
				// A package at one of raceGated's directories, so the box is asked for its -race run.
				writeFixtureFile(test, filepath.Join(worktreeA, "internal", "edit", "edit_test.go"),
					"package edit\n\nimport \"testing\"\n\nfunc TestPlantedRace(test *testing.T) {}\n")
			}
			commit := strings.Repeat("0123456789", 4)
			git := recordedGit(test, map[string]gitAnswer{
				gitCallKey(worktreeA, "log", "-1", "--first-parent", "--format=%b", "main"): {
					output: testCase.mainBody,
				},
			})
			covered, coveredError := readGatedWorkspace(worktreeA)
			if coveredError != nil {
				test.Fatal(coveredError)
			}
			var runError error
			if strings.Contains(testCase.name, "unreachable") {
				runError = errors.New("exit status 255")
			}
			if testCase.ended != "" {
				runError = errors.New(testCase.ended)
			}
			output := []byte(strings.ReplaceAll(testCase.box("COMMIT"), "COMMIT", commit))
			code, where := 1, ""
			said := capturedErrors(func() {
				verdict, unavailable := readBoxRun(output, runError, "the stand-in", commit, racePatterns(worktreeA))
				if unavailable == "" {
					unavailable = verdict.shardRefusal()
				}
				if unavailable != "" {
					fmt.Fprintln(streams.Errors, unavailable)
					return
				}
				code, where = verdictLine(git, worktreeA, covered, verdict, "scratch box, shared uid")
			})
			if lands := code == 0; lands != testCase.lands {
				test.Fatalf("passed: %t, want %t:\n%s", lands, testCase.lands, said)
			}
			if !testCase.lands {
				for _, want := range testCase.refusal {
					if !strings.Contains(said, want) {
						test.Errorf("the refusal does not say %q:\n%s", want, said)
					}
				}
				return
			}
			for _, want := range testCase.inBody {
				if !strings.Contains(where, want) {
					test.Errorf("the account lacks %q:\n%s", want, where)
				}
			}
		})
	}
}

// main's last landing's body says what its gate skipped: a count, "nothing it skipped" as none, and a body saying
// neither, or a main git can't read, as no count to compare.
func TestTheLastLandingsSkipsAreReadFromMainsBody(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name   string
		answer gitAnswer
		want   int
	}{
		{"a count", gitAnswer{output: "on Sun2 (linux/amd64, 4 packages, shared uid), 12 skipped on Sun2 and run " +
			"nowhere: TestOne (example.com/one)"}, 12},
		{"nothing skipped", gitAnswer{output: "on Sun2 (linux/amd64, 4 packages, shared uid), nothing it skipped"}, 0},
		{"no count", gitAnswer{output: "markdown: four captured tables are ours (#hsn8j0j)"}, -1},
		{"no main", gitAnswer{output: "fatal: ambiguous argument 'main'", exit: 128}, -1},
	} {
		git := recordedGit(test, map[string]gitAnswer{
			gitCallKey("/the/tree", "log", "-1", "--first-parent", "--format=%b", "main"): row.answer,
		})
		if got := previousSkipped(git, "/the/tree"); got != row.want {
			test.Errorf("%s read as %d skipped, want %d", row.name, got, row.want)
		}
	}
}

// capturedErrors runs say with streams.Errors writing to a buffer of its own, and returns what it wrote there. Never
// from a parallel test: streams.Errors is the package's.
func capturedErrors(say func()) string {
	var written bytes.Buffer
	kept := streams.Errors
	streams.Errors = bufio.NewWriter(&written)
	defer func() { streams.Errors = kept }()
	say()
	// Ignored: a buffer's write never fails, so neither does the flush into it.
	_ = streams.Errors.Flush()
	return written.String()
}

// plantedShards is a box's run of example.com/fixture/alpha in two shards, its listing TestPlantedShardPass and
// TestPlantedShardFailure: the first shard passes its test, and the second prints second, the second's JSON.
func plantedShards(second ...string) string {
	return strings.Join(slices.Concat([]string{
		boxShardListingMarker + "example.com/fixture/alpha TestPlantedShardPass TestPlantedShardFailure",
		boxShardMarker + "1 of 2 example.com/fixture/alpha TestPlantedShardPass",
		`{"Action":"pass","Package":"example.com/fixture/alpha","Test":"TestPlantedShardPass"}`,
		`{"Action":"pass","Package":"example.com/fixture/alpha","Elapsed":2}`,
		boxShardMarker + "2 of 2 example.com/fixture/alpha TestPlantedShardFailure",
	}, second), "\n") + "\n"
}

// raceReportEvent is one line of a race report as test2json gives it, to a test that passed, as a JSON line.
func raceReportEvent(line string) string {
	return `{"Action":"output","Package":"example.com/fixture/internal/edit","Test":"TestFramedWhenPrinted",` +
		`"Output":"` + line + `\n"}` + "\n"
}
