//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
	"golang.org/x/mod/modfile"
)

// The tests of cohere's verify as the steward library runs it (integrate_job_run_steward.go, #1tbvfes): its report,
// what it says of itself, and that every line Loom reads of an integrate job's log is the job's as it was.

// verifySteps are cohere's verify's steps, in the order they run.
var verifySteps = []string{"Preflight", "Copy", "Build", "Vet", "RuleCpu", "Isolation", "SelfCheck", "LinuxTypes",
	"Tests", "Documentation", "SwiftTests", "Measure"}

// integrationSteps are the steps an Integrate or a Preview with a base runs: the library's FirstParent, then
// cohere's verify's own.
var integrationSteps = slices.Concat([]string{steward.FirstParentStepName}, verifySteps)

// readReport reads the report an integrate job framed on its standard output, handed the job's exit, failing the test
// when it doesn't read whole.
func (fixture *integrateJobFixture) readReport(ran integrateJobRan) report.Result {
	fixture.test.Helper()
	return readFramedReport(fixture.test, ran.output, ran.exit)
}

// readFramedReport reads the report framed on log, a job's standard output or its whole log, handed its exit, failing
// the test when it doesn't read whole.
func readFramedReport(test *testing.T, log string, exit int) report.Result {
	test.Helper()
	exited := exit
	result, readLogError := report.ReadLog(strings.NewReader(log), report.ReadOptions{Exit: &exited})
	if readLogError != nil || result.Kind != report.ResultRead {
		test.Fatalf("the report framed on the log doesn't read (%v, %v):\n%s", readLogError, result.Refusal, log)
	}
	return result
}

// stepEnds reads the report an integrate job framed on its standard output, and returns the report's outcome and each
// step's end, in order, failing the test when it doesn't read.
func (fixture *integrateJobFixture) stepEnds(ran integrateJobRan) (report.Outcome, []report.StepEnded) {
	fixture.test.Helper()
	result := fixture.readReport(ran)
	ends := []report.StepEnded{}
	for _, object := range result.Objects {
		if ended, isEnded := object.Object.(report.StepEnded); isEnded {
			ends = append(ends, ended)
		}
	}
	return result.Outcome, ends
}

// stepNames are the names of ends, in order.
func stepNames(ends []report.StepEnded) []string {
	names := make([]string, 0, len(ends))
	for _, ended := range ends {
		names = append(names, ended.Name)
	}
	return names
}

// stepEnd is the end the report an integrate job framed on its standard output says of its step named name, failing
// the test when it says none.
func (fixture *integrateJobFixture) stepEnd(ran integrateJobRan, name string) report.StepEnded {
	fixture.test.Helper()
	_, ends := fixture.stepEnds(ran)
	for _, ended := range ends {
		if ended.Name == name {
			return ended
		}
	}
	fixture.test.Fatalf("the report says no end of a %s step, only of %q", name, stepNames(ends))
	return report.StepEnded{}
}

// stepFailed, stepPassed and stepSkipped report whether the report an integrate job framed on its standard output ends
// its step named name Failed, Passed or Skipped.
func (fixture *integrateJobFixture) stepFailed(ran integrateJobRan, name string) bool {
	fixture.test.Helper()
	return fixture.stepEnd(ran, name).Outcome == report.StepFailed
}

func (fixture *integrateJobFixture) stepPassed(ran integrateJobRan, name string) bool {
	fixture.test.Helper()
	return fixture.stepEnd(ran, name).Outcome == report.StepPassed
}

func (fixture *integrateJobFixture) stepSkipped(ran integrateJobRan, name string) bool {
	fixture.test.Helper()
	return fixture.stepEnd(ran, name).Outcome == report.StepSkipped
}

// endReason is what ended says of why it ended as it did, empty when it says nothing.
func endReason(ended report.StepEnded) string {
	if ended.Reason == nil {
		return ""
	}
	return *ended.Reason
}

// ranSteps are the names of the steps the report an integrate job framed says ran, in order: each that ended other
// than Skipped.
func (fixture *integrateJobFixture) ranSteps(ran integrateJobRan) []string {
	fixture.test.Helper()
	_, ends := fixture.stepEnds(ran)
	names := []string{}
	for _, ended := range ends {
		if ended.Outcome != report.StepSkipped {
			names = append(names, ended.Name)
		}
	}
	return names
}

// refusedInLine is a refused step's line on the error stream after `steward: verify step `, its name and its seconds.
var refusedInLine = regexp.MustCompile(`^[a-z-]+ refused in [0-9]+\.[0-9]s$`)

// droppedLine reports whether line is one an integrate job's log no longer holds, since the report it frames says
// each (#tp6rjn3): a red's failed step and a step skipped and why, under the marker or the account's word, any step
// line under the account's word, and a passed step's line on the error stream. The step lines Loom's job page builds
// its timeline from (JobSteps.ts) are kept under the marker until the page reads the report in their place: each
// step's seconds, `step total`, a box's timed part, `step box <part> <seconds>`, and a refused step's `steward: verify
// step <name> refused in <seconds>` on the error stream.
func droppedLine(line string) bool {
	if rest, found := strings.CutPrefix(line, "steward: verify step "); found {
		return !refusedInLine.MatchString(rest)
	}
	for _, opening := range []string{integrateJobMarker, integrateJobAccount} {
		rest, found := strings.CutPrefix(line, opening)
		if !found {
			continue
		}
		if strings.HasPrefix(rest, "failed step ") || (opening == integrateJobAccount && strings.HasPrefix(rest,
			"step ")) {
			return true
		}
		if name, _, skipped := strings.Cut(rest, " skipped: "); skipped && !strings.Contains(name, " ") {
			return true
		}
	}
	return false
}

