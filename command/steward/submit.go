package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// steward submit: the one way a cohere pull request opens (#xg8w9hk). Every change reaches main through GitHub's
// merge queue, and each queue cycle is judged on Shackler in 10 to 40 minutes, so a red a few seconds here could have
// said costs a whole cycle. Its job is to refuse in seconds what would waste one, never to be a second gate: the
// integrate job runs every package and the full self-check on Shackler's warm cache (#3ckdkby, Kirk). It runs from the
// author's own worktree, the pull request's head being its `HEAD`:
//
//  1. Clean: a worktree with a change, staged or not, or a file git doesn't ignore and the head doesn't track, is
//     refused naming its paths (submitDirtyPaths). A pull request carries commits, never the working tree, while
//     cohere's check and the tests read the working tree: a file left out of the commit would pass them here and
//     fail the job.
//  2. Fetch: what the preflight merges onto, origin's main and the queue's merge groups (submitFetchArguments), and a
//     fetch git refuses is refused in git's words. Then the branch is read on origin, and one origin already has is
//     refused naming it, before any check runs, since a push never overwrites one.
//  3. Checks, cheapest first, stopping at the first that fails, each said on a line of its own with its seconds, and
//     the whole run's seconds last; one that failed exits 1 with nothing pushed (submitChecks): the preflight on the
//     merge it makes onto the queue (integrateJobPreflightOnly), which itself stops at its first refusal, so a bad
//     subject answers in seconds with nothing else run; cohere on the packages and files the change touches
//     (submitCohere); and go test of every package but the job's own (submitTests), which Go's cache replays where
//     nothing they read moved (submit_selection.go), run in one kept tree every member's submit shares, so one
//     member's run is what the next one replays (submit_tree.go).
//  4. Green: the head the checks read is pushed to the branch on origin, never forced, and the pull request opened onto
//     main with gh, its body each check's line, so its reviewer reads what was checked. Its address is the last line
//     said. With --dry-run it says what it would push and open, and pushes and opens nothing.
//  5. Proof: the proof Loom keeps for the pull request at its head is read and said on a line before the address
//     (submit_proof.go), and only a Red naming a failing package refuses, exit 1, the pull request open and its
//     address said, since queueing it would spend a queue cycle on a test already known to fail.

// submitRepository is the repository a pull request opens on, and submitBase the branch it opens onto.
const (
	submitRepository = "system-inc/cohere"
	submitBase       = "main"
)

// submitFetchArguments are the fetch of what the preflight merges onto (preflightOnlyOntoRefs), pruned so a group the
// queue dropped isn't kept as a base. It is the one network read besides the push and gh. It never recurses into a
// submodule: most of the house's worktrees link TypeScript to another checkout, which git refuses to fetch into
// ("expected submodule path 'TypeScript' not to be a symbolic link", submit's first run on its own head), and the
// preflight copies each submodule's pin from this repository's own checkout of it, never from a fetch.
var submitFetchArguments = []string{"fetch", "--no-recurse-submodules", "--prune", "origin", "main",
	"refs/heads/gh-readonly-queue/*:refs/remotes/origin/gh-readonly-queue/*"}

// submitBranchPrefix opens the branch a pull request is pushed to when no --branch names one, and submitBranchMost is
// the most characters that branch takes, its title's words cut at a whole word to fit.
const (
	submitBranchPrefix = "integrate/"
	submitBranchMost   = 40
)

// submitBranchUnworded is what a branch's name doesn't take of a title, lowered: anything but letters and digits, each
// run of it a hyphen between two words.
var submitBranchUnworded = regexp.MustCompile(`[^a-z0-9]+`)

// submitTask is a task as a title's `(#<task>)` names it (pullRequestTaskSuffix).
var submitTask = regexp.MustCompile(`^[0-9a-z]+$`)

// submitTestsVariable names a command run in place of the tests check's listing and go test, for a test: it runs at
// the worktree's root, and its exit is the check's. Unset, the module's packages are tested (submitTests).
const submitTestsVariable = "COHERE_DEV_SUBMIT_TESTS"

