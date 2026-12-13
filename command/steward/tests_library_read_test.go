//go:build unix

package main

import (
	"bufio"
	"bytes"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/report"
)

// libraryRunOf is a run the library's RunTests would hand back for streams, one go test a stream, the -race ones where
// races says so, each reporting the units of units at its own index: the units as the library names them (an import
// path for the plain run and a shard, then ` -race` for a race run, or the test job's name), so a reader of TestsRan
// reads what the library writes.
func libraryRunOf(streams [][]string, races []bool, units []gotest.TestUnit) gotest.TestsRan {
	ran := gotest.TestsRan{Runs: []gotest.TestRun{}, Units: units}
	for index, stream := range streams {
		ran.Runs = append(ran.Runs, gotest.TestRun{Stream: reportStream(stream...), Race: races[index]})
	}
	return ran
}

// The library's road says the tests' environment as the script's lines say it: in byte order, a path's value as it is
// and any other's as the first 12 hex of its sha256, so the why-lines name a variable that moved on either road.
func TestTheLibrarysEnvironmentLinesAreTheScripts(test *testing.T) {
	test.Parallel()
	said := testsEnvironmentSaid(map[string]string{"TMPDIR": "/scratch/temporary", "GOPROXY": "off",
		"COHERE_TREE_TESTS": "1"})
	want := []string{"COHERE_TREE_TESTS sha256 6b86b273ff34", "GOPROXY sha256 b4dc66dde806",
		"TMPDIR /scratch/temporary"}
	if !slices.Equal(said, want) {
		test.Errorf("the library's environment lines are %q, want %q", said, want)
	}
}

// plantedFailure is one red planted the same in both roads' runs: name, what it is; script, the script's output with
// its markers; ran, the library's go tests with its units; and want, the failure Loom should read of it.
type plantedFailure struct {
	name   string
	script []string
	ran    gotest.TestsRan
	want   reportPackageFailure
}

