//go:build unix

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// stepTailPassingTests is a tests step's output whose every package passed.
var stepTailPassingTests = reportStream(
	`{"Action":"pass","Package":"example.com/m/a","Test":"TestFine","Elapsed":1}`,
	`{"Action":"pass","Package":"example.com/m/a","Elapsed":1}`,
	boxStepMarker+"tests 1",
)

// A red whose failing step names no failing test still says why (#550): its first failure names the step, and the
// check when it is the checks step, or what the step said, a vet's first place and a preflight's own refusal, and its
// lines are that step's own lines, Loom's reader taking each. A ruleCpu timeout, which names its package and no test,
// says the timeout's own lines. Each row named nothing before.
func TestARedStepThatNamesNoFailureSaysItsLastLines(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name        string
		failedStep  reportFailedStep
		checks      map[string][]byte
		steps       map[string][]byte
		tests       []byte
		wantMessage string
		wantLine    string
	}{
		{name: "a vet red, its output kept", failedStep: reportFailedStep{Step: "checks", Check: "vet"},
			checks: map[string][]byte{"vet": []byte("# example.com/m/user\n" +
				"user/user.go:5:12: example.com/m/other.Range struct literal uses unkeyed fields\n")},
			wantMessage: "example.com/m/other.Range struct literal uses unkeyed fields",
			wantLine:    "user/user.go:5:12: example.com/m/other.Range struct literal uses unkeyed fields"},
		{name: "a self-check red", failedStep: reportFailedStep{Step: "checks", Check: "selfCheck"},
			checks: map[string][]byte{"selfCheck": []byte(`{"kind":"summary","verdict":"fail"}` + "\n" +
				"cohere-dev: cohere on the tree being landed did not read 0, so nothing landed:\n" +
				"  internal/x/x.go:3:1 cohere-go/unused-parameter: parameter value is never read\n")},
			wantMessage: "the selfCheck check of the checks step refused",
			wantLine:    "internal/x/x.go:3:1 cohere-go/unused-parameter: parameter value is never read"},
		{name: "stale documentation, no test failing",
			failedStep: reportFailedStep{Step: "checks", Check: "documentation"},
			checks: map[string][]byte{"documentation": []byte("documentation/data/rules.json is stale\n" +
				"cohere-dev: the documentation is stale, so nothing landed: recapture it\n")},
			wantMessage: "the documentation check of the checks step refused",
			wantLine:    "cohere-dev: the documentation is stale, so nothing landed: recapture it"},
		{name: "a tests script that failed after every package passed", failedStep: reportFailedStep{Step: "tests"},
			tests: append(slices.Clone(stepTailPassingTests), []byte("cohere-dev-gate: refused: the -race run "+
				"ended before it said how it ended\n")...),
			steps: map[string][]byte{"tests": []byte("integrate-job: why tests example.com/m/a: new\n" +
				"cohere-dev: no verdict from Shackler's own run, so nothing integrates: it ended 1\n")},
			wantMessage: "the tests step refused",
			wantLine:    "cohere-dev: no verdict from Shackler's own run, so nothing integrates: it ended 1"},
		{name: "a ruleCpu timeout", failedStep: reportFailedStep{Step: "checks", Check: "ruleCpu"},
			checks: map[string][]byte{"ruleCpu": []byte("=== RUN   TestRegisteredRuleCpuBudget\n" +
				"panic: test timed out after 30s\n\trunning tests:\n\t\tTestRegisteredRuleCpuBudget (30s)\n" +
				"FAIL\texample.com/m/internal/typescript_language/registry\t30.012s\nFAIL\n")},
			wantMessage: "panic: test timed out after 30s",
			wantLine:    "TestRegisteredRuleCpuBudget (30s)"},
		{name: "a preflight refusal", failedStep: reportFailedStep{Step: "preflight"},
			steps: map[string][]byte{"preflight": []byte("cohere-dev: the merge 1234abcd is onto 5678ef01, and " +
				"this job runs at 9abc2345, so its code wouldn't be the main it judges\n")},
			wantMessage: "the merge 1234abcd is onto 5678ef01",
			wantLine: "cohere-dev: the merge 1234abcd is onto 5678ef01, and this job runs at 9abc2345, so its code " +
				"wouldn't be the main it judges"},
	} {
		var account bytes.Buffer
		failedStep := row.failedStep
		job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
			failedStep: &failedStep, checkOutputs: row.checks, stepOutputs: row.steps, testOutput: row.tests,
			errorStream: discarded()}
		report := job.report(1, 7)
		failure := report.FirstFailure.Failure
		if failure == nil || !strings.Contains(failure.Message, row.wantMessage) ||
			!slices.Contains(report.FirstFailure.Lines, row.wantLine) {
			test.Errorf("%s: the first failure reads %+v, its lines %q, want %q and the line %q", row.name, failure,
				report.FirstFailure.Lines, row.wantMessage, row.wantLine)
			continue
		}
		if slices.ContainsFunc(report.FirstFailure.Lines, func(line string) bool {
			return strings.HasPrefix(line, integrateJobMarker) || strings.HasPrefix(line, "{")
		}) {
			test.Errorf("%s: the lines hold the account's or an event's: %q", row.name, report.FirstFailure.Lines)
		}
		line, lineError := reportLine(report)
		if lineError != nil {
			test.Fatal(lineError)
		}
		readSchemaSevenLine(test, line)
	}
}