// noDroppedLines fails the test when log, a job's error stream or its whole log, holds a line droppedLine names.
func noDroppedLines(test *testing.T, log string) {
	test.Helper()
	for line := range strings.SplitSeq(log, "\n") {
		if droppedLine(line) {
			test.Errorf("the job's log holds a line its report says instead: %q", line)
		}
	}
}

// noReportFrames fails the test when errors, a job's error stream, holds a line of the report framed, which the
// library frames on standard output alone.
func noReportFrames(test *testing.T, errors string) {
	test.Helper()
	if strings.Contains(errors, reportFrameWord) {
		test.Errorf("the integrate job framed its report on its error stream:\n%s", errors)
	}
}

// A passing integrate job frames its report on standard output (#tp6rjn3), where it reads Passed, its steps in order
// and each Passed, the measurement among them, while the landing's lines, after every frame, still read as Loom's
// finisher reads them, and its error stream holds no frame.
func TestAPassingIntegrateJobFramesItsReport(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	noReportFrames(test, ran.errors)
	fixture.checkMergesOwnTree(merge, readLanding(test, ran.output))
	outcome, ends := fixture.stepEnds(ran)
	if outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), integrationSteps) {
		test.Fatalf(
			"the report reads %s with the steps %q, want Passed with %q",
			outcome,
			stepNames(ends),
			integrationSteps,
		)
	}
	for _, ended := range ends {
		if ended.Outcome != report.StepPassed {
			test.Errorf("the report's %s step ended %s, want Passed", ended.Name, ended.Outcome)
		}
	}
}

// A fill's report has its Measure step Skipped, saying a fill measures nothing, and the checks a fill leaves out
// Skipped saying why, the isolation and the integration's own, and still reads Passed, every other step Passed, while
// its log says none of those skips in a line of its own, and the fill's one line of its own is still its last, `filled
// <tree>`.
func TestAFillsReportSkipsItsMeasurement(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	tip := fixture.landedMain()
	ran := fixture.fill()
	if ran.exit != 0 {
		test.Fatalf("the fill exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if tree := fixture.git(fixture.repository, "rev-parse", tip+"^{tree}"); ran.lastLine != "filled "+tree {
		test.Errorf("the fill's last line is %q, want %q", ran.lastLine, "filled "+tree)
	}
	noReportFrames(test, ran.errors)
	noDroppedLines(test, ran.errors)
	// A Warm judges no change, so the library runs no FirstParent before verify's own steps.
	outcome, ends := fixture.stepEnds(ran)
	if outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want Passed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		want, reason := report.StepPassed, ""
		switch ended.Name {
		case "Measure":
			// The library skips a Warm's measurement itself, before the step runs, and gives no reason.
			want, reason = report.StepSkipped, ""
		case "Isolation":
			want, reason = report.StepSkipped, fillIsolatesNothing
		case "LinuxTypes", "SelfCheck", "Documentation", "SwiftTests":
			want, reason = report.StepSkipped, goVerdictsOnly
		}
		if ended.Outcome != want || endReason(ended) != reason {
			test.Errorf("the report's %s step ended %s, saying %q, want %s, saying %q", ended.Name, ended.Outcome,
				endReason(ended), want, reason)
		}
	}
}

// A job whose tests fail exits 1, and its report, framed on standard output alone, says what it did (#tp6rjn3): it
// reads Failed, the tests Failed and the checks after them and the measurement Skipped. Its log says no failed step
// or passed step's line on the error stream, which the report says instead, and still says the account's start of
// each step that ran, its report line and its refusal, and the lines Loom's job page builds its timeline from: each
// step's seconds under the marker, the tests' among them, the job's total, and the tests' refusal on the error
// stream, its one step line there. The pool token it took is given back, its holder's line removed, before the job
// ends.
func TestAnIntegrateJobWhoseTestsFailSaysWhatItDid(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 {
		test.Fatalf("the integrate job exited %d, want 1:\n%s", ran.exit, ran.errors)
	}
	noReportFrames(test, ran.errors)
	noDroppedLines(test, ran.errors)
	started := []string{}
	for line := range strings.SplitSeq(ran.errors, "\n") {
		if name, found := strings.CutPrefix(line, integrateJobAccount+"start "); found {
			started = append(started, name)
		}
	}
	if want := []string{"preflight", "copy", "build", "vet", "rule-cpu", "isolation", "self-check",
		"linux-types", "tests"}; !slices.Equal(started, want) {
		test.Errorf("the job's account starts the steps %q, want %q:\n%s", started, want, ran.errors)
	}
	stepLines := []string{}
	for line := range strings.SplitSeq(ran.errors, "\n") {
		if name, found := strings.CutPrefix(line, "steward: verify step "); found {
			stepLines = append(stepLines, name)
		}
	}
	if len(stepLines) != 1 || !refusedInLine.MatchString(stepLines[0]) ||
		!strings.HasPrefix(stepLines[0], "tests refused in ") {
		test.Errorf("the job's step lines on the error stream are %q, want the tests' refusal alone:\n%s", stepLines,
			ran.errors)
	}
	for _, want := range []string{
		integrateJobMarker + "step preflight ",
		integrateJobMarker + "step copy ",
		integrateJobMarker + "step build ",
		integrateJobMarker + "step tests ",
		integrateJobMarker + "step total ",
		integrateJobMarker + "report ",
		"steward: verify refused after ",
	} {
		if !strings.Contains(ran.errors, "\n"+want) {
			test.Errorf("the job's log lacks a line opening %q:\n%s", want, ran.errors)
		}
	}
	if strings.Contains(ran.output, integrateJobMarker) {
		test.Errorf("a red job printed a landing's line:\n%s", ran.output)
	}
	outcome, ends := fixture.stepEnds(ran)
	if outcome != report.OutcomeFailed || !slices.Equal(stepNames(ends), integrationSteps) {
		test.Fatalf(
			"the report reads %s with the steps %q, want Failed with %q",
			outcome,
			stepNames(ends),
			integrationSteps,
		)
	}
	for _, ended := range ends {
		want := map[string]report.StepOutcome{"Tests": report.StepFailed, "Documentation": report.StepSkipped,
			"SwiftTests": report.StepSkipped, "Measure": report.StepSkipped}[ended.Name]
		if want == "" {
			want = report.StepPassed
		}
		if ended.Outcome != want {
			test.Errorf("the report's %s step ended %s, want %s", ended.Name, ended.Outcome, want)
		}
	}
	fixture.checkTokenGivenBack()
}

