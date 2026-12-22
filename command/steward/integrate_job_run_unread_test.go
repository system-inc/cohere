package main

import (
	"bufio"
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"
)

// pastTheBuffer is a line of `go test -json` longer than the 16 MiB every reader of the tests' output buffers, a test's
// output that never broke its line, so a reader stops at it.
func pastTheBuffer() string {
	return `{"Action":"output","Package":"example.com/big","Test":"TestBig","Output":"` +
		strings.Repeat("x", 16*1024*1024) + `"}`
}

// unreadStream is a box's run that passed example.com/small, then printed a line past the buffer, then failed
// example.com/big: read only up to that line, it is a run that passed.
func unreadStream(commit string) []byte {
	return []byte(strings.Join([]string{
		boxMarker + commit + " on darwin/arm64",
		`{"Action":"pass","Package":"example.com/small","Test":"TestSmall"}`,
		`{"Action":"pass","Package":"example.com/small","Elapsed":0.1}`,
		pastTheBuffer(),
		`{"Action":"fail","Package":"example.com/big","Test":"TestBig"}`,
		`{"Action":"fail","Package":"example.com/big","Elapsed":0.2}`,
	}, "\n") + "\n")
}

// A run whose output holds a line past the readers' buffer is never read as a pass (#1wvvhvz): the box's verdict is
// no verdict, the report leaves out the tests it couldn't read whole and says why on the account, and the account's
// package counts say they are unread rather than counting what came before the line.
func TestAStreamPastTheReadersBufferIsNeverReadAsAPass(test *testing.T) {
	test.Parallel()
	commit := strings.Repeat("0123456789", 4)
	output := unreadStream(commit)
	if _, unavailable := readBoxRun(output, nil, "the box", commit, nil); !strings.Contains(unavailable,
		"the box's run couldn't be read whole") {
		test.Errorf("a run read in part is a verdict, its refusal %q", unavailable)
	}
	var account bytes.Buffer
	job := &integrateJobRun{testOutput: output, account: bufio.NewWriter(&account), errorStream: discarded()}
	report := job.report(1, integrateJobReportSchema)
	if report.Packages != nil || report.Tests != nil || report.FirstFailure.Said || report.testsUnread == nil {
		test.Errorf("a report of tests read in part says packages %+v, tests %+v, first failure %+v (unread %v)",
			report.Packages, report.Tests, report.FirstFailure, report.testsUnread)
	}
	job.sayReport(1)
	job.sayPackagesOf(scriptTestsRun(output))
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	for _, want := range []string{
		integrateJobAccount + "report tests unread, so its packages, tests and first failure are left out: ",
		integrateJobAccount + "packages tests unread: ",
	} {
		if !strings.Contains(account.String(), want) {
			test.Errorf("the account doesn't say %q:\n%s", want, account.String())
		}
	}
	if strings.Contains(account.String(), "packages tests 1 ran") {
		test.Errorf("the account counts the packages before the line as the run:\n%s", account.String())
	}
}

// Every other reader of the tests' output, and of cohere's, says it stopped at a line past its buffer: cohere's
// problems refuse it, the whole tree readers' logs are none, and the timeline and verify's projects say so on the
// account, verify leaving its projects out.
func TestEveryReaderSaysALinePastItsBuffer(test *testing.T) {
	test.Parallel()
	summary := `{"kind":"summary","label":"apps","verdict":"pass","seconds":2}`
	records := []byte(summary + "\n" + pastTheBuffer() + "\n" + summary + "\n")
	if problems := cohereProblems(records); !slices.ContainsFunc(problems, func(problem string) bool {
		return strings.HasPrefix(problem, "cohere's output couldn't be read whole: ")
	}) {
		test.Errorf("cohere's output read in part has the problems %q", problems)
	}
	output := unreadStream(strings.Repeat("0", 40))
	tests := scriptTestsRun(output)
	if logs, logsError := logsOfRunParts(tests.parts, tests.unread, nil, false); logsError == nil {
		test.Errorf("the whole tree readers' logs of output read in part are %v, with no error", logs)
	}
	var account bytes.Buffer
	job := &integrateJobRun{account: bufio.NewWriter(&account), errorStream: discarded()}
	job.sayPlainTimeline(output, time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC))
	job.verifySelfCheck(cohereRan{records: records})
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	for _, want := range []string{
		integrateJobAccount + "timeline tests unread past a line, so it times what came before: ",
		integrateJobAccount + "verify leaves out selfCheck's projects and format: cohere's records are unread past a " +
			"line: ",
	} {
		if !strings.Contains(account.String(), want) {
			test.Errorf("the account doesn't say %q:\n%s", want, account.String())
		}
	}
	if job.verify.SelfCheck != nil {
		test.Errorf("verify read in part keeps selfCheck %+v", job.verify.SelfCheck)
	}
}

// A line past the buffer in the -race half, before a package that failed there, is no pass either: the module half
// passed whole, so only the -race half's own read says the run can't be vouched for (the Go Square's must on #449).
func TestARaceHalfPastTheReadersBufferIsNeverReadAsAPass(test *testing.T) {
	test.Parallel()
	commit := strings.Repeat("0123456789", 4)
	output := []byte(strings.Join([]string{
		boxMarker + commit + " on darwin/arm64",
		`{"Action":"pass","Package":"example.com/small","Test":"TestSmall"}`,
		`{"Action":"pass","Package":"example.com/small","Elapsed":0.1}`,
		boxRaceMarker,
		pastTheBuffer(),
		`{"Action":"fail","Package":"example.com/big","Test":"TestBig"}`,
		`{"Action":"fail","Package":"example.com/big","Elapsed":0.2}`,
	}, "\n") + "\n")
	if _, unavailable := readBoxRun(output, nil, "the box", commit, []string{"example.com/big"}); !strings.Contains(
		unavailable, "the box's run couldn't be read whole") {
		test.Errorf("a -race half read in part is a verdict, its refusal %q", unavailable)
	}
}

// The measurement's readers read past their buffer too (the Go Square's must on #449): the measurement refuses with
// the read as its cause, never as a record the unread part held; the same-binary skip never says main's binary from a
// read cut short; and cohere's account says its records past the line are unread.
func TestTheMeasurementsReadersSayALinePastTheirBuffer(test *testing.T) {
	test.Parallel()
	commit := strings.Repeat("0123456789", 4)
	cut := []byte(performanceSameBinaryMarker + "\n" + pastTheBuffer() + "\n")
	// No reference tag: the read refuses before it names any row.
	if _, refusal := readPerformance("the box", cut, commit, "", nil); !strings.Contains(refusal,
		"measurement output couldn't be read whole") {
		test.Errorf("a measurement read in part refuses with %q, want the read as its cause", refusal)
	}
	if same, _, refusal := sameBinaryAsMain("the box", cut, commit, strings.Repeat("a", 64),
		nil); same || refusal != "" {
		test.Errorf("a same-binary read cut short says same %t, refusal %q, want neither", same, refusal)
	}
	summary := `{"kind":"summary","label":"apps","verdict":"pass","seconds":2}`
	account := cohereAccount([]byte(summary + "\n" + pastTheBuffer() + "\n"))
	if len(account) == 0 || !strings.HasPrefix(account[len(account)-1], "records unread past a line: ") {
		test.Errorf("cohere's account of records read in part is %q", account)
	}
}
