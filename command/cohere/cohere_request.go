package main

import (
	"fmt"
	"os"
	"time"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/release/packaging"
)

// cohereRequest is everything a run reads of the process that starts it (#5e6zvke): its command line, environment,
// working directory, executable, standard files, the verdict descriptor main took, and when it began. main fills one
// from the process, and a test fills one from a fixture of its own, so two runs in one process share none of it.
type cohereRequest struct {
	// arguments are the command line as os.Args spells one, the program's name first.
	arguments []string
	// environment is the environment the run starts from, each `NAME=value`, which it copies and keeps as its own.
	environment []string
	// workingDirectory is where the run stands, and workingDirectoryError why there is none.
	workingDirectory      string
	workingDirectoryError error
	// executable is the binary the run is, which keys its caches, and the cohere it starts as its children;
	// executableError is why it may start none.
	executable      string
	executableError error
	// parentProcess is the pid of the process that started the run, whose published Swift resolution the run trusts
	// (trustInheritedSwiftResolution): main hands it os.Getppid().
	parentProcess int
	// input, output and errors are the run's standard input, output and error.
	input  *os.File
	output *os.File
	errors *os.File
	// verdictFile is the dispatcher's verdict descriptor main took (takeVerdictFile), nil when nobody listens.
	verdictFile *os.File
	// started is when the run began: main hands it processStart.
	started time.Time
	// provenance is the build the run is, its commit and formatter identity among it: main hands it
	// release.Current(), the stamps this binary's linker wrote, and a test a stamp of its own. A request that names
	// none runs as this binary.
	provenance release.Provenance
}

// runRequest runs cohere once for request and returns the code it ends with, everything main does but end the
// process: the run, its run cache finished or abandoned, its streams flushed, its verdict sent and its content pack
// kept (finishProcess). Two calls in one process at once, each with its own request, share none of a run's state.
func runRequest(request cohereRequest) int {
	invocation := newCohereInvocation(
		newRunStreams(request.input, request.output, request.errors),
		request.verdictFile,
		request.environment,
		request.started,
	)
	invocation.arguments = request.arguments
	invocation.streams.program = invocation.programName()
	invocation.workingDirectory, invocation.workingDirectoryError =
		request.workingDirectory, request.workingDirectoryError
	invocation.executable, invocation.executableError = request.executable, request.executableError
	invocation.parentProcess = request.parentProcess
	invocation.provenance = request.provenance
	if invocation.provenance == (release.Provenance{}) {
		invocation.provenance = release.Current()
	}
	ending, runError := run(invocation)
	if runError != nil {
		// A failure of the tool is never recorded by the run cache, and the recording stops before the
		// error prints so the message reaches the terminal rather than a pipe nobody is reading.
		abandonRunCache(invocation)
		if invocation.open != nil {
			invocation.open.Checked = false
		}
		// The chain is lowercase clauses until here, the one place a person reads it, where it becomes a
		// sentence (see package sentence).
		fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", sentence.FromError(runError))
		writeFailedRunSummary(invocation, invocation.streams.output, runError)
		return finishProcess(invocation, 1)
	}
	// A replay printed a recorded run, and a run of several projects or of a project's folders left its recording to
	// each child, so neither finishes the run cache. Every other end does, which records the run when it may.
	if !ending.skipsRunCache {
		finishRunCache(invocation, ending.exitCode)
	}
	return finishProcess(invocation, ending.exitCode)
}
