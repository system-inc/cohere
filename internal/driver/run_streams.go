package driver

import (
	"bufio"
	"io"
	"os"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// runStreams are a run's own standard streams (#5e6zvke): the files it was handed and the buffered writers a person
// reads it through. The run cache's tee records the run by pointing outputFile and errorsFile at its pipes and back
// (teeStream), never the process's os.Stdout and os.Stderr, so two runs in one process each keep their own. output
// and errors follow the two file variables (streams.Over), so a write lands wherever the run's file points when it is
// flushed, and a child handed errorsFile after the recording began writes into the recording at the descriptor
// level, as it did when the process's stderr was swapped.
type runStreams struct {
	inputFile  *os.File
	outputFile *os.File
	errorsFile *os.File
	output     *bufio.Writer
	errors     *bufio.Writer
	// respelledOutput and respelledErrors move the project's real root back to the root as given in what output and
	// errors write, once the run has located its project (respell).
	respelledOutput *respelledWriter
	respelledErrors *respelledWriter
	// delivery is what is known about the run's output reaching its reader by the tee's copy and the other routes
	// beside output and errors, counted when the run finishes.
	delivery streams.Delivery
	// program is the run's program name, as its command line names it first, under which a failure of its output
	// is said.
	program string
}

// newRunStreams is a run's streams over the files it was handed.
func newRunStreams(inputFile *os.File, outputFile *os.File, errorsFile *os.File) *runStreams {
	theRun := &runStreams{inputFile: inputFile, outputFile: outputFile, errorsFile: errorsFile}
	theRun.output = streams.OverThrough(&theRun.outputFile, func(inner io.Writer) io.Writer {
		theRun.respelledOutput = &respelledWriter{inner: inner}
		return theRun.respelledOutput
	})
	theRun.errors = streams.OverThrough(&theRun.errorsFile, func(inner io.Writer) io.Writer {
		theRun.respelledErrors = &respelledWriter{inner: inner}
		return theRun.respelledErrors
	})
	return theRun
}

// respell makes everything the run writes from here on name the project's root as given where the program names its
// real path (#r7zqw26): findings, `--json` records and `--verbose` lines read as the person typed the root, and the run
// cache records and replays that spelling. Nothing changes where the two are one.
func (theRun *runStreams) respell(location projectLocation) {
	if location.GivenRoot == "" {
		return
	}
	streams.Show(theRun.output)
	streams.Show(theRun.errors)
	theRun.respelledOutput.set(location.Root, location.GivenRoot)
	theRun.respelledErrors.set(location.Root, location.GivenRoot)
}

// printedAnchor is the project root as a person reads it in what the run prints: anchor, the root the program names
// its files by, unless the run respells the root to the one it was given (respell), whose anchor then holds both. The
// run cache records and replays the run's output under it, since the output reads as the person typed the root.
func (theRun *runStreams) printedAnchor(anchor program.PathAnchor) program.PathAnchor {
	if len(theRun.respelledOutput.given) == 0 {
		return anchor
	}
	return program.NewPathAnchor(string(theRun.respelledOutput.given))
}

// printedPath is path as the run prints it, under the root as given where it is under the real one.
func (theRun *runStreams) printedPath(path string) string {
	return theRun.respelledOutput.spelled(path)
}

// finish flushes the run's two streams and returns the code the process ends with, by streams.Finish's contract: 1 in
// place of a 0 when the run's output did not reach its reader, by its streams or a route its delivery counts, said on
// the run's own stderr.
func (theRun *runStreams) finish(exitCode int) int {
	// What a respelling writer held back at the end of a write, for a root that might have continued, goes out first.
	streams.Show(theRun.output)
	streams.Show(theRun.errors)
	for _, held := range []*respelledWriter{theRun.respelledOutput, theRun.respelledErrors} {
		if drainError := held.drain(); drainError != nil {
			theRun.delivery.Report(drainError)
		}
	}
	finished := streams.FinishOver(
		exitCode,
		theRun.output,
		theRun.errors,
		&theRun.errorsFile,
		&theRun.delivery,
		theRun.program,
	)
	// The run is over, so its streams need no release: a process that runs many keeps nothing of the ones that ended.
	streams.Forget(theRun.output)
	streams.Forget(theRun.errors)
	return finished
}
