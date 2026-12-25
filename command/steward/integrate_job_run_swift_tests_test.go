//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// Swift Testing's own lines of a run that passed, of a run whose test failed, and of a run of no tests, beside
// XCTest's count of none.
const (
	swiftTestsPassing = "◇ Test run started.\n✔ Test \"alpha\" passed after 0.001 seconds.\n" +
		"✔ Test run with 1240 tests in 110 suites passed after 147.000 seconds.\n"
	swiftTestsFailing = "◇ Test run started.\n" +
		"✘ Test \"a planted failure\" recorded an issue at PlantedTests.swift:3:5: Expectation failed: 1 == 2\n" +
		"✘ Test \"a planted failure\" failed after 0.001 seconds with 1 issue.\n" +
		"✘ Test run with 1240 tests in 110 suites failed after 147.000 seconds with 1 issue.\n"
	swiftTestsNone = "✔ Test run with 0 tests passed after 0.001 seconds.\n" +
		"Executed 0 tests, with 0 failures (0 unexpected) in 0.000 (0.000) seconds\n"
)

// swiftTestsBuriedIssue is a run whose one issue, carried on over two lines, was recorded long before its last 60
// lines, as a long suite's are.
var swiftTestsBuriedIssue = "◇ Test run started.\n◇ Test aBuriedFailure() started.\n" +
	"✘ Test aBuriedFailure() recorded an issue at BuriedTests.swift:9:5: Expectation failed: " +
	"(run.outcome → \"failed\") == \"ran\"\n↳ the resolve needed the network\n   and said so on a second line\n" +
	"✘ Test aBuriedFailure() failed after 0.001 seconds with 1 issue.\n" + strings.Repeat("note: unrelated\n", 70) +
	"✘ Test run with 1240 tests in 110 suites failed after 147.000 seconds with 1 issue.\n"

// withSwiftTests gives the fixture a swift first on its path that is this test binary standing in for the Swift
// tests' swift (swiftStandInTests), answering reply, and, with manifest, commits a Swift package on worktree a's
// head: its Package.swift, a source, and the Package.resolved whose set is installed (withSwiftPackage). It returns
// the environment every job of the test adds: the stand-in's kind, and the tests' Swift toolchain asked of stand-in
// tools (standInSwiftTools), so the Swift tests' key has a toolchain to read.
func (fixture *integrateJobFixture) withSwiftTests(manifest bool, reply string) []string {
	fixture.test.Helper()
	linkThisTestBinary(fixture.test, filepath.Join(filepath.Dir(fixture.log), "swift"))
	fixture.reply("swift.reply", reply)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	if manifest {
		worktree := fixture.worktree("a")
		writeFixtureFile(fixture.test, filepath.Join(worktree, filepath.FromSlash(swiftTestsManifest)),
			"// swift-tools-version:6.2\n")
		writeFixtureFile(fixture.test, filepath.Join(worktree, swift_tests_read_paths.Package, "Sources", "Alpha",
			"Alpha.swift"), "let alpha = 1\n")
		fixture.withSwiftPackage(true)
	}
	return []string{swiftStandInSetting(swiftStandInTests), swiftPathVariable + "=" + standInSwiftTools(fixture.test,
		true)}
}

// swiftTestsCalls is how many times the stand-in swift ran.
func (fixture *integrateJobFixture) swiftTestsCalls() int {
	fixture.test.Helper()
	return strings.Count(string(readMaybeMissing(fixture.test, filepath.Join(fixture.replies, "swift.calls"))), "\n")
}

// A merge whose Swift package's tests pass passes the swift-tests check (#9csbtmc): swift test of swift_language, on a
// scratch of the job's own when it keeps no directory, built offline from the installed set, its account saying what
// ran and the landing that the Swift tests passed.
func TestTheIntegrateJobRunsTheSwiftPackagesTests(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftTests(true, swiftTestsPassing)
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	scratch := filepath.Join(fixture.home, integrateJobScratch, "swift-tests")
	want := []string{"test", "--package-path", swift_tests_read_paths.Package, "--scratch-path", scratch,
		"--disable-sandbox", "--skip-update"}
	called := strings.Split(strings.TrimSuffix(string(readMaybeMissing(test, filepath.Join(fixture.replies,
		"swift.arguments"))), "\n"), "\n")
	if !slices.Equal(called, want) {
		test.Errorf("swift was handed %q, want %q", called, want)
	}
	if _, statError := os.Stat(filepath.Join(scratch, "checkouts")); statError != nil {
		test.Errorf("the installed set wasn't copied into the Swift tests' scratch: %v", statError)
	}
	if want := integrateJobAccount + "swift-tests ran 1240 tests in 110 suites in "; !strings.Contains(ran.errors,
		want) {
		test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
	}
	if said := readLanding(test, ran.output); !strings.Contains(said.message,
		"swift test of swift_language, 1240 tests in 110 suites") {
		test.Errorf("the landing doesn't say the Swift tests passed:\n%s", said.message)
	}
}