// A step's last lines are at most reportFailureLinesMost, its last, each cut to reportTextBounds.line, and those
// holding a house path among them are left out and counted in the message.
func TestAStepsLastLinesAreHeldToTheirBounds(test *testing.T) {
	test.Parallel()
	said := []string{}
	for index := range reportFailureLinesMost + 10 {
		said = append(said, fmt.Sprintf("cohere-dev: line %d %s", index, strings.Repeat("x", 500)))
	}
	said = append(said, "cohere-dev: it read "+zachHousePaths[0]+"someone/secret.go", "cohere-dev: the last line")
	var account bytes.Buffer
	job := &integrateJobRun{account: bufio.NewWriter(&account), failedStep: &reportFailedStep{Step: "lay"},
		stepOutputs: map[string][]byte{"lay": []byte(strings.Join(said, "\n") + "\n")}, errorStream: discarded()}
	report := job.report(1, 7)
	lines := report.FirstFailure.Lines
	if len(lines) != reportFailureLinesMost || lines[len(lines)-1] != "cohere-dev: the last line" ||
		len(lines[0]) != reportTextBounds.line || slices.ContainsFunc(lines, holdsHousePath) {
		test.Fatalf("the lay step's lines read %q", lines)
	}
	if message := report.FirstFailure.Failure.Message; !strings.Contains(message,
		"1 of its lines naming where it failed") {
		test.Errorf("the message doesn't count the line left out: %q", message)
	}
}

// A first failure's message is a public comment's text, so each line of it holding a house path is left out, and the
// message says how many were, and how many of its lines were, at every schema (#550).
func TestAFirstFailuresMessageLeavesOutHousePaths(test *testing.T) {
	test.Parallel()
	output := []string{
		`{"Action":"output","Package":"a","Test":"TestTwo","Output":"    a_test.go:12: want 3, got 4\n"}`,
		`{"Action":"output","Package":"a","Test":"TestTwo","Output":"    reading ` + zachHousePaths[0] +
			`someone/tree/a.go\n"}`,
		`{"Action":"output","Package":"a","Test":"TestTwo","Output":"    a_test.go:13: opened ` + zachHousePaths[1] +
			`/x\n"}`,
		`{"Action":"fail","Package":"a","Test":"TestTwo"}`,
		`{"Action":"fail","Package":"a","Elapsed":0.1}`,
	}
	job := &integrateJobRun{testOutput: reportStream(output...), errorStream: discarded()}
	for _, schema := range []int{6, 7} {
		failure := job.report(1, schema).FirstFailure.Failure
		if failure == nil || slices.ContainsFunc(strings.Split(failure.Message, "\n"), holdsHousePath) ||
			!strings.Contains(failure.Message, "a_test.go:12: want 3, got 4") ||
			!strings.HasPrefix(failure.Message, "(left out for holding a house path: 2 of this message's lines") {
			test.Errorf("schema %d: the first failure's message reads %+v", schema, failure)
		}
	}
	if message := job.report(1, 7).FirstFailure.Failure.Message; !strings.Contains(message,
		"and 1 of its lines naming where it failed)") {
		test.Errorf("schema 7's message doesn't count the line left out of its lines: %q", message)
	}
}