// pool is the pool directory the fixture's jobs take their tokens in, under the private pool's home its environment
// names, failing the test when it names none.
func (fixture *integrateJobFixture) pool() string {
	fixture.test.Helper()
	home := ""
	for _, variable := range fixture.environment {
		if value, found := strings.CutPrefix(variable, homeVariable+"="); found {
			home = value
		}
	}
	if home == "" {
		fixture.test.Fatalf("the fixture's environment names no %s, so its pool can't be found", homeVariable)
	}
	return filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots")
}

// checkTokenGivenBack fails the test when the fixture's pool still names a holder: a token's holder line is removed
// only by its release, and a job that exits holding one leaves it behind.
func (fixture *integrateJobFixture) checkTokenGivenBack() {
	fixture.test.Helper()
	held, globError := filepath.Glob(filepath.Join(fixture.pool(), "slot-*.holder"))
	if globError != nil || len(held) > 0 {
		fixture.test.Errorf("the job's pool still names a holder, or couldn't be read (%v): %q", globError, held)
	}
}

// outsideTheRunner is environment with no STEWARD_ variable, which a runner hands a steward, and which the library
// reads strictly before any command, so a test run inside such a runner doesn't hand them to its own.
func outsideTheRunner(environment []string) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, "STEWARD_")
	})
}

// steward describe says what cohere checks and needs: verify's steps in order, after the library's own FirstParent,
// then release's four (release.go), no generator, and the Go of cohere's go.mod, and its report holds the same
// declaration.
func TestStewardDescribeSaysCoheresVerifyAndRelease(test *testing.T) {
	test.Parallel()
	reported := filepath.Join(test.TempDir(), "describe.jsonl")
	describing := exec.Command(cohereDevBinary(test), "describe", "--report", reported)
	describing.Dir = test.TempDir()
	describing.Env = outsideTheRunner(outsideThePool(os.Environ()))
	output, runError := describing.CombinedOutput()
	if runError != nil {
		test.Fatalf("steward describe failed: %v\n%s", runError, output)
	}
	said := string(output)
	if !strings.HasPrefix(said, "cohere holds verify, release, describe, explain.\n") {
		test.Errorf("steward describe doesn't open naming what cohere holds:\n%s", said)
	}
	at := strings.Index(said, "verify runs, in order:\n")
	for _, step := range integrationSteps {
		found := strings.Index(said[max(at, 0):], " "+step+" ")
		if at < 0 || found < 0 {
			test.Fatalf("steward describe doesn't say verify's %s step after the ones before it:\n%s", step, said)
		}
		at += found + len(step)
	}
	goMod, readError := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if readError != nil {
		test.Fatal(readError)
	}
	parsed, parseError := modfile.ParseLax("go.mod", goMod, nil)
	if parseError != nil || parsed.Go == nil {
		test.Fatalf("cohere's go.mod names no Go: %v", parseError)
	}
	if want := "  go " + parsed.Go.Version + "\n"; !strings.Contains(said, want) {
		test.Errorf("steward describe doesn't say the Go cohere's go.mod names, %q:\n%s", want, said)
	}
	contents, reportError := os.ReadFile(reported)
	if reportError != nil {
		test.Fatal(reportError)
	}
	exit := 0
	result, readFileError := report.ReadFile(bytes.NewReader(contents), report.ReadOptions{Exit: &exit})
	if readFileError != nil || result.Kind != report.ResultRead || result.Outcome != report.OutcomePassed {
		test.Fatalf("describe's report doesn't read Passed (%v, %v):\n%s", readFileError, result.Refusal, contents)
	}
	declared := []string{}
	generators := []string{}
	for _, object := range result.Objects {
		if declaration, isDeclaration := object.Object.(report.Declaration); isDeclaration {
			for _, command := range declaration.Commands {
				for _, step := range command.Steps {
					declared = append(declared, step.Name)
				}
			}
			for _, generator := range declaration.Generators {
				generators = append(generators, generator.Name)
			}
		}
	}
	want := slices.Concat(integrationSteps, []string{
		steward.FirstParentStepName, releaseStepVersion, releaseStepSwift, releaseStepPlatforms, releaseStepAssemble,
		releaseStepSwiftContract,
	})
	if !slices.Equal(declared, want) {
		test.Errorf("describe's report declares the steps %q, want %q", declared, want)
	}
	// cohere declares no generator, so verify holds no Generated step (#x9j5htd).
	if len(generators) > 0 {
		test.Errorf("describe's report declares the generators %q, want none", generators)
	}
}

// outsideAnyJob is the process's environment with no runner's STEWARD_ variable, no pool of its own, no job's history,
// and home as its `HOME`, for a verify that must run nothing of a job.
func outsideAnyJob(home string) []string {
	return append(slices.DeleteFunc(outsideTheRunner(outsideThePool(os.Environ())), func(variable string) bool {
		return strings.HasPrefix(variable, integrateJobHistoryVariable+"=") || strings.HasPrefix(variable, "HOME=")
	}), "HOME="+home)
}

