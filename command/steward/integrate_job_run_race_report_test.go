//go:build unix

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// raceReportLines is a race detector's report as it prints one, from raceReportStart to the stack before the rule that
// ends it, its stacks a frame for each of frames, so a test can make a report past what the account says of it.
func raceReportLines(frames int) []string {
	lines := []string{raceReportStart, "Write at 0x00c000124018 by goroutine 9:"}
	for frame := range frames {
		lines = append(lines, fmt.Sprintf("  example.com/race.helper%d()", frame),
			fmt.Sprintf("      /work/race/räce_test.go:%d +0x44", 10+frame))
	}
	return append(lines, "", "Previous read at 0x00c000124018 by goroutine 8:", "  example.com/race.TestRacy()",
		"      /work/race/räce_test.go:17 +0x88")
}

// raceStream is the -race run's `go test -json` of example.com/race as test2json frames it: report, the race
// detector's lines between its rules, given to TestBeside, the test it was framing, which passes, while TestRacy, the
// test that raced, fails on testing's line alone.
func raceStream(report []string) []byte {
	events := []string{
		`{"Action":"run","Package":"example.com/race","Test":"TestRacy"}`,
		`{"Action":"output","Package":"example.com/race","Test":"TestRacy","Output":"=== RUN   TestRacy\n"}`,
		`{"Action":"output","Package":"example.com/race","Test":"TestRacy","Output":"=== PAUSE TestRacy\n"}`,
		`{"Action":"run","Package":"example.com/race","Test":"TestBeside"}`,
		`{"Action":"output","Package":"example.com/race","Test":"TestBeside","Output":"=== RUN   TestBeside\n"}`,
	}
	for _, line := range append(append([]string{raceReportEnd}, report...), raceReportEnd) {
		events = append(events, `{"Action":"output","Package":"example.com/race","Test":"TestBeside","Output":`+
			jsonText(line+"\n")+`}`)
	}
	return reportStream(append(events,
		`{"Action":"output","Package":"example.com/race","Test":"TestBeside","Output":"--- PASS: TestBeside\n"}`,
		`{"Action":"pass","Package":"example.com/race","Test":"TestBeside"}`,
		`{"Action":"output","Package":"example.com/race","Test":"TestRacy","Output":"    testing.go:1490: `+
			raceDetected+` during execution of test\n"}`,
		`{"Action":"output","Package":"example.com/race","Test":"TestRacy","Output":"--- FAIL: TestRacy (0.00s)\n"}`,
		`{"Action":"fail","Package":"example.com/race","Test":"TestRacy"}`,
		`{"Action":"output","Package":"example.com/race","Output":"FAIL\texample.com/race\t1.2s\n"}`,
		`{"Action":"fail","Package":"example.com/race","Elapsed":1.2}`,
	)...)
}

// raceJob is a job whose tests' script printed a plain run that passed, then race as its -race run.
func raceJob(race []byte) (*integrateJobRun, *bytes.Buffer) {
	plain := reportStream(
		`{"Action":"pass","Package":"example.com/race","Test":"TestRacy"}`,
		`{"Action":"pass","Package":"example.com/race","Elapsed":0.4}`,
	)
	var account bytes.Buffer
	return &integrateJobRun{testOutput: append(append(plain, []byte(boxRaceMarker+"\n")...), race...),
		account: bufio.NewWriter(&account), errorStream: discarded()}, &account
}

// sayReportOf is what job says of its report, having exited code: its account, flushed.
func sayReportOf(test *testing.T, job *integrateJobRun, account *bytes.Buffer, code int) string {
	test.Helper()
	job.sayReport(code)
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	return account.String()
}

// raceLinesOf is every account line opening `race`, its marker and word taken off.
func raceLinesOf(account string) []string {
	lines := []string{}
	for _, line := range strings.Split(account, "\n") {
		if said, isRace := strings.CutPrefix(line, integrateJobAccount+"race"); isRace {
			lines = append(lines, strings.TrimPrefix(said, " "))
		}
	}
	return lines
}