// A package that fails in two parts, a shard of the plain run and the -race run, counts once in packages, and each
// part is its own failure.
func TestAPackageFailingInTwoPartsCountsOnce(test *testing.T) {
	test.Parallel()
	broken := []string{
		`{"Action":"fail","Package":"example.com/m/c","Test":"TestBroken","Elapsed":0.1}`,
		`{"Action":"fail","Package":"example.com/m/c","Elapsed":0.2}`,
	}
	output := slices.Concat(
		[]string{boxShardMarker + "1 of 2 example.com/m/c TestBroken"},
		broken,
		[]string{boxStepMarker + "sharded:example.com/m/c 1", boxRaceMarker},
		broken,
		[]string{boxStepMarker + "race 1"},
	)
	var account bytes.Buffer
	job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
		testOutput: reportStream(output...), errorStream: discarded()}
	report := job.report(1, 7)
	parts := []string{}
	for _, failure := range report.Failures {
		parts = append(parts, failure.Part)
	}
	if report.Packages == nil || report.Packages.Failed != 1 || !slices.Equal(parts, []string{"shard 1 of 2", "race"}) {
		test.Errorf("packages read %+v and the failures' parts %q, want 1 failed and both parts", report.Packages,
			parts)
	}
}

// Zach's reader before schema 7 takes 64 KiB and 100 test runs, and only from 7 its 256 KiB and 400 runs, so a report
// below 7 keeps the old caps.
func TestTheCapsRiseOnlyAtSchemaSeven(test *testing.T) {
	test.Parallel()
	events := []string{}
	for index := range 150 {
		events = append(events, fmt.Sprintf(`{"Action":"pass","Package":"example.com/m/p%d","Elapsed":%d}`, index,
			index+1))
	}
	var account bytes.Buffer
	job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
		testOutput: reportStream(events...), errorStream: discarded()}
	if six, seven := len(job.report(0, 6).TestRuns), len(job.report(0, 7).TestRuns); six != 100 || seven != 150 {
		test.Errorf("schema 6 says %d runs and schema 7 %d, want 100 and 150", six, seven)
	}
	if reportBytesMost(6) != 64*1024 || reportBytesMost(7) != 256*1024 {
		test.Errorf("the report holds %d bytes at schema 6 and %d at 7", reportBytesMost(6), reportBytesMost(7))
	}
}

// A kept output holds its last checkOutputMost bytes, so a check that prints without end can't fill the job's memory.
func TestAKeptOutputHoldsItsLastBytes(test *testing.T) {
	test.Parallel()
	kept := &checkOutput{}
	chunk := bytes.Repeat([]byte("x"), 1<<20)
	for range 9 {
		// Ignored: a checkOutput's write never fails.
		_, _ = kept.Write(chunk)
	}
	// Ignored: as the write above.
	_, _ = kept.Write([]byte("the end\n"))
	if held := kept.Bytes(); len(held) != checkOutputMost || !bytes.HasSuffix(held, []byte("the end\n")) {
		test.Errorf("the kept output holds %d bytes, want the last %d", len(held), checkOutputMost)
	}
}