// plantedFailures are the Go Square's reds on #na5ttma: a red test, a red race, a red shard, a timeout, and a whole
// tree reader's red -race job, named for its step as the library's test job is.
func plantedFailures() []plantedFailure {
	passing := []string{
		`{"Action":"pass","Package":"example.com/m/a","Test":"TestFine","Elapsed":1}`,
		`{"Action":"pass","Package":"example.com/m/a","Elapsed":1}`,
	}
	broken := func(importPath string) []string {
		return []string{
			`{"Action":"output","Package":"` + importPath +
				`","Test":"TestBroken","Output":"    b_test.go:7: want 1\n"}`,
			`{"Action":"fail","Package":"` + importPath + `","Test":"TestBroken","Elapsed":0.1}`,
			`{"Action":"fail","Package":"` + importPath + `","Elapsed":0.2}`,
		}
	}
	racy := []string{
		`{"Action":"output","Package":"example.com/m/r","Test":"TestRacy","Output":"WARNING: DATA RACE\n"}`,
		`{"Action":"output","Package":"example.com/m/r","Test":"TestRacy","Output":"  racy.go:9 +0x1\n"}`,
		`{"Action":"output","Package":"example.com/m/r","Test":"TestRacy","Output":"==================\n"}`,
		`{"Action":"output","Package":"example.com/m/r","Test":"TestRacy","Output":"    testing.go:1490: race ` +
			`detected during execution of test\n"}`,
		`{"Action":"fail","Package":"example.com/m/r","Test":"TestRacy","Elapsed":0.1}`,
		`{"Action":"fail","Package":"example.com/m/r","Elapsed":0.2}`,
	}
	timedOut := []string{
		`{"Action":"run","Package":"example.com/m/s","Test":"TestSlow"}`,
		`{"Action":"output","Package":"example.com/m/s","Test":"TestSlow","Output":"panic: test timed out after ` +
			`30m0s\n"}`,
		`{"Action":"output","Package":"example.com/m/s","Test":"TestSlow","Output":"\trunning tests:\n"}`,
		`{"Action":"output","Package":"example.com/m/s","Test":"TestSlow","Output":"\t\tTestSlow (30m0s)\n"}`,
		`{"Action":"output","Package":"example.com/m/s","Output":"FAIL\texample.com/m/s\t1800.1s\n"}`,
		`{"Action":"fail","Package":"example.com/m/s","Elapsed":1800.1}`,
	}
	unit := func(name string, importPath string, outcome report.StepOutcome, run int) gotest.TestUnit {
		return gotest.TestUnit{Unit: report.UnitEnded{Name: name, Outcome: outcome}, Run: run, Package: importPath}
	}
	return []plantedFailure{
		{name: "a red test",
			script: slices.Concat(passing, broken("example.com/m/b"), []string{boxStepMarker + "tests 2"}),
			ran: libraryRunOf([][]string{slices.Concat(passing, broken("example.com/m/b"))}, []bool{false},
				[]gotest.TestUnit{unit("example.com/m/a", "example.com/m/a", report.StepPassed, 0),
					unit("example.com/m/b", "example.com/m/b", report.StepFailed, 0)}),
			want: reportPackageFailure{Package: "b", Part: "plain", Tests: []string{"TestBroken"}}},
		{name: "a red race",
			script: slices.Concat(passing, []string{boxStepMarker + "tests 1", boxRaceMarker}, racy,
				[]string{boxStepMarker + "race 1"}),
			ran: libraryRunOf([][]string{passing, racy}, []bool{false, true},
				[]gotest.TestUnit{unit("example.com/m/a", "example.com/m/a", report.StepPassed, 0),
					unit("example.com/m/r -race", "example.com/m/r", report.StepFailed, 1)}),
			want: reportPackageFailure{Package: "r", Part: "race", Tests: []string{"TestRacy"}}},
		{name: "a red shard",
			script: slices.Concat(passing, []string{boxStepMarker + "tests 1",
				boxShardMarker + "2 of 3 example.com/m/c TestBroken"}, broken("example.com/m/c"),
				[]string{boxStepMarker + "sharded:example.com/m/c 1"}),
			ran: libraryRunOf([][]string{passing, broken("example.com/m/c")}, []bool{false, false},
				[]gotest.TestUnit{unit("example.com/m/a", "example.com/m/a", report.StepPassed, 0),
					{Unit: report.UnitEnded{Name: "example.com/m/c", Outcome: report.StepFailed,
						Shard: &report.Shard{Index: 2, Of: 3}}, Run: 1, Package: "example.com/m/c"}}),
			want: reportPackageFailure{Package: "c", Part: "shard 2 of 3", Tests: []string{"TestBroken"}}},
		{name: "a timeout",
			script: slices.Concat(passing, timedOut, []string{boxStepMarker + "tests 1800"}),
			ran: libraryRunOf([][]string{slices.Concat(passing, timedOut)}, []bool{false},
				[]gotest.TestUnit{unit("example.com/m/a", "example.com/m/a", report.StepPassed, 0),
					unit("example.com/m/s", "example.com/m/s", report.StepFailed, 0)}),
			want: reportPackageFailure{Package: "s", Part: "plain", Tests: []string{}}},
		{name: "a whole tree reader's red -race job",
			script: slices.Concat(passing, []string{boxStepMarker + "tests 1", boxRaceMarker, boxStepMarker + "race 0"},
				broken("example.com/m/w"), []string{boxStepMarker + "whole-tree-race 1"}),
			ran: libraryRunOf([][]string{passing, broken("example.com/m/w")}, []bool{false, true},
				[]gotest.TestUnit{unit("example.com/m/a", "example.com/m/a", report.StepPassed, 0),
					unit("example.com/m/w "+wholeTreeRaceJobStep+" w", "example.com/m/w", report.StepFailed, 1)}),
			want: reportPackageFailure{Package: "w", Part: "whole-tree-race", Tests: []string{"TestBroken"}}},
	}
}

