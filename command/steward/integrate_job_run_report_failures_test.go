//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// schemaSevenReport is the report as schema 7 says it: schema 6's keys, failedStep, failures and failuresMore beside
// them, and firstFailure with its lines, each held to exactly its own keys, so a strict decode refuses any other.
type schemaSevenReport struct {
	schemaSixReport
	FirstFailure *struct {
		reportFailure
		Lines []string `json:"lines"`
	} `json:"firstFailure"`
	FailedStep *struct {
		Step  string `json:"step"`
		Check string `json:"check"`
	} `json:"failedStep"`
	Failures []struct {
		Package   string   `json:"package"`
		Part      string   `json:"part"`
		Tests     []string `json:"tests"`
		TestsMore *int     `json:"testsMore"`
	} `json:"failures"`
	FailuresMore *int `json:"failuresMore"`
}

// Loom's schema 7 grammar, written out here rather than read from the job's own, so the report is held to the reader's
// (the team lead's word of Loom's reader on #20xf3gz): failedStep's step and check from closed lists, a failure's part
// one of its words or a plain shard's place, at most 20 failures and 20 tests apiece, failuresMore said only above 0,
// and at most 30 lines of at most 400 characters, none holding a machine path.
var (
	loomFailedSteps  = []string{"preflight", "copy", "build", "measure", "tests", "checks", "none"}
	loomFailedChecks = []string{"vet", "ruleCpu", "isolation", "documentation", "selfCheck", "linuxTypes",
		"swiftTests"}
	loomFailurePart = regexp.MustCompile(
		`^(?:plain|race|whole-tree-race|isolation|ruleCpu|documentation|shard [1-9][0-9]* of [1-9][0-9]*)$`)
	loomFailureLabel  = regexp.MustCompile(`^(?:\.|[A-Za-z0-9_][A-Za-z0-9_./-]{0,99})$`)
	loomFailureTest   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./(){},:+=#@%~-]{0,299}$`)
	loomFailuresMost  = 20
	loomFailureTests  = 20
	loomFailureLines  = 30
	loomFailureLength = 400
)

// loomHoldsMachinePath says whether text holds any of loomMachinePaths.
func loomHoldsMachinePath(text string) bool {
	return slices.ContainsFunc(loomMachinePaths, func(mark string) bool { return strings.Contains(text, mark) })
}

// schemaSevenRefusal is why Loom's schema 7 reader refuses report, nil when it takes it.
func schemaSevenRefusal(report schemaSevenReport) error {
	if step := report.FailedStep; step != nil && (!slices.Contains(loomFailedSteps, step.Step) ||
		step.Check != "" && (step.Step != "checks" || !slices.Contains(loomFailedChecks, step.Check))) {
		return fmt.Errorf("failedStep says %+v, outside Loom's words", *step)
	}
	if len(report.Failures) > loomFailuresMost {
		return fmt.Errorf("failures holds %d, past the %d Loom takes", len(report.Failures), loomFailuresMost)
	}
	if report.FailuresMore != nil && *report.FailuresMore < 1 {
		return fmt.Errorf("failuresMore says %d, which is said by leaving it out", *report.FailuresMore)
	}
	for _, failure := range report.Failures {
		switch {
		case !loomTakes(loomFailureLabel, failure.Package):
			return fmt.Errorf("a failure names the package %q, which Loom refuses", failure.Package)
		case !loomFailurePart.MatchString(failure.Part):
			return fmt.Errorf("a failure of %s names the part %q, outside Loom's words", failure.Package, failure.Part)
		case failure.Tests == nil || len(failure.Tests) > loomFailureTests || failure.TestsMore == nil ||
			*failure.TestsMore < 0:
			return fmt.Errorf("a failure of %s names %d tests, testsMore %v", failure.Package, len(failure.Tests),
				failure.TestsMore)
		case slices.ContainsFunc(failure.Tests, func(name string) bool {
			return !loomFailureTest.MatchString(name) || strings.Contains(name, "://") || loomHoldsMachinePath(name)
		}):
			return fmt.Errorf("a failure of %s names a test Loom refuses", failure.Package)
		}
	}
	if report.FirstFailure == nil {
		return nil
	}
	if len(report.FirstFailure.Lines) > loomFailureLines {
		return fmt.Errorf("firstFailure holds %d lines, past the %d Loom takes", len(report.FirstFailure.Lines),
			loomFailureLines)
	}
	for _, line := range report.FirstFailure.Lines {
		if utf8.RuneCountInString(line) > loomFailureLength || loomHoldsMachinePath(line) {
			return errors.New("firstFailure holds a line past 400 characters or holding a machine path")
		}
	}
	return nil
}

