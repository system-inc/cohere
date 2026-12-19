// Package streams holds the two streams a person reads from cohere's commands, buffered so a write that fails
// is never lost.
//
// A write to stdout or stderr can fail: the reader closed the pipe, the disk under a redirect filled. A command
// that drops that error exits as though its output arrived, which is a green nobody saw. Checking the error at
// every print would be several hundred checks saying the same thing, so every print goes through a
// bufio.Writer instead, whose error is sticky by its documented contract: "If an error occurs writing to a
// Writer, no more data will be accepted and all subsequent writes, and Flush, will return the error." Nothing
// is lost by not checking each write, as long as the Flush where the exit code is decided is checked, and
// Finish is that Flush (ruling 5 on #pp04nv8, its mechanism as ruled on #ec8mvbg).
package streams

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/system-inc/cohere/internal/command_line/sentence"
)

// Output is stdout, and Errors is stderr, each as a person reads it. Each writes to whatever file os.Stdout or
// os.Stderr names when it flushes; see following. A command whose runs keep streams of their own, as cohere's do,
// makes them with Over and finishes them with FinishOver instead.
//
// A bufio.Writer is not safe for use from two goroutines, so these are written only from the main one. A
// goroutine with something to say hands it back to the main goroutine, or writes it unbuffered to the real
// stream itself and handles that write's error there.
var Output, Errors = Over(&os.Stdout), Over(&os.Stderr)

// Over is a buffered stream that writes to whatever file *file names when it flushes. Output and Errors are two; a
// cohere run makes its own pair, and a test of code that swaps a file makes one over a file of its own.
func Over(file **os.File) *bufio.Writer {
	return bufio.NewWriter(following{file: file})
}

// releaser is a writer that holds bytes back until it knows what follows them.
type releaser interface{ Release() error }

// releasers maps a stream made by OverThrough to the writer behind it that holds bytes back, if it has one.
var releasers = struct {
	lock     sync.Mutex
	byStream map[*bufio.Writer]releaser
}{byStream: map[*bufio.Writer]releaser{}}

// OverThrough is Over with the file's bytes passed through a writer of the caller's on their way, which receives the
// following writer and returns the one the buffer writes to. A cohere run uses it to respell the project's root in
// what it prints (internal/driver's respelledWriter).
//
// A writer that holds bytes back may also have a `Release() error`: Show calls it after the flush, so what a person is
// shown is all of what was written, and a failure of the release is the writer's to keep and return from its next
// write, as a bufio.Writer keeps its own.
func OverThrough(file **os.File, through func(io.Writer) io.Writer) *bufio.Writer {
	writer := through(following{file: file})
	stream := bufio.NewWriter(writer)
	if holding, holds := writer.(releaser); holds {
		releasers.lock.Lock()
		defer releasers.lock.Unlock()
		releasers.byStream[stream] = holding
	}
	return stream
}

// Forget drops what OverThrough registered for stream, once the run that owns it is over. A process that makes streams
// for many runs, a batch or an embedder's, would otherwise keep each run's writer and the bytes it held for its life.
func Forget(stream *bufio.Writer) {
	releasers.lock.Lock()
	defer releasers.lock.Unlock()
	delete(releasers.byStream, stream)
}

// Registered reports whether Show would release a writer behind stream: the seam a test reads the registry through.
func Registered(stream *bufio.Writer) bool {
	releasers.lock.Lock()
	defer releasers.lock.Unlock()
	_, registered := releasers.byStream[stream]
	return registered
}

// sent is what is known about the output reaching its reader by any route beside Output and Errors.
var sent Delivery

// Show flushes a stream at a point where a person must see what was written so far: a line of progress before
// a wait, a finding as it streams, and anything written before the stream's file is swapped or handed to a
// child process. Its error is not checked here, because a bufio.Writer keeps it, and Finish returns it where
// the exit code is decided.
func Show(stream *bufio.Writer) {
	// Ignored: a bufio.Writer's error is sticky, and Finish's Flush returns it where the exit code is decided.
	_ = stream.Flush()
	releasers.lock.Lock()
	holding, holds := releasers.byStream[stream]
	releasers.lock.Unlock()
	if holds {
		// Ignored: the writer keeps its failure and returns it from its next write and from its last, where the exit
		// code is decided.
		_ = holding.Release()
	}
}

// Report records that the run's output failed to reach its reader by a route other than Output and Errors, such
// as a copy to the terminal made on another goroutine, so Finish counts it. Only the first failure is kept,
// and Report is safe from any goroutine.
func Report(failure error) {
	sent.Report(failure)
}

// Finish flushes both streams and returns the exit code the command should end with: the one it was going to
// end with, or 1 in place of a 0 when either stream failed or a failure was reported, since output that never
// reached the reader is a run that did not finish. The failure is said once on stderr, as far as stderr still
// works, however many times Finish runs, and every later Finish returns the same code for the same exitCode.
func Finish(exitCode int) int {
	return FinishOver(exitCode, Output, Errors, &os.Stderr, &sent, os.Args[0])
}

// FinishOver is Finish for a pair of streams of the caller's own rather than Output and Errors, made with Over, as a
// cohere run makes its own: it flushes output and errorStream and returns the exit code by the same contract, saying
// a failure unbuffered on whichever file *errorsFile names at that moment, under program's name, as a command line
// names its program first. delivery is the caller's record of the pair's other routes, where its failures were
// reported (Delivery.Report), never the package's.
func FinishOver(
	exitCode int,
	output *bufio.Writer,
	errorStream *bufio.Writer,
	errorsFile **os.File,
	delivery *Delivery,
	program string,
) int {
	return finish(exitCode, output, errorStream, following{file: errorsFile}, delivery, program)
}

// finish is Finish with its streams and its record handed in, so a test can make one fail. lastResort is where
// a failure of output is said, the unbuffered stderr, under program's name, since cohere, steward and
// cohere-dispatch all finish here.
func finish(
	exitCode int,
	output *bufio.Writer,
	errorStream *bufio.Writer,
	lastResort io.Writer,
	state *Delivery,
	program string,
) int {
	outputError, errorsError := output.Flush(), errorStream.Flush()
	failed, unsaid := state.settle(errors.Join(outputError, errorsError))
	if !failed {
		return exitCode
	}
	if unsaid != nil && errorsError == nil {
		// Ignored: this is the report of a failed write; if stderr fails too there is nowhere left to say it,
		// and the exit code below already says the run did not finish.
		_, _ = fmt.Fprintf(lastResort, "%s: %s\n", filepath.Base(program),
			sentence.FromError(fmt.Errorf("writing the output failed, so it may not have reached you: %w", unsaid)))
	}
	return max(exitCode, 1)
}
