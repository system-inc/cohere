package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// cohere-dev integrate-job --preflight-only: the integrate job's preflight, run where a pull request is queued from
// before it is queued (#tr0fb8a). Main's integrate job on Shackler refuses a merge's preflight in a tenth of a second,
// but only once GitHub's queue has given it a slot and Loom a box, and from Nov 26 on each of these cost a queue cycle:
// subjects over 72 (J-tsygh28), the landing's message (J-xpk5e6m), the Swift guard (J-698244y), a renamed variable the
// judge sets (J-4ph6afk), an area that names no folder (#13), a title holding `=` (J-crpmm9v), and two merges that
// didn't type-check (#150, #151). Each was knowable here in seconds. It runs in the repository the head was fetched
// into:
//
//  1. Merge: a merge shaped as a merge group's, the head onto --onto, or else onto the newest by committer date of
//     origin/main and the queue's merge groups as this repository last fetched them (preflightOnlyOntoRefs), by `git
//     merge-tree --write-tree` and `git commit-tree`, so only objects are written and no checkout or ref moves, its
//     message a merge group's, which pullRequestTitle reads the title from as the job does. One that conflicts is
//     refused naming its paths. That base is GitHub's only when the fetch is fresh and names every entry queued ahead:
//     the queue builds each group on the one before it, and an entry that lands or joins after the fetch is one this
//     merge doesn't hold, so the clean line says the base's commit, which ref it was and how long ago it was fetched.
//     The fetch before it is `git fetch --prune origin main
//     'refs/heads/gh-readonly-queue/*:refs/remotes/origin/gh-readonly-queue/*'`, pruned so a group the queue dropped
//     isn't kept as a base.
//  2. Preflight: the job's own checks through its own functions: the title (pullRequestTitle), main holding the head,
//     the commits' subjects, their task, the landing's subject and the gitlinks (integrateJobPreflight), and the Swift
//     guard as far as this machine can see it (preflightOnlySwift).
//  3. Variables: what main's integrate job hands the candidate's tests, read from main's tree and said, and a rename of
//     one of them refused (renamedJudgeVariable).
//  4. Type-check: go vet of the merge's tree exported to a scratch directory, the packages the merge changes and their
//     importers, through a pool token, as the job's checks vet it (preflightOnlyTypeCheck). Nothing is built.
//  5. Documentation: the job's documentation check (checkDocumentation) on the merge's tree, through a pool token,
//     replayed when a pass the preflight recorded read the same inputs, as the job's replays (documentationKeyAt), and
//     else run in the merge's tree laid as a worktree at one path under the user cache, so Go's test cache stays warm
//     from one preflight to the next (preflightOnlyDocumentation). Reorg C's merge spent 40 minutes on Shackler to
//     learn its rules.json was stale.
//
// It reads no network: the head and main must already be here, and go vet and the documentation check run with the
// proxy and the checksum database off. Each refusal is said as the job says it, `cohere-dev: <refusal>`, and the
// first exits 1; clean, its last line is `preflight clean onto <commit> (<ref>, fetched <age> ago), <the landing's
// subject>, <seconds>, documentation <checked or replayed> in <seconds>`, and what this machine couldn't check after
// it.

// preflightOnlyOntoRefs are what the merge goes onto when no --onto names it, the newest of them by committer date:
// main's tip, or a merge group GitHub's queue made on top of it, each as this repository last fetched it. Main is
// among them so a group that has since landed, whose committer date main's tip matches or passes, is never preferred.
var preflightOnlyOntoRefs = []string{"refs/remotes/origin/main", "refs/remotes/origin/gh-readonly-queue/main/"}

// preflightOnlyVetBound is how long the type-check's go vet may run before it is stopped and the preflight refused, so
// a vet that hangs costs minutes and never holds the pool's token for good.
const preflightOnlyVetBound = 10 * time.Minute

// preflightOnlyBranch is the branch the merge's subject names. A merge group's names the pull request's own, which a
// head fetched by its sha doesn't carry, and pullRequestTitle reads only the subject's shape and its number, which is
// --pull-request's, or 0 when none is named.
const preflightOnlyBranch = "local/preflight-only"

// preflightOnlyIdentity is who makes the merge, as GitHub makes a merge group's, set for that one git: a machine with
// no identity of its own still makes it, and the merge, an object no ref holds, names no one's account.
var preflightOnlyIdentity = []string{"GIT_AUTHOR_NAME=cohere-dev preflight",
	"GIT_AUTHOR_EMAIL=preflight@cohere-dev.invalid", "GIT_COMMITTER_NAME=cohere-dev preflight",
	"GIT_COMMITTER_EMAIL=preflight@cohere-dev.invalid"}

// preflightOnlyMerged is the merge the preflight judges: onto, main's commit, its first parent, and ontoSaid, where it
// came from, the ref and its fetch's age (preflightOnlyFetched) or --onto; head, the pull request's, its second; and
// merge itself.
type preflightOnlyMerged struct {
	onto     string
	ontoSaid string
	head     string
	merge    string
}

