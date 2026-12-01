package front_door

import (
	"bufio"
	"os"

	"github.com/system-inc/cohere/internal/command_line/streams"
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
	theRun.output = streams.Over(&theRun.outputFile)
	theRun.errors = streams.Over(&theRun.errorsFile)
	return theRun
}

// finish flushes the run's two streams and returns the code the process ends with, by streams.Finish's contract: 1 in
// place of a 0 when the run's output did not reach its reader, by its streams or a route its delivery counts, said on
// the run's own stderr.
func (theRun *runStreams) finish(exitCode int) int {
	return streams.FinishOver(
		exitCode,
		theRun.output,
		theRun.errors,
		&theRun.errorsFile,
		&theRun.delivery,
		theRun.program,
	)
}
