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
	job := &integrateJobRun{testOutput: output, account: bufio.NewWriter(&account)}
	report := job.report(1, integrateJobReportSchema)
	if report.Packages != nil || report.Tests != nil || report.FirstFailure.Said || report.testsUnread == nil {
		test.Errorf("a report of tests read in part says packages %+v, tests %+v, first failure %+v (unread %v)",
			report.Packages, report.Tests, report.FirstFailure, report.testsUnread)
	}
	job.sayReport(1)
	job.sayPackages(output)
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	for _, want := range []string{
		integrateJobMarker + "report tests unread, so its packages, tests and first failure are left out: ",
		integrateJobMarker + "packages tests unread: ",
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
	if logs, logsError := plainLogs(output, nil); logsError == nil {
		test.Errorf("the whole tree readers' logs of output read in part are %v, with no error", logs)
	}
	var account bytes.Buffer
	job := &integrateJobRun{account: bufio.NewWriter(&account)}
	job.sayPlainTimeline(output, time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC))
	job.verifySelfCheck(cohereRan{records: records})
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	for _, want := range []string{
		integrateJobMarker + "timeline tests unread past a line, so it times what came before: ",
		integrateJobMarker + "verify leaves out selfCheck's projects and format: cohere's records are unread past a " +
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
