package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// cohere-dev submit: the one way a cohere pull request opens (#xg8w9hk). Every change reaches main through GitHub's
// merge queue, and each queue cycle is judged on Shackler in 10 to 40 minutes, so a red a few seconds here could have
// said costs a whole cycle. It runs from the author's own worktree, the pull request's head being its `HEAD`:
//
//  1. Clean: a worktree with a change, staged or not, or a file git doesn't ignore and the head doesn't track, is
//     refused naming its paths (submitDirtyPaths). A pull request carries commits, never the working tree, while
//     cohere's check and the fast tier read the working tree: a file left out of the commit would pass them here and
//     fail the job.
//  2. Fetch: what the preflight merges onto, origin's main and the queue's merge groups (submitFetchArguments), and a
//     fetch git refuses is refused in git's words. Then the branch is read on origin, and one origin already has is
//     refused naming it, before any check runs, since a push never overwrites one.
//  3. Checks: every one, each run whatever the one before it said, each said on a line of its own, and any that failed
//     exits 1 with nothing pushed (submitChecks): the preflight on the merge it makes onto the queue
//     (integrateJobPreflightOnly), cohere on the head (checkCohere) and the fast tier (submitFastTier).
//  4. Green: the head the checks read is pushed to the branch on origin, never forced, and the pull request opened onto
//     main with gh, its body each check's line, so its reviewer reads what was checked. Its address is the last line
//     said. With --dry-run it says what it would push and open, and pushes and opens nothing.

// submitRepository is the repository a pull request opens on, and submitBase the branch it opens onto.
const (
	submitRepository = "system-inc/cohere"
	submitBase       = "main"
)

// submitFetchArguments are the fetch of what the preflight merges onto (preflightOnlyOntoRefs), pruned so a group the
// queue dropped isn't kept as a base. It is the one network read besides the push and gh. It never recurses into a
// submodule: most of the house's worktrees link TypeScript to another checkout, which git refuses to fetch into
// ("expected submodule path 'TypeScript' not to be a symbolic link", submit's first run on its own head), and the
// preflight lays each submodule's pin from this repository's own checkout of it, never from a fetch.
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

// submitFastTierVariable names a command run in place of the fast tier, for a test: it runs at the worktree's root in
// the pool token's environment, and its exit is the tier's. Unset, the fast tier runs (fastTest).
const submitFastTierVariable = "COHERE_DEV_SUBMIT_FAST_TIER"

// submitCohereSaid names the cohere check on its verdict line, in system_cohere's words: it reads the head's tree,
// which the author's warm cache answers in seconds, and the integrate job's own cohere reads the merge's.
const submitCohereSaid = "cohere on the head, not the merge; the job checks the merge"

// submitPreflightSaid names the preflight on its verdict line by what it checks.
const submitPreflightSaid = "the preflight: the merge onto the queue, the title, subjects and task, the commit " +
	"messages, module sums, go vet and the documentation"

// submitFastTierSaid names the fast tier on its verdict line.
const submitFastTierSaid = "the fast tier, as `cohere-dev test --fast` runs it"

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

