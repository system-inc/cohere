//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The tests of the checks that run beside the job's steps (#51pncv9): the documentation and the Swift package's tests
// start once the box is taken, run beside the checks and the Go tests, and are collected at their own steps.

// besideSwiftStandIn stands in for swift as swiftTestsStandIn does, and also writes `swift.started` once it runs. With
// `swift.sleeps` it sleeps 60 s first, writing `swift.interrupted` and ending when it is interrupted, and `swift.slept`
// when it slept the whole of it.
const besideSwiftStandIn = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
printf '%s\n' "$*" >> "$replies/swift.calls"
printf '%s\n' "$@" > "$replies/swift.arguments"
if [ -e "$replies/swift.sleeps" ]; then
  sleep 60 > /dev/null 2>&1 &
  sleeping=$!
  trap 'touch "$replies/swift.interrupted"; kill "$sleeping"; exit 130' INT
  touch "$replies/swift.started"
  wait "$sleeping"
  touch "$replies/swift.slept"
else
  touch "$replies/swift.started"
fi
cat "$replies/swift.reply" 2>/dev/null
exit "$(cat "$replies/swift.exit" 2>/dev/null || echo 0)"
`

// besideShellForm stands in for bash ahead of the fixture's own (integrateJobShell), whose path replaces
// besideShellOwn: when the script it is handed is the tests', neither the measurement's nor the build's, it waits up
// to 30 s for the file in the replies directory besideShellAwaits names, written by a stand-in run beside the tests,
// writing `tests.saw-beside` when it came and `tests.missed-beside` when it didn't, then hands the script on.
const besideShellForm = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
staged="$replies/beside-stdin.$$"
cat > "$staged"
if ! grep -q '` + performanceMarker + `' "$staged" && ! grep -qxF '` + macBoxBuildOnlySetting + `' "$staged"; then
  waited=0
  while [ ! -e "$replies/besideShellAwaits" ] && [ "$waited" -lt 600 ]; do sleep 0.05; waited=$((waited + 1)); done
  if [ -e "$replies/besideShellAwaits" ]; then touch "$replies/tests.saw-beside"
  else touch "$replies/tests.missed-beside"; fi
fi
exec besideShellOwn "$@" < "$staged"
`

// besideShellOwn is where besideShellForm names the fixture's own shell, and besideShellAwaits the file it waits for.
const (
	besideShellOwn    = "besideShellOwn"
	besideShellAwaits = "besideShellAwaits"
)

// besideDocumentationStandIn stands in for go ahead of the fixture's own, whose path replaces besideShellOwn: a
// `go run`, the documentation's, sleeps 3 s first, writing `documentation.started` once it sleeps,
// `documentation.interrupted` and ending when it is interrupted, and `documentation.ended` when it slept the whole of
// it. Every call is then the fixture's go's.
const besideDocumentationStandIn = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
if [ "$1" = run ]; then
  sleep 3 > /dev/null 2>&1 &
  sleeping=$!
  trap 'touch "$replies/documentation.interrupted"; kill "$sleeping"; exit 130' INT
  touch "$replies/documentation.started"
  wait "$sleeping"
  touch "$replies/documentation.ended"
