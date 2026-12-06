//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/steward-go/report"
	"github.com/system-inc/steward-go/steward"
	"golang.org/x/mod/modfile"
)

// The tests of cohere's verify as the steward library runs it (integrate_job_run_steward.go, #1tbvfes): its report,
// what it says of itself, and that every line Loom reads of an integrate job's log is the job's as it was.

// verifySteps are cohere's verify's steps, in the order they run.
var verifySteps = []string{"Preflight", "Lay", "Build", "Vet", "RuleCpu", "Isolation", "SelfCheck", "Tests",
	"Documentation", "SwiftTests", "Measure"}

// readReport reads the report an integrate job wrote in its scratch, handed exit, the library's exit code, failing the
// test when it doesn't read.
func (fixture *integrateJobFixture) readReport(exit int) report.Result {
	fixture.test.Helper()
	exited := exit
	path := filepath.Join(fixture.home, integrateJobScratch, verifyReportName)
	contents, readError := os.ReadFile(path)
	if readError != nil {
		fixture.test.Fatalf("the integrate job wrote no report at %s: %v", path, readError)
	}
	result, readFileError := report.ReadFile(bytes.NewReader(contents), report.ReadOptions{Exit: &exited})
	if readFileError != nil || result.Answer != report.AnswerRead {
		fixture.test.Fatalf("the report doesn't read (%v, %v):\n%s", readFileError, result.Refusal, contents)
	}
	return result
}

// stepEnds reads the report an integrate job wrote in its scratch, handed exit, its exit code, and returns the
// report's outcome and each step's end, in order, failing the test when it doesn't read.
func (fixture *integrateJobFixture) stepEnds(exit int) (report.Outcome, []report.StepEnded) {
	fixture.test.Helper()
	result := fixture.readReport(exit)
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

// noReportFrames fails the test when output holds a line of the report framed, which the integrate job writes to its
// scratch instead.
func noReportFrames(test *testing.T, output string) {
	test.Helper()
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, "steward-report") {
			test.Errorf("the integrate job framed its report on standard output:\n%s", output)
			return
		}
	}
}

// A passing integrate job writes its report to verify-report.jsonl in its scratch, which reads Passed, its seven steps
// in order and each Passed, the measurement among them, and frames none of it on standard output, where the landing's
// lines still read as Loom's finisher reads them.
func TestAPassingIntegrateJobWritesItsReport(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	noReportFrames(test, ran.output)
	fixture.checkMergesOwnTree(merge, readLanding(test, ran.output))
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want Passed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		if ended.Outcome != report.StepPassed {
			test.Errorf("the report's %s step ended %s, want Passed", ended.Name, ended.Outcome)
		}
	}
}

// A fill's report has its Measure step Skipped, saying a fill measures nothing, as its account says it once, and the
// checks a fill leaves out Skipped saying why, the isolation and the integration's own, and still reads Passed, every
// other step Passed, and the fill's one line of its own is still its last, `filled <tree>`.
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
	noReportFrames(test, ran.output)
	if said := integrateJobMarker + "measure skipped: a fill measures nothing\n"; strings.Count(ran.errors, said) != 1 {
		test.Errorf("the fill's account doesn't say %q once:\n%s", said, ran.errors)
	}
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want Passed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		want, reason := report.StepPassed, ""
		switch ended.Name {
		case "Measure":
			want, reason = report.StepSkipped, "a fill measures nothing"
		case "Isolation":
			want, reason = report.StepSkipped, fillIsolatesNothing
		case "SelfCheck", "Documentation", "SwiftTests":
			want, reason = report.StepSkipped, goVerdictsOnly
		}
		said := ""
		if ended.Reason != nil {
			said = *ended.Reason
		}
		if ended.Outcome != want || said != reason {
			test.Errorf("the report's %s step ended %s, saying %q, want %s, saying %q", ended.Name, ended.Outcome,
				said, want, reason)
		}
	}
}