// steward verify --help says what verify takes and the steps it runs, and runs nothing: it needs none of a job's
// history, and finds no git, says nothing of a job and writes no report.
func TestStewardVerifyHelpRunsNothing(test *testing.T) {
	test.Parallel()
	home := scratchHome(test)
	help := exec.Command(cohereDevBinary(test), "verify", "--help")
	help.Dir = test.TempDir()
	help.Env = outsideAnyJob(home)
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	help.Stdout, help.Stderr = &output, &errorOutput
	if runError := help.Run(); runError != nil {
		var exited *exec.ExitError
		if !errors.As(runError, &exited) {
			test.Fatal(runError)
		}
		test.Fatalf("steward verify --help exited %d:\n%s%s", exited.ExitCode(), output.String(), errorOutput.String())
	}
	for _, want := range []string{"Steps, in order:\n", " SelfCheck ", "--task <value>", "--message <value>"} {
		if !strings.Contains(output.String(), want) {
			test.Errorf("steward verify --help doesn't say %q:\n%s", want, output.String())
		}
	}
	if errorOutput.Len() > 0 || strings.Contains(output.String(), integrateJobMarker) ||
		strings.Contains(output.String(), integrateJobAccount) {
		test.Errorf("steward verify --help said something of a job:\n%s%s", output.String(), errorOutput.String())
	}
	if _, statError := os.Stat(filepath.Join(home, integrateJobScratch)); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("steward verify --help made the job's scratch, or it couldn't be read: %v", statError)
	}
}

// steward verify takes --help only as its one argument (#dpv4qx5). `--message --help` is a message, which verify's
// parser reads and refuses on a Local run, which integrates nothing, never help and never a run of the steps on no
// job, and a --help beside any other argument is refused, saying it stands alone. Each exits 2, prints no help and
// copies nothing.
func TestStewardVerifyTakesHelpOnlyAlone(test *testing.T) {
	test.Parallel()
	needsMergeAndTask := "verify takes --message for an Integrate alone"
	standsAlone := "verify takes --help only as its one argument"
	for _, row := range []struct {
		arguments []string
		refusal   string
	}{
		{arguments: []string{"--message", "--help"}, refusal: needsMergeAndTask},
		{arguments: []string{"--message=--help"}, refusal: needsMergeAndTask},
		{arguments: []string{"--task", fixtureTask, "--help"}, refusal: standsAlone},
		{arguments: []string{"--help", "--task", fixtureTask}, refusal: standsAlone},
	} {
		test.Run(strings.Join(row.arguments, " "), func(test *testing.T) {
			test.Parallel()
			home := scratchHome(test)
			verify := exec.Command(cohereDevBinary(test), append([]string{"verify"}, row.arguments...)...)
			verify.Dir = test.TempDir()
			verify.Env = outsideAnyJob(home)
			var output bytes.Buffer
			var errorOutput bytes.Buffer
			verify.Stdout, verify.Stderr = &output, &errorOutput
			runError := verify.Run()
			var exited *exec.ExitError
			if !errors.As(runError, &exited) || exited.ExitCode() != 2 {
				test.Fatalf("steward verify %q ended with %v, want exit 2:\n%s%s", row.arguments, runError,
					output.String(), errorOutput.String())
			}
			if !strings.Contains(errorOutput.String(), "steward: "+row.refusal) {
				test.Errorf("steward verify %q doesn't refuse saying %q:\n%s", row.arguments, row.refusal,
					errorOutput.String())
			}
			if strings.Contains(output.String(), "Steps, in order:") ||
				strings.Contains(errorOutput.String(), "panic") {
				test.Errorf("steward verify %q said help or panicked:\n%s%s", row.arguments, output.String(),
					errorOutput.String())
			}
			_, statError := os.Stat(filepath.Join(home, integrateJobScratch))
			if !errors.Is(statError, os.ErrNotExist) {
				test.Errorf("steward verify %q made the job's scratch, or it couldn't be read: %v", row.arguments,
					statError)
			}
		})
	}
}

// An integrate job handed the library's --step, which runs only the steps it names and skips the rest, is refused by
// cohere's own parser, as every flag verify doesn't take is, before anything is copied (#38xq1ba). The library refuses
// a landing on such a run, but cohere prints its landing's lines itself once the library returns 0, so that refusal
// never covers them, and the parser is what keeps a run of some of the steps from landing. `--step Tests` and
// `--step=Tests` each exit 2 saying the flag is none verify takes, with no scratch made, no script run and no
// landing's lines.
func TestAnIntegrateJobRefusesTheLibrarysStepFlag(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		arguments []string
		refused   string
	}{
		{arguments: []string{"--step", "Tests"}, refused: `"--step"`},
		{arguments: []string{"--step=Tests"}, refused: `"--step=Tests"`},
	} {
		test.Run(strings.Join(row.arguments, " "), func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			ran := fixture.runJob(append([]string{"--task", fixtureTask}, row.arguments...),
				fixture.judging(report.RunReasonIntegrate, fixture.merged())...)
			if ran.exit != 2 || ran.integrated != "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want 2 and no landing:\n%s%s", ran.exit,
					ran.lastLine, ran.output, ran.errors)
			}
			if said := row.refused + " is none of them\n"; !strings.Contains(ran.errors, "steward: verify takes ") ||
				!strings.Contains(ran.errors, said) {
				test.Errorf("the integrate job doesn't refuse saying %q:\n%s", said, ran.errors)
			}
			if strings.Contains(ran.output, integrateJobMarker) || strings.Contains(ran.errors,
				integrateJobAccount+"start ") {
				test.Errorf("the integrate job ran a step or said a landing's line:\n%s%s", ran.output, ran.errors)
			}
			if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); !errors.Is(statError,
				os.ErrNotExist) {
				test.Errorf("the integrate job copied into its scratch for a --step it refuses (%v)", statError)
			}
			if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
				test.Errorf("an integrate job refused its --step ran %q", calls)
			}
		})
	}
}

// A STEWARD_ variable the tests themselves run under, as a runner hands its steward, never reaches a job the
// integrate-job fixture runs (#dpv4qx5): the library reads each strictly before any step, so a
// STEWARD_PREVIOUS_BASELINE that isn't base64 would refuse every fixture's job, and the fixture's job passes beneath
// one.
//
// Not parallel: it sets the variable in the process's own environment, which the fixture reads.
func TestTheIntegrateJobFixtureHandsItsJobNoStewardVariable(test *testing.T) {
	test.Setenv(steward.VariablePreviousBaseline, "not base64")
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
}

