//go:build unix

package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// swiftTestsStandIn stands in for swift in the integrate job's Swift tests: it appends its arguments, joined, to
// `swift.calls` and keeps them one a line in `swift.arguments`, prints `swift.reply` and exits `swift.exit`, 0 when
// there is none.
const swiftTestsStandIn = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
printf '%s\n' "$*" >> "$replies/swift.calls"
printf '%s\n' "$@" > "$replies/swift.arguments"
cat "$replies/swift.reply" 2>/dev/null
exit "$(cat "$replies/swift.exit" 2>/dev/null || echo 0)"
`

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

// withSwiftTests gives the fixture a swift that is swiftTestsStandIn, first on its path, answering reply, and, with
// manifest, commits a Swift package on worktree a's head: its Package.swift, a source, and the Package.resolved whose
// set is laid (withSwiftPackage). It returns the environment every job of the test adds: the tests' Swift toolchain
// asked of stand-in tools (standInSwiftTools), so the Swift tests' key has a toolchain to read.
func (fixture *integrateJobFixture) withSwiftTests(manifest bool, reply string) []string {
	fixture.test.Helper()
	if writeError := executable_testing.WriteFile(filepath.Join(filepath.Dir(fixture.log), "swift"),
		[]byte(swiftTestsStandIn), 0o755); writeError != nil {
		fixture.test.Fatal(writeError)
	}
	fixture.reply("swift.reply", reply)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	if manifest {
		worktree := fixture.worktree("a")
		writeFixtureFile(fixture.test, filepath.Join(worktree, filepath.FromSlash(swiftTestsManifest)),
			"// swift-tools-version:6.2\n")
		writeFixtureFile(fixture.test, filepath.Join(worktree, swiftTestsPackage, "Sources", "Alpha", "Alpha.swift"),
			"let alpha = 1\n")
		fixture.withSwiftPackage(true)
	}
	return []string{swiftPathVariable + "=" + standInSwiftTools(fixture.test, true)}
}

// swiftTestsCalls is how many times the stand-in swift ran.
func (fixture *integrateJobFixture) swiftTestsCalls() int {
	fixture.test.Helper()
	return strings.Count(string(readMaybeMissing(fixture.test, filepath.Join(fixture.replies, "swift.calls"))), "\n")
}

// A merge whose Swift package's tests pass passes the swift-tests check (#9csbtmc): swift test of swift_language, on a
// scratch of the job's own when it keeps no directory, built offline from the laid set, its account saying what ran
// and the landing that the Swift tests passed.
func TestTheIntegrateJobRunsTheSwiftPackagesTests(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftTests(true, swiftTestsPassing)
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	scratch := filepath.Join(fixture.home, integrateJobScratch, "swift-tests")
	want := []string{"test", "--package-path", swiftTestsPackage, "--scratch-path", scratch, "--disable-sandbox",
		"--skip-update"}
	called := strings.Split(strings.TrimSuffix(string(readMaybeMissing(test, filepath.Join(fixture.replies,
		"swift.arguments"))), "\n"), "\n")
	if !slices.Equal(called, want) {
		test.Errorf("swift was handed %q, want %q", called, want)
	}
	if _, statError := os.Stat(filepath.Join(scratch, "checkouts")); statError != nil {
		test.Errorf("the laid set wasn't copied into the Swift tests' scratch: %v", statError)
	}
	if want := integrateJobMarker + "swift-tests ran 1240 tests in 110 suites in "; !strings.Contains(ran.errors,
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
				"integrate-job step checks refused in "}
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
// while one whose swift_language changed runs them again. The store is the integrate job's kept cache, and the Swift
// tests' scratch is kept beside it.
func TestTheSwiftTestsReplayWhenNothingTheyReadChanged(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		path     string
		replayed bool
	}{
		{"a test outside what they read", filepath.Join("alpha", "alpha_test.go"), true},
		{"a Swift source", filepath.Join(swiftTestsPackage, "Sources", "Alpha", "Alpha.swift"), false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			kept := filepath.Join(test.TempDir(), "kept")
			environment := append(fixture.withSwiftTests(true, swiftTestsPassing), integrateJobCacheVariable+"="+kept)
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
			if want := "--scratch-path\n" + filepath.Join(kept, "cohere-dev-swift-tests") + "\n"; !strings.Contains(
				arguments, want) {
				test.Errorf("swift was handed %q, want its scratch kept beside the replay store", arguments)
			}
		})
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

// swiftStringLiteral is a Swift string literal on one line, in double quotes, its escapes kept.
var swiftStringLiteral = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// The Swift tests' key holds every path outside their package they read (swiftTestsFiles), or a change to that path
// alone replays a pass that never read it. Every Swift test file that finds its way by `#filePath` is read from this
// module's own tree, and each string literal in it that names a path of the repository's top level, other than
// swift_language, must be one of swiftTestsFiles or under one.
func TestTheSwiftTestsKeyHoldsEveryRepositoryPathTheirTestsRead(test *testing.T) {
	test.Parallel()
	root, absolutePathError := filepath.Abs(filepath.Join("..", ".."))
	if absolutePathError != nil {
		test.Fatal(absolutePathError)
	}
	// Whether a literal's first element is a path of the repository's top level is asked of that path alone, never
	// by listing the root: a test that opens the root reads the whole tree to Go's test cache, so any edit anywhere
	// would rerun every test of this package (the integrate job's whole tree readers, J-mb9apkp).
	// An empty first element, a literal opening with `/`, would name the root itself, and `.` or `..` no path of its
	// top level.
	topLevel := func(first string) bool {
		if first == "" || first == "." || first == ".." {
			return false
		}
		_, statError := os.Stat(filepath.Join(root, first))
		return statError == nil
	}
	covered := func(literal string) bool {
		return slices.ContainsFunc(swiftTestsFiles, func(input string) bool {
			return literal == input || strings.HasPrefix(literal, input+"/")
		})
	}
	tests := filepath.Join(root, swiftTestsPackage, "Tests")
	read := 0
	walkError := filepath.WalkDir(tests, func(file string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() || filepath.Ext(file) != ".swift" {
			return walkError
		}
		contents, readError := os.ReadFile(file)
		if readError != nil {
			return readError
		}
		if !strings.Contains(string(contents), "#filePath") {
			return nil
		}
		read++
		for number, line := range strings.Split(string(contents), "\n") {
			for _, literal := range swiftStringLiteral.FindAllStringSubmatch(line, -1) {
				named := path.Clean(literal[1])
				first, _, nested := strings.Cut(named, "/")
				if !nested || first == swiftTestsPackage || covered(named) || !topLevel(first) {
					continue
				}
				test.Errorf("%s:%d reads %q, a repository path outside %s that swiftTestsFiles doesn't hold, so a "+
					"change to it alone replays the Swift tests: add %q to swiftTestsFiles", file, number+1,
					literal[1], swiftTestsPackage, named)
			}
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	// A tree whose Swift tests find nothing by #filePath checked nothing, and the guard would pass by reading none.
	if read == 0 {
		test.Fatalf("no Swift test under %s uses #filePath, so nothing was checked", tests)
	}
}

// swiftTestsGapRun is a failed Swift run of 1255 tests in 110 suites whose failed suites are suites, each with its
// issues, and whose whole run counts runIssues: each issue recorded in full before the summaries.
func swiftTestsGapRun(suites map[string]int, runIssues int) string {
	run := "◇ Test run started.\n"
	for _, suite := range slices.Sorted(maps.Keys(suites)) {
		for issue := range suites[suite] {
			run += fmt.Sprintf("✘ Test a%sCase%d() recorded an issue at %s.swift:%d:5: Expectation failed: "+
				"sandbox_apply: Operation not permitted\n↳ in %s\n", suite, issue, suite, issue+1, suite)
		}
		run += fmt.Sprintf("✘ Suite %s failed after 181.629 seconds with %d issues.\n", suite, suites[suite])
	}
	return run + fmt.Sprintf("✘ Test run with 1255 tests in 110 suites failed after 203.681 seconds with %d issues.\n",
		runIssues)
}

// XcodeProjectPipelineTests failing alone is a named gap until #k13mq0x (system_cohere's ruling on #gcnmps2): the job
// integrates, printing every issue whole, saying the gap on its log, and carrying it on its landing. Any other suite
// failing, beside it or alone, or a run counting an issue outside its suites, refuses as before.
func TestTheSwiftTestsNameOneSuitesFailuresAGapAndRefuseEveryOther(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		reply     string
		integrate bool
	}{
		{"only the named suite", swiftTestsGapRun(map[string]int{swiftTestsKnownGapSuite: 2}, 2), true},
		{"another suite beside it", swiftTestsGapRun(map[string]int{swiftTestsKnownGapSuite: 2, "LintTests": 1}, 3),
			false},
		{"another suite alone", swiftTestsGapRun(map[string]int{"LintTests": 1}, 1), false},
		{"an issue outside its suites", swiftTestsGapRun(map[string]int{swiftTestsKnownGapSuite: 2}, 3), false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			environment := fixture.withSwiftTests(true, row.reply)
			fixture.reply("swift.exit", "1")
			ran := fixture.integrateJob(fixture.merged(), environment...)
			if !row.integrate {
				if ran.exit != 1 || ran.integrated != "" || !strings.Contains(ran.errors, ", so nothing integrates.") {
					test.Fatalf("the integrate job exited %d, its last line %q, want 1, refused:\n%s", ran.exit,
						ran.lastLine, ran.errors)
				}
				return
			}
			if ran.exit != 0 || ran.integrated == "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want it integrated with a gap:\n%s",
					ran.exit, ran.lastLine, ran.errors)
			}
			gap := swiftTestsKnownGapSuite + " failed on " + integrateJobBox + " and is a named gap until " +
				swiftTestsKnownGapTask + ", 2 issues printed above"
			for _, want := range []string{
				"✘ Test a" + swiftTestsKnownGapSuite + "Case0() recorded an issue at " + swiftTestsKnownGapSuite +
					".swift:1:5: Expectation failed: sandbox_apply: Operation not permitted\n↳ in " +
					swiftTestsKnownGapSuite + "\n",
				"✘ Test a" + swiftTestsKnownGapSuite + "Case1() recorded an issue at ",
				integrateJobMarker + "swift-tests: " + gap + "\n",
				integrateJobMarker + "swift-tests ran 1255 tests in 110 suites in ",
			} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if said := readLanding(test, ran.output); !strings.Contains(said.message,
				"swift test of swift_language, 1255 tests in 110 suites, "+gap) {
				test.Errorf("the landing doesn't carry the gap:\n%s", said.message)
			}
		})
	}
}