// submitCohereSaid names the cohere check on its verdict line: it reads the head's packages and files the change
// touches, which the author's warm cache answers in seconds, and the integrate job's own cohere reads the whole merge.
const submitCohereSaid = "cohere on the packages and files the change touches, on the head; the job checks the " +
	"whole merge"

// submitPreflightSaid names the preflight on its verdict line by what it checks.
const submitPreflightSaid = "the preflight: the merge onto the queue, the title, subjects and task, the commit " +
	"messages, module sums, go vet and the documentation"

// submitTestsSaid names the tests check on its verdict line.
const submitTestsSaid = "go test of every package but the job's own, Go's cache replaying what didn't move"

// submitOptions are what submit is told: the task the pull request finishes, its title, the branch it is pushed to,
// empty for the one submitBranch makes of the title, and whether it is a dry run, pushing and opening nothing.
type submitOptions struct {
	Task   string
	Title  string
	Branch string
	DryRun bool
}

// submitValues are the options submit takes a value for.
var submitValues = []string{"task", "title", "branch"}

// parseSubmitOptions reads `--task <id>`, `--title <title>` and `--branch <name>`, each also as `--name=value`, the
// task and the title required, and `--dry-run`.
func parseSubmitOptions(arguments []string) (submitOptions, error) {
	options := submitOptions{}
	for index := 0; index < len(arguments); index++ {
		if arguments[index] == "--dry-run" {
			options.DryRun = true
			continue
		}
		name, value, joined := strings.Cut(strings.TrimPrefix(arguments[index], "--"), "=")
		if !strings.HasPrefix(arguments[index], "--") || !slices.Contains(submitValues, name) {
			return submitOptions{}, fmt.Errorf("submit takes --task <id>, --title <the pull request's title>, "+
				"--branch <name> and --dry-run, and %q is none of them", arguments[index])
		}
		if !joined {
			if index+1 == len(arguments) {
				return submitOptions{}, fmt.Errorf("--%s needs a value", name)
			}
			index++
			value = arguments[index]
		}
		switch name {
		case "task":
			options.Task = strings.TrimPrefix(strings.TrimSpace(value), "#")
		case "title":
			options.Title = strings.TrimSpace(value)
		case "branch":
			options.Branch = strings.TrimSpace(value)
		}
	}
	if options.Task == "" || options.Title == "" {
		return submitOptions{}, errors.New("submit needs --task <id> and --title <the pull request's title>")
	}
	if !submitTask.MatchString(options.Task) {
		return submitOptions{}, fmt.Errorf("--task takes a task's id, lowercase letters and digits, and %q is none",
			options.Task)
	}
	return options, nil
}

// submitTitle is title ending in its task, as every pull request's title does and the preflight reads the task from
// (pullRequestTitle): one that already ends in a task's `(#<id>)` is kept as it is, so one naming another task is the
// preflight's to refuse in its words, and any other has ` (#<task>)` added.
func submitTitle(title string, task string) string {
	if pullRequestTaskSuffix.MatchString(title) {
		return title
	}
	return title + " (#" + task + ")"
}

// submitBranch is the branch a pull request is pushed to when no --branch names one: `integrate/<task>-<the title's
// words>`, lowered, hyphens between them, its `(#<task>)` left out, and cut at a whole word to submitBranchMost.
func submitBranch(title string, task string) string {
	branch := submitBranchPrefix + task
	words := submitBranchUnworded.ReplaceAllString(strings.ToLower(pullRequestTaskSuffix.ReplaceAllString(title, "")),
		" ")
	for _, word := range strings.Fields(words) {
		if len(branch)+1+len(word) > submitBranchMost {
			break
		}
		branch += "-" + word
	}
	return branch
}