// A measurement that fails on an integration holds nothing back (Kirk's ruling, agreed by Loom on #mqnd074, which
// reverses cohere#779's must): the library writes it a MeasurementFailed finding and ends Measure Skipped saying the
// measurement failed and why, and the job exits 0 with its landing's lines, the merge's own tree, a message saying it
// wasn't measured and why, and `integrated <tree>`, and no performance line, which Loom reads as no record to keep, and
// its report line says no measured. The stand-in for the box's measurement exits 1, as a measurement that couldn't
// run does.
func TestAFailedMeasurementStillIntegrates(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("measure.exit", "1")
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 0 and a landing:\n%s%s", ran.exit,
			ran.lastLine, ran.output, ran.errors)
	}
	reason := "the measure step refused, as its lines say"
	if said := "steward: " + integrateJobBox() + "'s measurement failed: "; !strings.Contains(ran.errors, said) {
		test.Errorf("the integrate job doesn't say %q:\n%s", said, ran.errors)
	}
	tree := fixture.git(fixture.repository, "rev-parse", merge+"^{tree}")
	integration := fixture.integrationOf(ran)
	if want := "Not measured: " +
		reason +
		", so this landing carries no record, and a later landing measures."; integration.Tree != tree ||
		!strings.Contains(integration.Message, want) || !strings.HasSuffix(ran.output, "integrated "+tree+"\n") {
		test.Errorf(
			"the report integrates %s with %q, want the merge's %s saying %q, and the last line integrated:\n%s",
			integration.Tree,
			integration.Message,
			tree,
			want,
			ran.output,
		)
	}
	if strings.Contains(ran.output, integrateJobMarker+"performance ") {
		test.Errorf("a landing whose measurement failed says a performance line:\n%s", ran.output)
	}
	if _, keys := readReportLine(test, ran.errors); keys["measured"] != nil {
		test.Errorf("the report line says measured %s of a measurement that failed", keys["measured"])
	}
	result := fixture.readReport(ran)
	ends := []report.StepEnded{}
	findings := []report.Finding{}
	for _, object := range result.Objects {
		switch read := object.Object.(type) {
		case report.StepEnded:
			ends = append(ends, read)
		case report.Finding:
			findings = append(findings, read)
		}
	}
	if result.Outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), integrationSteps) {
		test.Fatalf("the report reads %s with the steps %q, want Passed with %q", result.Outcome, stepNames(ends),
			integrationSteps)
	}
	for _, ended := range ends {
		want, because := report.StepPassed, ""
		if ended.Name == "Measure" {
			want, because = report.StepSkipped, "measurement failed: "+reason
		}
		saidReason := ""
		if ended.Reason != nil {
			saidReason = *ended.Reason
		}
		if ended.Outcome != want || saidReason != because {
			test.Errorf("the report's %s step ended %s, saying %q, want %s, saying %q", ended.Name, ended.Outcome,
				saidReason, want, because)
		}
	}
	if len(findings) != 1 || findings[0].Step != "Measure" || findings[0].Rule != "MeasurementFailed" ||
		findings[0].Message != reason {
		test.Errorf("the report's findings are %+v, want Measure's one MeasurementFailed saying %q", findings, reason)
	}
	fixture.checkTokenGivenBack()
}

// A measurement that made its record and then failed lands as one that made none: the job exits 0 with its landing's
// lines, saying the record couldn't be written, and no performance line, and its report line says no measured, so the
// half made record is dropped rather than landed beside a message that says it wasn't measured. The stand-in for
// Shackler says a load before of NaN, which reads as a figure and makes a record JSON can't write, so the record is
// set, Measured, when the landing's lines refuse it.
func TestAMeasurementWhoseRecordWontRenderLandsWithNoRecord(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	said := shacklerSays([]int64{9900, 9700, 9800})
	if !strings.Contains(said, "load before 0.89 0.91 1.28\n") {
		test.Fatalf("the stand-in for Shackler no longer says the load before this test makes NaN:\n%s", said)
	}
	fixture.reply("measure.run", strings.Replace(said, "load before 0.89 0.91 1.28\n", "load before 0.89 NaN 1.28\n",
		1))
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q, want 0 and a landing:\n%s%s", ran.exit,
			ran.lastLine, ran.output, ran.errors)
	}
	tree := fixture.git(fixture.repository, "rev-parse", merge+"^{tree}")
	integration := fixture.integrationOf(ran)
	want := "Not measured: the measurement's record couldn't be written: rendering the measurement's record: "
	if integration.Tree != tree ||
		!strings.Contains(integration.Message, want) ||
		!strings.HasSuffix(ran.output, "integrated "+tree+"\n") {
		test.Errorf(
			"the report integrates %s with %q, want the merge's %s saying %q, and the last line integrated:\n%s",
			integration.Tree,
			integration.Message,
			tree,
			want,
			ran.output,
		)
	}
	if strings.Contains(ran.output, integrateJobMarker+"performance ") {
		test.Errorf("a landing whose record couldn't be written says a performance line:\n%s", ran.output)
	}
	if _, keys := readReportLine(test, ran.errors); keys["measured"] != nil {
		test.Errorf("the report line says measured %s of a record that couldn't be written", keys["measured"])
	}
	fixture.checkTokenGivenBack()
}