// readSchemaSevenLine reads line, a report line's value, as schema 7: base64 of at most reportBytesMost(7) bytes of
// JSON, held strictly to schemaSevenReport's keys.
func readSchemaSevenLine(test *testing.T, line string) (schemaSevenReport, []byte) {
	test.Helper()
	contents, decodeError := base64.StdEncoding.DecodeString(line)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	if len(contents) > reportBytesMost(7) {
		test.Fatalf("the report is %d bytes, past the %d Loom takes", len(contents), reportBytesMost(7))
	}
	report := schemaSevenReport{}
	decoder := json.NewDecoder(bytes.NewReader(contents))
	decoder.DisallowUnknownFields()
	if strictError := decoder.Decode(&report); strictError != nil {
		test.Fatalf("the report holds a key schema 7 doesn't take: %v\n%s", strictError, contents)
	}
	if refusal := schemaSevenRefusal(report); refusal != nil {
		test.Fatalf("Loom's schema 7 reader refuses the report: %v\n%s", refusal, contents)
	}
	return report, contents
}

// failuresModule writes a tree whose go.mod declares module, as the copied tree's does, and returns it.
func failuresModule(test *testing.T, module string) string {
	test.Helper()
	tree := test.TempDir()
	if writeError := os.WriteFile(filepath.Join(tree, "go.mod"), []byte("module "+module+"\n"),
		0o644); writeError != nil {
		test.Fatal(writeError)
	}
	return tree
}

// isolationPackage is the isolation test's package as J-z0z413p's go test named it.
const isolationPackage = "github.com/system-inc/cohere/internal/go_language/check"

// isolationRedOutput is J-z0z413p's unit isolation, trimmed: the text its go test printed when four of its fixtures'
// subtests failed (the job's log at lines 958 to 1065 holds eleven), each under its parent's `--- FAIL`, its lines
// naming unit_isolation_test.go:745, then the test's own line, and the package's `FAIL`.
var isolationRedOutput = strings.Join([]string{
	"--- FAIL: TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps (51.13s)",
	"    --- FAIL: TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps/fixtures (0.00s)",
	"        --- FAIL: TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps/fixtures/" +
		"struct_conversion_by_field_copy_testdata (0.22s)",
	`            unit_isolation_test.go:745: struct_conversion_by_field_copy/testdata: seed 2, go1.7/versions, ` +
		`in strict: the whole package finds cohere-go/S1016 strict.go:532-550 "should convert v1 (type t1) to ` +
		`tagged instead of using struct literal" 1 times, the variant 0`,
	`            unit_isolation_test.go:745: struct_conversion_by_field_copy/testdata: seed 3, go1.7/versions, ` +
		`in strict: the whole package finds cohere-go/S1016 strict.go:604-622 "should convert v2 (type otherTag) ` +
		`to tagged instead of using struct literal" 1 times, the variant 0`,
	"        --- FAIL: TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps/fixtures/staticcheck_code_testdata " +
		"(3.11s)",
	`            unit_isolation_test.go:745: staticcheck_code/testdata: seed 1, range_string_runes, in ` +
		`blankAndConstant: the whole package finds cohere-go/S1005 range_string_runes.go:2174-2175 "unnecessary ` +
		`assignment to the blank identifier" 1 times, the variant 0`,
	"        --- FAIL: TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps/fixtures/" +
		"redundant_sprintf_of_string_testdata (1.58s)",
	`            unit_isolation_test.go:745: redundant_sprintf_of_string/testdata: seed 1, go1.17/tagged, in older: ` +
		`the whole package finds cohere-go/S1025 tagged.go:334-358 "the argument's underlying type is a slice of ` +
		`bytes, should use a simple conversion instead of fmt.Sprintf" 1 times, the variant 0`,
	"        --- FAIL: TestEveryIsolatedRuleFindsTheSameInTheUnitsAVariantKeeps/fixtures/time_since_testdata (0.57s)",
	`            unit_isolation_test.go:745: time_since/testdata: seed 1, parity, in leftAlone: the whole package ` +
		`finds cohere-go/S1024 parity.go:2156-2173 "should use time.Until instead of t.Sub(time.Now())" 1 times, ` +
		`the variant 0`,
	"    unit_isolation_test.go:760: isolated 215 rules over 160 of 160 fixtures: 560 packages, 1680 variants over " +
		"seeds [1 2 3], 5493 function units stubbed and 4470 kept, 14758 findings in kept units compared; 60 " +
		"packages left out",
	"FAIL",
	"FAIL\t" + isolationPackage + "\t51.456s",
	"FAIL",
}, "\n") + "\n"