// submit runs the quick checks on the worktree's head and, only when every one passes, pushes it and opens its pull
// request, returning its exit code: 2 for a command line it refused, 1 for a refusal, a check that failed, or a pull
// request opened whose proof is red at its head naming a failing package, and 0 once the pull request is open, or a
// dry run's checks all passed.
func submit(arguments []string) int {
	options, parseError := parseSubmitOptions(arguments)
	if parseError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", parseError)
		return 2
	}
	title := submitTitle(options.Title, options.Task)
	branch := options.Branch
	if branch == "" {
		branch = submitBranch(options.Title, options.Task)
	}
	if _, formatError := gitOutput("", "check-ref-format", "--branch", branch); formatError != nil {
		fmt.Fprintf(streams.Errors, "steward: %q is no branch's name git takes, so nothing ran: name another with "+
			"--branch <name>\n", branch)
		return 2
	}
	// Every check runs niced, as every run through the pool is, so the author's typing never waits on it.
	level, nicenessError := niceness()
	if nicenessError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", nicenessError)
		return 2
	}
	if lowerPriorityError := lowerPriority(level); lowerPriorityError != nil {
		fmt.Fprintf(streams.Errors, "steward: lowering this run's priority: %v\n", lowerPriorityError)
		return 1
	}
	worktree, rootError := gitOutput("", "rev-parse", "--show-toplevel")
	if rootError != nil {
		fmt.Fprintf(streams.Errors, "steward: submit runs from a cohere worktree: %v\n", rootError)
		return 1
	}
	// The preflight reads the repository it runs in, and its git grep reads only the directory it runs from, so every
	// check runs at the worktree's root, wherever in it submit was started.
	if changeError := os.Chdir(worktree); changeError != nil {
		fmt.Fprintf(streams.Errors, "steward: moving to the worktree's root: %v\n", changeError)
		return 1
	}
	dirty, dirtyError := submitDirtyPaths(worktree)
	if dirtyError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", dirtyError)
		return 1
	}
	if len(dirty) > 0 {
		fmt.Fprintf(streams.Errors, "steward: submit refuses a worktree whose files aren't its head's, since a "+
			"pull request carries commits, never the working tree, and cohere's check and the tests read the "+
			"working tree, so a file left out of the commit would pass here and fail the job: commit, ignore or set "+
			"aside %s\n", strings.Join(dirty, ", "))
		return 1
	}
	head, headError := gitOutput(worktree, "rev-parse", "--verify", "HEAD^{commit}")
	if headError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading the worktree's head: %v\n", headError)
		return 1
	}
	fmt.Fprintf(streams.Errors, "steward: submit fetches what the preflight merges onto: git %s\n",
		strings.Join(submitFetchArguments, " "))
	streams.Show(streams.Errors)
	if fetchError := submitFetch(worktree, os.Environ()); fetchError != nil {
		fmt.Fprintf(streams.Errors, "steward: the fetch failed, so no check ran: %v\n", fetchError)
		return 1
	}
	held, heldError := gitOutput(worktree, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if heldError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading whether origin has %s: %v\n", branch, heldError)
		return 1
	}
	if held != "" {
		fmt.Fprintf(streams.Errors, "steward: origin already has the branch %s, at %s, and submit never "+
			"overwrites one, so no check ran: name another with --branch <name>\n", branch,
			shortCommit(strings.Fields(held)[0]))
		return 1
	}
	changed, changedError := submitChangedFiles(worktree, head)
	if changedError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v, so no check ran\n", changedError)
		return 1
	}
	started := time.Now()
	verdicts, failed := submitChecks(worktree, head, options.Task, title, changed)
	for _, verdict := range verdicts {
		fmt.Fprintf(streams.Output, "submit: %s\n", verdict)
	}
	fmt.Fprintf(streams.Output, "submit: the checks took %s\n", submitSeconds(time.Since(started)))
	if failed != "" {
		fmt.Fprintf(streams.Errors, "steward: %s failed, in its words above, and no check after it ran, so "+
			"nothing was pushed and no pull request opened\n", failed)
		return 1
	}
	if options.DryRun {
		fmt.Fprintf(streams.Output, "submit: a dry run, so nothing pushed: it would push %s to origin's %s and open "+
			"a pull request onto %s titled %q\n", shortCommit(head), branch, submitBase, title)
		return 0
	}
	// Never forced: the branch was read absent on origin above, and a push that meets one made since is refused by git
	// rather than moving it.
	pushing := exec.Command("git", "push", "origin", head+":refs/heads/"+branch)
	pushing.Dir = worktree
	if output, pushError := pushing.CombinedOutput(); pushError != nil {
		fmt.Fprintf(streams.Errors, "steward: every check passed, and the push of %s to origin's %s failed: %v: "+
			"%s\n", shortCommit(head), branch, pushError, strings.TrimSpace(string(output)))
		return 1
	}
	fmt.Fprintf(streams.Errors, "steward: pushed %s to origin's %s\n", shortCommit(head), branch)
	address, openError := submitOpen(worktree, branch, title, submitBody(head, verdicts))
	if openError != nil {
		fmt.Fprintf(streams.Errors, "steward: %s is pushed to origin's %s, and its pull request didn't open: %v\n",
			shortCommit(head), branch, openError)
		return 1
	}
	line, refusal := submitProof(submitProofReaderAt(os.Getenv(submitProofReaderVariable)), address, head)
	fmt.Fprintf(streams.Output, "submit: %s\n", line)
	fmt.Fprintln(streams.Output, address)
	if refusal != "" {
		fmt.Fprintf(streams.Errors, "steward: %s\n", refusal)
		return 1
	}
	return 0
}

