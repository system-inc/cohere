package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// The library's standard output (stewardOutput) shows what the job's errors stream holds before it writes a frame, so
// a line the job said on that stream before the frame, and never showed, lands before the frame in a log holding both
// streams, where it was said, never after it.
func TestTheLibrarysOutputShowsTheJobsErrorsBeforeAFrame(test *testing.T) {
	test.Parallel()
	log, createError := os.Create(filepath.Join(test.TempDir(), "log"))
	if createError != nil {
		test.Fatal(createError)
	}
	test.Cleanup(func() {
		if closeError := log.Close(); closeError != nil {
			test.Error(closeError)
		}
	})
	output, errorStream := streams.Over(&log), streams.Over(&log)
	accountLine := integrateJobAccount + "said before the frame\n"
	errorStream.WriteString(accountLine)
	frame := reportFrameWord + " 1 1/1 e30=\n"
	if written, writeError := (stewardOutput{output: &output, errors: &errorStream, file: &log}).Write(
		[]byte(frame)); writeError != nil || written != len(frame) {
		test.Fatalf("the frame's write wrote %d of %d bytes: %v", written, len(frame), writeError)
	}
	streams.Show(errorStream)
	contents, readError := os.ReadFile(log.Name())
	if readError != nil {
		test.Fatal(readError)
	}
	said := string(contents)
	if at, frameAt := strings.Index(said, accountLine), strings.Index(said, frame); at < 0 || frameAt < 0 ||
		at > frameAt {
		test.Errorf("the log doesn't hold the job's line before the frame, at %d and %d:\n%s", at, frameAt, said)
	}
}