// isolationRedJob is J-z0z413p at its end: its tests passed, the isolation test's package among them, its checks'
// isolation printed isolationRedOutput and refused, and the job recorded so.
func isolationRedJob(test *testing.T) *integrateJobRun {
	test.Helper()
	tests := reportStream(
		`{"Action":"pass","Package":"`+isolationPackage+`","Test":"`+unitIsolationTest+`","Elapsed":1}`,
		`{"Action":"pass","Package":"`+isolationPackage+`","Test":"TestTheIsolationCore","Elapsed":1}`,
		`{"Action":"pass","Package":"`+isolationPackage+`","Elapsed":2}`,
		`{"Action":"pass","Package":"github.com/system-inc/cohere/internal/go_language","Test":"TestLoad","Elapsed":1}`,
		`{"Action":"pass","Package":"github.com/system-inc/cohere/internal/go_language","Elapsed":1}`,
	)
	var account bytes.Buffer
	return &integrateJobRun{tree: failuresModule(test, "github.com/system-inc/cohere"),
		account: bufio.NewWriter(&account), testOutput: append(tests, []byte(boxStepMarker+"tests 3\n")...),
		stepSeconds: map[string]float64{"tests": 3, "checks": 52.7},
		failedStep:  &reportFailedStep{Step: "checks", Check: "isolation"},
		checkOutputs: map[string][]byte{"ruleCpu": []byte("ok  \tgithub.com/system-inc/cohere/internal/" +
			"typescript_language/registry\t1.010s\n"), "isolation": []byte(isolationRedOutput)},
		errorStream: discarded()}
}