// A job whose tests fail exits 1, and every line Loom reads of its log is the job's own as it was (#38xq1ba): each
// step's account line, each step's line on the error stream, the tests' refusal among them, and its report line; it
// frames none of the library's report on standard output, and that report reads Failed, the tests Failed and the
// checks after them and the measurement Skipped. The pool token it took is given back, its holder's line removed,
// before the job ends.
func TestAnIntegrateJobWhoseTestsFailSaysWhatItDid(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 {
		test.Fatalf("the integrate job exited %d, want 1:\n%s", ran.exit, ran.errors)
	}
	noReportFrames(test, ran.output)
	stepLines := []string{}
	for line := range strings.SplitSeq(ran.errors, "\n") {
		if name, found := strings.CutPrefix(line, "steward: verify step "); found {
			stepLines = append(stepLines, strings.Fields(name)[0]+" "+map[bool]string{false: "passed",
				true: "refused"}[strings.Contains(name, " refused in ")])
		}
	}
	if want := []string{"preflight passed", "lay passed", "build passed", "vet passed", "rule-cpu passed",
		"isolation passed", "self-check passed", "tests refused"}; !slices.Equal(stepLines, want) {
		test.Errorf("the job's step lines say %q, want %q:\n%s", stepLines, want, ran.errors)
	}
	for _, want := range []string{
		integrateJobMarker + "step preflight ",
		integrateJobMarker + "step lay ",
		integrateJobMarker + "step build ",
		integrateJobMarker + "step tests ",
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
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != report.OutcomeFailed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want Failed with %q", outcome, stepNames(ends), verifySteps)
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

// steward explain says what cohere checks and needs: verify's seven steps in order, after the library's own
// FirstParent, then release's four (release.go), the Go of cohere's go.mod, and its report holds the same declaration.
func TestStewardExplainSaysCoheresVerifyAndRelease(test *testing.T) {
	test.Parallel()
	reported := filepath.Join(test.TempDir(), "explain.jsonl")
	explain := exec.Command(cohereDevBinary(test), "explain", "--report", reported)
	explain.Dir = test.TempDir()
	explain.Env = outsideTheRunner(outsideThePool(os.Environ()))
	output, runError := explain.CombinedOutput()
	if runError != nil {
		test.Fatalf("steward explain failed: %v\n%s", runError, output)
	}
	said := string(output)
	if !strings.HasPrefix(said, "cohere holds verify, release, explain.\n") {
		test.Errorf("steward explain doesn't open naming what cohere holds:\n%s", said)
	}
	at := strings.Index(said, "verify runs, in order:\n")
	for _, step := range append([]string{"FirstParent"}, verifySteps...) {
		found := strings.Index(said[max(at, 0):], " "+step+" ")
		if at < 0 || found < 0 {
			test.Fatalf("steward explain doesn't say verify's %s step after the ones before it:\n%s", step, said)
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
		test.Errorf("steward explain doesn't say the Go cohere's go.mod names, %q:\n%s", want, said)
	}
	contents, reportError := os.ReadFile(reported)
	if reportError != nil {
		test.Fatal(reportError)
	}
	exit := 0
	result, readFileError := report.ReadFile(bytes.NewReader(contents), report.ReadOptions{Exit: &exit})
	if readFileError != nil || result.Answer != report.AnswerRead || result.Outcome != report.OutcomePassed {
		test.Fatalf("explain's report doesn't read Passed (%v, %v):\n%s", readFileError, result.Refusal, contents)
	}
	declared := []string{}
	for _, object := range result.Objects {
		if declaration, isDeclaration := object.Object.(report.Declaration); isDeclaration {
			for _, command := range declaration.Commands {
				for _, step := range command.Steps {
					declared = append(declared, step.Name)
				}
			}
		}
	}
	want := slices.Concat([]string{"FirstParent"}, verifySteps, []string{"FirstParent", releaseStepVersion,
		releaseStepPlatforms, releaseStepAssemble, releaseStepSwiftContract})
	if !slices.Equal(declared, want) {
		test.Errorf("explain's report declares the steps %q, want %q", declared, want)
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
	for _, want := range []string{"Steps, in order:\n", " SelfCheck ", "--merge <value>", "--fill "} {
		if !strings.Contains(output.String(), want) {
			test.Errorf("steward verify --help doesn't say %q:\n%s", want, output.String())
		}
	}
	if errorOutput.Len() > 0 || strings.Contains(output.String(), integrateJobMarker) {
		test.Errorf("steward verify --help said something of a job:\n%s%s", output.String(), errorOutput.String())
	}
	if _, statError := os.Stat(filepath.Join(home, integrateJobScratch)); !errors.Is(statError, os.ErrNotExist) {
		test.Errorf("steward verify --help made the job's scratch, or it couldn't be read: %v", statError)
	}
}

// steward verify takes --help only as its one argument (#dpv4qx5). `--message --help` is a message, which verify's
// parser reads and refuses for the merge and task it lacks, never help and never a run of the steps on no job, and a
// --help beside any other argument is refused, saying it stands alone. Each exits 2, prints no help and lays nothing.
func TestStewardVerifyTakesHelpOnlyAlone(test *testing.T) {
	test.Parallel()
	needsMergeAndTask := "verify needs --merge <the merge's whole sha> and --task <id>"
	standsAlone := "verify takes --help only as its one argument"
	for _, row := range []struct {
		arguments []string
		refusal   string
	}{
		{arguments: []string{"--message", "--help"}, refusal: needsMergeAndTask},
		{arguments: []string{"--message=--help"}, refusal: needsMergeAndTask},
		{
			arguments: []string{"--merge", strings.Repeat("a", 40), "--task", fixtureTask, "--help"},
			refusal:   standsAlone,
		},
		{arguments: []string{"--help", "--fill"}, refusal: standsAlone},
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
// cohere's own parser, as every flag verify doesn't take is, before anything is laid (#38xq1ba). The library refuses a
// landing on such a run, but cohere prints its landing's lines itself once the library returns 0, so that refusal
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
			ran := fixture.runJob(append([]string{"--merge", fixture.merged(), "--task", fixtureTask},
				row.arguments...))
			if ran.exit != 2 || ran.integrated != "" {
				test.Fatalf("the integrate job exited %d, its last line %q, want 2 and no landing:\n%s%s", ran.exit,
					ran.lastLine, ran.output, ran.errors)
			}
			if said := row.refused + " is none of them\n"; !strings.Contains(ran.errors, "steward: verify takes ") ||
				!strings.Contains(ran.errors, said) {
				test.Errorf("the integrate job doesn't refuse saying %q:\n%s", said, ran.errors)
			}
			if strings.Contains(ran.output, integrateJobMarker) || strings.Contains(ran.errors, "verify step ") {
				test.Errorf("the integrate job ran a step or said a landing's line:\n%s%s", ran.output, ran.errors)
			}
			if _, statError := os.Stat(filepath.Join(fixture.home, integrateJobScratch)); !errors.Is(statError,
				os.ErrNotExist) {
				test.Errorf("the integrate job laid its scratch for a --step it refuses (%v)", statError)
			}
			if calls := readMaybeMissing(test, filepath.Join(fixture.replies, "calls")); len(calls) > 0 {
				test.Errorf("an integrate job refused its --step ran %q", calls)
			}
		})
	}
}

// A STEWARD_ variable the tests themselves run under, as a runner hands its steward, never reaches a job the
// integrate-job fixture runs (#dpv4qx5): the library reads each strictly before any step, so a STEWARD_BASELINE that
// isn't base64 would refuse every fixture's job, and the fixture's job passes beneath one.
//
// Not parallel: it sets the variable in the process's own environment, which the fixture reads.
func TestTheIntegrateJobFixtureHandsItsJobNoStewardVariable(test *testing.T) {
	test.Setenv(steward.VariableBaseline, "not base64")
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
// its report line says no measured. The stand-in for Shackler's measurement exits 1, as a measurement that couldn't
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
	if said := "steward: " + performanceBox + "'s measurement failed: "; !strings.Contains(ran.errors, said) {
		test.Errorf("the integrate job doesn't say %q:\n%s", said, ran.errors)
	}
	tree := fixture.git(fixture.repository, "rev-parse", merge+"^{tree}")
	for _, want := range []string{integrateJobMarker + "tree " + tree + "\n",
		"Not measured: " + reason + ", so this landing carries no record, and a later landing measures.",
		integrateJobMarker + "message end\nintegrated " + tree + "\n"} {
		if !strings.Contains(ran.output, want) {
			test.Errorf("the landing's lines don't say %q:\n%s", want, ran.output)
		}
	}
	if strings.Contains(ran.output, integrateJobMarker+"performance ") {
		test.Errorf("a landing whose measurement failed says a performance line:\n%s", ran.output)
	}
	if _, keys := readReportLine(test, ran.errors); keys["measured"] != nil {
		test.Errorf("the report line says measured %s of a measurement that failed", keys["measured"])
	}
	result := fixture.readReport(0)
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
	if result.Outcome != report.OutcomePassed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want Passed with %q", result.Outcome, stepNames(ends),
			verifySteps)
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
	for _, want := range []string{integrateJobMarker + "tree " + tree + "\n",
		"Not measured: the measurement's record couldn't be written: rendering the measurement's record: ",
		integrateJobMarker + "message end\nintegrated " + tree + "\n"} {
		if !strings.Contains(ran.output, want) {
			test.Errorf("the landing's lines don't say %q:\n%s", want, ran.output)
		}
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
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != report.OutcomeFailed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want Failed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		want := map[string]report.StepOutcome{"SelfCheck": report.StepFailed, "Tests": report.StepSkipped,
			"Documentation": report.StepSkipped, "SwiftTests": report.StepSkipped,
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
// reaches Loom through the library: the report reads NotNow, Vet, the first check, Skipped and every step after it, the
// tests never run, and the pool names no holder.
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
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != report.OutcomeNotNow || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the report reads %s with the steps %q, want NotNow with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		want := report.StepSkipped
		if slices.Contains([]string{"Preflight", "Lay", "Build"}, ended.Name) {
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
		{name: "a base that is no commit", environment: []string{steward.VariableBase + "=main"},
			refusal: "steward verify: refused: " + steward.VariableBase + ` is "main", and a commit is 40 lowercase ` +
				"hex digits\n"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			arguments := []string{"--merge", fixture.merged(), "--task", fixtureTask, "--message", "a refused run"}
			if row.report {
				arguments = append(arguments, "--report", filepath.Join(test.TempDir(), "first.jsonl"),
					"--report="+filepath.Join(test.TempDir(), "second.jsonl"))
			}
			ran := fixture.runJob(arguments, row.environment...)
			if ran.exit != 2 {
				test.Fatalf("the integrate job exited %d, want 2:\n%s", ran.exit, ran.errors)
			}
			for _, want := range []string{row.refusal, "steward: verify refused after "} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the integrate job doesn't say %q:\n%s", want, ran.errors)
				}
			}
			if strings.Contains(ran.errors, "steward: verify step ") {
				test.Errorf("a step ran in a run the library refused:\n%s", ran.errors)
			}
		})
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
		{arguments: []string{"--merge", "m", "--report", "x", "--task", "t"}, kept: []string{"--merge", "m", "--task",
			"t"}, named: true},
		{arguments: []string{"--report=x", "--fill", "--task", "t"}, kept: []string{"--fill", "--task", "t"},
			named: true},
		{arguments: []string{"--fill", "--task", "t", "--report"}, kept: []string{"--fill", "--task", "t"},
			named: true},
		{arguments: []string{"--merge", "m", "--task", "t", "--message", "--reported"}, kept: []string{"--merge", "m",
			"--task", "t", "--message", "--reported"}},
		{arguments: []string{}, kept: []string{}},
	} {
		kept, named := withoutReportFlag(row.arguments)
		if !slices.Equal(kept, row.kept) || named != row.named {
			test.Errorf("withoutReportFlag(%q) is %q, %t, want %q, %t", row.arguments, kept, named, row.kept, row.named)
		}
	}
}
