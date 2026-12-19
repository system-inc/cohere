package driver

import (
	"errors"
	"flag"
	"fmt"
)

// newRunFlags is a run's own flag set, so a second run in one process defines its flags afresh rather than
// panicking on the first's (#5e6zvke), with the flags defined beside the code that reads them already on it:
// `--duplicates` and the language choice's two. It is named for the process, as flag.CommandLine is, so its usage
// opens with the same "Usage of" line, and it says a refusal and its usage on the run's own stderr, unbuffered, as
// flag.CommandLine said them on the process's.
func newRunFlags(invocation *cohereInvocation) *flag.FlagSet {
	commandLine := flag.NewFlagSet(invocation.programName(), flag.ContinueOnError)
	commandLine.SetOutput(invocation.streams.errorsFile)
	defineDuplicatesFlag(commandLine)
	defineLanguageChoiceFlags(commandLine)
	defineStdinFilesFlags(commandLine)
	return commandLine
}

// parseRunFlags parses arguments into a run's flags, and reports whether the run goes on. When it does not, the set
// has already printed what flag.CommandLine printed, the refusal and the usage on stderr, and the run ends with the
// code flag.CommandLine exited with: 0 for `-h` or `--help`, and 2 for a flag it refused. A retired flag is refused
// first, before the parse, in words naming its replacement (see retiredFlags). Returned rather than exited, since
// only main ends the process.
func parseRunFlags(commandLine *flag.FlagSet, arguments []string) (runEnd, bool) {
	if refusal := retiredFlagRefusal(commandLine, arguments); refusal != "" {
		// Ignored: the refusal is the run's last word, and a stderr that cannot be written has nowhere to say so.
		_, _ = fmt.Fprint(commandLine.Output(), refusal)
		return runEnd{exitCode: 2}, false
	}
	parseError := commandLine.Parse(arguments)
	switch {
	case parseError == nil:
		return runEnd{}, true
	case errors.Is(parseError, flag.ErrHelp):
		return runEnd{exitCode: 0}, false
	default:
		return runEnd{exitCode: 2}, false
	}
}

// flagValueOf reads a run's parsed flag by name, its value as text, and the empty string for a name the run does not
// define.
func flagValueOf(commandLine *flag.FlagSet) func(name string) string {
	return func(name string) string {
		if found := commandLine.Lookup(name); found != nil {
			return found.Value.String()
		}
		return ""
	}
}