fi
exec besideShellOwn "$@"
`

// withSwiftBeside gives the fixture the Swift package and swift of withSwiftTests, answering reply, but swift is
// besideSwiftStandIn, and the tests wait for it to start (awaitedBeforeTheTests). It returns the environment every job
// of the test adds.
func (fixture *integrateJobFixture) withSwiftBeside(reply string) []string {
	fixture.test.Helper()
	environment := fixture.withSwiftTests(true, reply)
	if writeError := executable_testing.WriteFile(filepath.Join(filepath.Dir(fixture.log), "swift"),
		[]byte(besideSwiftStandIn), 0o755); writeError != nil {
		fixture.test.Fatal(writeError)
	}
	return append(environment, fixture.awaitedBeforeTheTests("swift.started"))
}

// awaitedBeforeTheTests makes bash besideShellForm ahead of the fixture's own, waiting for marker, and returns the
// variable that hands it to the job.
func (fixture *integrateJobFixture) awaitedBeforeTheTests(marker string) string {
	fixture.test.Helper()
	shell := filepath.Join(fixture.test.TempDir(), "shell")
	own := shellQuoted(environmentValue(fixture.environment, integrateJobShellVariable))
	form := strings.ReplaceAll(strings.Replace(besideShellForm, besideShellOwn, own, 1), besideShellAwaits, marker)
	if writeError := executable_testing.WriteFile(shell, []byte(form), 0o755); writeError != nil {
		fixture.test.Fatal(writeError)
	}
	return integrateJobShellVariable + "=" + shell
}

// replied reports whether the stand-ins wrote file in the replies directory.
func (fixture *integrateJobFixture) replied(file string) bool {
	fixture.test.Helper()
	_, statError := os.Stat(filepath.Join(fixture.replies, file))
	return statError == nil
}

// The Swift tests start once the box is taken, so swift is running before the Go tests end: the stand-in tests wait
// for it, bounded, and find it started. Their step still comes after the tests, and says it ran beside.
func TestTheSwiftTestsStartBeforeTheGoTestsEnd(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftBeside(swiftTestsPassing)
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if !fixture.replied("tests.saw-beside") || fixture.replied("tests.missed-beside") {
		test.Errorf("the Go tests ran without the Swift tests started beside them:\n%s", ran.errors)
	}
	started := strings.Index(ran.errors, integrateJobAccount+"start swift-tests")
	if tests := strings.Index(ran.errors, integrateJobAccount+"start tests"); tests < 0 || started < tests {
		test.Errorf("the swift-tests step doesn't come after the tests step:\n%s", ran.errors)
	}
	if !strings.Contains(ran.errors[max(started, 0):], integrateJobAccount+"swift-tests ran beside from ") {
		test.Errorf("the swift-tests step doesn't say it ran beside:\n%s", ran.errors)
	}
}

// A red Go test stops the Swift tests running beside it, so the job never waits out their run: the stand-in swift,
// sleeping 60 s, is interrupted, and the job ends well inside that, its red the tests', never the Swift tests'.
func TestARedGoTestStopsTheSwiftTestsBesideIt(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftBeside(swiftTestsPassing)
	fixture.reply("swift.sleeps", "")
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	started := time.Now()
	ran := fixture.integrateJob(fixture.merged(), environment...)
	took := time.Since(started)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	if !fixture.replied("tests.saw-beside") {
		test.Fatalf("the Go tests ran before swift started, so nothing beside them was stopped:\n%s", ran.errors)
	}
	// Timing assertion: a job that waited out swift takes its 60 s sleep, and this one takes a few seconds, so 45 s
	// leaves a loaded pool room; swift.interrupted and swift.slept say the same without a clock.
	if !fixture.replied("swift.interrupted") || fixture.replied("swift.slept") || took > 45*time.Second {
		test.Errorf("swift was interrupted %t and slept its 60 s %t, and the job took %s, want it interrupted and "+
			"the job well inside its sleep:\n%s", fixture.replied("swift.interrupted"), fixture.replied("swift.slept"),
			took, ran.errors)
	}
	if said := failedStepSaid(test, ran.errors); said != (reportFailedStep{Step: "tests"}) ||
		!fixture.stepFailed(ran, "Tests") || !fixture.stepSkipped(ran, "SwiftTests") {
		test.Errorf("the report says the failed step %+v, want the tests, with Tests Failed and SwiftTests Skipped",
			said)
	}
	if want := integrateJobAccount + "swift-tests stopped after its own "; !strings.Contains(ran.errors, want) ||
		!strings.Contains(ran.errors, ", since the tests step refused\n") {
		test.Errorf("the job doesn't say the Swift tests stopped since the tests step refused:\n%s", ran.errors)
	}
	for _, red := range []string{"swift test ended", "verify step swift-tests refused"} {
		if strings.Contains(ran.errors, red) {
			test.Errorf("the job says %q of Swift tests it stopped:\n%s", red, ran.errors)
		}
	}
}

// A red Go test leaves the documentation running beside it uninterrupted, since interrupting its go would leave the
// generator running past the job: the job waits for the stand-in's 3 s to end on their own, and says it ended, its
// result unread.
func TestARedGoTestWaitsForTheDocumentationBesideIt(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.documented()
	goStandIn := filepath.Join(filepath.Dir(fixture.log), "go")
	own := goStandIn + ".fixture"
	if renameError := os.Rename(goStandIn, own); renameError != nil {
		test.Fatal(renameError)
	}
	if writeError := executable_testing.WriteFile(goStandIn, []byte(strings.Replace(besideDocumentationStandIn,
		besideShellOwn, shellQuoted(own), 1)), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged(), fixture.awaitedBeforeTheTests("documentation.started"))
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	if !fixture.replied("tests.saw-beside") {
		test.Fatalf("the Go tests ran before the documentation started, so nothing beside them was left:\n%s",
			ran.errors)
	}
	// Read as the job returns: a job that ended without waiting leaves the stand-in still asleep.
	if fixture.replied("documentation.interrupted") || !fixture.replied("documentation.ended") {
		test.Errorf("the documentation was interrupted %t and ended on its own %t, want it never interrupted and "+
			"waited for:\n%s", fixture.replied("documentation.interrupted"), fixture.replied("documentation.ended"),
			ran.errors)
	}
	if said := failedStepSaid(test, ran.errors); said != (reportFailedStep{Step: "tests"}) {
		test.Errorf("the report says the failed step %+v, want the tests", said)
	}
	if want := integrateJobAccount + "documentation ended beside after its own "; !strings.Contains(ran.errors,
		want) || !strings.Contains(ran.errors, ", and its result goes unread, since the tests step refused\n") {
		test.Errorf("the job doesn't say the documentation ended, its result unread since the tests step "+
			"refused:\n%s", ran.errors)
	}
}

// A red Swift run beside green Go tests refuses at its own step, after the tests passed, failing the checks, and the
// log says swift's lines in that step, where they would have been said had it run there.
func TestARedSwiftRunBesideGreenGoTestsRefusesAtItsStep(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withSwiftTests(true, swiftTestsFailing)
	fixture.reply("swift.exit", "1")
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	if said := failedStepSaid(test, ran.errors); said != (reportFailedStep{Step: "checks"}) ||
		!fixture.stepPassed(ran, "Tests") || !fixture.stepFailed(ran, "SwiftTests") {
		test.Errorf("the report says the failed step %+v, want the checks alone, with Tests Passed and SwiftTests "+
			"Failed", said)
	}
	previous := -1
	for _, said := range []string{integrateJobAccount + "start tests", integrateJobAccount + "start swift-tests",
		"steward: swift test ended (exit status 1) after", `its first failing test "a planted failure"`,
		"✘ Test run with 1240 tests in 110 suites failed", "steward: verify step swift-tests refused in "} {
		place := strings.Index(ran.errors, said)
		if place <= previous {
			test.Fatalf("the job's log doesn't say %q after what it said before it, at %d after %d:\n%s", said,
				place, previous, ran.errors)
		}
		previous = place
	}
}

// A second job whose inputs are the first's replays the Swift tests and the documentation beside its steps, as each did
// at its own step: swift and the documentation's go run once over the two jobs, and each step says it replayed.
func TestTheChecksBesideStillReplay(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.documented()
	kept := filepath.Join(test.TempDir(), "kept")
	environment := append(fixture.withSwiftTests(true, swiftTestsPassing), keptSettings(kept)...)
	if first := fixture.integrateJob(fixture.merged(), environment...); first.exit != 0 {
		test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
	}
	fixture.landedMain()
	worktree := fixture.worktree("a")
	writeFixtureFile(test, filepath.Join(worktree, "alpha", "alpha_test.go"),
		"package alpha\n\nimport \"testing\"\n\nfunc TestAlphaChanged(test *testing.T) {}\n")
	fixture.git(worktree, "add", ".")
	fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a test outside what the checks beside read"))
	second := fixture.integrateJob(fixture.merged(), environment...)
	if second.exit != 0 {
		test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
	}
	if calls, checks := fixture.swiftTestsCalls(), fixture.documentationChecks(); calls != 1 || checks != 1 {
		test.Errorf("swift ran %d times and the documentation check %d over the two jobs, want once each:\n%s",
			calls, checks, second.errors)
	}
	for _, name := range besideCheckNames {
		step := second.errors[max(strings.Index(second.errors, integrateJobAccount+"start "+name), 0):]
		step = step[:max(strings.Index(step, integrateJobMarker+"step "+name+" "), 0)]
		if !strings.Contains(step, integrateJobAccount+"skipped "+name+": replayed") {
			test.Errorf("the %s step doesn't say it replayed:\n%s", name, second.errors)
		}
	}
}

// A fill and a proof start nothing beside their steps, since each leaves the documentation and the Swift tests out
// (goVerdictsOnly): swift never runs, nor the documentation's go, and neither says it ran beside or stopped.
func TestAFillAndAProofStartNothingBeside(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.documented()
	environment := fixture.withSwiftTests(true, swiftTestsPassing)
	merge := fixture.merged()
	candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
	proved := fixture.runJob([]string{"--proof", merge, "--task", fixtureTask},
		append(environment, integrateJobCommitVariable+"="+candidate)...)
	fixture.git(fixture.repository, "update-ref", "refs/heads/main", merge)
	fixture.historyHolds(merge)
	filled := fixture.fill(environment...)
	for name, ran := range map[string]integrateJobRan{"proof": proved, "fill": filled} {
		if ran.exit != 0 {
			test.Fatalf("the %s exited %d:\n%s", name, ran.exit, ran.errors)
		}
		for _, check := range besideCheckNames {
			for _, said := range []string{check + " ran beside", check + " stopped", check + " ended beside"} {
				if strings.Contains(ran.errors, integrateJobAccount+said) {
					test.Errorf("the %s says %q:\n%s", name, said, ran.errors)
				}
			}
		}
	}
	if calls, checks := fixture.swiftTestsCalls(), fixture.documentationChecks(); calls != 0 || checks != 0 {
		test.Errorf("swift ran %d times and the documentation check %d over a proof and a fill, want neither", calls,
			checks)
	}
}