// J-z0z413p's red, read as schema 7: the checks step's isolation refused, which failedStep names; failures names the
// isolation test's package, its part the check, and every test that failed in the order its go test printed them; the
// first failure is the isolation test, its file and line unit_isolation_test.go:745 and its lines each line it printed
// naming one; and tests and packages count it failed, where schema 6 read 0. The record is the one Loom's reader will
// take, every key its own.
func TestJz0z413psRedNamesItsIsolationFailures(test *testing.T) {
	test.Parallel()
	job := isolationRedJob(test)
	report := job.report(1, 7)
	if report.FailedStep == nil || *report.FailedStep != (reportFailedStep{Step: "checks", Check: "isolation"}) {
		test.Errorf("failedStep reads %+v, want the checks step's isolation", report.FailedStep)
	}
	wantTests := []string{
		unitIsolationTest,
		unitIsolationTest + "/fixtures",
		unitIsolationTest + "/fixtures/struct_conversion_by_field_copy_testdata",
		unitIsolationTest + "/fixtures/staticcheck_code_testdata",
		unitIsolationTest + "/fixtures/redundant_sprintf_of_string_testdata",
		unitIsolationTest + "/fixtures/time_since_testdata",
	}
	if len(report.Failures) != 1 || report.Failures[0].Package != unitIsolationPackage ||
		report.Failures[0].Part != "isolation" || !slices.Equal(report.Failures[0].Tests, wantTests) ||
		report.Failures[0].TestsMore != 0 {
		test.Errorf("failures read %+v, want %s in isolation, its tests %q", report.Failures, unitIsolationPackage,
			wantTests)
	}
	failure := report.FirstFailure.Failure
	if failure == nil || failure.Package != isolationPackage || failure.Test != unitIsolationTest ||
		failure.File != "unit_isolation_test.go" || failure.Line != 745 {
		test.Fatalf("the first failure reads %+v, want %s at unit_isolation_test.go:745", failure, unitIsolationTest)
	}
	wantLines := []string{}
	for _, line := range strings.Split(isolationRedOutput, "\n") {
		if strings.Contains(line, "unit_isolation_test.go:") {
			wantLines = append(wantLines, strings.TrimSpace(line))
		}
	}
	if !slices.Equal(report.FirstFailure.Lines, wantLines) {
		test.Errorf("the first failure's lines read %q, want %q", report.FirstFailure.Lines, wantLines)
	}
	if report.Tests == nil || *report.Tests != (reportTests{Passed: 2, Failed: 1}) || report.Packages == nil ||
		report.Packages.Failed != 1 {
		test.Errorf("the counts read tests %+v and packages %+v, want the isolation test failed and its package",
			report.Tests, report.Packages)
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	read, contents := readSchemaSevenLine(test, line)
	if read.FailedStep == nil || read.FailedStep.Step != "checks" || read.FailedStep.Check != "isolation" ||
		len(read.Failures) != 1 || read.Failures[0].TestsMore == nil || read.FirstFailure == nil ||
		len(read.FirstFailure.Lines) != len(wantLines) {
		test.Errorf("the schema 7 line reads back as %s", contents)
	}
}

// Under schema 6, the schema the job says until Loom reads 7, the same red says none of schema 7's keys: no
// failedStep, no failures and no lines, its counts and first failure as schema 6 read them, and Loom's schema 6 reader
// takes the line.
func TestSchemaSevensKeysWaitForSchemaSeven(test *testing.T) {
	test.Parallel()
	report := isolationRedJob(test).report(1, 6)
	if report.FailedStep != nil || report.Failures != nil || report.FirstFailure.Said || report.Tests == nil ||
		report.Tests.Failed != 0 {
		test.Errorf("a schema 6 report says schema 7's reading: %+v", report)
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	contents, decodeError := base64.StdEncoding.DecodeString(line)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	if _, _, refusal := readReportContents(contents); refusal != nil {
		test.Errorf("Loom's schema 6 reader refuses the line: %v\n%s", refusal, contents)
	}
	// A red test's first failure keeps its lines to schema 7 as well.
	red := &integrateJobRun{testOutput: reportStream(
		`{"Action":"output","Package":"a","Test":"TestTwo","Output":"    a_test.go:12: want 3, got 4\n"}`,
		`{"Action":"fail","Package":"a","Test":"TestTwo"}`,
		`{"Action":"fail","Package":"a","Elapsed":0.1}`,
	), errorStream: discarded()}
	if lines := red.report(1, 6).FirstFailure.Lines; lines != nil {
		test.Errorf("a schema 6 first failure says lines %q", lines)
	}
	if lines := red.report(1, 7).FirstFailure.Lines; !slices.Equal(lines, []string{"a_test.go:12: want 3, got 4"}) {
		test.Errorf("a schema 7 first failure says lines %q, want its own line", lines)
	}
}

// A test that fails in any part of the tests step, or in a check's own go test, reads failed 1 and is named in
// failures with its part, in Loom's words: the plain run, a shard by its place, the -race run, the whole tree readers'
// plain job, which is the plain run's, their -race job, and the isolation check. A failure in any of them counts in
// tests and in packages, a failure under -race among them (the Go Square's ruling on #550). Each line Loom's reader
// takes.
func TestEachPartsFailureIsCountedAndNamed(test *testing.T) {
	test.Parallel()
	passing := []string{
		`{"Action":"pass","Package":"example.com/m/a","Test":"TestFine","Elapsed":1}`,
		`{"Action":"pass","Package":"example.com/m/a","Elapsed":1}`,
	}
	broken := func(importPath string) []string {
		return []string{
			`{"Action":"output","Package":"` +
				importPath +
				`","Test":"TestBroken","Output":"    b_test.go:7: want 1\n"}`,
			`{"Action":"fail","Package":"` + importPath + `","Test":"TestBroken","Elapsed":0.1}`,
			`{"Action":"fail","Package":"` + importPath + `","Elapsed":0.2}`,
		}
	}
	for _, row := range []struct {
		part, packageName string
		output            []string
		checks            map[string][]byte
		packagesFailed    int
	}{
		{part: "plain", packageName: "b", packagesFailed: 1,
			output: slices.Concat(passing, broken("example.com/m/b"), []string{boxStepMarker + "tests 2"})},
		{part: "shard 2 of 3", packageName: "c", packagesFailed: 1,
			output: slices.Concat(passing, []string{boxStepMarker + "tests 1",
				boxShardMarker + "2 of 3 example.com/m/c TestBroken"}, broken("example.com/m/c"),
				[]string{boxStepMarker + "sharded:example.com/m/c 1"})},
		{part: "race", packageName: "c", packagesFailed: 1,
			output: slices.Concat(passing, []string{boxStepMarker + "tests 1", boxRaceMarker},
				broken("example.com/m/c"), []string{boxStepMarker + "race 1"})},
		{part: "plain", packageName: "w", packagesFailed: 1,
			output: slices.Concat(passing, []string{boxStepMarker + "tests 1"}, broken("example.com/m/w"),
				[]string{boxStepMarker + "whole-tree 1"})},
		{part: "whole-tree-race", packageName: "w", packagesFailed: 1,
			output: slices.Concat(passing, []string{boxStepMarker + "tests 1", boxRaceMarker,
				boxStepMarker + "race 0"}, broken("example.com/m/w"), []string{boxStepMarker + "whole-tree-race 1"})},
		{part: "isolation", packageName: "check", packagesFailed: 1,
			output: slices.Concat(passing, []string{boxStepMarker + "tests 1"}),
			checks: map[string][]byte{"isolation": []byte("--- FAIL: TestBroken (0.01s)\n    b_test.go:7: want 1\n" +
				"FAIL\nFAIL\texample.com/m/check\t0.5s\nFAIL\n")}},
	} {
		var account bytes.Buffer
		job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
			testOutput: reportStream(row.output...), checkOutputs: row.checks, errorStream: discarded()}
		report := job.report(1, 7)
		if report.Tests == nil || report.Tests.Failed != 1 || report.Packages == nil ||
			report.Packages.Failed != row.packagesFailed {
			test.Errorf("%s: the counts read tests %+v and packages %+v, want 1 test and %d packages failed",
				row.part, report.Tests, report.Packages, row.packagesFailed)
		}
		want := reportPackageFailure{Package: row.packageName, Part: row.part, Tests: []string{"TestBroken"}}
		if len(report.Failures) != 1 || report.Failures[0].Package != want.Package ||
			report.Failures[0].Part != want.Part || !slices.Equal(report.Failures[0].Tests, want.Tests) ||
			report.Failures[0].TestsMore != 0 {
			test.Errorf("%s: failures read %+v, want %+v", row.part, report.Failures, want)
		}
		if lines := report.FirstFailure.Lines; !slices.Equal(lines, []string{"b_test.go:7: want 1"}) {
			test.Errorf("%s: the first failure's lines read %q", row.part, lines)
		}
		line, lineError := reportLine(report)
		if lineError != nil {
			test.Fatal(lineError)
		}
		readSchemaSevenLine(test, line)
	}
}

// A failure names at most reportFailureTestsMost tests and counts the rest, a test whose name holds a machine path
// among them; the first failure's lines are at most reportFailureLinesMost, each cut to its bound, and a line holding a
// machine path is left out. A -v run's lines, printed before its result, are its test's as well. A test whose name Loom
// doesn't take, a backtick in it, is counted as one holding a machine path is. Failures past reportFailuresMost are
// counted in failuresMore, and the module's own package is named `.`.
func TestAFailuresTestsAndLinesAreHeldToTheirBounds(test *testing.T) {
	test.Parallel()
	lines := []string{"=== RUN   TestMany", "    many_test.go:1: " + loomMachinePaths[0] + "someone/secret"}
	for index := range reportFailureLinesMost + 5 {
		lines = append(lines, fmt.Sprintf("    many_test.go:%d: %s", index+2, strings.Repeat("x", 600)))
	}
	lines = append(lines, "--- FAIL: TestMany (0.00s)", "    --- FAIL: TestMany/"+loomMachinePaths[1]+" (0.00s)",
		"    --- FAIL: TestMany/a_`quoted`_case (0.00s)")
	for index := range reportFailureTestsMost + 4 {
		lines = append(lines, fmt.Sprintf("    --- FAIL: TestMany/case_%d (0.00s)", index))
	}
	lines = append(lines, "FAIL", "FAIL\texample.com/m/many\t0.1s", "FAIL")
	read := readCheckFailures([]byte(strings.Join(lines, "\n")+"\n"), "ruleCpu")
	if len(read.firstLines) != reportFailureLinesMost || !strings.HasPrefix(read.firstLines[0], "many_test.go:2: ") ||
		len(read.firstLines[0]) != reportTextBounds.line {
		test.Fatalf("the first failure's lines are %q, want %d, the first many_test.go:2's cut to %d", read.firstLines,
			reportFailureLinesMost, reportTextBounds.line)
	}
	var account bytes.Buffer
	job := &integrateJobRun{tree: failuresModule(test, "example.com/m"), account: bufio.NewWriter(&account),
		errorStream: discarded()}
	failures, more := job.reportFailures(read.failing)
	if more != 0 ||
		len(failures) != 1 ||
		len(failures[0].Tests) != reportFailureTestsMost ||
		failures[0].TestsMore != 7 ||
		failures[0].Tests[0] != "TestMany" ||
		slices.ContainsFunc(failures[0].Tests, holdsMachinePath) ||
		slices.ContainsFunc(failures[0].Tests, func(name string) bool { return strings.Contains(name, "`") }) {
		test.Errorf("the failure reads %+v, %d more, want %d tests named and 7 more", failures, more,
			reportFailureTestsMost)
	}
	many := []failingRun{{importPath: "example.com/m", part: "plain"}}
	for index := range reportFailuresMost + 2 {
		many = append(many, failingRun{importPath: fmt.Sprintf("example.com/m/p%d", index), part: "plain"})
	}
	failures, more = job.reportFailures(many)
	if len(failures) != reportFailuresMost || failures[0].Package != "." || failures[1].Package != "p0" || more != 3 {
		test.Errorf("%d failures from %+v, %d more, want %d from the module's own and 3 more", len(failures),
			failures[0], more, reportFailuresMost)
	}
}

// A red whose failures carry the line past what Loom takes leaves out the failures past the first, the last first,
// until it fits, each counted in failuresMore. Names Loom takes can't carry a report that far, so its names are escapes
// no failure would name, and the line is read for its size and its failures alone, never held to Loom's grammar: the
// trim is the line's last defence, never a road a real report takes.
func TestTheFailuresAreLeftOutLastToFit(test *testing.T) {
	test.Parallel()
	report := integrateJobReport{Schema: 7, FailedStep: &reportFailedStep{Step: "tests"}}
	for index := range reportFailuresMost {
		failure := reportPackageFailure{Package: fmt.Sprintf("p%d", index), Part: "plain"}
		for named := range reportFailureTestsMost {
			// All escapes, so twenty failures at their widest carry the line past what Loom takes.
			failure.Tests = append(failure.Tests, fmt.Sprintf("%03d", named)+strings.Repeat("\x01", 297))
		}
		report.Failures = append(report.Failures, failure)
	}
	line, lineError := reportLine(report)
	if lineError != nil {
		test.Fatal(lineError)
	}
	contents, decodeError := base64.StdEncoding.DecodeString(line)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	if len(contents) > reportBytesMost(7) {
		test.Fatalf("the report is %d bytes, past the %d Loom takes", len(contents), reportBytesMost(7))
	}
	read := schemaSevenReport{}
	if readError := json.Unmarshal(contents, &read); readError != nil {
		test.Fatal(readError)
	}
	if len(read.Failures) == 0 || len(read.Failures) == reportFailuresMost || read.Failures[0].Package != "p0" ||
		read.FailuresMore == nil || *read.FailuresMore != reportFailuresMost-len(read.Failures) ||
		len(report.Failures) != reportFailuresMost {
		test.Errorf("%d failures are said, from %v, failuresMore %v, want the first few, the rest counted, and the "+
			"caller's %d kept", len(read.Failures), read.Failures[0].Package, read.FailuresMore, len(report.Failures))
	}
}

// A red that recorded no step that refused says failedStep none, Loom's word, in its report line, never silent; a red
// that recorded one says that step there, and a green says none. None of them says a failed step in a line of its own,
// which the library's report says.
func TestARedThatNamesNoFailureIsSaidSo(test *testing.T) {
	test.Parallel()
	var account bytes.Buffer
	saysItsReport := func(job *integrateJobRun, code int) {
		test.Helper()
		line, lineError := reportLine(job.report(code, integrateJobReportSchema))
		if lineError != nil {
			test.Fatal(lineError)
		}
		if !strings.Contains(account.String(), integrateJobMarker+"report "+line+"\n") {
			test.Errorf("the account doesn't say the job's report line:\n%s", account.String())
		}
		noDroppedLines(test, account.String())
		account.Reset()
	}
	job := &integrateJobRun{account: bufio.NewWriter(&account), errorStream: discarded()}
	if report := job.report(1, 7); report.FailedStep == nil || *report.FailedStep !=
		(reportFailedStep{Step: "none"}) {
		test.Errorf("a red that recorded no step says failedStep %+v, want none", report.FailedStep)
	}
	job.sayReport(1)
	saysItsReport(job, 1)
	job.failedStep = &reportFailedStep{Step: "checks", Check: "ruleCpu"}
	if report := job.report(1, 7); report.FailedStep == nil || *report.FailedStep != *job.failedStep {
		test.Errorf("a red that recorded the rule CPU budget says failedStep %+v", report.FailedStep)
	}
	job.sayReport(1)
	saysItsReport(job, 1)
	green := &integrateJobRun{account: bufio.NewWriter(&account), errorStream: discarded()}
	if report := green.report(0, 7); report.FailedStep != nil || report.Failures != nil {
		test.Errorf("a green job says a failed step: %+v", report)
	}
	green.sayReport(0)
	saysItsReport(green, 0)
}

// failedStepSaid is the failedStep the report line of a job's errors says, failing the test when it doesn't read.
func failedStepSaid(test *testing.T, errors string) reportFailedStep {
	test.Helper()
	_, keys := readReportLine(test, errors)
	read := reportFailedStep{}
	if unmarshalError := json.Unmarshal(keys["failedStep"], &read); unmarshalError != nil {
		test.Fatalf("the report line's failedStep %s doesn't read: %v", keys["failedStep"], unmarshalError)
	}
	return read
}

// A whole job records the step that refused where it refused, and says it in its report line and its framed report: a
// red test the tests step, and a stale documentation the checks step's documentation check.
func TestAnIntegrateJobRecordsTheStepThatRefused(test *testing.T) {
	test.Parallel()
	red := newIntegrateJobFixture(test)
	red.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	red.reply("tests.fails", "example.com/fixture/alpha")
	ran := red.integrateJob(red.merged())
	if said := failedStepSaid(test, ran.errors); ran.exit != 1 || said != (reportFailedStep{Step: "tests"}) ||
		!red.stepFailed(ran, "Tests") {
		test.Errorf("the red tests job exited %d and said the failed step %+v, not its tests:\n%s", ran.exit, said,
			ran.errors)
	}
	stale := newIntegrateJobFixture(test)
	stale.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	stale.commitOn(stale.worktree("a"), map[string]string{documentationGenerator + "/main.go": "package main\n\n" +
		"func main() {}\n"}, "internal: a documentation generator")
	ran = stale.integrateJob(stale.merged(), "INTEGRATE_JOB_DOCUMENTATION_FAILS=1")
	if said := failedStepSaid(test, ran.errors); ran.exit != 1 ||
		said != (reportFailedStep{Step: "checks", Check: "documentation"}) ||
		!stale.stepFailed(ran, "Documentation") {
		test.Errorf("the stale documentation's job exited %d and said the failed step %+v:\n%s", ran.exit, said,
			ran.errors)
	}
}