// integrateJobPreflightOnly runs the preflight alone on the merge it makes in the working directory's repository, and
// returns its exit code: 0 when every check passes, 1 at the first refusal or a git it couldn't read with, and the
// pool's own when the type-check's token is refused.
func integrateJobPreflightOnly(options integrateJobOptions) int {
	started := time.Now()
	repository, directoryError := os.Getwd()
	if directoryError != nil {
		fmt.Fprintf(streams.Errors, "cohere-dev: reading the repository's directory: %v\n", directoryError)
		return 1
	}
	merged, refusal, mergeError := preflightOnlyMerge(repository, options)
	if code := preflightOnlyRefused(refusal, mergeError); code != 0 {
		return code
	}
	fmt.Fprintf(streams.Errors, "cohere-dev: preflight-only merged %s onto main at %s (%s) as %s, as a merge group "+
		"is made, in %s\n", shortCommit(merged.head), shortCommit(merged.onto), merged.ontoSaid,
		shortCommit(merged.merge), integrateJobSeconds(time.Since(started)))
	subject, unchecked, refusal, checkError := preflightOnlyChecks(repository, merged, options.Task)
	if code := preflightOnlyRefused(refusal, checkError); code != 0 {
		return code
	}
	handed, refusal, variablesError := renamedJudgeVariable(repository, merged)
	if variablesError == nil {
		said := "nothing"
		if len(handed) > 0 {
			said = strings.Join(handed, ", ")
		}
		fmt.Fprintf(streams.Errors, "cohere-dev: main's integrate job at %s hands the candidate's tests %s\n",
			shortCommit(merged.onto), said)
	}
	if code := preflightOnlyRefused(refusal, variablesError); code != 0 {
		return code
	}
	streams.Show(streams.Errors)
	code := withToken("integrate-job --preflight-only type-check of "+shortCommit(merged.merge),
		func(environment []string) int {
			said, typeRefusal, typeError := preflightOnlyTypeCheck(repository, merged, environment)
			if typeCode := preflightOnlyRefused(typeRefusal, typeError); typeCode != 0 {
				return typeCode
			}
			fmt.Fprintf(streams.Errors, "cohere-dev: preflight-only type-check: %s\n", said)
			return 0
		})
	if code != 0 {
		return code
	}
	streams.Show(streams.Errors)
	documentationSaid := ""
	code = withToken("integrate-job --preflight-only documentation check of "+shortCommit(merged.merge),
		func(environment []string) int {
			said, documentationRefusal, documentationError := preflightOnlyDocumentation(repository, merged,
				environment)
			if refusedCode := preflightOnlyRefused(documentationRefusal, documentationError); refusedCode != 0 {
				return refusedCode
			}
			fmt.Fprintf(streams.Errors, "cohere-dev: preflight-only documentation: %s\n", said)
			documentationSaid = said
			return 0
		})
	if code != 0 {
		return code
	}
	streams.Show(streams.Errors)
	// What this machine couldn't check rides on the clean line itself, so a caller reading only the last line or the
	// exit reads it too.
	if unchecked != "" {
		unchecked = "; unchecked here: " + unchecked
	}
	fmt.Fprintf(streams.Output, "preflight clean onto %s (%s), %s, %s, documentation %s%s\n", shortCommit(merged.onto),
		merged.ontoSaid, subject, integrateJobSeconds(time.Since(started)), documentationSaid, unchecked)
	return 0
}

// preflightOnlyRefused says refusal or failure, as the integrate job says each, and returns 1 when there was either.
func preflightOnlyRefused(refusal string, failure error) int {
	switch {
	case failure != nil:
		fmt.Fprintf(streams.Errors, "cohere-dev: %v\n", failure)
	case refusal != "":
		fmt.Fprintf(streams.Errors, "cohere-dev: %s\n", refusal)
	default:
		return 0
	}
	return 1
}

