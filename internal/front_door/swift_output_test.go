package front_door

import (
	"bufio"
	"bytes"
	"testing"
	"time"
)

// TestASwiftWarningIsAWarning holds the contract's spelling: a compiler warning is `warning`, and the
// view spells it warn, as the settings do; an error stays an error. Both count as type errors, since
// both gate.
// Not parallel: it swaps testInvocation's output and summary, and acceptFinding counts into its summary
func TestASwiftWarningIsAWarning(test *testing.T) {
	restorePackageStateAfter(test)
	testInvocation.output, testInvocation.summary = outputSettings{Mode: outputHuman}, runSummary{}

	var out bytes.Buffer
	stream := bufio.NewWriter(&out)
	run := newContractRun(testInvocation, stream, contractModeCheck, swiftLanguage, "", time.Now())
	for _, severity := range []string{"warning", "error"} {
		record := &contractFindingRecord{Source: "compiler", File: "Sources/A.swift", Line: 3, Column: 7,
			Severity: severity, Rule: "VariableNeverMutated", Message: "never mutated"}
		if acceptFindingError := run.acceptFinding(record); acceptFindingError != nil {
			test.Fatal(acceptFindingError)
		}
	}
	flushStream(test, stream)
	want := "Sources/A.swift:3:7 warn #VariableNeverMutated never mutated\n" +
		"Sources/A.swift:3:7 error #VariableNeverMutated never mutated\n"
	if out.String() != want {
		test.Errorf("findings:\n got  %q\n want %q", out.String(), want)
	}
	if testInvocation.summary.TypeErrors != 2 {
		test.Errorf("counted %d type errors, want both", testInvocation.summary.TypeErrors)
	}
}

// TestASwiftGapSaysItself is the footer's wording for files nothing checked: the count and the kinds,
// since the notes that name the files are --verbose's.
func TestASwiftGapSaysItself(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		withoutRecord, unreadable int
		want                      string
	}{
		{1, 1, "2 files nothing checked: 1 with no compiler record, 1 unreadable"},
		{1, 0, "1 file nothing checked: 1 with no compiler record"},
		{0, 3, "3 files nothing checked: 3 unreadable"},
		{0, 0, ""},
	} {
		if got := contractUncheckedFiles(testCase.withoutRecord, testCase.unreadable); got != testCase.want {
			test.Errorf(
				"contractUncheckedFiles(%d, %d) = %q, want %q",
				testCase.withoutRecord,
				testCase.unreadable,
				got,
				testCase.want,
			)
		}
	}
}
