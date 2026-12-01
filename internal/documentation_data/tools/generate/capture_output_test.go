package main

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/documentation_data/capture"
)

// The records the lint tests print under capture.ToOutput are read from among go test -v's own lines, each whole and
// in order, and the rest is kept apart for a failure to say.
func TestTheCapturedOutputIsEveryRecordAndTheRest(test *testing.T) {
	test.Parallel()
	output := strings.Join([]string{
		"=== RUN   TestOne",
		capture.OutputPrefix + `{"rule":"a","source":"x\ny"}`,
		"=== CONT  TestTwo",
		capture.OutputPrefix + `{"rule":"b"}`,
		"--- PASS: TestOne (0.00s)",
		"ok  \texample.com/m/a\t(cached)",
		capture.OutputPrefix + `{"rule":"c"}`,
	}, "\n")
	records, rest, readError := capturedOutput([]byte(output))
	if readError != nil {
		test.Fatal(readError)
	}
	if want := `{"rule":"a","source":"x\ny"}` + "\n" + `{"rule":"b"}` + "\n" + `{"rule":"c"}`; string(records) != want {
		test.Errorf("the records read\n%s\nwant\n%s", records, want)
	}
	want := "=== RUN   TestOne\n=== CONT  TestTwo\n--- PASS: TestOne (0.00s)\nok  \texample.com/m/a\t(cached)\n"
	if string(rest) != want {
		test.Errorf("the rest reads\n%s\nwant\n%s", rest, want)
	}
}

// A record's line that other output broke into fails the read, never read in part or dropped.
func TestABrokenRecordLineFailsTheRead(test *testing.T) {
	test.Parallel()
	output := "--- PASS: TestOne (0.00s)" + capture.OutputPrefix + `{"rule":"a"}` + "\n"
	if _, _, readError := capturedOutput([]byte(output)); readError == nil {
		test.Errorf("a broken record's line was read")
	}
}