// The Go Square's sixth condition on #na5ttma: each planted red (plantedFailures), the same in both roads' runs,
// makes the same schema-7 failure lines, the same counts and the same first failure, and the lines Loom's reader
// takes. Each row's lines are also held to what Loom should read, so the roads can't agree on a wrong word.
func TestBothRoadsSayTheSameFailuresToLoom(test *testing.T) {
	test.Parallel()
	for _, row := range plantedFailures() {
		tree := failuresModule(test, "example.com/m")
		var scriptAccount bytes.Buffer
		var libraryAccount bytes.Buffer
		scriptJob := &integrateJobRun{tree: tree, account: bufio.NewWriter(&scriptAccount),
			testOutput: reportStream(row.script...), errorStream: discarded()}
		library := libraryTestsRun(row.ran, false, time.Second, map[string]string{})
		libraryJob := &integrateJobRun{tree: tree, account: bufio.NewWriter(&libraryAccount), libraryRun: &library,
			errorStream: discarded()}
		scriptReport, libraryReport := scriptJob.report(1, 7), libraryJob.report(1, 7)
		if !reflect.DeepEqual(scriptReport.Failures, libraryReport.Failures) ||
			scriptReport.FailuresMore != libraryReport.FailuresMore {
			test.Errorf("%s: the script's road says failures %+v and the library's %+v", row.name,
				scriptReport.Failures, libraryReport.Failures)
		}
		if want := []reportPackageFailure{row.want}; !reflect.DeepEqual(libraryReport.Failures, want) {
			test.Errorf("%s: the library's road says failures %+v, want %+v", row.name, libraryReport.Failures, want)
		}
		if !reflect.DeepEqual(scriptReport.Tests, libraryReport.Tests) ||
			!reflect.DeepEqual(scriptReport.Packages, libraryReport.Packages) {
			test.Errorf("%s: the script's road counts tests %+v and packages %+v, the library's %+v and %+v", row.name,
				scriptReport.Tests, scriptReport.Packages, libraryReport.Tests, libraryReport.Packages)
		}
		if !reflect.DeepEqual(scriptReport.FirstFailure, libraryReport.FirstFailure) {
			test.Errorf("%s: the script's road's first failure is %+v and the library's %+v", row.name,
				scriptReport.FirstFailure, libraryReport.FirstFailure)
		}
		line, lineError := reportLine(libraryReport)
		if lineError != nil {
			test.Fatal(lineError)
		}
		readSchemaSevenLine(test, line)
	}
}

// On the library's road each planted red (plantedFailures), handed back with the error the library answers a red with,
// is a verdict that fails, red in the half that held it, its failure report naming the failing package and its
// failing tests, so the step ends red saying what failed (verdictLine).
func TestTheLibrarysRoadEndsRedOnEachPlantedFailure(test *testing.T) {
	test.Parallel()
	for _, row := range plantedFailures() {
		tests := libraryTestsRun(row.ran, false, time.Second, map[string]string{})
		verdict, unavailable := libraryVerdict(row.ran, tests, errors.New("the go tests went red"), "the box",
			"commit", tests.raced)
		if unavailable != "" {
			test.Errorf("%s: the library's road gives no verdict: %s", row.name, unavailable)
			continue
		}
		said := ""
		switch {
		case verdict.failed():
			said = verdict.failureReport()
		case verdict.race != nil && verdict.race.failed():
			said = verdict.race.failureReport()
		default:
			test.Errorf("%s: the library's road reads green", row.name)
			continue
		}
		for _, want := range append([]string{"example.com/m/" + row.want.Package}, row.want.Tests...) {
			if !strings.Contains(said, want) {
				test.Errorf("%s: the library's road's red doesn't name %q:\n%s", row.name, want, said)
			}
		}
	}
}