// preflightOnlyMerge makes in repository the merge a merge group is, of the pull request's head onto --onto or the
// newest of preflightOnlyOntoRefs, or says why it can't: a head or a base this repository doesn't hold, since the
// preflight reads no network, or a merge that conflicts, naming its paths. Its message is a merge group's, `Merge pull
// request #<number> from <branch>`, a blank line and the title.
func preflightOnlyMerge(repository string, options integrateJobOptions) (preflightOnlyMerged, string, error) {
	head, headError := gitOutput(repository, "rev-parse", "--verify", "--quiet", options.PullRequestHead+"^{commit}")
	if headError != nil || head == "" {
		return preflightOnlyMerged{}, fmt.Sprintf("the pull request's head %s isn't in this repository, and the "+
			"preflight reads no network: fetch it first (git fetch origin %s)", options.PullRequestHead,
			options.PullRequestHead), nil
	}
	ontoName, ontoSaid := options.Onto, "named by --onto"
	if ontoName == "" {
		// Ties go to main, by refname descending: a group that landed is main's tip, the same commit, and names no
		// entry ahead.
		newest, newestError := gitOutput(repository, slices.Concat([]string{"for-each-ref", "--sort=-refname",
			"--sort=-committerdate", "--count=1", "--format=%(refname)%09%(refname:short)"},
			preflightOnlyOntoRefs)...)
		if newestError != nil {
			return preflightOnlyMerged{}, "", newestError
		}
		full, short, found := strings.Cut(newest, "\t")
		if !found {
			return preflightOnlyMerged{}, "neither origin/main nor a merge group of GitHub's queue is fetched into " +
				"this repository, and the preflight reads no network: fetch them first (git fetch --prune origin " +
				"main 'refs/heads/gh-readonly-queue/*:refs/remotes/origin/gh-readonly-queue/*'), or name what the " +
				"merge goes onto with --onto <sha>", nil
		}
		ontoName, ontoSaid = full, short+", "+preflightOnlyFetched(repository, full)
	}
	onto, ontoError := gitOutput(repository, "rev-parse", "--verify", "--quiet", ontoName+"^{commit}")
	if ontoError != nil || onto == "" {
		return preflightOnlyMerged{}, fmt.Sprintf("%s isn't in this repository, and the preflight reads no network: "+
			"fetch it first, or name a commit this repository holds with --onto <sha>", ontoName), nil
	}
	tree, conflicts, treeError := mergedTree(repository, onto, head)
	if treeError != nil {
		return preflightOnlyMerged{}, "", treeError
	}
	if len(conflicts) > 0 {
		return preflightOnlyMerged{}, fmt.Sprintf("%s doesn't merge onto main at %s, so GitHub's queue makes no merge "+
			"to judge: it conflicts in %s", shortCommit(head), shortCommit(onto), strings.Join(conflicts, ", ")), nil
	}
	number := options.PullRequest
	if number == "" {
		number = "0"
	}
	message := "Merge pull request #" + number + " from " + preflightOnlyBranch + "\n\n" + options.Title
	// Never signed, whatever the account's configuration asks: the merge is judged and then left for git to collect.
	committing := exec.Command("git", "commit-tree", "--no-gpg-sign", "-p", onto, "-p", head, "-m", message, tree)
	committing.Dir, committing.Env = repository, append(os.Environ(), preflightOnlyIdentity...)
	var committingErrors bytes.Buffer
	committing.Stderr = &committingErrors
	output, commitError := committing.Output()
	if commitError != nil {
		return preflightOnlyMerged{}, "", fmt.Errorf("git commit-tree of the merge: %w: %s", commitError,
			strings.TrimSpace(committingErrors.String()))
	}
	return preflightOnlyMerged{onto: onto, ontoSaid: ontoSaid, head: head, merge: strings.TrimSpace(string(output))},
		"", nil
}

// preflightOnlyFetched says how long ago repository fetched reference: by its reflog's last entry, which a fetch writes
// only when the ref moved, so it can say older than the last fetch and never newer; with no reflog, by FETCH_HEAD's
// time, which a fetch of any ref writes; and unknown with neither.
func preflightOnlyFetched(repository string, reference string) string {
	// Ignored: a ref with no reflog, as a repository logging no ref updates keeps, falls to FETCH_HEAD below.
	logged, _ := gitOutput(repository, "log", "--walk-reflogs", "-1", "--date=unix", "--format=%gd", reference)
	if _, stamp, found := strings.Cut(logged, "@{"); found {
		if seconds, parseError := strconv.ParseInt(strings.TrimSuffix(stamp, "}"), 10, 64); parseError == nil {
			return "fetched " + agoSaid(time.Since(time.Unix(seconds, 0))) + " ago"
		}
	}
	// Ignored: a repository git can't name FETCH_HEAD's path in says unknown below.
	fetchHead, _ := gitOutput(repository, "rev-parse", "--git-path", "FETCH_HEAD")
	if fetchHead != "" && !filepath.IsAbs(fetchHead) {
		fetchHead = filepath.Join(repository, fetchHead)
	}
	if information, statError := os.Stat(fetchHead); fetchHead != "" && statError == nil {
		return "the last fetch of any ref " + agoSaid(time.Since(information.ModTime())) + " ago"
	}
	return "fetched when unknown"
}

// agoSaid is how long ago, rounded down to its largest unit: seconds under a minute, minutes under an hour, hours
// under two days, and days after.
func agoSaid(since time.Duration) string {
	switch {
	case since < time.Minute:
		return fmt.Sprintf("%ds", max(int(since.Seconds()), 0))
	case since < time.Hour:
		return fmt.Sprintf("%dm", int(since.Minutes()))
	case since < 48*time.Hour:
		return fmt.Sprintf("%dh", int(since.Hours()))
	}
	return fmt.Sprintf("%dd", int(since.Hours()/24))
}

// mergedTree is the tree `git merge-tree --write-tree` writes in repository of head merged onto onto, and the paths
// that conflict, none when it merges clean. It writes objects alone.
func mergedTree(repository string, onto string, head string) (string, []string, error) {
	merging := exec.Command("git", "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", onto, head)
	merging.Dir = repository
	var mergingErrors bytes.Buffer
	merging.Stderr = &mergingErrors
	output, mergeError := merging.Output()
	fields := strings.Split(strings.TrimRight(string(output), "\x00"), "\x00")
	// git says a merge conflicts by exiting 1 with the tree it wrote first; any other end is a git that couldn't merge.
	var exited *exec.ExitError
	conflicted := errors.As(mergeError, &exited) && exited.ExitCode() == 1 && fullCommit.MatchString(fields[0])
	if mergeError != nil && !conflicted {
		return "", nil, fmt.Errorf("git merge-tree of %s onto %s: %w: %s", shortCommit(head), shortCommit(onto),
			mergeError, strings.TrimSpace(mergingErrors.String()))
	}
	if !fullCommit.MatchString(fields[0]) {
		return "", nil, fmt.Errorf("git merge-tree of %s onto %s said no tree: %q", shortCommit(head),
			shortCommit(onto), fields[0])
	}
	conflicts := []string{}
	if conflicted {
		for _, conflictedPath := range fields[1:] {
			if conflictedPath != "" && !slices.Contains(conflicts, conflictedPath) {
				conflicts = append(conflicts, conflictedPath)
			}
		}
	}
	return fields[0], conflicts, nil
}

