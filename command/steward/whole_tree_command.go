package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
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
// account. The flag rests on a contract with loom-node's test-exec, agreed with its owner on #stewverb, each side
// holding its half.
//
// Steward's half: it hands each reader's wrapper test-exec's end at descriptor 8 (testExecEndInScript), named in
// testExecFdVariable, and lends it to the readers' go tests alone (withTestExecLent). It writes each reader's keyed
// binary into the stage's build folder, `whole-tree-binaries` in --work (wholeTreeBinaries), checked against the sum
// its key holds, and names that folder on its output's first line, flushed before any reader runs
// (sayWholeTreeCommand). And it runs the binary from the reader's directory in the checkout, go test's working
// directory, with the environment and the arguments the wrapper sets (wholeTreeWrapperTemplate): `PATH`, `TMPDIR` and
// `GOTMPDIR` at the binary's temporary root, `CGO_ENABLED`, `COHERE_VERDICT_STORE` and `COHERE_VERDICT_PENDING`, a
// gated reader's gate at 1, `-test.testlogfile` first and a gated reader's `-test.run` last. Every key holds those
// settings (wholeTreeValue), so the binary must run with exactly them.
//
// loom-node's half, its test-exec: it takes a binary from the stage's build folder and a working directory inside the
// checkout; it keeps that working directory, the variables above and no other the wrapper was handed, the arguments in
// their order with `-test.run` last, and the binary's exit; it copies the log the binary wrote back to the path
// `-test.testlogfile` asked for, and never hands the binary a log named testlog.txt, go's own name, since a reader's
// TestMain drops every read outside its module from a log of that name (test_log.Trim), and the proof would never see
// them; and it unsets testExecFdVariable and closes that descriptor before it starts the
// binary as the other account, so the binary, the merge's own code, never holds the end.
//
// Until loom-node's half ships, every reader run through the flag is refused and comes out red, and the command exits
// 1, never green: today's test-exec takes only a binary go built under its own gotmp/ and a directory inside the
// go-test verb's copy, so it refuses each run, and a run it refused, or one whose log it left elsewhere, leaves no log
// where the wrapper asked, which the proof holds unproven (unloggedRefusal).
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
// temporary root lies in it. The store lies outside the checkout, whose status plan reads clean before it keys a
// reader, outside the repository's git folder, which a reader of the repository reads, and apart from the work folder,
// neither inside the other, since the stage empties folders of the work folder and the runner promotes the store whole.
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
	store := resolvedPath(options.store)
	if isWithin(store, resolvedPath(checkout)) {
		return fmt.Errorf("--store %s lies in the checkout, and it must lie outside it", options.store)
	}
	// A worktree's git folder lies outside it, in its repository's, which git names whole; a checkout's own is `.git`.
	common, commonError := git(checkout, "rev-parse", "--git-common-dir")
	if commonError != nil {
		return fmt.Errorf("the checkout %s's git folder couldn't be read: %w", checkout, commonError)
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(checkout, common)
	}
	if isWithin(store, resolvedPath(common)) {
		return fmt.Errorf("--store %s lies in the repository's git folder %s, and it must lie outside it",
			options.store, common)
	}
	if work := resolvedPath(options.work); isWithin(store, work) || isWithin(work, store) {
		return fmt.Errorf("--store %s and --work %s lie one inside the other, and each must lie apart",
			options.store, options.work)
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

// markUnhandedTestExecEnd marks close-on-exec the end lookup's testExecFdVariable names, when it names a descriptor
// (runnerEndNumber), for a run without --through-runner, which hands that end to no script: the runner hands its ends
// with close-on-exec clear, so unmarked it would reach every child steward starts, git, the build script, go and each
// reader's binary among them. A value naming no descriptor is left alone, since then no end was handed.
func markUnhandedTestExecEnd(lookup func(string) (string, bool)) {
	named, set := lookup(testExecFdVariable)
	if !set {
		return
	}
	if number, numberError := runnerEndNumber(testExecFdVariable, named); numberError == nil {
		markRunnerEnd(number)
	}
}

// wholeTreeCommand runs steward whole-tree on arguments, its working directory the checkout, and returns its exit
// code: 2 for a refusal of its own arguments, of test-exec's end, one not open or no Unix datagram socket
// (datagramEndRefusal), or of where it runs, before anything runs, and otherwise runWholeTreeCommand's.
func wholeTreeCommand(arguments []string) int {
	options, parseError := parseWholeTreeCommand(arguments, os.LookupEnv)
	if parseError != nil {
		fmt.Fprintf(streams.Errors, "steward %s: %v\n", wholeTreeVerb, parseError)
		return 2
	}
	// Taken before any child starts, so only the run of the due readers is handed it (takeRunnerEnd), and without
	// --through-runner kept from every child all the same.
	var testExecEnd *os.File
	if options.testExecEnd == 0 {
		markUnhandedTestExecEnd(os.LookupEnv)
	} else {
		testExecEnd = takeRunnerEnd(options.testExecEnd, "the runner's test-exec's end")
		if _, statError := testExecEnd.Stat(); statError != nil {
			fmt.Fprintf(streams.Errors, "steward %s: %s names descriptor %d, which isn't open: %v\n", wholeTreeVerb,
				testExecFdVariable, options.testExecEnd, statError)
			return 2
		}
		if refusal := datagramEndRefusal(testExecEnd); refusal != nil {
			// Ignored: the command ends here, and closing the end now keeps its file's finalizer from closing the
			// descriptor's number later, once it may name another file.
			_ = testExecEnd.Close()
			fmt.Fprintf(streams.Errors, "steward %s: %s names descriptor %d, which %v, and test-exec talks to the "+
				"runner over a Unix datagram socket\n", wholeTreeVerb, testExecFdVariable, options.testExecEnd, refusal)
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
// kept in the store only when every due run passed. Once plan returns it says the binaries folder on standard output,
// flushed before any reader runs, then a line for each keyed run (sayWholeTreeCommand), and returns 0 when none was
// red and 1 when any was, or when the stage couldn't run at all, saying why on standard error alone, the folder
// unsaid.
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
	// No verb here, so no account's lane beside it.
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
	runDue := func(due []dueWholeTreeReader) []wholeTreeOutcome {
		return stage.runDue(script, pin, typeScript, due, withoutWholeTreeGates(os.Environ(),
			whole_tree_readers.Readers), streams.Errors)
	}
	return sayWholeTreeCommand(streams.Output, streams.Errors, stage, due, fallbacks, runDue)
}

// sayWholeTreeCommand is steward whole-tree once plan found due and fallbacks on stage, without error: it says the
// folder plan built the readers into on output's first line, `binaries <folder>`, flushed to the runner before any
// reader runs, since root checks that folder against the one --work implies before it runs a reader through
// test-exec. It names the folder even when plan fell back before it built anything. A line that couldn't reach the
// runner is exit 1, running no reader, since the folder it names went unchecked, and says so on errorOutput. Then it
// runs due through runDue, only when any is due, and says the rest of its output on output (sayWholeTreeOutcomes),
// returning the exit code. That rest holds each run plan skipped, each it left to a module run, red, since none
// stands behind the command (fallbackOutcomes), each due run's outcome, what keeping their passes couldn't keep
// (notKept), read once runDue has kept them, and the stage's notes of the readers it judged nothing of
// (wholeTreeNotes). The integrate job on the runner's go-test verb road reads that output back as root forwards it
// (readWholeTreeAnswer).
func sayWholeTreeCommand(output *bufio.Writer, errorOutput io.Writer, stage *wholeTreeStage,
	due []dueWholeTreeReader, fallbacks []wholeTreeFallback,
	runDue func(due []dueWholeTreeReader) []wholeTreeOutcome) int {
	// Flushed here rather than shown (streams.Show), its error checked: a bufio.Writer's error is sticky, so a write
	// that failed fails this flush too.
	// Ignored: the flush below returns this write's error.
	fmt.Fprintf(output, "binaries %s\n", stage.wholeTreeBinaries())
	if flushError := output.Flush(); flushError != nil {
		// Ignored: the exit code already says the command failed, and errors is where it would say so.
		fmt.Fprintf(errorOutput, "steward %s: the binaries line couldn't reach the runner, so no reader ran: %v\n",
			wholeTreeVerb, flushError)
		return 1
	}
	outcomes := slices.Concat(skippedOutcomes(stage.skips), fallbackOutcomes(fallbacks))
	if len(due) > 0 {
		outcomes = append(outcomes, runDue(due)...)
	}
	return sayWholeTreeOutcomes(output, append(outcomes, stage.unkept...), stage.wholeTreeNotes())
}
