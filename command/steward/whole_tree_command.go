package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// wholeTreeVerb is steward's verb that runs the whole tree readers' stage alone on a checkout of a merge, as the job
// account runs it (#stewverb):
//
//	steward whole-tree --merge <sha> --store <dir> --work <dir> [--through-runner]
const wholeTreeVerb = "whole-tree"

// testExecFdVariable is the variable through which the runner hands its test-exec the end it talks to the runner on,
// without which --through-runner has no runner to run a reader's binary.
const testExecFdVariable = "LOOM_TEST_EXEC_FD"

// wholeTreeThroughRunner is the exec prefix --through-runner sets (wholeTreeStage.execPrefix): the runner's test-exec,
// at its fixed root-owned path, so it hashes the same on every machine, which runs a reader's keyed binary as another
// account.
var wholeTreeThroughRunner = []string{"/usr/local/sbin/loom-job-runner", "test-exec"}

// wholeCommit is a whole lowercase sha, of git's sha1 or sha256 form.
var wholeCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// wholeTreeCommandOptions is what steward whole-tree was handed: merge, the commit its checkout holds; store, the
// replay store's directory, holding the passes and the verdict store; work, the stage's one work folder, holding its
// binaries, wrappers, temporary roots and pending verdicts; execPrefix, the words a due reader's binary runs behind,
// empty when it runs itself; and testExecEnd, the descriptor testExecFdVariable names test-exec's end at, 0 with no
// prefix.
type wholeTreeCommandOptions struct {
	merge       string
	store       string
	work        string
	execPrefix  []string
	testExecEnd int
}

// parseWholeTreeCommand reads arguments, steward whole-tree's after its verb, each flag once, refusing a flag it
// doesn't take, a merge that isn't a whole lowercase sha, a store that isn't a whole path, no work folder, and
// --through-runner when lookup, the environment, holds no testExecFdVariable naming a descriptor (runnerEndNumber).
func parseWholeTreeCommand(arguments []string, lookup func(string) (string, bool)) (wholeTreeCommandOptions, error) {
	values := map[string]string{}
	throughRunner := false
	for index := 0; index < len(arguments); index++ {
		flag := arguments[index]
		switch flag {
		case "--through-runner":
			if throughRunner {
				return wholeTreeCommandOptions{}, fmt.Errorf("%s is given twice", flag)
			}
			throughRunner = true
		case "--merge", "--store", "--work":
			if _, given := values[flag]; given {
				return wholeTreeCommandOptions{}, fmt.Errorf("%s is given twice", flag)
			}
			if index+1 == len(arguments) {
				return wholeTreeCommandOptions{}, fmt.Errorf("%s takes a value, and none follows it", flag)
			}
			index++
			values[flag] = arguments[index]
		default:
			return wholeTreeCommandOptions{}, fmt.Errorf("%s takes no %q; it takes --merge <sha>, --store <dir>, "+
				"--work <dir> and --through-runner", wholeTreeVerb, flag)
		}
	}
	options := wholeTreeCommandOptions{merge: values["--merge"], store: values["--store"], work: values["--work"]}
	if !wholeCommit.MatchString(options.merge) {
		return wholeTreeCommandOptions{}, fmt.Errorf("--merge %q is no whole lowercase sha", options.merge)
	}
	if !filepath.IsAbs(options.store) {
		return wholeTreeCommandOptions{}, fmt.Errorf("--store %q is no whole path", options.store)
	}
	if options.work == "" {
		return wholeTreeCommandOptions{}, errors.New("--work names no folder")
	}
	if throughRunner {
		named, set := lookup(testExecFdVariable)
		if !set || strings.TrimSpace(named) == "" {
			return wholeTreeCommandOptions{}, fmt.Errorf("--through-runner runs each reader through the runner's "+
				"test-exec, and %s is unset, so there is no runner to run it", testExecFdVariable)
		}
		number, numberError := runnerEndNumber(testExecFdVariable, named)
		if numberError != nil {
			return wholeTreeCommandOptions{}, numberError
		}
		options.execPrefix, options.testExecEnd = slices.Clone(wholeTreeThroughRunner), number
	}
	return options, nil
}

