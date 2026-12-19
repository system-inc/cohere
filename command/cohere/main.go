// Command cohere type-checks, lints, fixes, and formats a TypeScript codebase in one process,
// over one AST, against one type graph.
//
// See the domain body at `ahra tasks show system_cohere` for why this exists and what it replaces. The run itself
// lives in package driver; this file is the binary's boundary and nothing more.
package main

import (
	"os"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/driver"
	"github.com/system-inc/cohere/internal/release/provenance"
	"github.com/system-inc/cohere/internal/settings/carried_sets"
	// Links cohere's TypeScript rules, which the driver reads from the catalog they register in.
	_ "github.com/system-inc/cohere/internal/typescript_language/every_rule"
)

// main is the one place the process exits, and the one place a run reads the process: it hands driver.RunRequest
// the process's command line, environment, working directory, executable and standard files, and exits with the code
// RunRequest returns, which went through the run's own finishing, since os.Exit runs no deferred call.
func main() {
	// The settings reader reads the sets cohere carries only once they are installed, so this is first.
	carried_sets.Install()
	// The collector and memory limit are the process's, set here as the binary starts and never by importing a run.
	driver.ApplyMemoryPolicy()
	// The dispatcher's verdict descriptor, taken first, whatever this process goes on to be: marked close-on-exec, and
	// its variable unset in the process's environment, so no process this one starts, cohere-go's children and the
	// tools dispatch runs among them, holds the descriptor or finds the variable naming it. main is the process's
	// boundary, and this is the one write of the process's environment it makes, before anything runs; a run never
	// writes it.
	verdictFile := driver.TakeVerdictFile(os.Getenv(driver.VerdictVariable))
	// Ignored: Unsetenv fails only for a name holding "=" or a NUL, and VerdictVariable holds neither.
	_ = os.Unsetenv(driver.VerdictVariable)
	// cohere-go is this binary in a hidden mode, matched before anything reads the command line or starts
	// a run cache, since a child is neither a driver nor a run of its own. So it is handed the process's own
	// streams, never a run's, and finishes package streams' pair, as steward and cohere-dispatch do.
	if len(os.Args) > 1 && os.Args[1] == driver.GoLanguageVerb {
		os.Exit(streams.Finish(driver.RunGoLanguageVerb(os.Args[2:], os.Stdin, os.Stdout, os.Stderr)))
	}
	// Everything else is a run, handed what it reads of the process here and nowhere beneath (see driver.Request).
	workingDirectory, workingDirectoryError := os.Getwd()
	executable, executableError := os.Executable()
	os.Exit(driver.RunRequest(driver.Request{
		Arguments:              os.Args,
		Environment:            os.Environ(),
		WorkingDirectory:       workingDirectory,
		WorkingDirectoryError:  workingDirectoryError,
		Executable:             executable,
		ExecutableError:        executableError,
		ParentProcess:          os.Getppid(),
		RunningExecutable:      executable,
		RunningExecutableError: executableError,
		Input:                  os.Stdin,
		Output:                 os.Stdout,
		Errors:                 os.Stderr,
		VerdictFile:            verdictFile,
		Started:                driver.ProcessStart(),
		Provenance:             provenance.Current(),
	}))
}