// submit runs every quick check on the worktree's head and, only when every one passes, pushes it and opens its pull
// request, returning its exit code: 2 for a command line it refused, 1 for a refusal or a check that failed, and 0
// once the pull request is open, or a dry run's checks all passed.
func submit(arguments []string) int {
	options, parseError := parseSubmitOptions(arguments)
	if parseError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: %v\n", parseError)
		return 2
	}
	title := submitTitle(options.Title, options.Task)
	branch := options.Branch
	if branch == "" {
		branch = submitBranch(options.Title, options.Task)
	}
	if _, formatError := gitOutput("", "check-ref-format", "--branch", branch); formatError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: %q is no branch's name git takes, so nothing ran: name another with "+
			"--branch <name>\n", branch)
		return 2
	}
	// Every check runs niced, as every run through the pool is, so the author's typing never waits on it.
	level, nicenessError := niceness()
	if nicenessError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: %v\n", nicenessError)
		return 2
	}
	if lowerPriorityError := lowerPriority(level); lowerPriorityError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: lowering this run's priority: %v\n", lowerPriorityError)
		return 1
	}
	worktree, rootError := gitOutput("", "rev-parse", "--show-toplevel")
	if rootError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: submit runs from a cohere worktree: %v\n", rootError)
		return 1
	}
	// The preflight reads the repository it runs in, and its git grep reads only the directory it runs from, so every
	// check runs at the worktree's root, wherever in it submit was started.
	if changeError := os.Chdir(worktree); changeError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: moving to the worktree's root: %v\n", changeError)
		return 1
	}
	dirty, dirtyError := submitDirtyPaths(worktree)
	if dirtyError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: %v\n", dirtyError)
		return 1
	}
	if len(dirty) > 0 {
		fmt.Fprintf(streams.Errors, "cohere-dev: submit refuses a worktree whose files aren't its head's, since a "+
			"pull request carries commits, never the working tree, and cohere's check and the fast tier read the "+
			"working tree, so a file left out of the commit would pass here and fail the job: commit, ignore or set "+
			"aside %s\n", strings.Join(dirty, ", "))
		return 1
	}
	head, headError := gitOutput(worktree, "rev-parse", "--verify", "HEAD^{commit}")
	if headError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: reading the worktree's head: %v\n", headError)
		return 1
	}
	fmt.Fprintf(streams.Errors, "cohere-dev: submit fetches what the preflight merges onto: git %s\n",
		strings.Join(submitFetchArguments, " "))
	streams.Show(streams.Errors)
	if fetchError := submitFetch(worktree, os.Environ()); fetchError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: the fetch failed, so no check ran: %v\n", fetchError)
		return 1
	}
	held, heldError := gitOutput(worktree, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if heldError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: reading whether origin has %s: %v\n", branch, heldError)
		return 1
	}
	if held != "" {
		fmt.Fprintf(streams.Errors, "cohere-dev: origin already has the branch %s, at %s, and submit never "+
			"overwrites one, so no check ran: name another with --branch <name>\n", branch,
			shortCommit(strings.Fields(held)[0]))
		return 1
	}
	verdicts, failed := submitChecks(worktree, head, options.Task, title)
	for _, verdict := range verdicts {
		fmt.Fprintf(streams.Output, "submit: %s\n", verdict)
	}
	if failed > 0 {
		fmt.Fprintf(streams.Errors, "cohere-dev: %d of %d checks failed, each in its words above, so nothing was "+
			"pushed and no pull request opened\n", failed, len(verdicts))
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
		fmt.Fprintf(streams.Errors, "cohere-dev: every check passed, and the push of %s to origin's %s failed: %v: "+
			"%s\n", shortCommit(head), branch, pushError, strings.TrimSpace(string(output)))
		return 1
	}
	fmt.Fprintf(streams.Errors, "cohere-dev: pushed %s to origin's %s\n", shortCommit(head), branch)
	address, openError := submitOpen(worktree, branch, title, submitBody(head, verdicts))
	if openError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: %s is pushed to origin's %s, and its pull request didn't open: %v\n",
			shortCommit(head), branch, openError)
		return 1
	}
	fmt.Fprintln(streams.Output, address)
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

// submitChecks runs every check on head, at worktree, its pull request titled title for task, each whatever the one
// before it said, so one run says every failure. It returns each check's verdict, `<what it checks>: passed` or
// `failed (exit <code>), in its words above`, and how many failed.
func submitChecks(worktree string, head string, task string, title string) ([]string, int) {
	checks := []submitCheck{
		{submitPreflightSaid, func() (int, string) {
			return integrateJobPreflightOnly(integrateJobOptions{PreflightOnly: true, PullRequestHead: head,
				Task: task, Title: title}), ""
		}},
		{submitCohereSaid, func() (int, string) {
			ran := false
			code := withToken("submit's cohere on the head "+shortCommit(head), func(environment []string) int {
				checkCode, checked, _ := checkCohere(worktree, gateCohereArguments,
					func() []string { return gateEnvironment(environment) },
					func() []string { return gateEnvironment(environment) }, nil)
				ran = checked
				return checkCode
			})
			if code == 0 && !ran {
				return 0, "not run, since the worktree holds no " + cohereSource
			}
			return code, ""
		}},
		{submitFastTierSaid, func() (int, string) {
			return withToken("submit's fast tier at "+shortCommit(head), func(environment []string) int {
				return submitFastTier(worktree, environment)
			}), ""
		}},
	}
	verdicts := []string{}
	failed := 0
	for _, check := range checks {
		code, note := check.run()
		streams.Show(streams.Output)
		streams.Show(streams.Errors)
		verdict := check.said + ": passed"
		if code != 0 {
			verdict = fmt.Sprintf("%s: failed (exit %d), in its words above", check.said, code)
			failed++
		}
		if note != "" {
			verdict += ", " + note
		}
		verdicts = append(verdicts, verdict)
	}
	return verdicts, failed
}

// submitFastTier runs the fast tier at worktree, as `cohere-dev test --fast` runs it there, in environment, the pool
// token's, or the command submitFastTierVariable names in its place, and returns its exit code.
func submitFastTier(worktree string, environment []string) int {
	base := withoutVcsStamping(environment)
	if standIn := os.Getenv(submitFastTierVariable); standIn != "" {
		return runAttached(nil, worktree, base, standIn, nil)
	}
	return fastTest(worktree, base, withEveryVetCheck(nil), nil)
}

// submitBody is the pull request's body: what opened it, the head its checks read, and each check's verdict, so its
// reviewer reads what was checked.
func submitBody(head string, verdicts []string) string {
	return "Opened by `cohere-dev submit`, which ran each check below on " + shortCommit(head) + " and pushed it " +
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