// wholeTreePlaceRefusal is why steward whole-tree can't run with its working directory at checkout, read through git,
// nil when it can: checkout must be the top of a checkout whose `HEAD` is the merge, and the work folder a whole path
// outside it, reached directly, whose every segment a key can stand for (wholeTreeRootShape), since each reader's
// temporary root lies in it.
func wholeTreePlaceRefusal(options wholeTreeCommandOptions, checkout string, git gitReader) error {
	top, topError := git(checkout, "rev-parse", "--show-toplevel")
	if topError != nil {
		return fmt.Errorf("the working directory %s is no checkout: %w", checkout, topError)
	}
	if resolvedPath(top) != resolvedPath(checkout) {
		return fmt.Errorf("the working directory %s is not its checkout's top, %s", checkout, top)
	}
	head, headError := git(checkout, "rev-parse", "--verify", "HEAD^{commit}")
	if headError != nil {
		return fmt.Errorf("the checkout %s has no HEAD: %w", checkout, headError)
	}
	if head != options.merge {
		return fmt.Errorf("the checkout's HEAD is %s, not the merge %s", head, options.merge)
	}
	if !filepath.IsAbs(options.work) {
		return fmt.Errorf("--work %q is no whole path", options.work)
	}
	if isWithin(resolvedPath(options.work), resolvedPath(checkout)) {
		return fmt.Errorf("--work %s lies in the checkout, and it must lie outside it", options.work)
	}
	shape, refusal := wholeTreeRootShape(options.work)
	if refusal != "" {
		return fmt.Errorf("--work %s can't hold the readers' temporary roots: %s", options.work, refusal)
	}
	if shape != "reached directly" {
		return fmt.Errorf("--work %s is %s, at %s; name the folder itself", options.work, shape,
			resolvedPath(options.work))
	}
	return nil
}

// wholeTreeCommandStage is the whole tree readers' stage of the command options says on checkout: its tree checkout,
// its scratch the work folder, its replay store the store, its exec prefix the options', saying its lines through
// account. It keeps no pass through the runner's verdict-cache program: the store is the runner's to promote from.
func wholeTreeCommandStage(options wholeTreeCommandOptions, checkout string, account func(string)) *wholeTreeStage {
	return &wholeTreeStage{tree: checkout, merge: options.merge, scratch: options.work, replay: options.store,
		execPrefix: options.execPrefix, account: account}
}

// wholeTreeCommand runs steward whole-tree on arguments, its working directory the checkout, and returns its exit
// code: 2 for a refusal of its own arguments or of where it runs, before anything runs, and otherwise
// runWholeTreeCommand's.
func wholeTreeCommand(arguments []string) int {
	options, parseError := parseWholeTreeCommand(arguments, os.LookupEnv)
	if parseError != nil {
		fmt.Fprintf(streams.Errors, "steward %s: %v\n", wholeTreeVerb, parseError)
		return 2
	}
	// Taken before any child starts, so only the run of the due readers is handed it (takeRunnerEnd).
	var testExecEnd *os.File
	if options.testExecEnd != 0 {
		testExecEnd = takeRunnerEnd(options.testExecEnd, "the runner's test-exec's end")
		if _, statError := testExecEnd.Stat(); statError != nil {
			fmt.Fprintf(streams.Errors, "steward %s: %s names descriptor %d, which isn't open: %v\n", wholeTreeVerb,
				testExecFdVariable, options.testExecEnd, statError)
			return 2
		}
	}
	git, gitError := integrateJobGitFirst()
	if gitError != nil {
		fmt.Fprintf(streams.Errors, "steward %s: %v\n", wholeTreeVerb, gitError)
		return 1
	}
	// The working directory as given, since the script's `cd` keeps that spelling and go lists the readers by it.
	checkout, directoryError := os.Getwd()
	if directoryError != nil {
		fmt.Fprintf(streams.Errors, "steward %s: reading the working directory: %v\n", wholeTreeVerb, directoryError)
		return 1
	}
	if refusal := wholeTreePlaceRefusal(options, checkout, gitOutput); refusal != nil {
		fmt.Fprintf(streams.Errors, "steward %s: %v\n", wholeTreeVerb, refusal)
		return 2
	}
	return runWholeTreeCommand(options, checkout, git, testExecEnd)
}

