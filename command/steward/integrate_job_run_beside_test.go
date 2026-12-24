//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/steward-go/source/report"
)

// The tests of the checks that run beside the job's steps (#51pncv9): the documentation starts as the tests step
// starts, runs beside the Go tests, and is collected at its own step, the Swift package's tests start and are collected
// at their own step, after the Go tests, and the types for Linux start as go vet does, run beside the checks before the
// tests, and are collected just before them.

// besideTheTests are the checks of besideCheckNames that start at the tests step or after it.
var besideTheTests = []string{"documentation", "swift-tests"}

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

// withMarkingSwift gives the fixture the Swift package and swift of withSwiftTests, answering reply, but swift stands
// in as the marking swift (swiftStandInMarking): it also writes `swift.started` once it runs, and
// `swift.before-tests-ended` when the tests had not yet written `tests.ended` (testsEndedShellForm). With
// `swift.sleeps` it waits 60 s first, writing `swift.interrupted` and ending when it is interrupted, and `swift.slept`
// when it waited the whole of it. It returns the environment every job of the test adds.
func (fixture *integrateJobFixture) withMarkingSwift(reply string) []string {
	fixture.test.Helper()
	return append(release.WithoutVariable(fixture.withSwiftTests(true, reply), swiftStandInVariable),
		swiftStandInSetting(swiftStandInMarking))
}

// testsEndedShellForm stands in for bash ahead of the fixture's own, whose path replaces besideShellOwn: when the
// script it is handed is the tests', neither the measurement's nor the build's, it waits up to 5 s for the stand-in
// swift's `swift.started`, writing `tests.saw-swift` when it came, then runs the script and writes `tests.ended` once
// it returns, ending with its code.
const testsEndedShellForm = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
staged="$replies/beside-stdin.$$"
cat > "$staged"
if grep -q '` + performanceMarker + `' "$staged" || grep -qxF '` + macBoxBuildOnlySetting + `' "$staged"; then
  exec besideShellOwn "$@" < "$staged"