// preflightOnlyChecks are the integrate job's preflight on merged, as job.preflight runs it on the pull request's road,
// where no --message is given: the title read back from the merge's message, then integrateJobPreflight, then the
// Swift guard. It returns the landing's subject and what the Swift guard couldn't check here, empty when it checked
// all, or the first refusal.
func preflightOnlyChecks(repository string, merged preflightOnlyMerged, task string) (string, string, string, error) {
	mergeMessage, messageError := gitOutput(repository, "log", "-1", "--format=%B", merged.merge)
	if messageError != nil {
		return "", "", "", fmt.Errorf("reading the merge's message: %w", messageError)
	}
	title, refusal := pullRequestTitle(mergeMessage, task)
	if refusal != "" {
		return "", "", refusal, nil
	}
	_, subject, refusal, preflightError := integrateJobPreflight(repository, merged.onto, merged.head, merged.merge,
		landingOptions{Task: task, Message: title})
	if preflightError != nil || refusal != "" {
		return "", "", refusal, preflightError
	}
	notice, refusal, swiftError := preflightOnlySwift(repository, merged)
	if notice != "" {
		fmt.Fprintf(streams.Errors, "cohere-dev: %s\n", notice)
	}
	return subject, notice, refusal, swiftError
}

// preflightOnlySwift is the Swift guard (nameSwiftResolved) as far as this machine can see it, returning what it says
// when it can't see enough, or its refusal. The merge's swiftResolvedFile is hashed as the job hashes it, and that part
// runs anywhere. Whether a set is laid for the hash is a directory on Shackler (integrateJobSwiftResolvedRoot), which
// this machine can't read unless it is Shackler: where the root is here, or integrateJobSwiftResolvedVariable names
// one, the job's own check runs on it (laidSwiftSet). Anywhere else it never refuses, since a preflight that refuses
// what the job would pass teaches its reader to pass over it: a file that is main's says nothing, main's own jobs
// building from that very set, and a changed one says so in one line and leaves the job's own guard to decide.
func preflightOnlySwift(repository string, merged preflightOnlyMerged) (string, string, error) {
	sha, shaError := swiftResolvedSha(repository, merged.merge)
	if shaError != nil {
		return "", "", fmt.Errorf("reading the merge's %s: %w", swiftResolvedFile, shaError)
	}
	if sha == "" {
		return "", "", nil
	}
	root := settingOr(integrateJobSwiftResolvedVariable, integrateJobSwiftResolvedRoot)
	if information, statError := os.Stat(root); statError == nil && information.IsDir() {
		_, refusal := laidSwiftSet(sha, "merge")
		return "", refusal, nil
	}
	mainSha, mainError := swiftResolvedSha(repository, merged.onto)
	if mainError != nil {
		return "", "", fmt.Errorf("reading main's %s: %w", swiftResolvedFile, mainError)
	}
	if mainSha == sha {
		return "", "", nil
	}
	if mainSha == "" {
		mainSha = "none"
	}
	return fmt.Sprintf("preflight can't see Shackler's laid Swift sets: Package.resolved changed (%s to %s), so the "+
		"job's own guard decides", mainSha, sha), "", nil
}

// judgeSource is the directory of main's integrate job in the tree: the job, its pool and the scripts it runs the
// candidate's tests with, whose files other than tests hand the tests their environment.
const judgeSource = "command/cohere-dev"

// houseVariable is a variable of the house's own as a tree's sources spell it.
var houseVariable = regexp.MustCompile(`COHERE_[A-Z0-9_]*[A-Z0-9]`)

// renamedJudgeVariable lists what main's integrate job hands the candidate's tests (judgeHandedVariables), and refuses
// a merge that renames one: a name the judge hands that main's tree reads and the merge's no longer does, while the
// merge reads a house variable main's tree doesn't and the judge doesn't hand. The judge that runs is main's, so a
// rename made in the judge and its readers together leaves the tests reading a name nothing sets: J-4ph6afk renamed
// the one the Swift skip read, and six Swift tests ran unskipped and went red after 15 minutes. A new variable alone,
// which a test sets for its own child, is no rename and passes, as does a reader dropped alone.
func renamedJudgeVariable(repository string, merged preflightOnlyMerged) ([]string, string, error) {
	handed, handedError := judgeHandedVariables(repository, merged.onto)
	if handedError != nil {
		return nil, "", fmt.Errorf("reading what main's integrate job hands the tests: %w", handedError)
	}
	mainReads, mainError := treeVariableReads(repository, merged.onto)
	if mainError != nil {
		return nil, "", mainError
	}
	mergeReads, mergeReadsError := treeVariableReads(repository, merged.merge)
	if mergeReadsError != nil {
		return nil, "", mergeReadsError
	}
	dropped := []string{}
	for _, name := range handed {
		if mainReads[name] && !mergeReads[name] {
			dropped = append(dropped, name)
		}
	}
	added := []string{}
	for name := range mergeReads {
		if !mainReads[name] && !slices.Contains(handed, name) {
			added = append(added, name)
		}
	}
	slices.Sort(added)
	if len(dropped) == 0 || len(added) == 0 {
		return handed, "", nil
	}
	return handed, fmt.Sprintf("main's integrate job hands the candidate's tests %s, which main's tree reads and the "+
		"merge's no longer does, and the merge reads %s, which that judge doesn't set: the judge that runs is main's, "+
		"so a renamed variable leaves the tests that read it unset (J-4ph6afk). Keep the old name until a judge that "+
		"sets the new one is main's", strings.Join(dropped, ", "), strings.Join(added, ", ")), nil
}