// A job whose checks before the tests refuse gives the pool token they took back before it ends: its report reads
// ChecksBeforeTests Failed and every step after it Skipped, and its pool names no holder.
func TestAJobWhoseChecksBeforeTheTestsRefuseGivesItsTokenBack(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	finding := `{"kind":"finding","path":"command/long.go","line":3,"column":121,"rule":"max-line-length",` +
		`"message":"a line over 120 columns"}`
	ran := fixture.integrateJob(fixture.merged(), "INTEGRATE_JOB_COHERE_FINDING="+finding)
	if ran.exit != 1 {
		test.Fatalf("the integrate job exited %d, want 1:\n%s", ran.exit, ran.errors)
	}
	outcome, ends := fixture.stepEnds(ran)
	if outcome != report.OutcomeFailed || !slices.Equal(stepNames(ends), integrationSteps) {
		test.Fatalf(
			"the report reads %s with the steps %q, want Failed with %q",
			outcome,
			stepNames(ends),
			integrationSteps,
		)
	}
	for _, ended := range ends {
		want := map[string]report.StepOutcome{"SelfCheck": report.StepFailed, "LinuxTypes": report.StepSkipped,
			"Tests": report.StepSkipped, "Documentation": report.StepSkipped, "SwiftTests": report.StepSkipped,
			"Measure": report.StepSkipped}[ended.Name]
		if want == "" {
			want = report.StepPassed
		}
		if ended.Outcome != want {
			test.Errorf("the report's %s step ended %s, want %s", ended.Name, ended.Outcome, want)
		}
	}
	fixture.checkTokenGivenBack()
}

// A step that panics, which the library catches and records Failed, still leaves the pool token given back: the job
// gives back what a step took once the library returns, whatever road the steps ended on.
//
// Not parallel: giving the token back reaches the code that may start the cache's trim, which a parallel test may not
// (TestNoParallelTestReachesThePackageWideStreams).
func TestAStepThatPanicsLeavesTheTokenGivenBack(test *testing.T) {
	job := &integrateJobRun{}
	project := steward.Project{
		Name: "cohere",
		Verify: &steward.Command{Steps: []steward.Step{
			{Name: "Takes", Phase: report.PhaseCheck, Run: func(*steward.Context) error {
				job.token = &steppedToken{}
				return nil
			}},
			{Name: "Panics", Phase: report.PhaseTest, Run: func(*steward.Context) error {
				panic("a step's own bug")
			}},
		}},
	}
	var output bytes.Buffer
	environment := steward.Environment{StandardOutput: &output, StandardError: &output, Variables: map[string]string{},
		WorkingDirectory: test.TempDir(), Now: time.Now}
	reported := filepath.Join(test.TempDir(), "report.jsonl")
	if code := job.runSteps(project, []string{"verify", "--report", reported}, environment); code != 1 {
		test.Fatalf("the steps exited %d, want 1:\n%s", code, output.String())
	}
	if !strings.Contains(output.String(), "the step panicked: a step's own bug") {
		test.Errorf("the library doesn't say the step panicked:\n%s", output.String())
	}
	if job.token == nil || !job.token.released {
		test.Errorf("the token the steps took wasn't given back after a step panicked")
	}
}

// A quiet window the job meets where its checks take their pool token ends it NotNow, and its 75, try again later,
// reaches Loom through the library: the report reads NotNow, the steps before Vet, the first check, Passed, Vet Skipped
// and every step after it, the tests never run, and the pool names no holder.
func TestAnIntegrateJobInAQuietWindowExitsNotNow(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	writeFixtureFile(test, quietPath(fixture.pool()), time.Now().Add(time.Hour).Format(time.RFC3339)+
		"\na test's quiet window\n")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != quietRefusedExitCode {
		test.Fatalf("the integrate job exited %d, want %d:\n%s", ran.exit, quietRefusedExitCode, ran.errors)
	}
	outcome, ends := fixture.stepEnds(ran)
	if outcome != report.OutcomeNotNow || !slices.Equal(stepNames(ends), integrationSteps) {
		test.Fatalf(
			"the report reads %s with the steps %q, want NotNow with %q",
			outcome,
			stepNames(ends),
			integrationSteps,
		)
	}
	for _, ended := range ends {
		want := report.StepSkipped
		if slices.Contains([]string{steward.FirstParentStepName, "Preflight", "Copy", "Build"}, ended.Name) {
			want = report.StepPassed
		}
		if ended.Outcome != want {
			test.Errorf("the report's %s step ended %s, want %s", ended.Name, ended.Outcome, want)
		}
	}
	if calls := string(readMaybeMissing(test, filepath.Join(fixture.replies, "calls"))); strings.Contains(calls,
		"tests") {
		test.Errorf("the tests ran inside a quiet window: the script was called for %q", calls)
	}
	fixture.checkTokenGivenBack()
}

// A step's own code reaches the library as its outcome (verifyOutcome), and the library's exit code as the step's: 0
// passes, the quiet window's 75 is NotNow, 75 again, and any other refusal Fails, 1.
func TestAStepsCodeReachesTheLibraryAsItsOutcome(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		code int
		exit int
	}{
		{code: 0, exit: 0},
		{code: quietRefusedExitCode, exit: quietRefusedExitCode},
		{code: 1, exit: 1},
		{code: 2, exit: 1},
	} {
		project := steward.Project{Name: "cohere", Verify: &steward.Command{Steps: []steward.Step{{Name: "Says",
			Phase: report.PhaseCheck, Run: func(*steward.Context) error { return verifyOutcome("says", row.code) }}}}}
		var output bytes.Buffer
		environment := steward.Environment{StandardOutput: &output, StandardError: &output,
			Variables: map[string]string{}, WorkingDirectory: test.TempDir(), Now: time.Now}
		reported := filepath.Join(test.TempDir(), "report.jsonl")
		if exit := steward.Run(project, []string{"verify", "--report", reported}, environment); exit != row.exit {
			test.Errorf("a step whose code was %d exited %d, want %d:\n%s", row.code, exit, row.exit, output.String())
		}
	}
}

