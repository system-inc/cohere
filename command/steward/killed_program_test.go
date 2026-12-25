//go:build unix

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// killedOutput is the output of a test whose program was killed, as testing prints it, and ordinaryOutput one of a test
// red for a reason of its own.
const (
	killedOutput   = "    launcher_test.go:41: running the binary: signal: killed\n"
	ordinaryOutput = "    launcher_test.go:41: the binary exited 1, want 0\n"
)

// failingEvents is what `go test -json` prints of a package whose tests failed, each with its output.
func failingEvents(test *testing.T, importPath string, tests ...[2]string) []string {
	test.Helper()
	events := []string{}
	add := func(event testEvent) {
		event.Package = importPath
		written, marshalError := json.Marshal(event)
		if marshalError != nil {
			test.Fatal(marshalError)
		}
		events = append(events, string(written))
	}
	for _, failed := range tests {
		add(testEvent{Action: "output", Test: failed[0], Output: failed[1]})
		add(testEvent{Action: "fail", Test: failed[0], Elapsed: 0.1})
	}
	add(testEvent{Action: "fail", Elapsed: 0.2})
	return events
}

// killedLine is the line a red says of a test whose program was killed.
func killedLine(test string, packageName string) string {
	return test + " (" + packageName + "): its output says a program was killed (`signal: killed`). Where neither " +
		"the test nor cohere kills one, it came from outside, as in #qwq8h4h: look there first"
}

// killedRows are red runs of a package's tests, and which of its tests each red says had a program killed.
func killedRows() []struct {
	name  string
	tests [][2]string
	said  []string
} {
	return []struct {
		name  string
		tests [][2]string
		said  []string
	}{
		{"a killed program", [][2]string{{"TestLaunch", killedOutput}}, []string{"TestLaunch"}},
		{"an ordinary red", [][2]string{{"TestLaunch", ordinaryOutput}}, nil},
		{"a killed program after an ordinary red", [][2]string{{"TestFirst", ordinaryOutput},
			{"TestLaunch", killedOutput}}, []string{"TestLaunch"}},
		{"a test go stopped at its time limit", [][2]string{{"TestLaunch",
			killedOutput + "panic: test timed out after 10m0s\n"}}, nil},
		{"more than a red says", [][2]string{{"TestA", killedOutput}, {"TestB", killedOutput}, {"TestC", killedOutput},
			{"TestD", killedOutput}}, []string{"TestA", "TestB", "TestC"}},
	}
}

// A red landing's comment says which failed tests had a program killed, before the lines of the first failure, whether
// they failed in the tests step or in a check's own go test, and says nothing of one red for a reason of its own. A
// landing refused is refused all the same, and Loom's reader takes each line.
func TestARedLandingSaysAProgramWasKilled(test *testing.T) {
	test.Parallel()
	for _, row := range killedRows() {
		printed := strings.Builder{}
		for _, failed := range row.tests {
			printed.WriteString("--- FAIL: " + failed[0] + " (0.01s)\n" + failed[1])
		}
		passing := []string{`{"Action":"pass","Package":"example.com/m/a","Elapsed":1}`}
		for _, where := range []struct {
			name   string
			events []string
			checks map[string][]byte
		}{
			{"the tests step", failingEvents(test, "example.com/m/launcher", row.tests...), nil},
			{"a check", passing, map[string][]byte{
				"isolation": []byte(printed.String() + "FAIL\nFAIL\texample.com/m/launcher\t0.5s\nFAIL\n")}},
		} {
			job := &integrateJobRun{tree: failuresModule(test, "example.com/m"),
				account:    bufio.NewWriter(&bytes.Buffer{}),
				testOutput: reportStream(append(where.events, boxStepMarker+"tests 2")...), checkOutputs: where.checks,
				errorStream: discarded()}
			want := []string{}
			for _, said := range row.said {
				want = append(want, killedLine(said, "launcher"))
			}
			want = append(want, strings.TrimSpace(strings.Split(row.tests[0][1], "\n")[0]))
			report := job.report(1, 7)
			if !slices.Equal(report.FirstFailure.Lines, want) {
				test.Errorf("%s in %s: the first failure's lines read\n%q\nwant\n%q", row.name, where.name,
					report.FirstFailure.Lines, want)
			}
			if report.Tests == nil || report.Tests.Failed != len(row.tests) {
				test.Errorf("%s in %s: the counts read %+v, want %d failed", row.name, where.name, report.Tests,
					len(row.tests))
			}
			line, lineError := reportLine(report)
			if lineError != nil {
				test.Fatal(lineError)
			}
			readSchemaSevenLine(test, line)
			if lines := job.report(0, 7).FirstFailure.Lines; len(lines) != 0 {
				test.Errorf("%s in %s: a landing that passed says %q", row.name, where.name, lines)
			}
		}
	}
}

// Submit's boxes say the same after what failed, and stay red.
func TestASubmitsRedSaysAProgramWasKilled(test *testing.T) {
	test.Parallel()
	for _, row := range killedRows() {
		run := &submitBoxTestRun{isEnded: true, endError: errors.New("exit status 1")}
		run.output.Write(reportStream(failingEvents(test, "example.com/m/launcher", row.tests...)...))
		said := &strings.Builder{}
		if _, isPassed := run.end(said); isPassed {
			test.Errorf("%s: a red run passed", row.name)
		}
		if count := strings.Count(said.String(), "a program was killed"); count != len(row.said) {
			test.Errorf("%s: it says %d programs were killed, want %d:\n%s", row.name, count, len(row.said), said)
		}
		for _, name := range row.said {
			if !strings.Contains(said.String(), "\n"+killedLine(name, "example.com/m/launcher")+"\n") {
				test.Errorf("%s: it doesn't say a line of its own for %s:\n%s", row.name, name, said)
			}
		}
	}
}