// runWholeTreeCommand runs the whole tree readers' stage on checkout as options say, the due readers' run handed
// testExecEnd, test-exec's end, nil with no exec prefix, with the integrate job's own functions: the gate's packages
// and race tokens from the checkout (gatePackagesOf), the script from the shared builder (gateScriptOf), the readers
// planned and built (plan), the due ones run alone with the tree held still and proven (runDue), and their passes
// kept in the store only when every due run passed. It says a line for each keyed run on standard output
// (sayWholeTreeOutcomes) and returns 0 when every one was skipped or passed and 1 when any was red, or when the stage
// couldn't run at all, saying why.
func runWholeTreeCommand(options wholeTreeCommandOptions, checkout string, git string, testExecEnd *os.File) int {
	failed := func(format string, arguments ...any) int {
		fmt.Fprintf(streams.Errors, "steward %s: %s\n", wholeTreeVerb, fmt.Sprintf(format, arguments...))
		return 1
	}
	if offlineError := offlineWithInstalledModules(); offlineError != nil {
		return failed("%v", offlineError)
	}
	steward := strings.TrimSpace(os.Getenv(runnerStewardCacheVariable))
	if steward != "" && !filepath.IsAbs(steward) {
		return failed("%s=%q is no directory's whole path", runnerStewardCacheVariable, steward)
	}
	if makeError := os.MkdirAll(options.work, 0o755); makeError != nil {
		return failed("making the work folder: %v", makeError)
	}
	stage := wholeTreeCommandStage(options, checkout, func(line string) {
		fmt.Fprintf(streams.Errors, "steward: %s\n", line)
	})
	stage.testExecEnd = testExecEnd
	typeScript, pathError := typescript_submodule.PathAt(checkout, options.merge)
	if pathError != nil {
		return failed("reading where the merge holds TypeScript: %v", pathError)
	}
	pin := typeScriptPinAt(checkout, options.merge, typeScript)
	gated, gatedError := gatePackagesOf(checkout, gateEnvironment(os.Environ()), "so no reader ran")
	if gatedError != nil {
		return failed("%v", gatedError)
	}
	script, scriptError := gateScriptOf(checkout, options.work, steward, git, "")
	if scriptError != nil {
		return failed("%v", scriptError)
	}
	// The module's packages plan leaves are the integrate job's to test, so they run nowhere here.
	_, due, fallbacks, planError := stage.plan(
		whole_tree_readers.Readers,
		gated.listing.packages,
		gated.races,
		func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error) {
			return stage.buildWholeTreeReaders(script, pin, typeScript, importPaths, raceImportPaths, streams.Errors)
		},
	)
	if planError != nil {
		return failed("%v, so no reader ran", planError)
	}
	outcomes := slices.Concat(skippedOutcomes(stage.skips), fallbackOutcomes(fallbacks))
	if len(due) > 0 {
		outcomes = append(outcomes, stage.runDue(script, pin, typeScript, due,
			withoutWholeTreeGates(os.Environ(), whole_tree_readers.Readers), streams.Errors)...)
	}
	gatedDirectories := []string{}
	for _, reader := range stage.gating.keyed {
		gatedDirectories = append(gatedDirectories, reader.Directory)
	}
	slices.Sort(gatedDirectories)
	return sayWholeTreeOutcomes(streams.Output, stage.wholeTreeBinaries(), outcomes, slices.Compact(gatedDirectories))
}