// The compiler's and go vet's `<file>.go:<line>:<column>: ` lines are failure lines, as testing's are.
func TestCompileAndVetLinesAreFailureLines(test *testing.T) {
	test.Parallel()
	lines, housed := reportFailureLines([]string{"# example.com/m/d\n", "d.go:3:2: undefined: missing\n",
		"    d_test.go:7: want 1\n", "not a place\n"})
	if !slices.Equal(lines, []string{"d.go:3:2: undefined: missing", "d_test.go:7: want 1"}) || housed != 0 {
		test.Errorf("the failure lines read %q, %d left out", lines, housed)
	}
}

// What a step says on the job's errors stream while it runs is kept beside the terminal's copy, and the stream is
// given back after. The package-wide stream, the job's in production, is swapped with the job's, so a line said there
// is kept too; a job's own stream, a test's, is teed alone, into itself, and the package-wide one is left as it is.
// Not parallel: it swaps the package-wide errors stream, as a step does.
func TestAStepsOwnLinesAreKept(test *testing.T) {
	kept := &checkOutput{}
	before := streams.Errors
	keepingErrors(kept, streams.Errors, func(*bufio.Writer) {
		fmt.Fprintf(streams.Errors, "cohere-dev: a step's own refusal\n")
	})
	if streams.Errors != before || string(kept.Bytes()) != "cohere-dev: a step's own refusal\n" {
		test.Errorf("the step kept %q, and the stream was given back %t", kept.Bytes(), streams.Errors == before)
	}
	ownKept := &checkOutput{}
	written := &strings.Builder{}
	own := bufio.NewWriter(written)
	job := &integrateJobRun{errorStream: own}
	job.keepingJobErrors(ownKept, func() {
		if streams.Errors != before {
			test.Error("a job's own stream swapped the package-wide one")
		}
		fmt.Fprintf(job.errorStream, "cohere-dev: a step's own refusal\n")
	})
	if flushError := own.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	if job.errorStream != own || string(ownKept.Bytes()) != "cohere-dev: a step's own refusal\n" ||
		written.String() != "cohere-dev: a step's own refusal\n" {
		test.Errorf("a job's own stream kept %q and said %q, and was given back %t", ownKept.Bytes(),
			written.String(), job.errorStream == own)
	}
}

