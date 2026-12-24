package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// testedNamed is what the gate's account says it tested: the module, or go.work's modules by directory, as the gate's
// report names them, not the package patterns, which in cohere run to about 900 characters of shim paths.
func testedNamed(covered project.Workspace) string {
	if !covered.FromWorkspace {
		return "go test of the module"
	}
	directories := make([]string, 0, len(covered.Modules))
	for _, module := range covered.Modules {
		directories = append(directories, module.Directory)
	}
	return fmt.Sprintf("go test of %d modules from go.work (%s)", len(directories), strings.Join(directories, ", "))
}

// goVet runs go vet of patterns in the worktree, in environment, writing to the terminal, and returns its exit code:
// the first of the integrate job's checks (integrate_job_run.go). It is stopped when bounded ends: the preflight bounds
// it (preflightOnlyVetBound), and the job's own vet passes a context that never does. What it printed is kept in kept
// as well, when it is not nil, so a red vet's report says go vet's own lines.
func goVet(bounded context.Context, worktree string, patterns []string, environment []string, kept *checkOutput) int {
	vet := exec.CommandContext(bounded, "go", goShareArguments(environment, append([]string{"vet"}, patterns...))...)
	vet.Dir, vet.Env = worktree, environment
	// The command writes to the terminal itself, so what this run said first is delivered first.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	vet.Stdout, vet.Stderr = checkStreams(kept)
	vet.WaitDelay = checkOutputDelay(kept)
	if runError := kept.run(vet, "vet", streams.Errors); runError != nil {
		return exitCodeOf(runError)
	}
	return 0
}

// ruleCpuCheck is the repository-local, generated stress corpus and its budget test.
const ruleCpuCheck = "./internal/typescript_language/registry/rule_budget_test.go"

// ruleCpuTest is the budget test in ruleCpuCheck that the gate runs by name. A -run pattern that names no test runs
// none and passes, so TestCohereHasTheRuleCpuCheckTheGateRuns holds the file to this name.
const ruleCpuTest = "TestRegisteredRuleCpuBudget"

// documentationGenerator is the repository's generator of the website's data, relative to its root.
const documentationGenerator = "./internal/documentation_data/tools/generate"

// checkRuleCpu runs uncached in every integrate job, among its checks (integrate_job_run.go).
// Repositories without this cohere-specific check say so, like the documentation check.
//
// The boolean reports whether the check ran: a repository without it passes, having checked nothing. What its go test
// printed is kept in kept as well, when it is not nil.
func checkRuleCpu(worktree string, environment func() []string, kept *checkOutput) (int, bool) {
	if _, statError := os.Stat(filepath.Join(worktree, ruleCpuCheck)); statError != nil {
		if !os.IsNotExist(statError) {
			fmt.Fprintf(streams.Errors, "steward: reading the rule CPU check: %v\n", statError)
			return 1, false
		}
		fmt.Fprintf(streams.Errors, "steward: no %s here, so no rule CPU budget to check\n", ruleCpuCheck)
		return 0, false
	}
	started := time.Now()
	// Uncached: the budget is thread CPU measured on this machine now, which the cache does not key on, so a
	// cached pass would replay an old measurement as this landing's.
	ruleCpuEnvironment := environment()
	check := exec.Command("go", goShareArguments(ruleCpuEnvironment, []string{
		"test",
		"-count=1",
		"-timeout=30s",
		"-run=^" + ruleCpuTest + "$",
		"-v",
		"./" + filepath.ToSlash(filepath.Dir(ruleCpuCheck)),
	})...)
	check.Dir, check.Env = worktree, ruleCpuEnvironment
	// The command writes to the terminal itself, so what this run said first is delivered first.
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	check.Stdout, check.Stderr = checkStreams(kept)
	check.WaitDelay = checkOutputDelay(kept)
	if runError := kept.run(check, "ruleCpu", streams.Errors); runError != nil {
		return exitCodeOf(runError), true
	}
	fmt.Fprintf(streams.Errors, "steward: rule CPU budget passed (%s)\n",
		time.Since(started).Round(time.Millisecond))
	return 0, true
}

// documentationRecapture is what a landing whose documentation went stale runs, then commits.
const documentationRecapture = "go run " + documentationGenerator + " -capture"

// checkDocumentation refuses a landing that leaves the website's data stale, where the change that made it stale
// is (#h31rcf0). The release checked it and the gate did not, so 0b892cc9 changed no_concatenated_classes,
// landed green without recapturing its examples, and the 1.0 dry run would have failed at its first step.
// -check recaptures every example from the lint tests rather than reading the committed ones back, so it
// can find one stale. A repository without the generator has no documentation, and the gate says so. The
// boolean reports whether the check ran. What it printed, its lint tests' go test among it, is kept in kept as well,
// when it is not nil.
//
// cohere declares no generator, so this check is the one place the generator's output is held current: steward-go's
// Generated step doesn't replay a generator whose inputs are unchanged, so declaring it would run its recapture of
// every example on every verify (#x9j5htd).
func checkDocumentation(worktree string, environment func() []string, kept *checkOutput) (int, bool) {
	// The command writes to the terminal itself, so what this run said first is delivered first.
	streams.Show(streams.Output)
	output, errorOutput := checkStreams(kept)
	return checkDocumentationSaying(worktree, environment, kept,
		checkSaying{errorStream: streams.Errors, output: output, errors: errorOutput})
}

