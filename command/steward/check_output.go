package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// checkOutput keeps a copy of what a check or a step printed, its commands' output and errors and its own lines on
// the job's errors stream alike (keepingErrors), for the report's failures (readCheckFailures) and a red's last lines
// (stepTail), while everything is written to the terminal as before. exec copies a command's output and its errors on
// a goroutine apiece when neither is a file, so its writes are held one at a time. It keeps the last checkOutputMost
// bytes, so a check that prints without end can't fill the job's memory.
type checkOutput struct {
	mutex sync.Mutex
	kept  []byte
	// wait is how long a command whose output this keeps is waited on for its output to close once it exits,
	// checkOutputWait when it is 0, which a test shortens.
	wait time.Duration
	// held is whether a process the command started still held its output when the wait ran out (runHeld).
	held bool
}

// checkOutputMost is the most bytes a checkOutput keeps, its last.
const checkOutputMost = 4 << 20

// Write keeps data, one write at a time.
func (output *checkOutput) Write(data []byte) (int, error) {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	output.kept = append(output.kept, data...)
	// Cut once it holds twice its bound, so a long run copies its last bytes now and then, never on every write.
	if len(output.kept) > 2*checkOutputMost {
		output.kept = bytes.Clone(output.kept[len(output.kept)-checkOutputMost:])
	}
	return len(data), nil
}

// Bytes is what was kept, its last checkOutputMost bytes.
func (output *checkOutput) Bytes() []byte {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	return bytes.Clone(output.kept[max(len(output.kept)-checkOutputMost, 0):])
}

// Held says whether a process a command started still held the command's output when its wait ran out.
func (output *checkOutput) Held() bool {
	output.mutex.Lock()
	defer output.mutex.Unlock()
	return output.held
}

// checkOutputWait is how long a check's command is waited on, once it has exited, for its output to close. Kept, its
// output is a pipe exec copies from, and Run waits until every process holding the pipe closes it, so a process a
// test left running would hold the integration open with it; past this, exec closes the pipe and Run returns.
const checkOutputWait = time.Minute

// checkStreams are the output and the errors a check's command writes to: the terminal's, and kept as well when kept
// is not nil.
func checkStreams(kept *checkOutput) (io.Writer, io.Writer) {
	if kept == nil {
		return os.Stdout, os.Stderr
	}
	return io.MultiWriter(os.Stdout, kept), io.MultiWriter(os.Stderr, kept)
}

// checkOutputDelay is a check command's WaitDelay: checkOutputWait, or kept's own wait, when its output is kept, which
// makes it a pipe, and none when it writes to the terminal's own files, which nothing waits on.
func checkOutputDelay(kept *checkOutput) time.Duration {
	switch {
	case kept == nil:
		return 0
	case kept.wait > 0:
		return kept.wait
	}
	return checkOutputWait
}

// checkHeldSentence is why a check that passed is refused when a process it started still held its output past wait
// (#550): the check named, by its name in verify.
func checkHeldSentence(check string, wait time.Duration) string {
	waited := wait.String()
	if wait == checkOutputWait {
		waited = "a minute"
	}
	return fmt.Sprintf("a process the %s check started still held its output after %s", check, waited)
}

// run runs command, the check named check, whose streams and wait its caller set from output (checkStreams,
// checkOutputDelay), output nil when nothing of it is kept. A command that passed but left a process holding its
// output past the wait returns exec.ErrWaitDelay, a refusal with no failure in it, so it is said in words on
// errorStream, the check named, and output records that it was held, so the report says why the check is red (#550).
func (output *checkOutput) run(command *exec.Cmd, check string, errorStream *bufio.Writer) error {
	runError := command.Run()
	if output != nil && errors.Is(runError, exec.ErrWaitDelay) {
		output.mutex.Lock()
		output.held = true
		output.mutex.Unlock()
		fmt.Fprintf(errorStream, "steward: %s, so nothing landed\n", checkHeldSentence(check,
			checkOutputDelay(output)))
	}
	return runError
}

// keepingErrors runs work, handing it errorStream, the job's errors stream, teed: written to kept as well as to where
// errorStream went, so what a step or a check said of itself, its refusal among it, is kept for the report (stepTail):
// a refusal said only there, the preflight's or a self-check's findings, would otherwise reach no report. The stream
// is shown before and after, so every line lands in the order it was said. A failed write to the terminal is reported
// (streams.Report), so the exit still counts it.
//
// The job's stream is the package-wide streams.Errors where integrateJob makes the job, and then the tee writes to the
// terminal as it is said and stands in for the package-wide stream too, given back on every way out, so what the
// step's other functions say there is kept as well. A test's own stream is teed alone, into itself, and the
// package-wide one is left as it is (#fk3108s).
func keepingErrors(kept *checkOutput, errorStream *bufio.Writer, work func(teed *bufio.Writer)) {
	streams.Show(errorStream)
	packageWide := errorStream == streams.Errors
	var said io.Writer = errorStream
	if packageWide {
		said = errorsNow{}
	}
	teed := bufio.NewWriter(io.MultiWriter(said, kept))
	if packageWide {
		streams.Errors = teed
	}
	defer func() {
		if flushError := teed.Flush(); flushError != nil {
			streams.Report(flushError)
		}
		if packageWide {
			streams.Errors = errorStream
		}
	}()
	work(teed)
}
