package driver

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/go_language"
)

// GoLanguageVerb is the hidden first argument that runs this binary as cohere-go rather than as the driver
// . Hidden because nobody types it: the driver runs it as a child, the way it runs cohere-swift.
const GoLanguageVerb = "go-language"

// goChildVariable marks a process the driver started as its cohere-go.
//
// The child is this same binary, so a child that missed the `go-language` dispatch would read its command
// line as a driver's, find the same Go root, and start another child, without end: each generation a
// new process in a process group of its own, out of reach of any kill aimed at the first. So the driver
// marks its child, and a driver that finds the mark refuses to start a child, which makes the
// recursion impossible however the dispatch is broken.
const goChildVariable = "COHERE_GO_CHILD"

// RunGoLanguageVerb is the hidden `go-language` mode, matched by main before anything else reads the command
// line: cohere-go, given everything after the verb, writing contract 4 to standardOutput for the driver
// that started it, or for the editor's save the file's text, from the buffer on standardInput (runGoStdin). The
// memory available is this process's own policy's reading, taken at init, which the child's limit is half of, divided
// by the projects it shares that half with (memoryShareVariable; go_language's decideMemory).
func RunGoLanguageVerb(
	arguments []string,
	standardInput io.Reader,
	standardOutput io.Writer,
	standardError io.Writer,
) int {
	return go_language.Main(arguments, activeMemoryPolicy.available, activeMemoryPolicy.share, standardInput,
		standardOutput, standardError)
}

// goFlags are the flags a Go run takes, as agreed with the child on #a0cgmh6. `lint-configuration` is forwarded
// with its absolute path, and the child reads that file's `go` block in place of the root's settings. Any
// flag in neither list is refused by name, among them the unused report, explain, the tsconfig and fix
// passes, none of which cohere-go implements yet.
//
// `no-cache` is the driver's as much as the child's: the run neither replays nor records (see
// beginGoRunCache), and it is forwarded so a cache the child keeps of its own is off too.
//
// `no-system-cache` is the child's alone (#syscache): it neither reads nor writes its system cache, the standard
// library's entries in the user's cache directory, which `no-cache` leaves on. The run cache admits it, since its key
// holds every argument, so a run under it never replays one without it, nor the reverse.
//
// `host-build-only` is Go's alone. Without it the child checks every build the project's files name beside the
// host's, so a file only another build compiles is checked and no gap (#72n9mq0, #qqyq61s); with it the child checks
// the host's build alone and names each such file as a gap. The run cache admits it, as its own record, since the key
// holds every argument, and a run without it is replayed only while every build's inputs are unchanged, since the
// child's inputs record names every build's load (#e4b08k7).
//
// `timing` asks the child for its timing record, what the run's CPU went to, which the driver prints as
// TypeScript's timing table (#3apgjer). The run cache never admits it (see runCacheAdmits).
//
// `timeline` is Go's alone too: the child's timeline record, when each phase and each build began and ended on the
// run's clock, which the driver prints as a table (#3v2zp7g). It changes nothing of the run, but a replay would
// print another run's clock, so the run cache never admits it either.
//
// `stdin-filepath` is the editor's save (#qtna8m4), forwarded with its absolute path, and run by runGoStdin rather
// than as a check: the child reads the buffer on stdin and writes the file's text where a check writes records.
//
// `profile` is the driver's CPU profile of its own process, and the child writes its own beside it, named `go`
// (contractProfilePath), since the run's work is the child's and a profile of the driver alone shows it waiting
// (#r33n96f). The run cache never admits it, so a profiled run is always one the child ran.
var goFlags = contractFlags{
	PassThroughSwitches: []string{
		"no-fix", "fix", "types", "lint", "format", "format-all", "format-only", "no-format", "single-threaded",
		"rules", "rules-enabled", "version", "no-cache", "no-system-cache", "host-build-only", "timing", "timeline",
		"duplicates",
	},
	DriverFlags: []string{
		"directory", "lint-configuration", "verbose", "json", "phases", "coverage", "profile", "open", "stdin-filepath",
		"languages", "formats", "cache-directory",
	},
	ProfileName: "go",
}