// checkSaying is where a check says what it says, errorStream, and where its command prints, output and errors: the
// terminal's own for a check on the main goroutine, and a record of its own for one run beside the job's steps
// (startBeside), which a goroutine may write while the main one writes the terminal.
type checkSaying struct {
	errorStream *bufio.Writer
	output      io.Writer
	errors      io.Writer
}

// documentationBound is how long the documentation check may run before its go is killed and it is refused. With its
// key missed on Shackler it takes about 110 s, and 337 s beside the tests (J-wn8qr88), longer again the more of them
// run at once, so the bound is many times that and there only for a run that hangs.
const documentationBound = 45 * time.Minute

// checkDocumentationSaying is checkDocumentation saying through saying. It is never interrupted, beside the steps
// either: go run ignores an interrupt once its program runs (cmd/go's RunStdin), so stopping it would kill the go
// alone and leave the generator and its go test running past the job, and it runs to its own end, unless it runs past
// documentationBound, when a generator left running beats a job that hangs.
func checkDocumentationSaying(worktree string, environment func() []string, kept *checkOutput,
	saying checkSaying) (int, bool) {
	// Only a generator that isn't there passes unchecked: one that can't be read is a check that couldn't run.
	if _, statError := os.Stat(filepath.Join(worktree, documentationGenerator)); errors.Is(statError,
		os.ErrNotExist) {
		fmt.Fprintf(saying.errorStream, "steward: no %s here, so no documentation to check\n",
			documentationGenerator)
		return 0, false
	} else if statError != nil {
		fmt.Fprintf(saying.errorStream, "steward: the documentation wasn't checked: reading %s: %v\n",
			documentationGenerator, statError)
		return 1, true
	}
	started := time.Now()
	documentationEnvironment := environment()
	bounded, cancel := context.WithTimeout(context.Background(), documentationBound)
	defer cancel()
	// Past the bound, exec kills the go this started, by its own pid, never a group or a name.
	check := exec.CommandContext(bounded, "go", goShareArguments(documentationEnvironment,
		[]string{"run", documentationGenerator, "-check"})...)
	check.Dir, check.Env = worktree, documentationEnvironment
	streams.Show(saying.errorStream)
	check.Stdout, check.Stderr = saying.output, saying.errors
	check.WaitDelay = checkOutputDelay(kept)
	if runError := kept.run(check, "documentation", saying.errorStream); runError != nil {
		if errors.Is(bounded.Err(), context.DeadlineExceeded) {
			fmt.Fprintf(saying.errorStream, "steward: the documentation check ran past its bound of %s, so its go "+
				"was killed and the documentation has no verdict, and nothing landed; the generator that go started "+
				"may outlive it\n", documentationBound)
			return 1, true
		}
		fmt.Fprintf(
			saying.errorStream,
			"steward: the documentation is stale, so nothing landed: recapture it with `%s`, commit "+
				"documentation/generated, and land again\n",
			documentationRecapture,
		)
		return exitCodeSaying(runError, saying.errorStream), true
	}
	fmt.Fprintf(saying.errorStream, "steward: the documentation is current (%s)\n",
		time.Since(started).Round(time.Second))
	return 0, true
}

// gateEnvironment is the budget's environment with `GOFLAGS` reduced to -buildvcs=false and -trimpath, so every
// landing is gated the same way, whatever its caller's shell has set. A caller's -tags or the like once changed what a
// gate tested. The share's -p is on each go command's own line (goShareArguments), never here. -trimpath is the pool's
// own (budgetEnvironment): it once failed tests that found their fixtures from their own source path (2026-10-05), and
// since they find them from the module instead, it lets every gate share compiles with every other worktree.
//
// -buildvcs=false because most worktrees are made with TypeScript a symlink to another checkout's, and git
// status refuses that tree, so every go build a test runs failed "error obtaining VCS status": cache's land
// at 04:15 on 2026-10-06, after a full gate. Nothing the gate runs reads its own stamp: a build with none says so
// (packaging's version.go).
func gateEnvironment(budget []string) []string {
	environment := make([]string, 0, len(budget))
	for _, variable := range budget {
		if !strings.HasPrefix(variable, "GOFLAGS=") {
			environment = append(environment, variable)
			continue
		}
		environment = append(environment, "GOFLAGS=-buildvcs=false "+trimpathFlag)
	}
	return environment
}
