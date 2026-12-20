package main

import (
	"bytes"
	"slices"
	"testing"
	"time"
)

// Each line is stamped when the write holding its first byte arrived, a line split across writes once, and a last
// line with no newline yet among them, while the buffer holds every byte as written (#4yek22e).
func TestStampedOutputStampsEachLineWhenItBegins(test *testing.T) {
	test.Parallel()
	var buffer bytes.Buffer
	output := &stampedOutput{buffer: &buffer}
	for _, written := range []string{"◇ Test a() sta", "rted.\n◇ Test b() started.\n",
		"Test Case '-[S t]' started."} {
		if _, writeError := output.Write([]byte(written)); writeError != nil {
			test.Fatal(writeError)
		}
		// Timing: the stamps are read from the clock, so each write is a moment after the last.
		time.Sleep(5 * time.Millisecond)
	}
	if want := "◇ Test a() started.\n◇ Test b() started.\nTest Case '-[S t]' started."; buffer.String() != want {
		test.Errorf("the buffer holds %q, want %q", buffer.String(), want)
	}
	lines := output.lines()
	texts := []string{}
	for _, line := range lines {
		texts = append(texts, line.text)
	}
	if want := []string{"◇ Test a() started.", "◇ Test b() started.", "Test Case '-[S t]' started."}; !slices.Equal(
		texts, want) {
		test.Fatalf("the stamped lines are %q, want %q", texts, want)
	}
	if !lines[0].started.Before(lines[1].started) || !lines[1].started.Before(lines[2].started) {
		test.Errorf("the lines are stamped %s, %s and %s, want each at its own write, in order", lines[0].started,
			lines[1].started, lines[2].started)
	}
}