// The library's own refusals reach Loom as their exit code, 2, through the integrate job: a --report given twice,
// which cohere's own options never see, and a STEWARD_BASE that names no commit, which verify reads none of. Each is
// refused before any step runs, and the job says it refused.
func TestAnIntegrateJobExitsWithTheLibrarysRefusal(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name        string
		report      bool
		environment []string
		refusal     string
	}{
		{name: "report twice", report: true, refusal: "steward verify: refused: --report was given twice\n"},
		{name: "a retired name", environment: []string{"STEWARD_EVENT=Land"},
			refusal: "steward verify: refused: STEWARD_EVENT is set, a name the contract retired for " +
				steward.VariableRunReason},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			arguments := []string{"--task", fixtureTask, "--message", "a refused run"}
			if row.report {
				arguments = append(arguments, "--report", filepath.Join(test.TempDir(), "first.jsonl"),
					"--report="+filepath.Join(test.TempDir(), "second.jsonl"))
			}
			ran := fixture.runJob(arguments, append(fixture.judging(report.RunReasonIntegrate, fixture.merged()),
				row.environment...)...)
			if ran.exit != 2 {
				test.Fatalf("the integrate job exited %d, want 2:\n%s", ran.exit, ran.errors)
			}
			for _, want := range []string{row.refusal, "steward: verify refused after "} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if strings.Contains(ran.errors, integrateJobAccount+"start ") {
				test.Errorf("a step ran in a run the library refused:\n%s", ran.errors)
			}
		})
	}
}

// runJobInOneLog runs verify with arguments as runJob does, but with its output and its errors written to one pipe, as
// a runner's log holds both, and returns its exit and that log.
func (fixture *integrateJobFixture) runJobInOneLog(arguments []string, environment ...string) (int, string) {
	fixture.test.Helper()
	job := exec.Command(fixture.wrapper, append([]string{"verify"}, arguments...)...)
	job.Dir = fixture.job
	job.Env = append(append(fixture.environment, integrateJobCommitVariable+"="+fixture.git(fixture.repository,
		"rev-parse", "main")), environment...)
	// One writer for both, so exec hands the job one pipe for its two streams, and each write lands as it is made.
	var log bytes.Buffer
	job.Stdout, job.Stderr = &log, &log
	exit := 0
	if runError := job.Run(); runError != nil {
		var exited *exec.ExitError
		if !errors.As(runError, &exited) {
			fixture.test.Fatal(runError)
		}
		exit = exited.ExitCode()
	}
	return exit, log.String()
}

// An integrate job's log, its output and its errors in one, as Loom's runner keeps it, holds the library's report
// framed beside the lines Loom's finisher reads (#tp6rjn3): the log reads whole as a report whose End is the job's
// exit, Passed for a green, Failed for a red and Refused for a run the library refused; no line holds a frame, a marker
// or an account line anywhere but at its start, so neither stream cut a line of the other; and no line says what the
// report says instead, a failed step, a skip or a passed step's line on the error stream (droppedLine).
func TestAnIntegrateJobsLogHoldsItsReportBesideItsMarkers(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name        string
		replies     map[string]string
		environment []string
		exit        int
		outcome     report.Outcome
	}{
		{name: "green", exit: 0, outcome: report.OutcomePassed},
		{name: "red", replies: map[string]string{"tests.fails": "example.com/fixture/alpha"}, exit: 1,
			outcome: report.OutcomeFailed},
		{name: "refused", environment: []string{"STEWARD_EVENT=Land"}, exit: 2,
			outcome: report.OutcomeRefused},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			for file, contents := range row.replies {
				fixture.reply(file, contents)
			}
			exit, log := fixture.runJobInOneLog(
				[]string{"--task", fixtureTask, "--message", "a module measured and gated"},
				append(fixture.judging(report.RunReasonIntegrate, fixture.merged()), row.environment...)...,
			)
			if exit != row.exit {
				test.Fatalf("the integrate job exited %d, want %d:\n%s", exit, row.exit, log)
			}
			result := readFramedReport(test, log, exit)
			ends := []report.End{}
			for _, object := range result.Objects {
				if end, isEnd := object.Object.(report.End); isEnd {
					ends = append(ends, end)
				}
			}
			if result.Outcome != row.outcome || len(ends) != 1 || ends[0].Outcome != row.outcome {
				test.Errorf("the report reads %s with the ends %+v, want %s and one End saying it:\n%s",
					result.Outcome, ends, row.outcome, log)
			}
			for line := range strings.SplitSeq(log, "\n") {
				for _, word := range []string{reportFrameWord, integrateJobMarker, integrateJobAccount} {
					if strings.Index(line, word) > 0 {
						test.Errorf("a line of the log holds %q past its start, so a line was cut:\n%s", word, line)
					}
				}
			}
			noDroppedLines(test, log)
			if !strings.Contains(log, "\n"+integrateJobMarker+"report ") {
				test.Errorf("the log lacks the job's report line:\n%s", log)
			}
		})
	}
}

