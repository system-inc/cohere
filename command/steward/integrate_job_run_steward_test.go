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

	"github.com/system-inc/steward-go/record"
	"golang.org/x/mod/modfile"
)

// The tests of cohere's verify as the steward library runs it (integrate_job_run_steward.go, #1tbvfes): its record,
// what it says of itself, and that every line Loom reads of an integrate job's log is the job's as it was.

// verifySteps are cohere's verify's steps, in the order they run.
var verifySteps = []string{"Preflight", "Lay", "Build", "ChecksBeforeTests", "Tests", "Checks", "Measure"}

// stepEnds reads the record an integrate job wrote in its scratch, handed exit, its exit code, and returns the
// record's outcome and each step's end, in order, failing the test when it doesn't read.
func (fixture *integrateJobFixture) stepEnds(exit int) (record.Outcome, []record.StepEnded) {
	fixture.test.Helper()
	exited := exit
	path := filepath.Join(fixture.home, integrateJobScratch, verifyRecordName)
	contents, readError := os.ReadFile(path)
	if readError != nil {
		fixture.test.Fatalf("the integrate job wrote no record at %s: %v", path, readError)
	}
	result, readFileError := record.ReadFile(bytes.NewReader(contents), record.ReadOptions{Exit: &exited})
	if readFileError != nil || result.Answer != record.AnswerRead {
		fixture.test.Fatalf("the record doesn't read (%v, %v):\n%s", readFileError, result.Refusal, contents)
	}
	ends := []record.StepEnded{}
	for _, object := range result.Objects {
		if ended, isEnded := object.Object.(record.StepEnded); isEnded {
			ends = append(ends, ended)
		}
	}
	return result.Outcome, ends
}

// stepNames are the names of ends, in order.
func stepNames(ends []record.StepEnded) []string {
	names := make([]string, 0, len(ends))
	for _, ended := range ends {
		names = append(names, ended.Name)
	}
	return names
}

// noRecordFrames fails the test when output holds a line of the record framed, which the integrate job writes to its
// scratch instead.
func noRecordFrames(test *testing.T, output string) {
	test.Helper()
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, "steward-record") {
			test.Errorf("the integrate job framed its record on standard output:\n%s", output)
			return
		}
	}
}

// A passing integrate job writes its record to verify-record.jsonl in its scratch, which reads Passed, its seven steps
// in order and each Passed, the measurement among them, and frames none of it on standard output, where the landing's
// lines still read as Loom's finisher reads them.
func TestAPassingIntegrateJobWritesItsRecord(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	merge := fixture.merged()
	ran := fixture.integrateJob(merge)
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	noRecordFrames(test, ran.output)
	fixture.checkMergesOwnTree(merge, readLanding(test, ran.output))
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != record.OutcomePassed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the record reads %s with the steps %q, want Passed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		if ended.Outcome != record.StepPassed {
			test.Errorf("the record's %s step ended %s, want Passed", ended.Name, ended.Outcome)
		}
	}
}

// A fill's record has its Measure step Skipped, saying a fill measures nothing, as its account says it once, and still
// reads Passed, every other step Passed, and the fill's one line of its own is still its last, `filled <tree>`.
func TestAFillsRecordSkipsItsMeasurement(test *testing.T) {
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
	noRecordFrames(test, ran.output)
	if said := integrateJobMarker + "measure skipped: a fill measures nothing\n"; strings.Count(ran.errors, said) != 1 {
		test.Errorf("the fill's account doesn't say %q once:\n%s", said, ran.errors)
	}
	outcome, ends := fixture.stepEnds(ran.exit)
	if outcome != record.OutcomePassed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the record reads %s with the steps %q, want Passed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		want, reason := record.StepPassed, ""
		if ended.Name == "Measure" {
			want, reason = record.StepSkipped, "a fill measures nothing"
		}
		said := ""
		if ended.Reason != nil {
			said = *ended.Reason
		}
		if ended.Outcome != want || said != reason {
			test.Errorf("the record's %s step ended %s, saying %q, want %s, saying %q", ended.Name, ended.Outcome,
				said, want, reason)
		}
	}
}