// runGoProject checks a Go workspace or module by running this binary as cohere-go on it and rendering
// its records.
//
// A child of this same executable rather than a call in process, for the reason cohere-swift is a
// child: a panic or an out-of-memory in a full-syntax load ends the child, and the driver is left to
// say that nothing was checked. And not a separate binary, because one shipped beside cohere would need its
// own resolution and packaging path, where `os.Executable()` already names a child whose provenance is
// this cohere's own.
func runGoProject(
	invocation *cohereInvocation,
	location projectLocation,
	given map[string]bool,
	flagValue func(name string) string,
	positionals []string,
) (runEnd, error) {
	if invocation.environmentValue(goChildVariable) != "" {
		// Exit 2, the contract's "did not run", so the driver above reports nothing checked.
		fmt.Fprintf(invocation.streams.errors, "cohere: %s\n", sentence.Of(fmt.Sprintf(
			"this process was started as cohere-go (%s is set) and was about to start another, "+
				"so it refused, and nothing was checked", goChildVariable)))
		showWarning(invocation)
		return runEnd{exitCode: 2}, nil
	}
	if given["tsconfig"] {
		return runEnd{exitCode: 1}, fmt.Errorf(
			"--tsconfig names a TypeScript program, and %s is a Go %s, so there is no tsconfig to use",
			location.Root, goContainer(location.Root))
	}
	if given["stdin-filepath"] {
		exitCode, runGoStdinError := runGoStdin(
			invocation,
			location,
			given,
			flagValue,
			positionals,
			invocation.streams.inputFile,
			invocation.streams.outputFile,
		)
		return runEnd{exitCode: exitCode}, runGoStdinError
	}
	language := goLanguage(goContainer(location.Root))
	arguments, mode, argumentsError := contractArguments(language, goFlags, location, given, flagValue, positionals)
	if argumentsError != nil {
		return runEnd{exitCode: 1}, argumentsError
	}
	executable, childArguments, executableError :=
		invocation.childCommand(append([]string{GoLanguageVerb}, arguments...)...)
	if executableError != nil {
		return runEnd{exitCode: 1}, fmt.Errorf(
			"finding this cohere's own executable, which runs as cohere-go: %w",
			executableError,
		)
	}

	// Before the child is started, so a run with nothing changed replays here and ends without one. Only a
	// check: a listing is no verdict, and none of its flags is one the run cache admits anyway.
	if mode == contractModeCheck {
		if replay := beginGoRunCache(invocation, location); replay.replayed {
			return runEnd{exitCode: replay.exitCode, skipsRunCache: true}, nil
		}
	}
	// After the replay check, so a replay pays nothing for the scan, whose listings are this run's inputs.
	if checkNestedPlainFolderSettingsError := checkNestedPlainFolderSettings(
		invocation,
		location,
	); checkNestedPlainFolderSettingsError != nil {
		return runEnd{exitCode: 1}, checkNestedPlainFolderSettingsError
	}

	run := newContractRun(
		invocation,
		invocation.streams.output,
		mode,
		language,
		location.rootNote(),
		invocation.started,
	)
	run.details = given["coverage"] && flagValue("coverage") == "true"
	run.requested = contractRequestedPhases(given, flagValue)
	run.timingRequested = given["timing"] && flagValue("timing") == "true"
	run.timelineRequested = given["timeline"] && flagValue("timeline") == "true"
	run.duplicatesRequested = given["duplicates"] && flagValue("duplicates") == "true"
	run.childEnvironment = []string{goChildVariable + "=1"}
	run.spellUnderGivenRoot(location.Root)
	// The run's stderr is read here, after the run cache began, so the child writes into the recording's tee.
	exitCode, runError := runContractBinary(invocation, executable, childArguments, run,
		invocation.streams.errorsFile)
	// A test instrument: a file written after the child read the tree and before its run is recorded, holding
	// COHERE_TEST_WRITE_AFTER_GO_CHILD_TEXT, so a test can change an input the verdict was read from. See
	// TestAGoInputChangedDuringTheRunIsNeverReplayedOver.
	if written := invocation.environmentValue("COHERE_TEST_WRITE_AFTER_GO_CHILD"); written != "" {
		if createDirectoryError := os.MkdirAll(filepath.Dir(written), 0o755); createDirectoryError != nil {
			return runEnd{exitCode: 1}, createDirectoryError
		}
		text := []byte(invocation.environmentValue("COHERE_TEST_WRITE_AFTER_GO_CHILD_TEXT"))
		if writeError := os.WriteFile(written, text, 0o644); writeError != nil {
			return runEnd{exitCode: 1}, writeError
		}
	}
	if runError == nil {
		declareGoRunCacheInputs(invocation, run, exitCode, location.LintConfigurationFileName)
	}
	return runEnd{exitCode: exitCode}, runError
}

// goContainer is what a Go root is called in the run's words: a workspace when it holds a go.work, which is
// then the build go runs there, and otherwise a module.
func goContainer(root string) string {
	if isRegularFile(filepath.Join(root, goWorkspaceMarker)) {
		return "workspace"
	}
	return "module"
}
