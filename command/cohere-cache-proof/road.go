package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// runBound is how long one run of cohere may take before the command ends it and says so.
const runBound = 15 * time.Minute

// road is one way cohere is started, with a cache of its own carried from commit to commit. The roads that only read
// share one tree and, where their answers are the same question, one cold run (roadsApart).
type road struct {
	name string
	// command is the program and its first arguments.
	command []string
	// environment is added to the run's own.
	environment []string
	// cacheFolder is where the road keeps its cache, handed as --cache-directory; empty for the tree's own `.cache`,
	// where an install keeps it.
	cacheFolder string
	// verdictPipe hands the run the descriptor a dispatcher listens on, without which cohere never spends time after
	// its answer on graduating its type shapes.
	verdictPipe bool
	// checksFirst ends each of the road's steps with a run that only checks (walk.keepFixes).
	checksFirst bool
	// cold says which cold run the road is held to, one shared by every road of the same kind.
	cold coldKind
}

// coldKind is what a cold run must share with the cached one it judges.
type coldKind struct {
	// singleThreaded runs one checker.
	singleThreaded bool
	// writes runs as a bare run does, fixing and formatting. The tree is put back after each such run.
	writes bool
}

// The roads' names, which steps carry and a planted case's open mark names.
const (
	roadInstalled    = "installed"
	roadDispatched   = "dispatched"
	roadOneChecker   = "one checker"
	roadBare         = "bare"
	roadCheckThenFix = "check then fix"
)

// roadNames is every road there is.
var roadNames = []string{roadInstalled, roadDispatched, roadOneChecker, roadBare, roadCheckThenFix}

// roads are the roads the flags name, the installed one always: the command as a person types it, its cache in the
// tree. The dispatched one runs under cohere-dispatch when it is given, and otherwise under a verdict pipe as
// cohere-dispatch opens one, and needs the binary itself, since npm's launcher passes no descriptor on. A bare run is
// two roads, one after another bare run and one after a check, since each leaves in the cache what the other doesn't.
func roads(options options, caches string) []road {
	found := []road{{name: roadInstalled, command: []string{options.cohere}}}
	if options.binary != "" {
		dispatched := road{name: roadDispatched, command: []string{options.binary},
			cacheFolder: filepath.Join(caches, "dispatched"), verdictPipe: true}
		if options.dispatcher != "" {
			dispatched.command, dispatched.verdictPipe = []string{options.dispatcher}, false
			dispatched.environment = []string{"COHERE_BINARY=" + options.binary}
		}
		found = append(found, dispatched)
	}
	if options.oneChecker {
		found = append(found, road{name: roadOneChecker, command: []string{options.cohere},
			cacheFolder: filepath.Join(caches, "one-checker"), cold: coldKind{singleThreaded: true}})
	}
	if options.bare {
		found = append(found, road{name: roadBare, command: []string{options.cohere},
			cacheFolder: filepath.Join(caches, "bare"), cold: coldKind{writes: true}},
			road{name: roadCheckThenFix, command: []string{options.cohere},
				cacheFolder: filepath.Join(caches, "check-then-fix"), checksFirst: true, cold: coldKind{writes: true}})
	}
	return found
}

// roadsApart are the roads that write, or those that only read. The two never share a tree: putting back what one wrote
// moves those files' times, and then no run of another road replays whole, so a whole replay that should have noticed
// an edit would never be seen.
func roadsApart(options options, caches string, writes bool) []road {
	return slices.DeleteFunc(roads(options, caches), func(each road) bool { return each.cold.writes != writes })
}

// checkersVariable is cohere's own instrument for how many checkers a run has.
const checkersVariable = "COHERE_TEST_CHECKERS"

// on is the road on count checkers, by cohere's own instrument for it.
func (taken road) on(count string) road {
	taken.environment = append(slices.Clone(taken.environment), checkersVariable+"="+count)
	return taken
}

// ranRun is one run's answer and how long it took.
type ranRun struct {
	answer  answer
	seconds float64
}