fi
waited=0
while [ ! -e "$replies/swift.started" ] && [ "$waited" -lt 100 ]; do sleep 0.05; waited=$((waited + 1)); done
[ -e "$replies/swift.started" ] && touch "$replies/tests.saw-swift"
besideShellOwn "$@" < "$staged"
code=$?
touch "$replies/tests.ended"
exit "$code"
`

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

// The Swift tests start only after the Go tests end, at their own step, since beside them the Go tests went red
// (J-q8kt0sg): the stand-in tests wait 5 s for swift and never see it start, and swift, once it starts, finds them
// ended. Its step says it ran in its step, never beside.
func TestTheSwiftTestsStartOnlyAfterTheGoTestsEnd(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withMarkingSwift(swiftTestsPassing)
	shell := filepath.Join(test.TempDir(), "shell")
	own := shellQuoted(environmentValue(fixture.environment, integrateJobShellVariable))
	if writeError := executable_testing.WriteFile(shell, []byte(strings.Replace(testsEndedShellForm, besideShellOwn,
		own, 2)), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	ran := fixture.integrateJob(fixture.merged(), append(environment, integrateJobShellVariable+"="+shell)...)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if fixture.swiftTestsCalls() == 0 || !fixture.replied("tests.ended") {
		test.Fatalf("swift ran %d times and the Go tests ended %t, want both:\n%s", fixture.swiftTestsCalls(),
			fixture.replied("tests.ended"), ran.errors)
	}
	if fixture.replied("tests.saw-swift") || fixture.replied("swift.before-tests-ended") {
		test.Errorf("the Go tests saw swift start %t, and swift started before they ended %t, want neither:\n%s",
			fixture.replied("tests.saw-swift"), fixture.replied("swift.before-tests-ended"), ran.errors)
	}
	started := strings.Index(ran.errors, integrateJobAccount+"start swift-tests")
	if tests := strings.Index(ran.errors, integrateJobAccount+"start tests"); tests < 0 || started < tests {
		test.Errorf("the swift-tests step doesn't come after the tests step:\n%s", ran.errors)
	}
	if step := ran.errors[max(started, 0):]; !strings.Contains(step, integrateJobAccount+"swift-tests ran in its "+
		"step from ") || strings.Contains(ran.errors, integrateJobAccount+"swift-tests ran beside") {
		test.Errorf("the swift-tests step doesn't say it ran in its step, never beside:\n%s", ran.errors)
	}
}

// A red Go test ends the job before the Swift tests' step, so swift never starts: the stand-in, which would sleep 60
// s, is never called, so the job can't have waited for it, its red the tests', SwiftTests Skipped.
func TestARedGoTestLeavesTheSwiftTestsUnstarted(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withMarkingSwift(swiftTestsPassing)
	fixture.reply("swift.sleeps", "")
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	// The stand-in counts its call as it starts, so a job that waited for swift is one whose count says it ran.
	if calls := fixture.swiftTestsCalls(); calls != 0 || fixture.replied("swift.started") {
		test.Errorf("swift ran %d times after a red Go test, want it never run:\n%s", calls, ran.errors)
	}
	if said := failedStepSaid(test, ran.errors); said != (reportFailedStep{Step: "tests"}) ||
		!fixture.stepFailed(ran, "Tests") || !fixture.stepSkipped(ran, "SwiftTests") {
		test.Errorf("the report says the failed step %+v, want the tests, with Tests Failed and SwiftTests Skipped",
			said)
	}
	for _, said := range []string{"swift-tests ran", "swift-tests stopped", "swift-tests ended beside",
		"swift-tests unread"} {
		if strings.Contains(ran.errors, integrateJobAccount+said) {
			test.Errorf("the job says %q after a red Go test:\n%s", said, ran.errors)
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
	for _, want := range []string{integrateJobAccount + "documentation unread: steward: the documentation is current",
		integrateJobAccount + "documentation unread: exit code 0\n"} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the job doesn't say %q:\n%s", want, ran.errors)
		}
	}
}

// A red Swift run after green Go tests refuses at its own step, failing the checks' Swift tests, and the log says
// swift's lines in that step.
func TestARedSwiftRunAfterGreenGoTestsRefusesAtItsStep(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	environment := fixture.withMarkingSwift(swiftTestsFailing)
	fixture.reply("swift.exit", "1")
	ran := fixture.integrateJob(fixture.merged(), environment...)
	if ran.exit != 1 || ran.integrated != "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 1 and no landing:\n%s", ran.exit,
			ran.lastLine, ran.errors)
	}
	if said := failedStepSaid(test, ran.errors); said != (reportFailedStep{Step: "checks", Check: "swiftTests"}) ||
		!fixture.stepPassed(ran, "Tests") || !fixture.stepFailed(ran, "SwiftTests") {
		test.Errorf("the report says the failed step %+v, want the checks' swiftTests, with Tests Passed and "+
			"SwiftTests Failed", said)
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

// A second job whose inputs are the first's replays the documentation beside its steps and the Swift tests at their
// own: swift and the documentation's go run once over the two jobs, and each step says it replayed.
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
	for _, name := range besideTheTests {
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
	proved := fixture.runJob(nil, append(
		fixture.judging(report.RunReasonPreview, merge),
		append(environment, integrateJobCommitVariable+"="+candidate)...,
	)...)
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

// A check before the tests that refuses ends the job with nothing started beside the tests (#1j7qd09): a
// red vet, before a Swift package whose stand-in swift would sleep 60 s and a generator to document, never runs swift
// or the documentation, and the job never says either ran, stopped or ended beside.
func TestARefusalBeforeTheTestsStartsNothingBeside(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.documented()
	environment := fixture.withMarkingSwift(swiftTestsPassing)
	fixture.reply("swift.sleeps", "")
	ran := fixture.integrateJob(fixture.merged(), append(environment, "INTEGRATE_JOB_GO_FAILS= vet ")...)
	if ran.exit != 1 || !fixture.stepFailed(ran, "Vet") {
		test.Fatalf("the integrate job exited %d, want 1 with Vet Failed:\n%s", ran.exit, ran.errors)
	}
	// A stand-in counts its call as it starts, so a job that waited for either is one whose count says it ran.
	if calls, checks := fixture.swiftTestsCalls(), fixture.documentationChecks(); calls != 0 || checks != 0 ||
		fixture.replied("swift.started") {
		test.Errorf("swift ran %d times and the documentation check %d after vet refused, want neither:\n%s", calls,
			checks, ran.errors)
	}
	for _, check := range besideTheTests {
		for _, said := range []string{check + " ran beside", check + " stopped", check + " ended beside"} {
			if strings.Contains(ran.errors, integrateJobAccount+said) {
				test.Errorf("the job says %q after vet refused:\n%s", said, ran.errors)
			}
		}
	}
}

// besideCountsShellForm stands in for bash ahead of the fixture's own, whose path replaces besideShellOwn: when the
// script it is handed is the tests', it writes `tests.started`, waits up to 30 s for the stand-in documentation's
// `documentation.counted`, writing `tests.missed-beside` when it never came, then appends the tests' own counts line,
// `7 2 1`, to the runner's counts file, whose path replaces besideCountsFile, as the tests' go processes would, and
// hands the script on. Before that it waits as long for the documentation's notes folder to go, writing
// `documentation.notes-stayed` when it doesn't, and then writes `scratch.changed` when the job's scratch, whose path
// replaces besideScratch, gained or lost anything since `tests.started`.
const besideCountsShellForm = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
staged="$replies/beside-stdin.$$"
cat > "$staged"
if ! grep -q '` + performanceMarker + `' "$staged" && ! grep -qxF '` + macBoxBuildOnlySetting + `' "$staged"; then
  touch "$replies/tests.started"
  waited=0
  while [ ! -e "$replies/documentation.counted" ] && [ "$waited" -lt 600 ]; do
    sleep 0.05; waited=$((waited + 1))
  done
  [ -e "$replies/documentation.counted" ] || touch "$replies/tests.missed-beside"
  notes=$(sed 's/.* //' "$replies/documentation.program")
  waited=0
  while [ -e "$notes" ] && [ "$waited" -lt 600 ]; do sleep 0.05; waited=$((waited + 1)); done
  [ ! -e "$notes" ] || touch "$replies/documentation.notes-stayed"
  [ -z "$(find besideScratch -maxdepth 0 -newer "$replies/tests.started")" ] || touch "$replies/scratch.changed"
  echo '7 2 1' >> besideCountsFile
fi
exec besideShellOwn "$@" < "$staged"
`