// treeVariableReads are the house variables commit's tree reads, a grep of `COHERE_` names in its Go and shell
// sources, which is enough to see a name come and go between two trees: a Go constant naming one, an os.Getenv of
// one, a script's `$COHERE_...` alike. The judge's own sources but its tests (judgeSource) are left out, since there a
// name is what the judge sets, never what a test reads.
func treeVariableReads(repository string, commit string) (map[string]bool, error) {
	grep := exec.Command("git", "grep", "-I", "-o", "-E", houseVariable.String(), commit, "--", "*.go", "*.sh")
	grep.Dir = repository
	var grepErrors bytes.Buffer
	grep.Stderr = &grepErrors
	output, grepError := grep.Output()
	// git grep exits 1, saying nothing, when nothing matches.
	var exited *exec.ExitError
	if grepError != nil && (!errors.As(grepError, &exited) || exited.ExitCode() != 1 || len(output) > 0) {
		return nil, fmt.Errorf("git grep of %s's house variables: %w: %s", shortCommit(commit), grepError,
			strings.TrimSpace(grepErrors.String()))
	}
	reads := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
		found := strings.TrimPrefix(line, commit+":")
		separator := strings.LastIndex(found, ":")
		if separator < 0 {
			continue
		}
		sourcePath, name := found[:separator], found[separator+1:]
		if path.Dir(sourcePath) == judgeSource && !strings.HasSuffix(sourcePath, "_test.go") {
			continue
		}
		reads[name] = true
	}
	return reads, nil
}

// preflightOnlyTypeCheck type-checks merged's tree as the integrate job's checks vet the laid tree (goVet), in
// environment, the pool token's, building nothing, and says what it vetted and its seconds, or refuses in go's own
// words: #150 and #151 merged clean as text onto a main that had changed a call they made, and failed after a 4-minute
// cycle each. The tree is exported to a scratch directory, removed after, through an index of its own, so no checkout
// moves (exportTree). go vet runs on the packages the merge changes and their importers (preflightOnlyVetPatterns).
func preflightOnlyTypeCheck(repository string, merged preflightOnlyMerged, environment []string) (string, string,
	error,
) {
	started := time.Now()
	scratch, scratchError := os.MkdirTemp("", "cohere-preflight-only-")
	if scratchError != nil {
		return "", "", fmt.Errorf("making the type-check's scratch: %w", scratchError)
	}
	// Ignored: the scratch is the system's temporary directory's, which the system empties in time if this can't.
	defer func() { _ = os.RemoveAll(scratch) }()
	tree := filepath.Join(scratch, "tree")
	refusal, exportError := exportTree(repository, merged.merge, tree, filepath.Join(scratch, "index"))
	if exportError != nil || refusal != "" {
		return "", refusal, exportError
	}
	exported := integrateJobSeconds(time.Since(started))
	patterns, vetted, patternsError := preflightOnlyVetPatterns(repository, merged, tree)
	if patternsError != nil {
		return "", "", patternsError
	}
	if len(patterns) == 0 {
		return "no Go package changed, so nothing to vet, exported in " + exported, "", nil
	}
	vetStarted := time.Now()
	bounded, cancel := context.WithTimeout(context.Background(), preflightOnlyVetBound)
	defer cancel()
	code := goVet(bounded, tree, patterns, preflightOnlyGoEnvironment(environment))
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return "", fmt.Sprintf("the merge's tree wasn't type-checked: go vet ran past its bound of %s on %s and was "+
			"stopped, so the preflight can't say the integrate job would pass it", preflightOnlyVetBound, vetted), nil
	}
	if code != 0 {
		return "", fmt.Sprintf("the merge's tree doesn't type-check: go vet exited %d after %s on %s, in go's words "+
			"before this, so the integrate job would refuse it", code, integrateJobSeconds(time.Since(vetStarted)),
			vetted), nil
	}
	return fmt.Sprintf("go vet passed in %s on %s, the tree exported in %s",
		integrateJobSeconds(time.Since(vetStarted)), vetted, exported), "", nil
}

// preflightOnlyGoEnvironment is environment, a pool token's, as the preflight's go commands run in it, the gate's
// (gateEnvironment): the tree's own go.work is the workspace, never one the account names, and the proxy and the
// checksum database are off, as the integrate job's go commands run on its laid module set. The preflight reads no
// network, so a module this machine lacks fails naming it rather than being fetched.
func preflightOnlyGoEnvironment(environment []string) []string {
	return append(gateEnvironment(slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, "GOWORK=") || strings.HasPrefix(variable, "GOPROXY=") ||
			strings.HasPrefix(variable, "GOSUMDB=")
	})), "GOPROXY=off", "GOSUMDB=off")
}