// mode is what a run does with the cache.
type mode string

const (
	// modeCached reads and keeps the road's cache.
	modeCached mode = "Cached"
	// modeCold reads and keeps none.
	modeCold mode = "Cold"
	// modeFilling is modeCached that fixes and formats whatever the road, as the bare runs a person makes between
	// others do. It keeps things a --no-fix run doesn't, the compiler's own build info among them.
	modeFilling mode = "Filling"
	// modeChecking is modeCached that writes nothing whatever the road, as the check a person's fix comes after.
	modeChecking mode = "Checking"
)

// run runs cohere over the tree at root by the road, as ran says.
func (taken road) run(root string, ran mode) (ranRun, error) {
	arguments := append(slices.Clone(taken.command[1:]), "--json")
	if ran == modeChecking || ran != modeFilling && !taken.cold.writes {
		arguments = append(arguments, "--no-fix")
	}
	cold := ran == modeCold
	switch {
	case cold:
		arguments = append(arguments, "--no-cache")
	case taken.cacheFolder != "":
		arguments = append(arguments, "--cache-directory", taken.cacheFolder)
	}
	if taken.cold.singleThreaded {
		arguments = append(arguments, "--single-threaded")
	}
	bounded, cancel := context.WithTimeout(context.Background(), runBound)
	defer cancel()
	command := exec.CommandContext(bounded, taken.command[0], arguments...)
	command.Dir = root
	command.Env = append(runEnvironment(root), taken.environment...)
	var output bytes.Buffer
	var errorOutput bytes.Buffer
	command.Stdout, command.Stderr = &output, &errorOutput
	closePipe, pipeError := taken.openVerdictPipe(command, cold)
	if pipeError != nil {
		return ranRun{}, pipeError
	}
	started := time.Now()
	runError := command.Run()
	seconds := time.Since(started).Seconds()
	closePipe()
	var exitError *exec.ExitError
	if runError != nil && !errors.As(runError, &exitError) {
		return ranRun{}, fmt.Errorf("running %s in %s: %w", strings.Join(command.Args, " "), root, runError)
	}
	if bounded.Err() != nil {
		return ranRun{}, fmt.Errorf("%s in %s ran past %s", strings.Join(command.Args, " "), root, runBound)
	}
	read, readError := readAnswer(root, command.ProcessState.ExitCode(), output.Bytes(), errorOutput.Bytes())
	if readError != nil {
		return ranRun{}, fmt.Errorf("%s in %s: %w", strings.Join(command.Args, " "), root, readError)
	}
	return ranRun{answer: read, seconds: seconds}, nil
}

// openVerdictPipe gives command the descriptor cohere writes its exit code to, a live pipe as cohere-dispatch's is,
// and returns what closes this process's ends. A cold run keeps nothing after its answer, so it gets none.
//
// Mutates: command it is handed the pipe's write end and the variable that names it
func (taken road) openVerdictPipe(command *exec.Cmd, cold bool) (func(), error) {
	if !taken.verdictPipe || cold {
		return func() { /* No pipe was opened, so there is nothing to close. */ }, nil
	}
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		return nil, fmt.Errorf("opening the verdict pipe: %w", pipeError)
	}
	command.ExtraFiles = []*os.File{writer}
	command.Env = append(command.Env, "COHERE_VERDICT_FD=3")
	return func() {
		// Ignored: both ends are this process's own and nothing was written through them, so a close can lose nothing.
		_, _ = writer.Close(), reader.Close()
	}, nil
}

// runEnvironment is this process's environment without cohere's own variables, which steer a run in ways a road names
// for itself, nor git's (withoutGitVariables), with `PWD` at root, where the run starts.
func runEnvironment(root string) []string {
	kept := []string{"PWD=" + root}
	for _, variable := range withoutGitVariables(os.Environ()) {
		if !strings.HasPrefix(variable, "COHERE_") && !strings.HasPrefix(variable, "PWD=") {
			kept = append(kept, variable)
		}
	}
	return kept
}