// submitFetch runs submitFetchArguments at worktree in environment, and returns git's words when it fails.
func submitFetch(worktree string, environment []string) error {
	fetching := exec.Command("git", submitFetchArguments...)
	fetching.Dir, fetching.Env = worktree, environment
	if output, fetchError := fetching.CombinedOutput(); fetchError != nil {
		return fmt.Errorf("%w: %s", fetchError, strings.TrimSpace(string(output)))
	}
	return nil
}

// submitDirtyPaths are the paths of worktree that hold a change, staged or not, or that the head doesn't track and git
// doesn't ignore, as `git status --porcelain` names them, and any submodule whose pin is staged. The status leaves
// submodules out, since most worktrees link TypeScript to another checkout and git's status refuses a submodule that
// is a link; the staged pins are read apart, from the index alone, which never reads a submodule's checkout.
func submitDirtyPaths(worktree string) ([]string, error) {
	reading := exec.Command("git", "status", "--porcelain", "-z", "--untracked-files=all", "--ignore-submodules=all")
	reading.Dir = worktree
	var readingErrors bytes.Buffer
	reading.Stderr = &readingErrors
	output, statusError := reading.Output()
	if statusError != nil {
		return nil, fmt.Errorf("reading the worktree's status: %w: %s", statusError,
			strings.TrimSpace(readingErrors.String()))
	}
	dirty := []string{}
	entries := strings.Split(strings.TrimRight(string(output), "\x00"), "\x00")
	for index := 0; index < len(entries); index++ {
		entry := entries[index]
		if len(entry) < 4 {
			continue
		}
		dirty = append(dirty, entry[3:])
		// A rename or a copy names its source in the entry after its own, which is no change of its own to name.
		if entry[0] == 'R' || entry[0] == 'C' {
			index++
		}
	}
	staged, stagedError := gitOutput(worktree, "diff-index", "--cached", "--name-only", "HEAD")
	if stagedError != nil {
		return nil, fmt.Errorf("reading the worktree's staged changes: %w", stagedError)
	}
	for _, stagedPath := range strings.Fields(staged) {
		if !slices.Contains(dirty, stagedPath) {
			dirty = append(dirty, stagedPath)
		}
	}
	return dirty, nil
}

// submitCheck is one check submit runs: what its verdict line names it, and its run, which returns its exit code and
// anything its verdict says beside it, empty when there is nothing.
type submitCheck struct {
	said string
	run  func() (int, string)
}

