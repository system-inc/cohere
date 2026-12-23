//go:build unix

package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/swift_tests_read_paths"
)

// A red Swift tests check names its failing tests (readSwiftCheckFailures, #20xf3gz): J-jnqnqh5's checks refused on
// two issues Swift Testing recorded in aScriptsVerdictIsKeptAndMissesAfterAnEdit(), and its record said "0 tests
// failed", since only the checks' go tests were read.

// swiftTestsRedOutput is what J-jnqnqh5's Swift tests check printed of swift test: the two issues it recorded, each
// with the lines that carry it on, and swift test's last lines, its own words as the job's log kept them.
func swiftTestsRedOutput(test *testing.T) []byte {
	test.Helper()
	output, readError := os.ReadFile(filepath.Join("testdata", "swift_tests_red.txt"))
	if readError != nil {
		test.Fatal(readError)
	}
	return output
}

// The transcript reads as one failing test, named once though it recorded two issues; its first issue is the first
// failure, at LintVerdictCacheTests.swift:466, its message the expectation and the lines that carry it on; and
// swift_language is the package that failed.
func TestASwiftTranscriptsIssuesAreItsFailures(test *testing.T) {
	test.Parallel()
	read := readSwiftCheckFailures(swiftTestsRedOutput(test), test.TempDir())
	const failing = "aScriptsVerdictIsKeptAndMissesAfterAnEdit()"
	if want := []string{swift_tests_read_paths.Package + " " + failing}; !slices.Equal(read.failedTests, want) {
		test.Errorf("failing tests read %q, want %q", read.failedTests, want)
	}
	if want := []string{swift_tests_read_paths.Package}; !slices.Equal(read.unnamedPackages, want) {
		test.Errorf("failed packages read %q, want %q", read.unnamedPackages, want)
	}
	if read.first == nil {
		test.Fatal("no first failure was read")
	}
	if read.first.Package != swift_tests_read_paths.Package || read.first.Test != failing ||
		read.first.File != "LintVerdictCacheTests.swift" || read.first.Line != 466 ||
		!strings.HasPrefix(read.first.Message, "Expectation failed: !edited.typesBuild.contains(") ||
		!strings.Contains(read.first.Message, "TypesPhase.reusedWords → \"no input changed") {
		test.Errorf("the first failure read %+v", *read.first)
	}
	if len(read.firstLines) != 7 || !strings.HasPrefix(read.firstLines[0], "✘ Test "+failing) ||
		!strings.HasPrefix(read.firstLines[6], "↳     TypesPhase.reusedWords") {
		test.Errorf("the first failure's lines read %q, want its issue and the six that carry it on", read.firstLines)
	}
}

// XCTest's failures, and a Swift Testing test that failed with no issue line, are read too, each once; XCTest names a
// file by its absolute path, which is said relative to the job's tree, never as the tree's own path.
func TestXcTestsAndPlainSwiftFailuresAreRead(test *testing.T) {
	test.Parallel()
	tree := test.TempDir()
	file := filepath.Join(tree, "swift_language", "Tests", "B.swift")
	read := readSwiftCheckFailures([]byte("✘ Test \"a named case\" failed after 0.1 seconds.\n"+
		file+":12: error: -[CohereTests.SomeTests testIt] : XCTAssertEqual failed\n"+
		file+":14: error: -[CohereTests.SomeTests testIt] : again\n"+
		"✘ Test run with 3 tests in 1 suite failed after 0.2 seconds with 1 issue.\n"), tree)
	want := []string{swift_tests_read_paths.Package + " a_named_case",
		swift_tests_read_paths.Package + " CohereTests.SomeTests.testIt"}
	if !slices.Equal(read.failedTests, want) {
		test.Errorf("failing tests read %q, want %q", read.failedTests, want)
	}
	if read.first == nil || read.first.File != "swift_language/Tests/B.swift" || read.first.Line != 12 ||
		read.first.Message != "XCTAssertEqual failed" {
		test.Errorf("the first failure read %+v, want XCTest's at swift_language/Tests/B.swift:12", read.first)
	}
	if len(read.firstLines) != 1 || strings.Contains(read.firstLines[0], tree) {
		test.Errorf("the first failure's lines read %q, want its one line without the tree's path", read.firstLines)
	}
}

// A first failure's file outside the job's tree is left out of its file and its lines, and counted with the lines
// left out, so no path of the machine's reaches a public comment.
func TestASwiftFailuresFileOutsideTheTreeIsLeftOut(test *testing.T) {
	test.Parallel()
	read := readSwiftCheckFailures([]byte(filepath.Join(test.TempDir(), "B.swift")+
		":3: error: -[CohereTests.SomeTests testIt] : XCTAssertTrue failed\n"), test.TempDir())
	if read.first == nil || read.first.File != "" || read.first.Line != 3 || len(read.firstLines) != 0 ||
		read.firstLinesWithMachinePaths != 1 {
		test.Errorf("the first failure read %+v, lines %q and %d left out, want no file, no lines and 1 left out",
			read.first, read.firstLines, read.firstLinesWithMachinePaths)
	}
}

// J-jnqnqh5 read as schema 7: its tests passed, its Swift tests check refused, so the record counts the Swift test
// failed and swift_language a failed package, names it as the first failure, and counts it in failuresMore, since
// Loom's reader has no part word for the Swift tests, where it said 0 tests failed.
func TestJjnqnqh5sRedNamesItsSwiftFailure(test *testing.T) {
	test.Parallel()
	tests := reportStream(
		`{"Action":"pass","Package":"github.com/system-inc/cohere/internal/go_language","Test":"TestLoad","Elapsed":1}`,
		`{"Action":"pass","Package":"github.com/system-inc/cohere/internal/go_language","Elapsed":1}`,
	)
	var account bytes.Buffer
	job := &integrateJobRun{tree: failuresModule(test, redsModule), account: bufio.NewWriter(&account),
		testOutput:   append(tests, []byte(boxStepMarker+"tests 3\n")...),
		stepSeconds:  map[string]float64{"tests": 3, "checks": 278.9},
		failedStep:   &reportFailedStep{Step: "checks", Check: "swiftTests"},
		checkOutputs: map[string][]byte{"documentation": nil, "swiftTests": swiftTestsRedOutput(test)},
		errorStream:  discarded()}
	report := job.report(1, 7)
	if report.Tests == nil || report.Tests.Failed != 1 || report.Tests.Passed != 1 {
		test.Errorf("tests read %+v, want 1 passed and the Swift test failed", report.Tests)
	}
	if report.Packages == nil || report.Packages.Failed != 1 {
		test.Errorf("packages read %+v, want swift_language failed", report.Packages)
	}
	if report.FailuresMore != 1 || len(report.Failures) != 0 {
		test.Errorf("failures read %+v and %d more, want none named and swift_language counted", report.Failures,
			report.FailuresMore)
	}
	failure := report.FirstFailure.Failure
	if failure == nil || failure.Package != swift_tests_read_paths.Package ||
		failure.Test != "aScriptsVerdictIsKeptAndMissesAfterAnEdit()" || failure.Line != 466 {
		test.Errorf("the first failure reads %+v, want the Swift test at its line 466", failure)
	}
	if _, encodeError := reportLine(report); encodeError != nil {
		test.Errorf("the record didn't encode: %v", encodeError)
	}
}