// exportTree writes commit's tree into directory through index, an index of its own, never the repository's: `git
// read-tree` then `git checkout-index`, every file as a checkout writes it (.gitattributes). Each submodule the tree
// pins is laid by laySubmodules, or refused when this machine doesn't hold its pin.
func exportTree(repository string, commit string, directory string, index string) (string, error) {
	indexed := append(os.Environ(), "GIT_INDEX_FILE="+index)
	for _, arguments := range [][]string{{"read-tree", commit},
		{"checkout-index", "--all", "--force", "--prefix=" + directory + string(filepath.Separator)}} {
		exporting := exec.Command("git", arguments...)
		exporting.Dir, exporting.Env = repository, indexed
		if output, exportError := exporting.CombinedOutput(); exportError != nil {
			return "", fmt.Errorf("git %s exporting %s: %w: %s", arguments[0], shortCommit(commit), exportError,
				strings.TrimSpace(string(output)))
		}
	}
	return laySubmodules(repository, commit, directory, index)
}

// laySubmodules lays each submodule commit's tree pins into directory, where that tree is written, by laySubmodule
// from repository's own checkout of it, an export of one reading through index and its submodule's name beside it, or
// refuses the first whose pin this machine doesn't hold.
func laySubmodules(repository string, commit string, directory string, index string) (string, error) {
	listing, listError := readTreeListing(repository, commit)
	if listError != nil {
		return "", listError
	}
	submodules := []string{}
	for entryPath, mode := range listing.modes {
		if mode == git_tree.ModeGitlink {
			submodules = append(submodules, entryPath)
		}
	}
	slices.Sort(submodules)
	top, topError := gitOutput(repository, "rev-parse", "--show-toplevel")
	if topError != nil {
		return "", topError
	}
	for _, submodule := range submodules {
		refusal, layError := laySubmodule(filepath.Join(top, filepath.FromSlash(submodule)),
			listing.objects[submodule], filepath.Join(directory, filepath.FromSlash(submodule)),
			index+"-"+strings.ReplaceAll(submodule, "/", "-"))
		if layError != nil || refusal != "" {
			return refusal, layError
		}
	}
	return "", nil
}

// laySubmodule makes the submodule pinned at pin readable at place in the export, from checkout, this repository's own
// checkout of it: linked, as most of the house's worktrees link TypeScript, when checkout's `HEAD` is the pin, so its
// files are read as they are there; else the pin's tree exported from checkout's repository through index, when it
// holds the pin. One it doesn't hold is refused, since the preflight reads no network.
func laySubmodule(checkout string, pin string, place string, index string) (string, error) {
	// Ignored: an export leaves a submodule's place empty or absent, and the link or the export below says why it
	// failed if it is neither.
	_ = os.Remove(place)
	// Ignored: a checkout with no `HEAD` of its own is read below as one that doesn't hold the pin.
	if head, _ := gitOutput(checkout, "rev-parse", "HEAD"); head == pin {
		return "", os.Symlink(checkout, place)
	}
	if _, holdsError := gitOutput(checkout, "cat-file", "-e", pin+"^{commit}"); holdsError != nil {
		return fmt.Sprintf("the merge pins %s at %s, which %s doesn't hold, and the preflight reads no network: fetch "+
			"it there (git -C %s fetch origin %s)", filepath.Base(place), shortCommit(pin), checkout, checkout,
			pin), nil
	}
	return exportTree(checkout, pin, place, index)
}

// preflightOnlyVetPatterns are the patterns go vet takes in tree, merged's exported, and what they cover: the packages
// whose files the merge changes from main and every package importing one however deep, or importing one the merge
// deleted or moved away, as the forecast reads them from git (importGraph.reruns), each that builds here
// (build.ImportDir); or, when a module or workspace file or a submodule's pin changed, which moves what every package
// is built from, every module go.work uses outside a submodule, as the gate vets them, refusing a module go.work
// doesn't use as the gate does (readGatedWorkspace).
func preflightOnlyVetPatterns(repository string, merged preflightOnlyMerged, tree string) ([]string, string, error) {
	mainObjects, mainError := laidTreeObjects(repository, merged.onto)
	if mainError != nil {
		return nil, "", mainError
	}
	mergeObjects, mergeError := laidTreeObjects(repository, merged.merge)
	if mergeError != nil {
		return nil, "", mergeError
	}
	listing, listError := readTreeListing(repository, merged.merge)
	if listError != nil {
		return nil, "", listError
	}
	graph, graphError := readImportGraph(listing, repository)
	if graphError != nil {
		return nil, "", graphError
	}
	submodules, moduleDirectories := []string{}, []string{"."}
	for entryPath, mode := range listing.modes {
		if mode == git_tree.ModeGitlink {
			submodules = append(submodules, entryPath)
		}
	}
	for _, directory := range graph.modules {
		moduleDirectories = append(moduleDirectories, directory)
	}
	inSubmodule := func(directory string) bool {
		return slices.ContainsFunc(submodules, func(submodule string) bool {
			return directory == submodule || strings.HasPrefix(directory, submodule+"/")
		})
	}
	changed := changedSince(mainObjects, mergeObjects)
	for _, changedPath := range changed {
		moved := headerType(mainObjects[changedPath]) == "commit" || headerType(mergeObjects[changedPath]) == "commit"
		if !moved && (!slices.Contains(buildModuleFiles, path.Base(changedPath)) ||
			!slices.Contains(moduleDirectories, path.Dir(changedPath))) {
			continue
		}
		covered, readError := readGatedWorkspace(tree)
		if readError != nil {
			return nil, "", readError
		}
		owned := project.Workspace{}
		for _, module := range covered.Modules {
			if !inSubmodule(module.Directory) {
				owned.Modules = append(owned.Modules, module)
			}
		}
		return owned.Patterns(), fmt.Sprintf("every module go.work uses outside a submodule, %d, since %s changed",
			len(owned.Modules), changedPath), nil
	}
	reruns, _ := graph.reruns(changed)
	directories := make([]string, 0, len(reruns))
	for directory := range reruns {
		directories = append(directories, directory)
	}
	slices.Sort(directories)
	patterns := []string{}
	for _, directory := range directories {
		if inSubmodule(directory) {
			continue
		}
		// A package no file of builds for this machine, by its build tags, is one go vet refuses to name.
		var noGo *build.NoGoError
		if _, importError := build.ImportDir(filepath.Join(tree, filepath.FromSlash(directory)), 0); errors.As(
			importError, &noGo) {
			continue
		}
		pattern := "./" + directory
		if directory == "." {
			pattern = "."
		}
		patterns = append(patterns, pattern)
	}
	counted := fmt.Sprintf("%d packages", len(patterns))
	if len(patterns) == 1 {
		counted = "1 package"
	}
	return patterns, counted + ", the ones the merge changes and their importers", nil
}