// submitChecks runs the checks on head, at worktree, its pull request titled title for task and changed the files it
// touches, cheapest first, and stops at the first that fails, so a refusal a check says in seconds is never kept
// waiting on the ones after it. It returns each check's verdict, `<what it checks>: passed in <seconds>`, `failed
// (exit <code>) in <seconds>, in its words above` or, after a failure, `not run`, and what failed, empty when nothing
// did.
func submitChecks(worktree string, head string, task string, title string, changed []string) ([]string, string) {
	checks := []submitCheck{
		{submitPreflightSaid, func() (int, string) {
			return integrateJobPreflightOnly(integrateJobOptions{PreflightOnly: true, PullRequestHead: head,
				Task: task, Title: title}), ""
		}},
		{submitCohereSaid, func() (int, string) {
			return submitCohere(worktree, head, changed)
		}},
		{submitTestsSaid, func() (int, string) {
			return submitTests(worktree, head)
		}},
	}
	verdicts := []string{}
	failed := ""
	for _, check := range checks {
		if failed != "" {
			verdicts = append(verdicts, check.said+": not run")
			continue
		}
		started := time.Now()
		code, note := check.run()
		streams.Show(streams.Output)
		streams.Show(streams.Errors)
		verdict := check.said + ": passed in " + submitSeconds(time.Since(started))
		if code != 0 {
			verdict = fmt.Sprintf("%s: failed (exit %d) in %s, in its words above", check.said, code,
				submitSeconds(time.Since(started)))
			failed = check.said
		}
		if note != "" {
			verdict += ", " + note
		}
		verdicts = append(verdicts, verdict)
	}
	return verdicts, failed
}

// submitSeconds is a check's time as its verdict line says it, to the tenth of a second.
func submitSeconds(took time.Duration) string {
	return took.Round(100 * time.Millisecond).String()
}

// submitCohere runs cohere --no-fix on what of changed it checks (submitCohereTargets), on the head, through a pool
// token, and returns its exit code and its note: what it left to the job, or that nothing of the change was for it.
// cohere is the one gateCohereVariable names, else built at the worktree's tree. A run narrowed to some files says the
// narrowing among its gaps, so it refuses on a finding, a type error, an error or a failed verdict, never a gap.
func submitCohere(worktree string, head string, changed []string) (int, string) {
	files, swift, targetsError := submitCohereTargets(worktree, changed)
	if targetsError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", targetsError)
		return 1, "its settings file couldn't be read in steward: " + targetsError.Error()
	}
	note := ""
	if len(swift) > 0 {
		note = "its Swift files left to the job: " + strings.Join(swift, ", ")
	}
	if len(files) == 0 {
		return 0, strings.TrimPrefix(note+", nothing else of the change is cohere's to check here", ", ")
	}
	code := withToken("submit", "submit's cohere on "+shortCommit(head), func(environment []string) int {
		binary := os.Getenv(gateCohereVariable)
		if binary == "" {
			directory, temporaryDirectoryError := os.MkdirTemp("", "steward-submit-")
			if temporaryDirectoryError != nil {
				fmt.Fprintf(streams.Errors, "steward: making a place to build cohere: %v\n", temporaryDirectoryError)
				return 1
			}
			// Ignored: a temporary directory left behind costs a binary's worth of disk, and the verdict is decided.
			defer os.RemoveAll(directory)
			binary = filepath.Join(directory, "cohere")
			building := exec.Command("go", goShareArguments(environment,
				[]string{"build", "-o", binary, cohereSource})...)
			building.Dir, building.Env = worktree, gateEnvironment(environment)
			building.Stdout, building.Stderr = streams.Errors, streams.Errors
			if buildError := building.Run(); buildError != nil {
				fmt.Fprintf(streams.Errors, "steward: cohere did not build at the head: %v\n", buildError)
				return 1
			}
		}
		var output bytes.Buffer
		checking := exec.Command(binary, append(slices.Clone(gateCohereArguments), files...)...)
		checking.Dir, checking.Env = worktree, withCohereSource(gateEnvironment(environment), worktree)
		checking.Stdout, checking.Stderr = &output, streams.Errors
		runError := checking.Run()
		problems := cohereProblemsJudging(output.Bytes(), false)
		if runError != nil && len(problems) == 0 {
			problems = append(problems, fmt.Sprintf("cohere exited with %v and its records name no reason", runError))
		}
		if len(problems) > 0 {
			fmt.Fprintf(streams.Errors, "steward: cohere on what the change touches (%s) did not read 0:\n",
				strings.Join(files, ", "))
			for _, problem := range problems {
				fmt.Fprintf(streams.Errors, "  %s\n", problem)
			}
			return 1
		}
		fmt.Fprintf(streams.Errors, "steward: cohere on what the change touches (%s) reads 0\n",
			strings.Join(files, ", "))
		return 0
	})
	return code, note
}