// The library's road gives no verdict, never a green, for every run the script's road gives none for: a stream read
// only in part, in either half, so a failure past a line too long to read is never missed; a red the library stopped
// at with no failure printed; a run that passed no package; races asked with no -race half; and a -race half that
// passed no package.
func TestTheLibrarysRoadGivesNoVerdictForARunItCantVouchFor(test *testing.T) {
	test.Parallel()
	passing := []string{
		`{"Action":"pass","Package":"example.com/m/a","Test":"TestFine","Elapsed":1}`,
		`{"Action":"pass","Package":"example.com/m/a","Elapsed":1}`,
	}
	// A failing test past a line too long to read, every unit passed, so only the stream says it failed.
	unread := []string{pastTheBuffer(), `{"Action":"fail","Package":"example.com/m/b","Test":"TestPast"}`,
		`{"Action":"fail","Package":"example.com/m/b","Elapsed":0.2}`}
	unit := func(name string, importPath string, outcome report.StepOutcome, run int) gotest.TestUnit {
		return gotest.TestUnit{Unit: report.UnitEnded{Name: name, Outcome: outcome}, Run: run, Package: importPath}
	}
	passed := unit("example.com/m/a", "example.com/m/a", report.StepPassed, 0)
	stopped := libraryRunOf([][]string{passing}, []bool{false}, []gotest.TestUnit{passed})
	stopped.Red = "example.com/m/c failed"
	for _, row := range []struct {
		name       string
		ran        gotest.TestsRan
		runError   error
		racesAsked bool
		refusal    string
	}{
		{name: "the plain half read in part", ran: libraryRunOf([][]string{slices.Concat(passing, unread)},
			[]bool{false}, []gotest.TestUnit{passed, unit("example.com/m/b", "example.com/m/b", report.StepPassed, 0)}),
			refusal: "couldn't be read whole"},
		{name: "the -race half read in part", ran: libraryRunOf([][]string{passing, slices.Concat(passing, unread)},
			[]bool{false, true}, []gotest.TestUnit{passed, unit("example.com/m/a -race", "example.com/m/a",
				report.StepPassed, 1)}), racesAsked: true, refusal: "couldn't be read whole"},
		{name: "a red stopped at with no failure printed", ran: stopped, runError: errors.New("a red"),
			refusal: "ended with no test failing"},
		{name: "no package passed", ran: libraryRunOf([][]string{{}}, []bool{false}, nil),
			refusal: "passed no package"},
		{name: "races asked with no -race half", ran: libraryRunOf([][]string{passing}, []bool{false},
			[]gotest.TestUnit{passed}), racesAsked: true, refusal: "said nothing of its -race run"},
		{name: "a -race half that passed no package", ran: libraryRunOf([][]string{passing, {}}, []bool{false, true},
			[]gotest.TestUnit{passed}), racesAsked: true, refusal: "-race run passed no package"},
	} {
		tests := libraryTestsRun(row.ran, false, time.Second, map[string]string{})
		verdict, unavailable := libraryVerdict(row.ran, tests, row.runError, "the box", "commit", row.racesAsked)
		if !strings.Contains(unavailable, row.refusal) {
			test.Errorf("%s: the library's road reads %q, verdict %+v, want no verdict saying %q", row.name,
				unavailable, verdict, row.refusal)
		}
	}
}

// The core budget the library's plan reads is the budget block's: none for an empty budget, two threads a test binary
// and the cores over them as go test's -p, a budget padded as the variable may hold it, and a refusal for a budget
// that is no count or holds no test binary, as the block refuses it.
func TestTheCoreBudgetIsTheBudgetBlocks(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		value   string
		want    coreBudget
		refused bool
	}{
		{value: "", want: coreBudget{}},
		{value: "9", want: coreBudget{cores: 9, threads: 2, packages: 4}},
		{value: " 8\n", want: coreBudget{cores: 8, threads: 2, packages: 4}},
		{value: "2", want: coreBudget{cores: 2, threads: 2, packages: 1}},
		{value: "1", refused: true},
		{value: "eight", refused: true},
	} {
		budget, budgetError := testsCoreBudget(row.value)
		if (budgetError != nil) != row.refused || budget != row.want {
			test.Errorf("a budget of %q reads %+v (%v), want %+v, refused %v", row.value, budget, budgetError, row.want,
				row.refused)
		}
	}
}
