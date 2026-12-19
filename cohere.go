// Package cohere runs cohere in the caller's process: a program whose own binary is not cohere, Adamic's toolchain
// as `adamic cohere`, imports it and calls Run where a shell would have started the cohere binary.
//
// The run itself lives in internal/driver, which command/cohere's main also calls: RunRequest is the one run path,
// and Run is that path handed what the caller names instead of what the process holds. Run leaves the host process as
// it found it, with these exceptions, each said where it is:
//
//   - the collector percent and memory limit are the host's, set only by ApplyMemoryPolicy, which the host calls;
//   - while a run has children, it takes the interrupt, terminate and hangup signals it is not ignoring, to stop them
//     (see Run);
//   - a Run of the hidden go-language verb is a child process's whole life, not a call a host makes while it lives on
//     (see Run).
package cohere

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/driver"
	"github.com/system-inc/cohere/internal/program_path"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
	// Links cohere's TypeScript rules, which the driver reads from the catalog they register in.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
)

// Invocation is everything one Run reads of the caller, so two Runs at once, each with an Invocation of its own,
// share nothing.
type Invocation struct {
	// Program is the name messages use for the run, "cohere" or "adamic cohere", and "cohere" when empty. It may hold a
	// space: it is only ever printed, as the name of the command line's flags and of a failure to write the output.
	Program string
	// Arguments is the command line after the program name.
	Arguments []string
	// WorkingDirectory is where the run stands, an absolute path: Run refuses a relative one, which would be read
	// against a directory it was not given. Empty means the process's own working directory.
	WorkingDirectory string
	// Environment is the environment the run starts from and hands its children, each `NAME=value`. Nil means the
	// process's own. It is also where Self[0] is looked up, by its `PATH`.
	Environment []string
	// Input, Output and Errors are the run's standard input, output and error. Nil means the process's own.
	Input, Output, Errors *os.File
	// Self is the command line that starts this same cohere as a child: each child is Self[0] with Self[1:] before its
	// own arguments, so `adamic cohere` names itself as {adamic, cohere}. Nil means this binary is cohere, and a child
	// is this executable alone.
	//
	// Self[0] is resolved once, as the first thing Run does, to an absolute path to a regular executable file with its
	// links followed: a bare name is found on Environment's `PATH`, as a shell would, and a relative path is taken
	// from WorkingDirectory. Run refuses, with exit code 2 and a sentence on Errors, a Self[0] that is empty or names
	// no such file. That one path is what every child is started by, what cohere-swift is looked for beside, and what
	// the caches are keyed on, by its path, size and modification time.
	//
	// The caches are keyed on two files, each by path, size and modification time: Self[0], the cohere its children
	// are, and the binary the caller is running, whose code does the work a Run does in process. For `adamic cohere`
	// they are one file; where they differ, what one computed is never filed under the other's identity.
	Self []string
}

// ApplyMemoryPolicy sets the process's collector off under a ceiling at half the memory available (the policy
// cohere's own binary runs under, since it runs for seconds and dies), unless the environment sets the collector. It
// is for a process whose whole life is a cohere run, as `adamic cohere` is, and it is called before Run, as cohere's
// main calls it: a host that lives on calling Run keeps its own collector and does not call it. Without it a report
// says the collector is the host's own, and a child the run starts through Self (which is that process again) gets
// the policy only if it calls this too.
func ApplyMemoryPolicy() {
	driver.ApplyMemoryPolicy()
}