// preflightOnlyTreeWait is how long a preflight waits between tries for the documentation tree another preflight
// holds (preflightOnlyHoldTree).
const preflightOnlyTreeWait = 250 * time.Millisecond

// preflightOnlyTreeGit are the settings the preflight's git runs with where it lays the documentation tree: no hook of
// the repository's runs for a tree no one works in, and no submodule is checked out by git, whatever the account's
// configuration asks, since a submodule's checkout could reach the network and laySubmodule lays it from this machine.
var preflightOnlyTreeGit = []string{"-c", "core.hooksPath=/dev/null", "-c", "submodule.recurse=false"}

// preflightOnlyDirectory is the preflight's own directory under the user cache, which holds the documentation check's
// tree and its replay store.
func preflightOnlyDirectory() (string, error) {
	cache, cacheError := os.UserCacheDir()
	if cacheError != nil {
		return "", fmt.Errorf("finding the user cache for the preflight's documentation check: %w", cacheError)
	}
	return filepath.Join(cache, "cohere", "preflight-only"), nil
}

// preflightOnlyDocumentation runs the integrate job's documentation check (checkDocumentation) on merged's tree, in
// environment, the pool token's, and says whether it ran or replayed and its seconds, or refuses: reorg C's merge
// spent 40 minutes of an integration on Shackler to learn its rules.json was stale, which the check says here in the
// job's own words. A pass is recorded under the user cache, keyed as the job keys it (documentationKeyAt), and a
// later preflight whose merge reads the same inputs replays it, as the job's store does. Run, it lays the merge's tree
// where every preflight lays it (preflightOnlyLayTree). A tree with no generator checks nothing and passes, as the
// job's does.
func preflightOnlyDocumentation(repository string, merged preflightOnlyMerged, environment []string) (string, string,
	error,
) {
	started := time.Now()
	directory, directoryError := preflightOnlyDirectory()
	if directoryError != nil {
		return "", "", directoryError
	}
	// Set by the work alone: a replay never calls it, and a refusal or a failure laying the tree is the step's own.
	ran := false
	refusal := ""
	var layError error
	store := integrateJobReplay{directory: filepath.Join(directory, "replay"), by: merged.merge,
		say: func(line string) { fmt.Fprintf(streams.Errors, "cohere-dev: %s\n", line) }}
	code, said := store.run("documentation", func(string) (string, []string, error) {
		return documentationKeyAt(repository, merged.merge)
	}, repository, func() (int, string) {
		release, holdError := preflightOnlyHoldTree(directory)
		if holdError != nil {
			layError = holdError
			return 1, ""
		}
		defer release()
		tree, laidRefusal, laidError := preflightOnlyLayTree(repository, merged, directory)
		if laidError != nil || laidRefusal != "" {
			refusal, layError = laidRefusal, laidError
			return 1, ""
		}
		checkCode, checked := checkDocumentation(tree, func() []string {
			return preflightOnlyGoEnvironment(environment)
		})
		ran = checked
		return checkCode, map[bool]string{true: "the documentation"}[checked]
	})
	if layError != nil || refusal != "" {
		return "", refusal, layError
	}
	seconds := integrateJobSeconds(time.Since(started))
	switch {
	case code != 0:
		return "", fmt.Sprintf("the integrate job would refuse the merge at its documentation check, which exited %d "+
			"after %s, in its words before this", code, seconds), nil
	case ran:
		return "checked in " + seconds, "", nil
	case said != "":
		return "replayed in " + seconds, "", nil
	}
	return "none to check in the merge's tree, " + seconds, "", nil
}

