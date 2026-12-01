// Package cohere runs cohere in the caller's process: a program whose own binary is not cohere, Adamic's toolchain
// as `adamic cohere`, imports it and calls Run where a shell would have started the cohere binary.
//
// The run itself lives in internal/front_door, which command/cohere's main also calls. Run is that same path, handed
// what the caller names instead of what the process holds, and it leaves the host process as it found it: it sets no
// collector percent or memory limit (the binary's main does, front_door.ApplyMemoryPolicy), starts no signal handling
// it does not stop, and ignores no signal.
package cohere

import (
	"os"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/front_door"
	"github.com/system-inc/cohere/internal/release/packaging"
)

// Invocation is everything one Run reads of the caller, so two Runs at once, each with an Invocation of its own,
// share nothing.
type Invocation struct {
	// Program is the name messages use for the run, "cohere" or "adamic cohere". It may hold a space: it is only ever
	// printed, as the name of the command line's flags and of a failure to write the output.
	Program string
	// Arguments is the command line after the program name.
	Arguments []string
	// WorkingDirectory is where the run stands. Empty means the process's own working directory.
	WorkingDirectory string
	// Environment is the environment the run starts from and hands its children, each `NAME=value`. Nil means the
	// process's own.
	Environment []string
	// Input, Output and Errors are the run's standard input, output and error. Nil means the process's own.
	Input, Output, Errors *os.File
	// Self is the command line that starts this same cohere as a child: each child is Self[0] with Self[1:] before its
	// own arguments, so `adamic cohere` names itself as {adamic, cohere}. Self[0] is also the file the run's caches
	// are keyed on, since its bytes are the cohere's code. Nil means this binary is cohere, and a child is this
	// executable alone.
	Self []string
}

// Run runs cohere once and returns its exit code. Two Runs at once share nothing.
func Run(invocation Invocation) int {
	started := time.Now()
	// Each file the caller left nil is the process's own, which the caller asked for by naming none.
	input, output, errorsFile := invocation.Input, invocation.Output, invocation.Errors
	if input == nil {
		input = os.Stdin
	}
	if output == nil {
		output = os.Stdout
	}
	if errorsFile == nil {
		errorsFile = os.Stderr
	}
	arguments := append([]string{invocation.Program}, invocation.Arguments...)
	// The hidden mode a cohere starts as its Go engine, matched before a run, as main matches it: the host's binary
	// hands it here when Self names it as a child. It writes to the caller's files unbuffered, so nothing is
	// left for streams.Finish, whose buffers and last resort are the process's own, to flush.
	if len(invocation.Arguments) > 0 && invocation.Arguments[0] == front_door.GoLanguageVerb {
		return front_door.RunGoLanguageVerb(invocation.Arguments[1:], input, output, errorsFile)
	}
	environment := invocation.Environment
	if environment == nil {
		environment = os.Environ()
	}
	// The dispatcher's verdict descriptor is main's to take, never an embedder's: a host started by it would hand the
	// run a number that means nothing here, and a run that took it would ignore the interrupt for the whole process
	// once it answered (sendVerdict). So the run is handed an environment without it, and holds no verdict.
	environment = slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, front_door.VerdictVariable+"=")
	})
	workingDirectory, workingDirectoryError := invocation.WorkingDirectory, error(nil)
	if workingDirectory == "" {
		workingDirectory, workingDirectoryError = os.Getwd()
	}
	executable, executableError := "", error(nil)
	if len(invocation.Self) > 0 {
		executable = invocation.Self[0]
	} else {
		executable, executableError = os.Executable()
	}
	return front_door.RunRequest(front_door.Request{
		Arguments:             arguments,
		Environment:           environment,
		WorkingDirectory:      workingDirectory,
		WorkingDirectoryError: workingDirectoryError,
		Executable:            executable,
		ExecutableError:       executableError,
		Self:                  invocation.Self,
		// The process that started this one, whose published Swift resolution the run trusts, as the binary's main
		// hands it: a Self child is this program again, started by the run that published one.
		ParentProcess: os.Getppid(),
		Input:         input,
		Output:        output,
		Errors:        errorsFile,
		Started:       started,
		Provenance:    release.Current(),
	})
}