// A job whose tests fail exits 1, and every line Loom reads of its log is the job's own as it was (#38xq1ba): each
// step's account line, each step's line on the error stream, the tests' refusal among them, and its report; it frames
// no record on standard output, and its record reads Failed, the tests Failed and the checks after them and the
// measurement Skipped. The pool token it took is given back, its holder's line removed, before the job ends.
func TestAnIntegrateJobWhoseTestsFailSaysWhatItDid(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.fails", "example.com/fixture/alpha")
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 1 {
		test.Fatalf("the integrate job exited %d, want 1:\n%s", ran.exit, ran.errors)
	}
	noRecordFrames(test, ran.output)
	stepLines := []string{}
	for line := range strings.SplitSeq(ran.errors, "\n") {
		if name, found := strings.CutPrefix(line, "steward: verify step "); found {
			stepLines = append(stepLines, strings.Fields(name)[0]+" "+map[bool]string{false: "passed",
				true: "refused"}[strings.Contains(name, " refused in ")])
		}
	}
	if want := []string{"preflight passed", "lay passed", "build passed", "checks passed",
		"tests refused"}; !slices.Equal(stepLines, want) {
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
	if outcome != record.OutcomeFailed || !slices.Equal(stepNames(ends), verifySteps) {
		test.Fatalf("the record reads %s with the steps %q, want Failed with %q", outcome, stepNames(ends), verifySteps)
	}
	for _, ended := range ends {
		want := map[string]record.StepOutcome{"Tests": record.StepFailed, "Checks": record.StepSkipped,
			"Measure": record.StepSkipped}[ended.Name]
		if want == "" {
			want = record.StepPassed
		}
		if ended.Outcome != want {
			test.Errorf("the record's %s step ended %s, want %s", ended.Name, ended.Outcome, want)
		}
	}
	// A token's holder line is removed only by its release, and a job that exits holding one leaves it behind.
	home := ""
	for _, variable := range fixture.environment {
		if value, found := strings.CutPrefix(variable, homeVariable+"="); found {
			home = value
		}
	}
	held, globError := filepath.Glob(filepath.Join(userCacheDirectoryIn(home), "cohere", "test-slots", "slot-*.holder"))
	if home == "" || globError != nil || len(held) > 0 {
		test.Errorf("the job's pool at %q still names a holder, or couldn't be read (%v): %q", home, globError, held)
	}
}

// outsideTheRunner is environment with no STEWARD_ variable, which a runner hands a steward, and which the library
// reads strictly before any verb, so a test run inside such a runner doesn't hand them to its own.
func outsideTheRunner(environment []string) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, "STEWARD_")
	})
}

// steward explain says what cohere checks and needs: verify's seven steps in order, after the library's own
// FirstParent, the Go of cohere's go.mod, and its record holds the same declaration.
func TestStewardExplainSaysCoheresVerify(test *testing.T) {
	test.Parallel()
	recorded := filepath.Join(test.TempDir(), "explain.jsonl")
	explain := exec.Command(cohereDevBinary(test), "explain", "--record", recorded)
	explain.Dir = test.TempDir()
	explain.Env = outsideTheRunner(outsideThePool(os.Environ()))
	output, runError := explain.CombinedOutput()
	if runError != nil {
		test.Fatalf("steward explain failed: %v\n%s", runError, output)
	}
	said := string(output)
	if !strings.HasPrefix(said, "cohere holds verify, explain.\n") {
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
	contents, recordError := os.ReadFile(recorded)
	if recordError != nil {
		test.Fatal(recordError)
	}
	exit := 0
	result, readFileError := record.ReadFile(bytes.NewReader(contents), record.ReadOptions{Exit: &exit})
	if readFileError != nil || result.Answer != record.AnswerRead || result.Outcome != record.OutcomePassed {
		test.Fatalf("explain's record doesn't read Passed (%v, %v):\n%s", readFileError, result.Refusal, contents)
	}
	declared := []string{}
	for _, object := range result.Objects {
		if declaration, isDeclaration := object.Object.(record.Declaration); isDeclaration {
			for _, verb := range declaration.Verbs {
				for _, step := range verb.Steps {
					declared = append(declared, step.Name)
				}
			}
		}
	}
	if want := append([]string{"FirstParent"}, verifySteps...); !slices.Equal(declared, want) {
		test.Errorf("explain's record declares the steps %q, want %q", declared, want)
	}
}

// steward verify --help says what verify takes and the steps it runs, and runs nothing: it needs none of a job's
// history, and finds no git, says nothing of a job and writes no record.
func TestStewardVerifyHelpRunsNothing(test *testing.T) {
	test.Parallel()
	home := scratchHome(test)
	help := exec.Command(cohereDevBinary(test), "verify", "--help")
	help.Dir = test.TempDir()
	help.Env = append(slices.DeleteFunc(outsideTheRunner(outsideThePool(os.Environ())), func(variable string) bool {
		return strings.HasPrefix(variable, integrateJobHistoryVariable+"=") || strings.HasPrefix(variable, "HOME=")
	}), "HOME="+home)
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
	for _, want := range []string{"Steps, in order:\n", " ChecksBeforeTests ", "--merge <value>", "--fill "} {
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