// The library's standard output in an integrate job (stewardOutput) writes each of its writes whole, after what the
// job's own two streams hold, so in a log holding both streams no frame is cut and no line lands inside one. Here the
// job's output holds 4000 bytes of whole lines unshown as the library begins, so its first frame crosses the stream's
// 4096 byte buffer, and the step then says an account line on the errors stream and shows it, as job.say does: the log
// reads whole as a report, and every line in it is one the job or the library said whole, the job's first.
func TestTheLibrarysOutputWritesEachFrameWhole(test *testing.T) {
	test.Parallel()
	log, createError := os.Create(filepath.Join(test.TempDir(), "log"))
	if createError != nil {
		test.Fatal(createError)
	}
	test.Cleanup(func() {
		if closeError := log.Close(); closeError != nil {
			test.Error(closeError)
		}
	})
	output, errorStream := streams.Over(&log), streams.Over(&log)
	unshown := strings.Repeat("o", 99)
	output.WriteString(strings.Repeat(unshown+"\n", 40))
	accountLine := integrateJobAccount + "start says"
	childWords := "a child's words, unended"
	project := steward.Project{Name: "cohere", Verify: &steward.Command{Steps: []steward.Step{{Name: "Says",
		Phase: report.PhaseCheck, Run: func(*steward.Context) error {
			errorStream.WriteString(accountLine + "\n")
			streams.Show(errorStream)
			// A tool the job runs writes to the log itself, and may end without a newline.
			_, writeError := log.WriteString(childWords)
			return writeError
		}}}}}
	environment := steward.Environment{StandardOutput: stewardOutput{output: &output, errors: &errorStream,
		file: &log}, StandardError: errorStream, Variables: map[string]string{}, WorkingDirectory: test.TempDir(),
		Now: time.Now}
	exit := steward.Run(project, []string{"verify", "--report", verifyReportFramed}, environment)
	streams.Show(output)
	streams.Show(errorStream)
	contents, readError := os.ReadFile(log.Name())
	if readError != nil {
		test.Fatal(readError)
	}
	said := string(contents)
	if exit != 0 || readFramedReport(test, said, exit).Outcome != report.OutcomePassed {
		test.Fatalf("the steps exited %d, want 0 and a report that reads Passed:\n%s", exit, said)
	}
	if !strings.HasPrefix(said, strings.Repeat(unshown+"\n", 40)) {
		test.Errorf("the log doesn't open with the job's own lines, whole, said before the library's:\n%s", said)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(said, "\n"), "\n") {
		whole := line == "" || line == unshown || line == accountLine || line == childWords ||
			line == "Says Passed 0.0s" || strings.HasPrefix(line, "verify Passed in ") ||
			strings.HasPrefix(line, reportFrameWord)
		if !whole || strings.Index(line, reportFrameWord) > 0 || strings.Index(line, integrateJobAccount) > 0 {
			test.Errorf("a line of the log is no line said whole, so one was cut:\n%s", line)
		}
	}
	if strings.Count(said, "\n"+accountLine+"\n") != 1 {
		test.Errorf("the log doesn't hold the step's account line once, whole:\n%s", said)
	}
}

// An integrate job handed --report <path> writes the library's report to that file, as it did before the job framed
// it, and frames none of it on its log.
func TestAnIntegrateJobHandedAReportPathWritesItThere(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	reported := filepath.Join(test.TempDir(), "verify.jsonl")
	ran := fixture.runJob(
		[]string{"--task", fixtureTask, "--message", "a module measured and gated", "--report", reported},
		fixture.judging(report.RunReasonIntegrate, fixture.merged())...,
	)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if strings.Contains(ran.output+ran.errors, reportFrameWord) {
		test.Errorf("an integrate job handed a report's path framed its report on its log:\n%s%s", ran.output,
			ran.errors)
	}
	contents, readError := os.ReadFile(reported)
	if readError != nil {
		test.Fatalf("the integrate job wrote no report at %s: %v", reported, readError)
	}
	exit := ran.exit
	result, readFileError := report.ReadFile(bytes.NewReader(contents), report.ReadOptions{Exit: &exit})
	if readFileError != nil || result.Kind != report.ResultRead || result.Outcome != report.OutcomePassed {
		test.Errorf("the report at %s doesn't read Passed (%v, %v):\n%s", reported, readFileError, result.Refusal,
			contents)
	}
}

// withoutReportFlag takes the library's --report and its value out of verify's arguments, whether given as `--report
// <destination>` or `--report=<destination>`, and a --report with no value after it, which the library refuses, and
// says whether one was named; arguments with none come back as they were.
func TestWithoutReportFlagTakesOutTheLibrarysReport(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		arguments []string
		kept      []string
		named     bool
	}{
		{
			arguments: []string{"--message", "m", "--report", "x", "--task", "t"},
			kept: []string{"--message", "m", "--task",
				"t"},
			named: true,
		},
		{
			arguments: []string{"--report=x", "--message", "f", "--task", "t"},
			kept:      []string{"--message", "f", "--task", "t"},
			named:     true,
		},
		{
			arguments: []string{"--message", "f", "--task", "t", "--report"},
			kept:      []string{"--message", "f", "--task", "t"},
			named:     true,
		},
		{
			arguments: []string{"--message", "m", "--task", "t", "--message", "--reported"},
			kept: []string{"--message", "m",
				"--task", "t", "--message", "--reported"},
		},
		{arguments: []string{}, kept: []string{}},
	} {
		kept, named := withoutReportFlag(row.arguments)
		if !slices.Equal(kept, row.kept) || named != row.named {
			test.Errorf("withoutReportFlag(%q) is %q, %t, want %q, %t", row.arguments, kept, named, row.kept, row.named)
		}
	}
}

// verify hands the library `--report Log` only when its arguments name no --report and standard output isn't a
// terminal, so a job's log holds the report framed, while a person running verify by hand at a terminal is left the
// library's own rule and never has frames on their screen; a --report they named is theirs either way.
func TestVerifyFramesItsReportOnlyOffATerminal(test *testing.T) {
	test.Parallel()
	given := []string{"--message", "m", "--task", "t"}
	for _, row := range []struct {
		reportNamed bool
		terminal    bool
		want        []string
	}{
		{want: []string{"verify", "--report", verifyReportFramed, "--message", "m", "--task", "t"}},
		{terminal: true, want: []string{"verify", "--message", "m", "--task", "t"}},
		{reportNamed: true, want: []string{"verify", "--message", "m", "--task", "t"}},
		{reportNamed: true, terminal: true, want: []string{"verify", "--message", "m", "--task", "t"}},
	} {
		if got := verifyArguments(given, row.reportNamed, row.terminal); !slices.Equal(got, row.want) {
			test.Errorf("verifyArguments(%q, %t, %t) is %q, want %q", given, row.reportNamed, row.terminal, got,
				row.want)
		}
	}
}
