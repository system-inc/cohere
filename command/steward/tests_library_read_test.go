//go:build unix

package main

import (
	"bufio"
	"bytes"
	"reflect"
	"slices"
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

// The Go Square's sixth condition on #na5ttma: a red test, a red race, a red shard and a timeout, each planted the
// same in both roads' runs, the script's output with its markers and the library's go tests with its units, make the
// same schema-7 failure lines, the same counts and the same first failure, and the lines Loom's reader takes. A
// whole tree reader's -race job, named for its step as the library's test job is, makes Loom's whole-tree-race too.
// Each row's lines are also held to what Loom should read, so the roads can't agree on a wrong word.
func TestBothRoadsSayTheSameFailuresToLoom(test *testing.T) {
	test.Parallel()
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
	for _, row := range []struct {
		name   string
		script []string
		ran    gotest.TestsRan
		want   reportPackageFailure
	}{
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
	} {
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