// submitTests runs go test of the module's packages but those it leaves to the job (submitTested), in submit's kept
// tree checked out at head from worktree's repository (holdSubmitTree), through a pool token, as the fast tier runs
// them, and returns its exit code and its note, what it left to the job; or the command submitTestsVariable names in
// their place, run in the same tree. go is handed the tree as its `PWD`, which every test that asks for its directory
// reads and Go keys it on, since a command handed an environment keeps the caller's `PWD` and every author's differs.
func submitTests(worktree string, head string) (int, string) {
	tree, held, holdError := holdSubmitTree(worktree, head)
	if holdError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", holdError)
		return 1, ""
	}
	defer held.release()
	if standIn := os.Getenv(submitTestsVariable); standIn != "" {
		return runAttached(nil, tree, append(os.Environ(), "PWD="+tree), standIn, nil), ""
	}
	// Its tests run in lanes (lanes.go), so a token they borrowed goes back between two batches to anyone who
	// waits: a commit gate waited 392 s behind one go test of every package holding three tokens (#q4a1a3z).
	token, takeCode := takeSteppedToken("submit", "submit's tests at "+shortCommit(head), false)
	if token == nil {
		return takeCode, ""
	}
	listing := append(withoutVcsStamping(token.ownShare()), "PWD="+tree)
	packages, listError := modulePackagesIn(tree, listing, []string{"./..."})
	if listError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", listError)
		token.release(1)
		return 1, ""
	}
	tested, left := submitTested(slices.Sorted(maps.Keys(packages)))
	fmt.Fprintf(streams.Errors, "steward: submit tests %d packages, Go's cache replaying what nothing they read "+
		"moved, and leaves %d to the job\n", len(tested), len(left))
	code := testInLanes(token, tested, func(environment []string, batch []string, output io.Writer,
		errorsOutput io.Writer) int {
		base := append(withoutVcsStamping(environment), "PWD="+tree)
		return runCaptured(tree, submitTestsEnvironment(base), "go", goShareArguments(base,
			fastTierArguments(nil, batch)), output, errorsOutput)
	})
	token.release(code)
	return code, "left to the job: " + strings.Join(left, ", ")
}

// submitBody is the pull request's body: what opened it, the head its checks read, and each check's verdict, so its
// reviewer reads what was checked.
func submitBody(head string, verdicts []string) string {
	return "Opened by `steward submit`, which ran each check below on " + shortCommit(head) + " and pushed it " +
		"only once every one passed.\n\n- " + strings.Join(verdicts, "\n- ") + "\n"
}

// submitOpen opens the pull request of branch onto submitBase with gh, titled title with body, from worktree, and
// returns its address, the last line gh printed, or gh's own words when it couldn't.
func submitOpen(worktree string, branch string, title string, body string) (string, error) {
	opening := exec.Command("gh", "pr", "create", "--repo", submitRepository, "--base", submitBase, "--head", branch,
		"--title", title, "--body", body)
	opening.Dir = worktree
	var openingErrors bytes.Buffer
	opening.Stderr = &openingErrors
	output, openError := opening.Output()
	if openError != nil {
		return "", fmt.Errorf("gh pr create: %w: %s", openError, strings.TrimSpace(openingErrors.String()))
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	address := strings.TrimSpace(lines[len(lines)-1])
	if address == "" {
		return "", errors.New("gh pr create said no address")
	}
	return address, nil
}