// Run runs cohere once and returns its exit code. Two Runs at once share nothing.
//
// A Run leaves the host's process as it found it, except that while it has children (a Go or Swift check, or a root
// of several projects) it takes the interrupt, terminate and hangup signals to forward them to stop those children,
// and returns the code that signal would have ended it with. A signal the host already ignores is not taken, so its
// ignore stands; one the host handles with signal.Notify is delivered to the host as well. No other state of the
// process is set: the collector and memory limit are ApplyMemoryPolicy's, the working directory and environment are
// read and never written.
//
// A Run whose first argument is the hidden `go-language` verb is cohere starting its Go engine as a child, which
// Self makes this process's own binary again, and it is a child process's whole life: it sets that process's memory
// limit, may write its profile, refuses to run twice in one process, and reads the process's own environment and
// directory, not the Invocation's. A host calls it only from the main of the process the run started for that verb.
func Run(invocation Invocation) int {
	started := time.Now()
	// The settings reader reads the sets cohere carries only once they are installed, and Run is an embedding
	// program's start, so a host never has to know to install them.
	carried_sets.Install()
	program := invocation.Program
	if program == "" {
		program = "cohere"
	}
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
	arguments := append([]string{program}, invocation.Arguments...)
	// The hidden mode a cohere starts as its Go engine, matched before a run, as main matches it: the host's binary
	// hands it here when Self names it as a child. It writes to the caller's files unbuffered, so nothing is
	// left for streams.Finish, whose buffers and last resort are the process's own, to flush.
	if len(invocation.Arguments) > 0 && invocation.Arguments[0] == driver.GoLanguageVerb {
		return driver.RunGoLanguageVerb(invocation.Arguments[1:], input, output, errorsFile)
	}
	environment := invocation.Environment
	if environment == nil {
		environment = os.Environ()
	}
	// The dispatcher's verdict descriptor is main's to take, never an embedder's: a host started by it would hand the
	// run a number that means nothing here, and a run that took it would ignore the interrupt for the whole process
	// once it answered (sendVerdict). So the run is handed an environment without it, and holds no verdict.
	environment = slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, driver.VerdictVariable+"=")
	})
	if environment == nil {
		// A lookup over a nil environment is a lookup over the process's, which this one is not.
		environment = []string{}
	}
	workingDirectory, workingDirectoryError := invocation.WorkingDirectory, error(nil)
	switch {
	case workingDirectory == "":
		workingDirectory, workingDirectoryError = os.Getwd()
	case !filepath.IsAbs(workingDirectory):
		return refuse(errorsFile, program,
			fmt.Errorf("the working directory %q is not an absolute path", workingDirectory))
	}
	// The binary whose code does this run's work, which is the cohere's own only when Self names none other.
	running, runningError := os.Executable()
	executable, executableError := running, runningError
	var self []string
	if len(invocation.Self) > 0 {
		executable, executableError = "", nil
		resolved, resolveError := resolveSelf(invocation.Self[0], environment, workingDirectory)
		if resolveError != nil {
			return refuse(errorsFile, program, resolveError)
		}
		executable = resolved
		self = append([]string{resolved}, invocation.Self[1:]...)
	}
	if runningError == nil {
		// Links followed, so the same file named two ways is one key.
		if resolved, linksError := filepath.EvalSymlinks(running); linksError == nil {
			running = resolved
		}
	} else {
		// Without it the run keeps no cache and says why (Request.RunningExecutableError), since a key on Self[0]
		// alone could replay what another binary's code computed.
		running = ""
	}
	return driver.RunRequest(driver.Request{
		Arguments:              arguments,
		Environment:            environment,
		WorkingDirectory:       workingDirectory,
		WorkingDirectoryError:  workingDirectoryError,
		Executable:             executable,
		ExecutableError:        executableError,
		RunningExecutable:      running,
		RunningExecutableError: runningError,
		Self:                   self,
		// The process that started this one, whose published Swift resolution the run trusts, as the binary's main
		// hands it: a Self child is this program again, started by the run that published one.
		ParentProcess: os.Getppid(),
		Input:         input,
		Output:        output,
		Errors:        errorsFile,
		Started:       started,
		Provenance:    provenance.Current(),
	})
}

// refuse says on errorsFile, in one sentence, why a Run could not start, and returns exit code 2, the code of a run
// that did not run.
func refuse(errorsFile *os.File, program string, reason error) int {
	// Ignored: the exit code is the answer when the sentence cannot be written, and there is nowhere else to say it.
	_, _ = fmt.Fprintf(errorsFile, "%s: %s\n", program, reason)
	return 2
}

// resolveSelf is the file the first element of Invocation.Self names, as an absolute path with its links followed,
// found as the Invocation says: a bare name on environment's `PATH`, a relative path from workingDirectory, and an
// absolute path as it is. It is an error unless that is a regular file with an execute bit.
func resolveSelf(name string, environment []string, workingDirectory string) (string, error) {
	if name == "" {
		return "", errors.New("Self names no program to start cohere as: its first element is empty")
	}
	path := name
	switch {
	case !strings.ContainsRune(name, filepath.Separator) && !strings.ContainsRune(name, '/'):
		found, lookError := program_path.InEnvironment(environment, name)
		if lookError != nil {
			return "", fmt.Errorf("Self names %q, which is on no directory of the PATH the run was given: %w",
				name, lookError)
		}
		path = found
	case !filepath.IsAbs(name):
		path = filepath.Join(workingDirectory, name)
	}
	resolved, linksError := filepath.EvalSymlinks(path)
	if linksError != nil {
		return "", fmt.Errorf("Self names %q, which cannot be found as %s: %w", name, path, linksError)
	}
	information, statError := os.Stat(resolved)
	if statError != nil {
		return "", fmt.Errorf("Self names %q, which cannot be read as %s: %w", name, resolved, statError)
	}
	if !information.Mode().IsRegular() || (runtime.GOOS != "windows" && information.Mode().Perm()&0o111 == 0) {
		return "", fmt.Errorf("Self names %q, which is %s and not a regular executable file", name, resolved)
	}
	return resolved, nil
}
