package driver

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/release/provenance"
)

// Request is everything a run reads of the process that starts it (#5e6zvke): its command line, environment,
// working directory, executable, standard files, the verdict descriptor main took, and when it began. The binary's main
// fills one from the process, and a test fills one from a fixture of its own, so two runs in one process share none
// of it.
type Request struct {
	// Arguments are the command line as os.Args spells one, the program's name first.
	Arguments []string
	// Environment is the environment the run starts from, each `NAME=value`, which it copies and keeps as its own.
	Environment []string
	// WorkingDirectory is where the run stands, and WorkingDirectoryError why there is none.
	WorkingDirectory      string
	WorkingDirectoryError error
	// Executable is the binary the run is, which keys its caches, and the cohere it starts as its children;
	// ExecutableError is why it may start none.
	Executable      string
	ExecutableError error
	// ParentProcess is the pid of the process that started the run, whose published Swift resolution the run trusts
	// (trustInheritedSwiftResolution): main hands it os.Getppid().
	ParentProcess int
	// RunningExecutable is the binary whose code does this run's work in this process, which a host that embeds the run
	// names apart from Executable (the cohere its children are). The caches are keyed on both files, by path, size and
	// modification time, so a run never replays what another build of either computed. Empty means Executable, the
	// ordinary case where one binary is both.
	RunningExecutable string
	// RunningExecutableError is why the binary doing this run's work could not be named. Every cache is keyed on that
	// binary, so a run without it keeps none: it runs as under `--no-cache`, which it takes as given, and says why
	// (cohereInvocation.cachesOffReason).
	RunningExecutableError error
	// Self is the command line that starts this same cohere as a child: each child is Self[0] with Self[1:] before
	// its own arguments, which is how an embedder whose binary is not cohere (`adamic cohere`) has the run start
	// itself. Nil means Executable alone. Self[0] is an absolute path to a regular file (cohere.Run resolves it), and
	// is also the Executable: cohere-swift is looked for beside it, and the run cache is keyed on it, by its path, size
	// and modification time, beside RunningExecutable.
	Self []string
	// Input, Output and Errors are the run's standard input, output and error.
	Input  *os.File
	Output *os.File
	Errors *os.File
	// VerdictFile is the dispatcher's verdict descriptor main took (TakeVerdictFile), nil when nobody listens.
	VerdictFile *os.File
	// ReleaseStandardFiles lets go of the process's standard output and error, called once the verdict is sent with
	// the file the next run says a crash from, empty when there is none. Only a process that is this run's alone hands
	// one; nil keeps both, as a run in process must, since they are its host's.
	ReleaseStandardFiles func(crashPath string)
	// StopUnheard ends the process, called when whoever listens on VerdictFile is gone before the run has answered. Only
	// a process that is this run's alone hands one; with nil the run goes on to its end.
	StopUnheard func()
	// Started is when the run began: main hands it ProcessStart.
	Started time.Time
	// Provenance is the build the run is, its commit and formatter identity among it: main hands it
	// provenance.Current(), the stamps this binary's linker wrote, and a test a stamp of its own. A request that names
	// none runs as this binary.
	Provenance provenance.Provenance
}

// RunRequest runs cohere once for request and returns the code it ends with, everything main does but end the
// process: the run, its run cache finished or abandoned, its streams flushed, its verdict sent and its content pack
// kept (finishProcess). Two calls in one process at once, each with its own request, share none of a run's state.
func RunRequest(request Request) int {
	return runInvocation(newRequestInvocation(request))
}

// newRequestInvocation is the run state a request names, before anything has run.
func newRequestInvocation(request Request) *cohereInvocation {
	invocation := newCohereInvocation(
		newRunStreams(request.Input, request.Output, request.Errors),
		request.VerdictFile,
		request.Environment,
		request.Started,
	)
	invocation.releaseStandardFiles = request.ReleaseStandardFiles
	if request.VerdictFile != nil && request.StopUnheard != nil {
		invocation.listener.watch(request.VerdictFile, request.StopUnheard)
	}
	invocation.arguments = request.Arguments
	invocation.streams.program = invocation.programName()
	invocation.workingDirectory, invocation.workingDirectoryError =
		request.WorkingDirectory, request.WorkingDirectoryError
	invocation.executable, invocation.executableError = request.Executable, request.ExecutableError
	invocation.parentProcess = request.ParentProcess
	invocation.self = slices.Clone(request.Self)
	invocation.runningExecutable = request.RunningExecutable
	if request.RunningExecutableError != nil {
		invocation.cachesOffReason = fmt.Sprintf("the binary doing its work could not be found (%v)",
			request.RunningExecutableError)
	}
	invocation.provenance = request.Provenance
	if invocation.provenance == (provenance.Provenance{}) {
		invocation.provenance = provenance.Current()
	}
	return invocation
}

// runInvocation runs an invocation to its end and returns the code it ends with: the run, its run cache finished or
// abandoned, its streams flushed, its verdict sent and its content pack kept (finishProcess).
func runInvocation(invocation *cohereInvocation) int {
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