// preflightOnlyHoldTree holds the documentation tree in directory for this preflight alone, waiting while another
// holds it, and returns what lets it go: two preflights moving one worktree would each check the other's files. The
// lock is a file's, which the kernel drops when its holder exits, however it exits.
func preflightOnlyHoldTree(directory string) (func(), error) {
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		return nil, fmt.Errorf("making the preflight's directory: %w", makeError)
	}
	lockPath := filepath.Join(directory, "tree.lock")
	lock, openError := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		return nil, fmt.Errorf("opening the documentation tree's lock: %w", openError)
	}
	for waited := false; ; waited = true {
		taken, lockError := tryLockFile(lock)
		if lockError != nil {
			_ = lock.Close() // Ignored: never written, and the lock's error is the one returned.
			return nil, fmt.Errorf("locking the documentation tree: %w", lockError)
		}
		if taken {
			return func() {
				unlockFile(lock)
				_ = lock.Close() // Ignored: never written, and the lock is gone with the descriptor.
			}, nil
		}
		if !waited {
			fmt.Fprintf(streams.Errors, "cohere-dev: waiting for another preflight's documentation check, which holds "+
				"%s\n", lockPath)
			streams.Show(streams.Errors)
		}
		time.Sleep(preflightOnlyTreeWait)
	}
}

// preflightOnlyLayTree lays merged's tree at directory's `tree`, a worktree of repository detached at the merge, and
// returns its path, or refuses a submodule whose pin this machine doesn't hold. The path never moves, so Go's test
// cache, keyed on a file's absolute path and its time, keeps what the check ran there: the first preflight adds the
// worktree, and each after moves it to its own merge, which rewrites only the files that changed and leaves the
// others' times. A path that isn't a worktree of repository, or one that won't move, is removed and added afresh. Each
// submodule is laid as the type-check's export lays it (laySubmodules): a link to repository's own checkout when its
// `HEAD` is the pin.
func preflightOnlyLayTree(repository string, merged preflightOnlyMerged, directory string) (string, string, error) {
	tree := filepath.Join(directory, "tree")
	moved := false
	if _, statError := os.Lstat(tree); statError == nil {
		if afresh := preflightOnlyMoveTree(repository, tree, merged.merge); afresh != "" {
			fmt.Fprintf(streams.Errors, "cohere-dev: the preflight's documentation tree at %s %s, so it is laid "+
				"afresh\n", tree, afresh)
		} else {
			moved = true
		}
	}
	if !moved {
		// Ignored: a path that couldn't be removed fails the add below, which says why.
		_ = os.RemoveAll(tree)
		// --force adds over the registration a removed worktree leaves in the repository.
		if output, addError := gitCombined(repository, slices.Concat(preflightOnlyTreeGit, []string{"worktree", "add",
			"--quiet", "--force", "--detach", tree, merged.merge})...); addError != nil {
			return "", "", fmt.Errorf("git worktree add of the merge's tree at %s: %w: %s", tree, addError, output)
		}
	}
	scratch, scratchError := os.MkdirTemp("", "cohere-preflight-only-submodules-")
	if scratchError != nil {
		return "", "", fmt.Errorf("making the submodules' scratch: %w", scratchError)
	}
	// Ignored: the scratch is the system's temporary directory's, which the system empties in time if this can't.
	defer func() { _ = os.RemoveAll(scratch) }()
	refusal, layError := laySubmodules(repository, merged.merge, tree, filepath.Join(scratch, "index"))
	if layError != nil {
		return "", "", fmt.Errorf("laying the merge's submodules in its documentation tree: %w", layError)
	}
	return tree, refusal, nil
}

// preflightOnlyMoveTree moves tree, a worktree of repository a preflight laid, to merge, and says why it couldn't,
// empty when it moved: a path that isn't a worktree of repository, or a checkout that failed. The submodules the tree
// was laid with are taken out first, since git won't move a tree whose submodule is a link or a stranger's files:
// each is removed by its path alone, which removes a link and never what it links to.
func preflightOnlyMoveTree(repository string, tree string, merge string) string {
	// Ignored: a tree git can't read in is no worktree of repository, which the comparison below says.
	top, _ := gitOutput(tree, "rev-parse", "--show-toplevel")
	// Ignored: as top's, a tree with no common directory git can name is no worktree of repository.
	treeCommon, _ := gitOutput(tree, "rev-parse", "--path-format=absolute", "--git-common-dir")
	repositoryCommon, repositoryError := gitOutput(repository, "rev-parse", "--path-format=absolute",
		"--git-common-dir")
	if repositoryError != nil || !samePlace(top, tree) || !samePlace(treeCommon, repositoryCommon) {
		return "isn't a worktree of this repository"
	}
	laid, listError := readTreeListing(tree, "HEAD")
	if listError != nil {
		return "has no commit git can read"
	}
	for entryPath, mode := range laid.modes {
		if mode != git_tree.ModeGitlink {
			continue
		}
		if removeError := os.RemoveAll(filepath.Join(tree, filepath.FromSlash(entryPath))); removeError != nil {
			return "kept its submodule " + entryPath + ": " + removeError.Error()
		}
	}
	if output, moveError := gitCombined(tree, slices.Concat(preflightOnlyTreeGit, []string{"checkout", "--quiet",
		"--detach", "--force", merge})...); moveError != nil {
		return "wouldn't move to " + shortCommit(merge) + ": " + moveError.Error() + ": " + output
	}
	return ""
}

// samePlace reports whether two paths, neither empty, name one place once their links are resolved, as git names a
// directory resolved and a caller may not.
func samePlace(first string, second string) bool {
	if first == "" || second == "" {
		return false
	}
	resolvedFirst, firstError := filepath.EvalSymlinks(first)
	resolvedSecond, secondError := filepath.EvalSymlinks(second)
	return firstError == nil && secondError == nil && resolvedFirst == resolvedSecond
}