// A red -race run names its race (#j8jzzv7): the account prints the first race report of the -race run's stream, a
// line each, naming its package and the test test2json gave it to, and the report's first failure, the test testing
// failed for the race, leads its message with the report's first lines, testing's own line after them, though the
// report came in the output of another test running beside it.
func TestARedRaceRunNamesItsRaceOnTheAccountAndInTheReport(test *testing.T) {
	test.Parallel()
	job, account := raceJob(raceStream(raceReportLines(2)))
	said := sayReportOf(test, job, account, 1)
	want := append([]string{"example.com/race in TestBeside, the first of 1 races the -race run reported:"},
		raceReportLines(2)...)
	if got := raceLinesOf(said); strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Errorf("the account's race lines are\n%s\nwant\n%s\nwhole account:\n%s", strings.Join(got, "\n"),
			strings.Join(want, "\n"), said)
	}
	report, _ := readReportLine(test, said)
	failure := report.FirstFailure
	if failure == nil || failure.Package != "example.com/race" || failure.Test != "TestRacy" {
		test.Fatalf("the report's first failure is %#v, want TestRacy in example.com/race", failure)
	}
	wantMessage := strings.Join(raceReportLines(2), "\n") + "\ntesting.go:1490: " + raceDetected +
		" during execution of test"
	if failure.Message != wantMessage {
		test.Errorf("the first failure's message is\n%s\nwant\n%s", failure.Message, wantMessage)
	}
	if failure.File != "testing.go" || failure.Line != 1490 {
		test.Errorf("the first failure is at %s:%d, want testing's line, testing.go:1490", failure.File, failure.Line)
	}
}

// A race report past raceLinesSaid is cut on the account, which says how many lines it left, and in the report's
// message at its byte bound, at a character's edge, its first lines kept.
func TestALongRaceReportIsCutOnTheAccountAndInTheReport(test *testing.T) {
	test.Parallel()
	report := raceReportLines(120)
	job, account := raceJob(raceStream(report))
	said := sayReportOf(test, job, account, 1)
	got := raceLinesOf(said)
	if len(got) != raceLinesSaid+2 || got[len(got)-1] != fmt.Sprintf("cut at %d lines, %d more", raceLinesSaid,
		len(report)-raceLinesSaid) || strings.Join(got[1:raceLinesSaid+1], "\n") !=
		strings.Join(report[:raceLinesSaid], "\n") {
		test.Errorf("the account's race lines are\n%s", strings.Join(got, "\n"))
	}
	failure := readReportOf(test, said).FirstFailure
	if failure == nil || len(failure.Message) > reportTextBounds.message || !utf8.ValidString(failure.Message) ||
		!strings.HasPrefix(failure.Message, strings.Join(report[:20], "\n")) {
		test.Errorf("the cut message is %d bytes, valid %t, want at most %d opening with the report:\n%#v",
			len(failureMessage(failure)), utf8.ValidString(failureMessage(failure)), reportTextBounds.message, failure)
	}
}

// A -race run that reported no race prints no race line, and its failure's message is its own: a test that failed for
// another reason beside a race in its package never takes that race as its own.
func TestARaceRunWithNoRaceSaysNoRace(test *testing.T) {
	test.Parallel()
	green := reportStream(
		`{"Action":"output","Package":"example.com/race","Test":"TestRacy","Output":"=== RUN   TestRacy\n"}`,
		`{"Action":"pass","Package":"example.com/race","Test":"TestRacy"}`,
		`{"Action":"pass","Package":"example.com/race","Elapsed":1.2}`,
	)
	job, account := raceJob(green)
	said := sayReportOf(test, job, account, 0)
	if got := raceLinesOf(said); len(got) != 0 {
		test.Errorf("a green -race run says race lines:\n%s", said)
	}
	if report := readReportOf(test, said); report.FirstFailure != nil {
		test.Errorf("a green job's first failure is %#v", report.FirstFailure)
	}
	beside := bytes.Replace(raceStream(raceReportLines(1)), []byte(`testing.go:1490: `+raceDetected+
		` during execution of test`), []byte(`racy_test.go:9: want 3, got 4`), 1)
	run := readReportRunOf(testParts(beside))
	if run.first == nil || run.first.Message != "racy_test.go:9: want 3, got 4" {
		test.Errorf("a test that failed beside a race reads %#v, want its own message alone", run.first)
	}
}

// readReportOf is the report the account said, as Loom reads it.
func readReportOf(test *testing.T, account string) schemaSixReport {
	test.Helper()
	report, _ := readReportLine(test, account)
	return report
}

// failureMessage is failure's message, empty when there is no failure.
func failureMessage(failure *reportFailure) string {
	if failure == nil {
		return ""
	}
	return failure.Message
}