// A check that passed but left a process holding its output past its wait is refused, said in words with the check
// named, and its report's first failure says so (#550). The stand-in go leaves a child holding its output until the
// test lets it go, and the test waits for the child to end, so nothing outlives it.
// Not parallel: the check finds go on this process's own path, which the test sets, and writes the package-wide
// streams.
func TestACheckWhoseProcessHoldsItsOutputIsNamed(test *testing.T) {
	worktree := test.TempDir()
	path := filepath.Join(worktree, ruleCpuCheck)
	if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := os.WriteFile(path, []byte("stand-in budget check\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	bin := test.TempDir()
	holding, ended := filepath.Join(bin, "holding"), filepath.Join(bin, "ended")
	if writeError := os.WriteFile(holding, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	stand := "#!/bin/sh\n( while [ -e '" + holding + "' ]; do sleep 0.05; done; : > '" + ended + "' ) &\n" +
		"echo 'rule CPU budget check passed'\nexit 0\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "go"), []byte(stand), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	kept := &checkOutput{wait: 200 * time.Millisecond}
	code, checked := 0, false
	said := capturedErrors(func() {
		code, checked = checkRuleCpu(worktree, func() []string { return []string{"PATH=" + os.Getenv("PATH")} },
			kept)
	})
	if removeError := os.Remove(holding); removeError != nil {
		test.Fatal(removeError)
	}
	for deadline := time.Now().Add(10 * time.Second); !fileExists(ended); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			test.Fatal("the stand-in's child never ended")
		}
	}
	if code == 0 || !checked || !kept.Held() || !strings.Contains(said,
		"a process the ruleCpu check started still held its output after 200ms") {
		test.Fatalf("the held check exited %d, checked %t, held %t, said:\n%s", code, checked, kept.Held(), said)
	}
	var account bytes.Buffer
	job := &integrateJobRun{account: bufio.NewWriter(&account), heldCheck: "ruleCpu",
		failedStep:   &reportFailedStep{Step: "checks", Check: "ruleCpu"},
		checkOutputs: map[string][]byte{"ruleCpu": kept.Bytes()}, errorStream: discarded()}
	if failure := job.report(1, 7).FirstFailure.Failure; failure == nil ||
		failure.Message != "a process the ruleCpu check started still held its output after a minute" {
		test.Errorf("the held check's first failure reads %+v", failure)
	}
}

// A red in the tree's sampled isolation pass reaches failures as a red in the rules' pass does: its go test's output
// is kept beside the terminal's, so the report names the isolation test's package and the tree test that failed.
// Here the change reaches the isolation package alone, so the tree pass runs and the rules' pass has no rule to run.
// Not parallel: the check finds go on this process's own path, which the test sets, and writes the package-wide
// streams.
func TestARedTreeSamplePassReachesTheFailures(test *testing.T) {
	fixture := newRepositoryFixture(test)
	worktree := fixture.worktree("a")
	fixture.commitOn(worktree, map[string]string{
		"go.mod":                       "module example.com/m\n\ngo 1.21\n",
		registryFile:                   "package rules\n",
		unitIsolationFile:              "package check\n",
		unitIsolationPackage + "/a.go": "package check\n",
	}, "internal: the isolation package")
	commit := fixture.git(worktree, "rev-parse", "HEAD")
	bin := test.TempDir()
	stand := "#!/bin/sh\ncase \" $* \" in *\" -run=^" + unitIsolationTreeTest + "$ \"*)\n" +
		"echo '=== RUN   " + unitIsolationTreeTest + "'\n" +
		"echo '    unit_isolation_test.go:9: seed 1: cohere-go/S1005 finds otherwise in a unit a variant keeps'\n" +
		"echo '--- FAIL: " + unitIsolationTreeTest + " (0.01s)'\necho FAIL\n" +
		"printf 'FAIL\\texample.com/m/" + unitIsolationPackage + "\\t0.1s\\n'\necho FAIL\nexit 1 ;;\nesac\nexit 0\n"
	if writeError := executable_testing.WriteFile(filepath.Join(bin, "go"), []byte(stand), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	kept := &checkOutput{}
	code, ran := 0, false
	// The terminal is a file of the test's own, so the stand-in's `--- FAIL` lines never reach this test's own output,
	// where go test -json would read them as a result.
	said := capturedTerminal(test, func() {
		code, ran, _ = checkUnitIsolation(worktree, commit,
			func() []string { return []string{"PATH=" + os.Getenv("PATH")} }, kept)
	})
	if code == 0 || !ran {
		test.Fatalf("the red tree pass exited %d, ran %t:\n%s", code, ran, said)
	}
	var account bytes.Buffer
	job := &integrateJobRun{tree: worktree, account: bufio.NewWriter(&account),
		failedStep:   &reportFailedStep{Step: "checks", Check: "isolation"},
		checkOutputs: map[string][]byte{"isolation": kept.Bytes()}, errorStream: discarded()}
	report := job.report(1, 7)
	if len(report.Failures) != 1 || report.Failures[0].Package != unitIsolationPackage ||
		report.Failures[0].Part != "isolation" || !slices.Equal(report.Failures[0].Tests,
		[]string{unitIsolationTreeTest}) {
		test.Errorf("the red tree pass's failures read %+v\n%s", report.Failures, said)
	}
	if failure := report.FirstFailure.Failure; failure == nil || failure.Test != unitIsolationTreeTest ||
		!slices.Contains(report.FirstFailure.Lines, "unit_isolation_test.go:9: seed 1: cohere-go/S1005 finds "+
			"otherwise in a unit a variant keeps") {
		test.Errorf("the red tree pass's first failure reads %+v, lines %q", failure, report.FirstFailure.Lines)
	}
}
