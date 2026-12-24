package main

import (
	"bytes"
	"errors"
	"fmt"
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
// merge queue, and each queue cycle is judged on Shackler in 10 to 40 minutes, so a red submit could have said costs a
// whole cycle. Its job is to refuse what would waste one. What reads git answers here in seconds, and everything heavy
// runs on a box Loom chooses, never in line for this machine (submit_box.go, #zg9frgh). It runs from the author's own
// worktree, the pull request's head being its `HEAD`:
//
//  1. Clean: a worktree with a change, staged or not, or a file git doesn't ignore and the head doesn't track, is
//     refused naming its paths (submitDirtyPaths). A pull request carries commits, never the working tree.
//  2. Fetch: what the preflight merges onto, origin's main and the queue's merge groups (submitFetchArguments), and a
//     fetch git refuses is refused in git's words. Then the branch is read on origin, and one origin already has is
//     refused naming it, before any check runs, since a push never overwrites one.
//  3. Quick checks, here: the merge onto the queue, the title, subjects and task, the commit messages and the Swift
//     guard (preflightOnlyQuick). The first refusal exits 1, so a bad subject answers in seconds with nothing asked.
//  4. The box: one job at that merge runs go vet, the module sums, cohere, the documentation check, every test and
//     every planted cache case. The first submit of a head asks for it, says its id and exits submitNotYet with nothing
//     pushed. The job's ending lands on the task, and the same line run again reads it: still running exits
//     submitNotYet, red exits 1 with the box's words, and green goes on. Where Loom can't take the job, submit says so
//     and runs its checks here, in the pool: the whole preflight, then cohere on what the change touches
//     (submitChecks), and no test. A Mac is asked beside the box for the tests of the packages the change touches, and
//     its red refuses as the box's does; one that never came is said and holds nothing (submit_mac.go).
//  5. Green: the head is pushed to the branch on origin, never forced, and the pull request opened onto main with gh,
//     its body each check's line, the main the box tested and what no box could check, so its reviewer reads what was
//     checked and what wasn't. Its address is the last line said. With --dry-run it says what it would ask or open, and
//     asks, pushes and opens nothing.
//  6. Proof: the proof Loom keeps for the pull request at its head is read and said on a line before the address
//     (submit_proof.go), and only a Red naming a failing package refuses, exit 1, the pull request open and its
//     address said, since queueing it would spend a queue cycle on a test already known to fail.

// submitNotYet is the exit of a submit whose checks are asked for or running on a box: nothing failed, and no pull
// request is open.
const submitNotYet = 3

// submitRepository is the repository a pull request opens on, and submitBase the branch it opens onto.
const (
	submitRepository = "system-inc/cohere"
	submitBase       = "main"
)

// submitFetchArguments are the fetch of what the preflight merges onto (preflightOnlyOntoRefs), pruned so a group the
// queue dropped isn't kept as a base. It is the one network read besides the push and gh. It never recurses into a
// submodule: most of our worktrees link TypeScript to another checkout, which git refuses to fetch into
// ("expected submodule path 'TypeScript' not to be a symbolic link", submit's first run on its own head), and the
// preflight copies each submodule's pin from this repository's own checkout of it, never from a fetch. The queue's
// groups are taken as GitHub holds them, forced: GitHub writes a pull request's group again when it is queued again,
// and git refuses that rewrite of a group already fetched, which stopped every hand's submit at once.
var submitFetchArguments = []string{"fetch", "--no-recurse-submodules", "--prune", "origin", "main",
	"+refs/heads/gh-readonly-queue/*:refs/remotes/origin/gh-readonly-queue/*"}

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

// submitCohereSaid names the cohere check on its verdict line: it reads the head's packages and files the change
// touches, which the author's warm cache answers in seconds, and the integrate job's own cohere reads the whole merge.
const submitCohereSaid = "cohere on the packages and files the change touches, on the head; the job checks the " +
	"whole merge"

// submitPreflightSaid names the preflight on its verdict line by what it checks.
const submitPreflightSaid = "the preflight: the merge onto the queue, the title, subjects and task, the commit " +
	"messages, module sums, go vet and the documentation"

// submitQuickSaid names the quick checks on their verdict line, when the rest run on a box.
const submitQuickSaid = "the merge onto the queue, the title, subjects and task, and the commit messages"

// submitNoTestsSaid is said once the checks pass here, on a line of its own and in the pull request's body: they run no
// test, and this says where they run and where their first verdict appears, so nothing it says reads as a green test.
const submitNoTestsSaid = "no test has run yet: every test runs in CI on a box, and Loom's proof of the pull " +
	"request is where the first test verdict appears"

// submitOptions are what submit is told: the task the pull request finishes, its title, the branch it is pushed to,
// empty for the one submitBranch makes of the title, and whether it is a dry run, pushing and opening nothing.
type submitOptions struct {
	Task   string
	Title  string
	Branch string
	DryRun bool
	// Again asks a box again for a head whose job was red with main where it was.
	Again bool
}

// submitAgainFlag is Again's.
const submitAgainFlag = "--again"

// submitValues are the options submit takes a value for.
var submitValues = []string{"task", "title", "branch"}

// parseSubmitOptions reads `--task <id>`, `--title <title>` and `--branch <name>`, each also as `--name=value`, the
// task and the title required, `--dry-run` and submitAgainFlag.
func parseSubmitOptions(arguments []string) (submitOptions, error) {
	options := submitOptions{}
	for index := 0; index < len(arguments); index++ {
		if arguments[index] == "--dry-run" {
			options.DryRun = true
			continue
		}
		if arguments[index] == submitAgainFlag {
			options.Again = true
			continue
		}
		name, value, joined := strings.Cut(strings.TrimPrefix(arguments[index], "--"), "=")
		if !strings.HasPrefix(arguments[index], "--") || !slices.Contains(submitValues, name) {
			return submitOptions{}, fmt.Errorf("submit takes --task <id>, --title <the pull request's title>, "+
				"--branch <name>, --again and --dry-run, and %q is none of them", arguments[index])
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

// submit has the worktree's head checked and, only when every check passes, pushes it and opens its pull request,
// returning its exit code: 2 for a command line it refused, submitNotYet while a box runs the checks, 1 for a refusal,
// a check that failed, or a pull request opened whose proof is red at its head naming a failing package, and 0 once the
// pull request is open, or a dry run found nothing against it.
func submit(arguments []string) int {
	if len(arguments) > 0 && arguments[0] == submitOnBoxFlag {
		return submitOnBox(arguments[1:])
	}
	if len(arguments) > 0 && arguments[0] == submitOnMacFlag {
		return submitOnMac(arguments[1:])
	}
	// The worktree submitted from is in use (markStewardActive), so it isn't retired as idle.
	markStewardActive()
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
			"pull request carries commits, never the working tree, and cohere's check reads the working tree, so a "+
			"file left out of the commit would pass here and fail the job: commit, ignore or set aside %s\n",
			strings.Join(dirty, ", "))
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
	body, code := submitChecked(worktree, head, options, title, changed)
	if body == "" {
		return code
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
	address, openError := submitOpen(worktree, branch, title, body)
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

// submitChecked has head checked and returns its pull request's body, or an empty one and the exit code when no pull
// request may open now. The checks run on a box when submitProofReaderVariable names the checkout Loom is asked through
// and Loom takes them, and here otherwise.
func submitChecked(worktree string, head string, options submitOptions, title string, changed []string) (string, int) {
	if checkout := strings.TrimSpace(os.Getenv(submitProofReaderVariable)); checkout != "" {
		body, code, isDecided := submitCheckedOnBox(submitLoom{checkout: checkout}, worktree, head, options, title,
			changed)
		if isDecided {
			return body, code
		}
	}
	return submitCheckedHere(worktree, head, options.Task, title, changed)
}

// submitCheckedOnBox runs the quick checks here and has a box run the rest (submitBox). It returns what submitChecked
// does, and false when Loom can't take them.
func submitCheckedOnBox(loom submitLoom, worktree string, head string, options submitOptions, title string,
	changed []string,
) (string, int, bool) {
	started := time.Now()
	merged, _, unchecked, code := preflightOnlyQuick(worktree, integrateJobOptions{PreflightOnly: true,
		PullRequestHead: head, Task: options.Task, Title: title})
	if code != 0 {
		fmt.Fprintf(streams.Errors, "steward: %s failed, in its words above, so nothing was asked of a box, nothing "+
			"was pushed and no pull request opened\n", submitQuickSaid)
		return "", code, true
	}
	quick := submitQuickSaid + ": passed in " + submitSeconds(time.Since(started))
	if unchecked != "" {
		quick += ", unchecked here: " + unchecked
	}
	fmt.Fprintf(streams.Output, "submit: %s\n", quick)
	macPackages, macError := submitMacPackages(worktree, changed)
	opensGates, gatesError := submitOpensGates(worktree, merged.onto, head)
	kept, keptError := submitBoxRecords()
	if readError := errors.Join(macError, gatesError, keptError); readError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", readError)
		return "", 1, true
	}
	streams.Show(streams.Output)
	streams.Show(streams.Errors)
	answer, answerError := submitBox(loom, kept, submitBoxAsk{merged: merged, task: options.Task,
		opensGates: opensGates, macPackages: macPackages, again: options.Again, askNone: options.DryRun})
	if answerError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", answerError)
		return "", 1, true
	}
	if answer.isRed() {
		submitSayRed(answer, head)
		return "", 1, true
	}
	switch answer.state {
	case submitBoxAsked:
		if answer.job == "" {
			fmt.Fprintf(streams.Output, "submit: a dry run, so nothing asked: it would have a box check %s merged "+
				"with main at %s, and a Mac run the tests of %d packages: %s\n", shortCommit(head),
				shortCommit(answer.onto), len(macPackages), strings.Join(macPackages, ", "))
			return "", 0, true
		}
		fmt.Fprintf(streams.Output, "submit: %s runs every other check on a box, over %s merged with main at %s. Its "+
			"ending lands on #%s: run this same line again then, and it opens the pull request or says what failed%s\n"+
			"submit: %s\n", answer.job, shortCommit(head), shortCommit(answer.onto), options.Task,
			submitRedsSaid(answer.reds), submitMacAsked(answer.mac.submitMacRecord))
		return "", submitNotYet, true
	case submitBoxRunning:
		fmt.Fprintf(streams.Output, "submit: %s is still checking %s: run this same line again when it ends\n",
			answer.job, shortCommit(head))
		return "", submitNotYet, true
	case submitBoxUnavailable:
		fmt.Fprintf(streams.Errors, "steward: no box ran the checks, so they run here: %s\n", answer.why)
		return "", 0, false
	case submitBoxRed, submitBoxGreen:
	}
	if answer.mac.state == submitBoxRunning {
		fmt.Fprintf(streams.Output, "submit: %s passed every check of %s on a box, and %s is still running its "+
			"tests on a Mac: run this same line again when it ends\n", answer.job, shortCommit(head), answer.mac.Job)
		return "", submitNotYet, true
	}
	left, leftError := submitLeftToTheJob(worktree, changed, answer.mac.state == submitBoxGreen)
	if leftError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", leftError)
		return "", 1, true
	}
	for _, said := range slices.Concat(answer.said, submitMacLines(answer.mac)) {
		fmt.Fprintf(streams.Output, "submit: %s\n", said)
	}
	for _, each := range left {
		fmt.Fprintf(streams.Output, "submit: left to the integrate job, %s\n", each)
	}
	return submitBoxBody(merged, answer, quick, left), 0, true
}

// submitSayRed says what the box, the Mac or both failed head on, each in its own words, and how to ask again.
func submitSayRed(answer submitBoxAnswer, head string) {
	for _, red := range []struct {
		state submitBoxState
		job   string
		where string
		said  []string
	}{
		{answer.state, answer.job, "a box", answer.said},
		{answer.mac.state, answer.mac.Job, "a Mac", answer.mac.said},
	} {
		if red.state == submitBoxRed {
			fmt.Fprintf(streams.Errors, "%s\nsteward: %s failed on %s, in its words above. Its whole log: ahra loom "+
				"job %s --log\n", strings.Join(red.said, "\n"), red.job, red.where, red.job)
		}
	}
	fmt.Fprintf(streams.Errors, "steward: %s merged with main at %s failed, so nothing was pushed and no pull request "+
		"opened%s. If the red isn't this change's, a flake or main's own, this same line asks again once main has "+
		"moved, and with %s now\n", shortCommit(head), shortCommit(answer.onto), submitRedsSaid(answer.reds),
		submitAgainFlag)
}

// submitRedsSaid names the jobs that were red on a head before the one spoken of, and is empty when none was.
func submitRedsSaid(reds []string) string {
	if len(reds) == 0 {
		return ""
	}
	return ". This head was red before, on " + strings.Join(reds, ", ")
}

// submitBoxBody is the body of a pull request a box checked: the main it was tested on, and the one it opens on when
// main has moved, each check's verdict, and what was left to the integrate job.
func submitBoxBody(merged preflightOnlyMerged, answer submitBoxAnswer, quick string, left []string) string {
	body := "Opened by `steward submit`. " + answer.job + " ran the checks below on a box, over " +
		shortCommit(merged.head) + " merged with main at " + shortCommit(answer.onto)
	if answer.onto != merged.onto {
		body += ". Main has moved to " + shortCommit(merged.onto) + " since, which it still merges onto and which " +
			"no box has tested it with"
	}
	body += submitRedsSaid(answer.reds) + ".\n\n- " + quick + "\n- " +
		strings.Join(slices.Concat(answer.said, submitMacLines(answer.mac)), "\n- ") + "\n"
	for _, each := range left {
		body += "- left to the integrate job, " + each + "\n"
	}
	return body
}

// submitCheckedHere runs submitChecks on this machine and returns what submitChecked does.
func submitCheckedHere(worktree string, head string, task string, title string, changed []string) (string, int) {
	started := time.Now()
	verdicts, failed := submitChecks(worktree, head, task, title, changed)
	for _, verdict := range verdicts {
		fmt.Fprintf(streams.Output, "submit: %s\n", verdict)
	}
	fmt.Fprintf(streams.Output, "submit: the checks took %s\n", submitSeconds(time.Since(started)))
	if failed != "" {
		fmt.Fprintf(streams.Errors, "steward: %s failed, in its words above, and no check after it ran, so "+
			"nothing was pushed and no pull request opened\n", failed)
		return "", 1
	}
	fmt.Fprintf(streams.Output, "submit: %s\n", submitNoTestsSaid)
	return submitBody(head, verdicts), 0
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

// submitChecks runs the checks a box didn't (submitCheckedOnBox) on head, at worktree, its pull request titled title
// for task and changed the files it touches, cheapest first, and stops at the first that fails, so a refusal a check
// says in seconds is never kept waiting on the ones after it. It returns each check's verdict, `<what it checks>:
// passed in <seconds>`, `failed (exit <code>) in <seconds>, in its words above` or, after a failure, `not run`, and
// what failed, empty when nothing did.
func submitChecks(worktree string, head string, task string, title string, changed []string) ([]string, string) {
	checks := []submitCheck{
		{submitPreflightSaid, func() (int, string) {
			return integrateJobPreflightOnly(integrateJobOptions{PreflightOnly: true, PullRequestHead: head,
				Task: task, Title: title}), ""
		}},
		{submitCohereSaid, func() (int, string) {
			return submitCohere(worktree, head, changed)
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

// submitBody is the pull request's body: what opened it, the head its checks read, each check's verdict, and that no
// test has run yet, so its reviewer reads what was checked and what wasn't.
func submitBody(head string, verdicts []string) string {
	return "Opened by `steward submit`, which ran each check below on " + shortCommit(head) + " and pushed it " +
		"only once every one passed.\n\n- " + strings.Join(verdicts, "\n- ") + "\n- " + submitNoTestsSaid + "\n"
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