// A Swift test that fails refuses the merge naming it, as does a run of no tests, which vouches for nothing, each
// printing swift test's last lines and leaving no landing. XCTest's failing test is named as Swift Testing's is.
func TestTheIntegrateJobRefusesTheSwiftTestsFailingOrNone(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		reply string
		exit  string
		want  string
	}{
		{"a failing Swift Testing test", swiftTestsFailing, "1",
			"swift test ended (exit status 1) after"},
		{"a failing XCTest test", "/package/Tests/PlantedTests.swift:3: error: -[CohereSwiftTests.PlantedTests " +
			"testFails] : XCTAssertEqual failed\nExecuted 1 test, with 1 failure (0 unexpected) in 0.001 (0.001) " +
			"seconds\n", "1", "its first failing test CohereSwiftTests.PlantedTests testFails"},
		{"no tests", swiftTestsNone, "0", "swift test exited 0 after "},
		{"every test skipped", swiftTestsAllSkipping, "0",
			"and every test skipped itself, 1 tests in 0 suites, 1 of them skipped: alone(), which vouches for " +
				"nothing"},
		{"an issue long before the run's end", swiftTestsBuriedIssue, "1",
			"swift test ended (exit status 1) after"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			environment := fixture.withSwiftTests(true, row.reply)
			fixture.reply("swift.exit", row.exit)
			ran := fixture.integrateJob(fixture.merged(), environment...)
			if ran.exit != 1 || ran.integrated != "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
					ran.lastLine, ran.errors)
			}
			wants := []string{row.want, ", so nothing integrates.", " Its last 60 lines, of `swift test " +
				"--package-path swift_language", strings.TrimSpace(lastLines([]byte(row.reply), 1)),
				"verify step swift-tests refused in "}
			if said := failedStepSaid(test, ran.errors); said != (reportFailedStep{Step: "checks",
				Check: "swiftTests"}) || !fixture.stepFailed(ran, "SwiftTests") {
				test.Errorf("the integrate job's report line says the failed step %+v, want the checks' swiftTests, "+
					"or its report doesn't end SwiftTests Failed", said)
			}
			if row.name == "a failing Swift Testing test" {
				wants = append(wants, `its first failing test "a planted failure"`)
			}
			// Every issue is said whole, its lines carried on with it, though the run's last 60 lines hold none
			// (#gcnmps2: J-gsymqk8's 7 issues were each recorded minutes before its end).
			if row.name == "an issue long before the run's end" {
				wants = append(wants, " The issues it recorded:\n✘ Test aBuriedFailure() recorded an issue at "+
					"BuriedTests.swift:9:5: Expectation failed: (run.outcome → \"failed\") == \"ran\"\n"+
					"↳ the resolve needed the network\n   and said so on a second line\n Its last 60 lines")
			}
			if row.name == "no tests" {
				wants = append(wants, "said no test ran, which vouches for nothing")
			}
			for _, want := range wants {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
				}
			}
		})
	}
}

// A second job of a merge whose Swift tests' inputs didn't change replays the first's pass, swift never running again,
// while one whose swift_language changed runs them again. The store is in the runner's steward folder, and the Swift
// tests' scratch is kept beside it.
func TestTheSwiftTestsReplayWhenNothingTheyReadChanged(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		path     string
		replayed bool
	}{
		{"a test outside what they read", filepath.Join("alpha", "alpha_test.go"), true},
		{"a Swift source", filepath.Join(swift_tests_read_paths.Package, "Sources", "Alpha", "Alpha.swift"), false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			kept := filepath.Join(test.TempDir(), "kept")
			environment := append(fixture.withSwiftTests(true, swiftTestsPassing), keptSettings(kept)...)
			if first := fixture.integrateJob(fixture.merged(), environment...); first.exit != 0 {
				test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
			}
			fixture.landedMain()
			worktree := fixture.worktree("a")
			writeFixtureFile(test, filepath.Join(worktree, row.path), "// "+row.name+", changed\n")
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a change to "+row.name))
			second := fixture.integrateJob(fixture.merged(), environment...)
			if second.exit != 0 {
				test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
			}
			if calls, want := fixture.swiftTestsCalls(), map[bool]int{true: 1, false: 2}[row.replayed]; calls != want {
				test.Errorf("swift ran %d times over the two jobs, want %d:\n%s", calls, want, second.errors)
			}
			if said := strings.Contains(second.errors, "skipped swift-tests: replayed"); said != row.replayed {
				test.Errorf("the second job's account says the Swift tests replayed %t, want %t:\n%s", said,
					row.replayed, second.errors)
			}
			arguments := string(readMaybeMissing(test, filepath.Join(fixture.replies, "swift.arguments")))
			if want := "--scratch-path\n" + filepath.Join(kept, "steward-swift-tests") + "\n"; !strings.Contains(
				arguments, want) {
				test.Errorf("swift was handed %q, want its scratch kept beside the replay store", arguments)
			}
		})
	}
}