// besideCountsGoForm stands in for go ahead of the fixture's own, whose path replaces besideShellOwn: a `go run`, the
// documentation's, waits up to 30 s for the tests' `tests.started`, then appends `100 100 100` to the counts file in
// the notes folder its `GOCACHEPROG` names last, as the runner's verdict-cache program would for its go processes,
// keeps that program in `documentation.program` and writes `documentation.counted`. Every call is then the fixture's
// go's.
const besideCountsGoForm = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
if [ "$1" = run ]; then
  waited=0
  while [ ! -e "$replies/tests.started" ] && [ "$waited" -lt 600 ]; do sleep 0.05; waited=$((waited + 1)); done
  printf '%s\n' "$GOCACHEPROG" > "$replies/documentation.program"
  echo '100 100 100' >> "${GOCACHEPROG##* }/` + loomCountsName + `"
  touch "$replies/documentation.counted"
fi
exec besideShellOwn "$@"
`

// besideCountsFile is where besideCountsShellForm names the runner's counts file.
const besideCountsFile = "besideCountsFile"

// besideScratch is where besideCountsShellForm names the job's scratch.
const besideScratch = "besideScratch"

// The documentation's go processes, beside the tests and on the runner's verdict-cache program, count their cache gets
// in a notes folder of their own, so the tests' verdicts line says the tests' gets alone: the stand-in documentation
// counts 100 of each while the tests run, and the line says the tests' 7, 2 and 1. Its program keeps the runner's
// snapshot and owned folder, so it reads the cache the tests read.
//
// And the documentation ending beside the tests, its notes folder removed, leaves the job's scratch as it was. That
// folder holds the tests' temporary directory, and were both to change during a cohere run, the run would keep no
// record, and a test that waits for it to replay would be red (#d8er4m1).
func TestAGoProcessBesideTheTestsAddsNothingToTheirCounts(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.documented()
	kept := filepath.Join(test.TempDir(), "kept")
	gocache := filepath.Join(kept, "gocache")
	notes := test.TempDir()
	counts := filepath.Join(notes, loomCountsName)
	program := "/usr/local/sbin/loom-job-runner verdict-cache /snapshots/main --owned " + gocache
	goStandIn := filepath.Join(filepath.Dir(fixture.log), "go")
	ownGo := goStandIn + ".fixture"
	if renameError := os.Rename(goStandIn, ownGo); renameError != nil {
		test.Fatal(renameError)
	}
	if writeError := executable_testing.WriteFile(goStandIn, []byte(strings.Replace(besideCountsGoForm,
		besideShellOwn, shellQuoted(ownGo), 1)), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	shell := filepath.Join(test.TempDir(), "shell")
	form := strings.Replace(strings.Replace(besideCountsShellForm, besideShellOwn,
		shellQuoted(environmentValue(fixture.environment, integrateJobShellVariable)), 1), besideCountsFile,
		shellQuoted(counts), 1)
	form = strings.Replace(form, besideScratch, shellQuoted(filepath.Join(fixture.home, integrateJobScratch)), 1)
	if writeError := executable_testing.WriteFile(shell, []byte(form), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	ran := fixture.integrateJob(fixture.merged(), append(keptSettings(kept), "GOCACHEPROG="+program+" "+notes,
		integrateJobShellVariable+"="+shell)...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	if !fixture.replied("documentation.counted") || fixture.replied("tests.missed-beside") {
		test.Fatalf("the documentation counted nothing while the tests ran:\n%s", ran.errors)
	}
	if fixture.replied("documentation.notes-stayed") || fixture.replied("scratch.changed") {
		test.Errorf("the documentation's notes folder stayed %t and the job's scratch changed under the tests %t, "+
			"want neither:\n%s", fixture.replied("documentation.notes-stayed"), fixture.replied("scratch.changed"),
			ran.errors)
	}
	want := integrateJobAccount + "verdicts: test-result cache gets: 7 from Loom's snapshot, each one the shared " +
		"folder missed, 2 from the shared folder, 1 from neither"
	if !strings.Contains(ran.errors, want) {
		test.Errorf("the job doesn't say %q, the tests' gets alone:\n%s", want, ran.errors)
	}
	documentationProgram := strings.TrimSpace(string(readMaybeMissing(test, filepath.Join(fixture.replies,
		"documentation.program"))))
	if apart, kept := strings.CutPrefix(documentationProgram, program+" "); !kept || apart == notes {
		test.Errorf("the documentation's go ran on the program %q, want %q over a notes folder of its own",
			documentationProgram, program)
	}
}