// swift test runs without the runner's Go cache, neither its program nor its folder, both set for the job, so nothing
// a Swift test starts puts a result under the job's name (#fm9c50d). The rest of the job's environment reaches it. The
// program is one no path names, never the runner's own, which a merging Mac holds and the step starts for its pass.
func TestTheSwiftTestsRunWithoutTheRunnersGoCache(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	layer := test.TempDir()
	program := "loom-job-runner gocacheprog shared layer"
	environment := append(append(fixture.withSwiftTests(true, swiftTestsPassing),
		own_go_cache.Environment(nil, layer)...), "GOCACHEPROG="+program, runnerSharedCacheVariable+"="+layer)
	if ran := fixture.integrateJob(fixture.merged(), environment...); ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	handed := strings.Split(string(readMaybeMissing(test, filepath.Join(fixture.replies, "swift.environment"))), "\n")
	for _, name := range []string{"GOCACHEPROG", "GOCACHE"} {
		if value := environmentValue(handed, name); value != "" {
			test.Errorf("swift was handed %s=%s, want none of the runner's Go cache", name, value)
		}
	}
	// The control: what the job was handed did reach the stand-in.
	if value := environmentValue(handed, runnerSharedCacheVariable); value != layer {
		test.Errorf("swift was handed %s=%q, want %q, as the job was", runnerSharedCacheVariable, value, layer)
	}
}

// A tree with no Swift package checks nothing: swift never runs, the account says why, and the merge passes.
func TestTheSwiftTestsCheckNothingInATreeWithNoSwiftPackage(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftTests(false, swiftTestsPassing)
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if calls := fixture.swiftTestsCalls(); calls != 0 {
		test.Errorf("swift ran %d times in a tree with no Swift package", calls)
	}
	if want := "no " + swiftTestsManifest + " here, so no Swift tests to run"; !strings.Contains(ran.errors, want) {
		test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
	}
}

// Every swift the fixture installs is this test binary, never a script, so a test that asks for swift starts no
// program but its own (servedSwiftStandIn): the swift on the fixture's path is this binary, under withSwiftTests and
// under withMarkingSwift, and the environment each returns names the stand-in it is, once.
func TestTheSwiftStandInsAreThisTestBinary(test *testing.T) {
	test.Parallel()
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	this, statError := os.Stat(executable)
	if statError != nil {
		test.Fatal(statError)
	}
	fixture := newIntegrateJobFixture(test)
	swift := filepath.Join(filepath.Dir(fixture.log), "swift")
	for _, row := range []struct {
		name    string
		install func() []string
		kind    swiftStandInKind
	}{
		{"withSwiftTests", func() []string { return fixture.withSwiftTests(false, swiftTestsPassing) },
			swiftStandInTests},
		{"withMarkingSwift", func() []string { return fixture.withMarkingSwift(swiftTestsPassing) },
			swiftStandInMarking},
	} {
		environment := row.install()
		installed, installedError := os.Stat(swift)
		if installedError != nil {
			test.Fatalf("%s installed no swift: %v", row.name, installedError)
		}
		if !os.SameFile(installed, this) {
			test.Errorf("the swift %s installs at %s isn't this test binary, %s", row.name, swift, executable)
		}
		kinds := []string{}
		for _, variable := range environment {
			if kind, found := strings.CutPrefix(variable, swiftStandInVariable+"="); found {
				kinds = append(kinds, kind)
			}
		}
		if !slices.Equal(kinds, []string{string(row.kind)}) {
			test.Errorf("%s hands the job the stand-in kinds %q, want %s alone", row.name, kinds, row.kind)
		}
	}
}
