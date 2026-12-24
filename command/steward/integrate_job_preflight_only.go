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

// steward verify --preflight-only: the integrate job's preflight, run where a pull request is queued from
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
//     '+refs/heads/gh-readonly-queue/*:refs/remotes/origin/gh-readonly-queue/*'`, pruned so a group the queue dropped
//     isn't kept as a base.
//  2. Preflight: the job's own checks through its own functions: the title (pullRequestTitle), main holding the head,
//     the commits' subjects, their task, the landing's subject and the gitlinks (integrateJobPreflight), and the Swift
//     guard as far as this machine can see it (preflightOnlySwift).
//  3. Messages: each commit's message the head brings and the title, held to what Loom's land refuses at the
//     integration since cohere is public: a machine path, a message past the bytes Loom's land scan reads, and the
//     land scan's text form where this machine has it (preflightOnlyMessages). #437 was dropped three times in a night
//     on a machine path in its message, a queue cycle each.
//  4. Variables: what main's integrate job hands the candidate's tests, read from main's tree and said, and a rename of
//     one of them refused (renamedJudgeVariable).
//  5. Type-check and documentation: the merge's tree exported once to a scratch directory, inside one pool token, and
//     removed after, whatever the checks said (preflightOnlyExportChecks). go vet runs there on the packages the merge
//     changes and their importers, as the job's checks vet it (preflightOnlyTypeCheck), building nothing. Before the
//     vet, the module sums: go list of every package the workspace builds and their tests, which has go verify each
//     module it extracts and write any sum the tree lacks, refused naming each line it wrote (preflightOnlySums). #491
//     passed every test and went red after 40 minutes, since the job's build wrote four lines into go.work.sum and its
//     tree guard refused a tree that moved during the run. A root go.mod that loads only through go.work is refused
//     beside them (rootModuleRefused). Then the job's documentation check (checkDocumentation)
//     runs there, or replays a pass the preflight recorded of the same inputs, keyed as the job keys it
//     (documentationKeyAt, preflightOnlyDocumentation). Reorg C's merge spent 40 minutes on Shackler to learn its
//     rules.json was stale.
//
// It reads no network: the head and main must already be here, and go vet and the documentation check run with the
// proxy and the checksum database off. Each refusal is said as the job says it, `steward: <refusal>`, and the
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
var preflightOnlyIdentity = []string{"GIT_AUTHOR_NAME=steward preflight",
	"GIT_AUTHOR_EMAIL=preflight@steward.invalid", "GIT_COMMITTER_NAME=steward preflight",
	"GIT_COMMITTER_EMAIL=preflight@steward.invalid"}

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
		fmt.Fprintf(streams.Errors, "steward: reading the repository's directory: %v\n", directoryError)
		return 1
	}
	merged, subject, unchecked, quickCode := preflightOnlyQuick(repository, options)
	if quickCode != 0 {
		return quickCode
	}
	streams.Show(streams.Errors)
	documentationSaid := ""
	code := withToken(
		"verify",
		"verify --preflight-only type-check and documentation check of "+shortCommit(merged.merge),
		func(environment []string) int {
			typeSaid, typeUnchecked, said, refusal, checkError := preflightOnlyExportChecks(repository, merged,
				environment)
			if refusedCode := preflightOnlyRefused(refusal, checkError); refusedCode != 0 {
				return refusedCode
			}
			fmt.Fprintf(streams.Errors, "steward: preflight-only type-check: %s\n", typeSaid)
			if typeUnchecked != "" {
				fmt.Fprintf(streams.Errors, "steward: preflight-only type-check: %s unchecked here\n",
					typeUnchecked)
				unchecked = strings.Join(slices.DeleteFunc([]string{unchecked, typeUnchecked}, func(said string) bool {
					return said == ""
				}), "; ")
			}
			fmt.Fprintf(streams.Errors, "steward: preflight-only documentation: %s\n", said)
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

// preflightOnlyQuick makes the merge and runs every check of it that reads git and this machine alone, in seconds and
// with no pool token: the preflight's steps 1 to 4. It returns the merge, the landing's subject and what this machine
// couldn't check, or the exit code of the first refusal. submit runs these here and the rest on a box (submit_box.go).
func preflightOnlyQuick(repository string, options integrateJobOptions) (preflightOnlyMerged, string, string, int) {
	started := time.Now()
	merged, refusal, mergeError := preflightOnlyMerge(repository, options)
	if code := preflightOnlyRefused(refusal, mergeError); code != 0 {
		return merged, "", "", code
	}
	fmt.Fprintf(streams.Errors, "steward: preflight-only merged %s onto main at %s (%s) as %s, as a merge group "+
		"is made, in %s\n", shortCommit(merged.head), shortCommit(merged.onto), merged.ontoSaid,
		shortCommit(merged.merge), integrateJobSeconds(time.Since(started)))
	subject, unchecked, refusal, checkError := preflightOnlyChecks(repository, merged, options.Task)
	if code := preflightOnlyRefused(refusal, checkError); code != 0 {
		return merged, "", "", code
	}
	messagesUnchecked, refusal, messagesError := preflightOnlyMessages(repository, merged, options.Title)
	if code := preflightOnlyRefused(refusal, messagesError); code != 0 {
		return merged, "", "", code
	}
	if messagesUnchecked != "" {
		fmt.Fprintf(streams.Errors, "steward: preflight-only messages: %s unchecked here\n", messagesUnchecked)
		unchecked = strings.Join(slices.DeleteFunc([]string{unchecked, messagesUnchecked}, func(said string) bool {
			return said == ""
		}), "; ")
	}
	handed, refusal, variablesError := renamedJudgeVariable(repository, merged)
	if variablesError == nil {
		said := "nothing"
		if len(handed) > 0 {
			said = strings.Join(handed, ", ")
		}
		fmt.Fprintf(streams.Errors, "steward: main's integrate job at %s hands the candidate's tests %s\n",
			shortCommit(merged.onto), said)
	}
	if code := preflightOnlyRefused(refusal, variablesError); code != 0 {
		return merged, "", "", code
	}
	return merged, subject, unchecked, 0
}

// preflightOnlyRefused says refusal or failure, as the integrate job says each, and returns 1 when there was either.
func preflightOnlyRefused(refusal string, failure error) int {
	switch {
	case failure != nil:
		fmt.Fprintf(streams.Errors, "steward: %v\n", failure)
	case refusal != "":
		fmt.Fprintf(streams.Errors, "steward: %s\n", refusal)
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
				"main '+refs/heads/gh-readonly-queue/*:refs/remotes/origin/gh-readonly-queue/*'), or name what the " +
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
		fmt.Fprintf(streams.Errors, "steward: %s\n", notice)
	}
	return subject, notice, refusal, swiftError
}

// preflightOnlySwift is the Swift guard (nameSwiftResolved) as far as this machine can see it, returning what it says
// when it can't see enough, or its refusal. The merge's swiftResolvedFile is hashed as the job hashes it, and that part
// runs anywhere. Whether a set is installed for the hash is a directory on Shackler (integrateJobSwiftResolvedRoot),
// which this machine can't read unless it is Shackler: where the root is here, or integrateJobSwiftResolvedVariable
// names one, the job's own check runs on it (installedSwiftSet). Anywhere else it never refuses, since a preflight that
// refuses what the job would pass teaches its reader to pass over it: a file that is main's says nothing, main's own
// jobs building from that very set, and a changed one says so in one line and leaves the job's own guard to decide.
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
		_, refusal := installedSwiftSet(sha, "merge")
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
	return fmt.Sprintf(
		"preflight can't see Shackler's installed Swift sets: Package.resolved changed (%s to %s), so the "+
			"job's own guard decides",
		mainSha,
		sha,
	), "", nil
}

// preflightOnlyLandScanVariable names the text form of Loom's land scan the preflight asks of each message and the
// title, a command and its arguments split at spaces: Loom's own `loom-door-scan --text`, as Loom's land asks it, or
// a stand-in. Unset or empty, the scan is said unchecked here.
const preflightOnlyLandScanVariable = "COHERE_DEV_LAND_SCAN"

// preflightOnlyMessageBytesMost is the most bytes of a text the land scan reads, Loom's `LandDoorScanBodyBytesMost`:
// Loom's land refuses a message past it as one it can't check.
const preflightOnlyMessageBytesMost = 65536

// preflightOnlyLandScanBound is how long one ask of the land scan may run before it is stopped and its text said
// unchecked, Loom's own bound (`LandDoorScanTimeoutMilliseconds`): both scanners' self test and the text with room.
const preflightOnlyLandScanBound = 5 * time.Minute

// preflightOnlyLandScanLinePrefix opens the one line the land scan's text form answers, in Loom's own spelling
// (`LandDoorScan.ts`), and the patterns after it hold a refusal's fields to their shapes before a word of them is
// said, as Loom's reading of it does.
const preflightOnlyLandScanLinePrefix = "door-scan 1 text - - "

// preflightOnlyLandScanFindsCount is how many finds the scan counts.
var preflightOnlyLandScanFindsCount = regexp.MustCompile(`^[1-9][0-9]{0,5}$`)

// preflightOnlyLandScanPython is the scan's python, its hash and its version.
var preflightOnlyLandScanPython = regexp.MustCompile(`^python=[0-9a-f]{12}:[A-Za-z0-9._+-]{1,40}$`)

// preflightOnlyLandScanGit is the scan's git, its hash and its version.
var preflightOnlyLandScanGit = regexp.MustCompile(`^git=[0-9a-f]{12}:[A-Za-z0-9._+-]{1,40}$`)

// preflightOnlyLandScanFind is one find, its scanner and rule, which a refusal says, and the byte offset of the line it
// opens on, which it doesn't. Loom's own scanner writes loom; house is the word it wrote before, still read until Loom
// stops writing it.
var preflightOnlyLandScanFind = regexp.MustCompile(`^((?:gitleaks|house|loom):[A-Za-z0-9_.-]{1,80})@[0-9]{1,6}$`)

// preflightOnlyLandScanWord is the scan's own word for why it didn't scan, as its manifest's words read.
var preflightOnlyLandScanWord = regexp.MustCompile(`^[A-Z][A-Za-z]{1,30}$`)

// preflightOnlyLandScanFindsMost is the most finds the scan names on its line.
const preflightOnlyLandScanFindsMost = 8

// preflightOnlyText is one text the pull request carries into main: a commit's message or its title, and how a
// refusal names it, never by a word of the text.
type preflightOnlyText struct {
	named string
	text  string
}

// preflightOnlyMessages holds the pull request's texts to what Loom's land refuses at the integration
// (LandPublicCheck.ts messageJudged), since cohere is public and every message a pull request carries goes public with
// it: each commit's message the head brings and onto doesn't hold, read as Loom reads it, and the title, refused when
// one holds a machine path (reportMachinePaths, Loom's MachinePathMarks in source/capacity/machines/MachinePaths.ts),
// when it is past the bytes the land scan reads (preflightOnlyMessageBytesMost), or when the land scan's text form
// finds something in it, where this machine has the scan (preflightOnlyLandScanVariable). Every text refused is named
// in the one refusal, so a mind fixes them all at once, and each by its commit or as the title with the rule, never the
// text it matched, since the refusal is said where the text mustn't be. It returns what this machine couldn't check,
// empty when it checked all, and the refusal.
func preflightOnlyMessages(repository string, merged preflightOnlyMerged, title string) (string, string, error) {
	git := func(arguments ...string) (string, error) { return gitOutput(repository, arguments...) }
	listing, listError := git(append([]string{"rev-list", "--reverse"},
		broughtRevisions(git, merged.onto, merged.head)...)...)
	if listError != nil {
		return "", "", fmt.Errorf("listing the pull request's commits: %w", listError)
	}
	texts := []preflightOnlyText{}
	for commit := range strings.FieldsSeq(listing) {
		// Read untrimmed, as Loom reads it, so the bound measures the bytes the scan would be handed.
		reading := exec.Command("git", "log", "-1", "--format=%B", commit, "--")
		reading.Dir = repository
		var readingErrors bytes.Buffer
		reading.Stderr = &readingErrors
		message, readError := reading.Output()
		if readError != nil {
			return "", "", fmt.Errorf("reading commit %s's message: %w: %s", shortCommit(commit), readError,
				strings.TrimSpace(readingErrors.String()))
		}
		texts = append(texts, preflightOnlyText{named: "commit " + shortCommit(commit) + "'s message",
			text: string(message)})
	}
	texts = append(texts, preflightOnlyText{named: "the title", text: title})
	scan := strings.Fields(os.Getenv(preflightOnlyLandScanVariable))
	refused := []string{}
	// Each why the scan couldn't say, and the texts it couldn't say it of, in the order first met.
	uncheckedWhy := []string{}
	uncheckedNamed := map[string][]string{}
	for _, carried := range texts {
		if slices.ContainsFunc(reportMachinePaths, func(mark string) bool {
			return strings.Contains(carried.text, mark)
		}) {
			refused = append(refused, carried.named+": by "+preflightOnlyMachinePathRule())
			continue
		}
		if len(carried.text) > preflightOnlyMessageBytesMost {
			refused = append(refused, fmt.Sprintf("%s: %d bytes, past the %d Loom's land scan reads, so it can't be "+
				"checked; shorten it", carried.named, len(carried.text), preflightOnlyMessageBytesMost))
			continue
		}
		if len(scan) == 0 {
			continue
		}
		found, why := preflightOnlyLandScan(scan, carried.text)
		switch {
		case found != "":
			refused = append(refused, carried.named+": by Loom's land scan, "+found)
		case why != "":
			if _, met := uncheckedNamed[why]; !met {
				uncheckedWhy = append(uncheckedWhy, why)
			}
			uncheckedNamed[why] = append(uncheckedNamed[why], carried.named)
		}
	}
	unchecked := []string{}
	if len(scan) == 0 {
		unchecked = append(unchecked, "Loom's land scan ("+preflightOnlyLandScanVariable+" names no scanner here)")
	}
	for _, why := range uncheckedWhy {
		unchecked = append(unchecked, "Loom's land scan of "+strings.Join(uncheckedNamed[why], ", ")+" ("+why+")")
	}
	if len(refused) == 0 {
		return strings.Join(unchecked, "; "), "", nil
	}
	return "", "cohere is public, and every message a pull request carries goes public with it, so Loom's land " +
		"refuses these at the integration, a queue cycle each:\n  " + strings.Join(refused, "\n  ") + "\nReword " +
		"each commit named and push the branch again, or retitle the pull request", nil
}

// preflightOnlyMachinePathRule says the machine-path rule by its marks, as Loom's refusal says it
// (machinePathRuleWords).
func preflightOnlyMachinePathRule() string {
	marks := make([]string, 0, len(reportMachinePaths))
	for _, mark := range reportMachinePaths {
		marks = append(marks, "`"+mark+"`")
	}
	said := strings.Join(marks, ", ")
	if last := len(marks) - 1; last > 0 {
		said = strings.Join(marks[:last], ", ") + " or " + marks[last]
	}
	return "the machine-path rule (no " + said + " in a message)"
}

// preflightOnlyLandScan asks the text form of Loom's land scan, command, of text on its standard input, and reads its
// answer's first line in the scan's grammar, as Loom's land reads it (`LandDoorScan.ts` `doorAnswerOf`): `passed` with
// exit 0 is clean, both returns empty; `refused` with exit 1, its fields each held to their shapes, is found, the
// finds' scanner:rule fields alone; and anything else, or a command that can't start, is why it couldn't say, never a
// pass and never a refusal, in fixed words or the scan's own held to a word's shape, never the line it printed.
func preflightOnlyLandScan(command []string, text string) (string, string) {
	bounded, cancel := context.WithTimeout(context.Background(), preflightOnlyLandScanBound)
	defer cancel()
	scanning := exec.CommandContext(bounded, command[0], command[1:]...)
	scanning.Stdin = strings.NewReader(text)
	output, scanError := scanning.Output()
	code := 0
	var exited *exec.ExitError
	switch {
	case errors.Is(bounded.Err(), context.DeadlineExceeded):
		return "", fmt.Sprintf("the land scan ran past its bound of %s and was stopped", preflightOnlyLandScanBound)
	case errors.As(scanError, &exited):
		code = exited.ExitCode()
	case scanError != nil:
		return "", "the land scan didn't start: " + scanError.Error()
	}
	line, _, _ := strings.Cut(string(output), "\n")
	if !strings.HasPrefix(line, preflightOnlyLandScanLinePrefix) {
		return "", fmt.Sprintf("the land scan's answer isn't a line of its grammar (exit %d)", code)
	}
	fields := strings.Split(strings.TrimPrefix(line, preflightOnlyLandScanLinePrefix), " ")
	switch {
	case fields[0] == "passed" && code == 0:
		return "", ""
	case fields[0] == "passed":
		return "", fmt.Sprintf("the land scan said passed with exit %d, which isn't a pass", code)
	case fields[0] == "refused":
		if found := preflightOnlyLandScanFinds(fields[1:]); found != "" && code == 1 {
			return found, ""
		}
		return "", fmt.Sprintf("the land scan refused it with exit %d, in a line its grammar doesn't read, so no "+
			"find is said", code)
	case fields[0] == "unscanned" && code == 2 && len(fields) == 2 &&
		preflightOnlyLandScanWord.MatchString(fields[1]):
		return "", "the land scan didn't scan it: " + fields[1]
	}
	return "", fmt.Sprintf("the land scan answered exit %d in a line its grammar doesn't read", code)
}

// preflightOnlyLandScanFinds are a refusal's fields after `refused`, `<finds> <python> <git> <find>...`, said as each
// find's scanner:rule, each said once, or empty when any field breaks its shape.
func preflightOnlyLandScanFinds(fields []string) string {
	if len(fields) < 4 || !preflightOnlyLandScanFindsCount.MatchString(fields[0]) ||
		!preflightOnlyLandScanPython.MatchString(fields[1]) || !preflightOnlyLandScanGit.MatchString(fields[2]) {
		return ""
	}
	// Ignored: held to its shape above, at most six digits, so it always reads as a number.
	finds, _ := strconv.Atoi(fields[0])
	named := fields[3:]
	if len(named) > preflightOnlyLandScanFindsMost || len(named) > finds {
		return ""
	}
	rules := []string{}
	for _, find := range named {
		matched := preflightOnlyLandScanFind.FindStringSubmatch(find)
		if matched == nil {
			return ""
		}
		if !slices.Contains(rules, matched[1]) {
			rules = append(rules, matched[1])
		}
	}
	return strings.Join(rules, ", ")
}

// judgeSource is the directory of main's integrate job in the tree: the job, its pool and the scripts it runs the
// candidate's tests with, whose files other than tests hand the tests their environment.
const judgeSource = "command/steward"

// cohereVariable is a variable of cohere's own as a tree's sources spell it.
var cohereVariable = regexp.MustCompile(`COHERE_[A-Z0-9_]*[A-Z0-9]`)

// renamedJudgeVariable lists what main's integrate job hands the candidate's tests (judgeHandedVariables), and refuses
// a merge that renames one: a name the judge hands that main's tree reads and the merge's no longer does, while the
// merge reads a cohere variable main's tree doesn't and the judge doesn't hand. The judge that runs is main's, so a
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

// treeVariableReads are the cohere variables commit's tree reads, a grep of `COHERE_` names in its Go and shell
// sources, which is enough to see a name come and go between two trees: a Go constant naming one, an os.Getenv of
// one, a script's `$COHERE_...` alike. The judge's own sources but its tests (judgeSource) are left out, since there a
// name is what the judge sets, never what a test reads.
func treeVariableReads(repository string, commit string) (map[string]bool, error) {
	grep := exec.Command("git", "grep", "-I", "-o", "-E", cohereVariable.String(), commit, "--", "*.go", "*.sh")
	grep.Dir = repository
	var grepErrors bytes.Buffer
	grep.Stderr = &grepErrors
	output, grepError := grep.Output()
	// git grep exits 1, saying nothing, when nothing matches.
	var exited *exec.ExitError
	if grepError != nil && (!errors.As(grepError, &exited) || exited.ExitCode() != 1 || len(output) > 0) {
		return nil, fmt.Errorf("git grep of %s's cohere variables: %w: %s", shortCommit(commit), grepError,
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

// preflightOnlyExportChecks exports merged's tree to a scratch directory, through an index of its own so no checkout
// moves (exportTree), runs the type-check (preflightOnlyTypeCheck) and then the documentation check
// (preflightOnlyDocumentation) there, in environment, the pool token's, and removes the scratch whatever they said. It
// returns what each said and what the type-check couldn't check here, or the first refusal.
func preflightOnlyExportChecks(repository string, merged preflightOnlyMerged, environment []string) (string, string,
	string, string, error,
) {
	started := time.Now()
	scratch, scratchError := os.MkdirTemp("", "cohere-preflight-only-")
	if scratchError != nil {
		return "", "", "", "", fmt.Errorf("making the preflight's scratch: %w", scratchError)
	}
	// Ignored: the scratch is the system's temporary directory's, which the system empties in time if this can't. A
	// submodule written as a link is removed as the link, never what it links to.
	defer func() { _ = os.RemoveAll(scratch) }()
	tree := filepath.Join(scratch, "tree")
	refusal, exportError := exportTree(repository, merged.merge, tree, filepath.Join(scratch, "index"))
	if exportError != nil || refusal != "" {
		return "", "", "", refusal, exportError
	}
	exported := integrateJobSeconds(time.Since(started))
	typeSaid, typeUnchecked, refusal, typeError := preflightOnlyTypeCheck(repository, merged, tree, exported,
		environment)
	if typeError != nil || refusal != "" {
		return "", "", "", refusal, typeError
	}
	documentationSaid, refusal, documentationError := preflightOnlyDocumentation(repository, merged, tree,
		environment)
	return typeSaid, typeUnchecked, documentationSaid, refusal, documentationError
}

// preflightOnlyTypeCheck type-checks tree, merged's exported in exported seconds, as the integrate job's checks vet the
// copied tree (goVet), in environment, the pool token's, building nothing, and says what it vetted and its seconds, or
// refuses in go's own words: #150 and #151 merged clean as text onto a main that had changed a call they made, and
// failed after a 4-minute cycle each. go vet runs on the packages the merge changes and their importers
// (preflightOnlyVetPatterns), after the module sums are held to what the whole workspace's packages need
// (preflightOnlySums), both within one bound. It returns, besides, what this machine couldn't check, empty when it
// checked all.
func preflightOnlyTypeCheck(repository string, merged preflightOnlyMerged, tree string, exported string,
	environment []string,
) (string, string, string, error) {
	patterns, vetted, patternsError := preflightOnlyVetPatterns(repository, merged, tree)
	if patternsError != nil {
		return "", "", "", patternsError
	}
	// A merge that changes no Go package, no module file and no submodule's pin changes nothing a module sum answers
	// for, so its sums are main's, which main's own integration held.
	if len(patterns) == 0 {
		return "no Go package changed, so nothing to vet, exported in " + exported, "", "", nil
	}
	bounded, cancel := context.WithTimeout(context.Background(), preflightOnlyVetBound)
	defer cancel()
	goEnvironment := preflightOnlyGoEnvironment(environment)
	sumsSaid, unchecked, refusal, sumsError := preflightOnlySums(bounded, repository, merged, tree, goEnvironment)
	if sumsError != nil || refusal != "" {
		return "", "", refusal, sumsError
	}
	vetStarted := time.Now()
	code := goVet(bounded, tree, patterns, goEnvironment, nil)
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return "", "", fmt.Sprintf("the merge's tree wasn't type-checked: go vet ran past its bound of %s on %s "+
			"and was stopped, so the preflight can't say the integrate job would pass it", preflightOnlyVetBound,
			vetted), nil
	}
	if code != 0 {
		return "", "", fmt.Sprintf("the merge's tree doesn't type-check: go vet exited %d after %s on %s, in go's "+
			"words before this, so the integrate job would refuse it", code,
			integrateJobSeconds(time.Since(vetStarted)), vetted), nil
	}
	return fmt.Sprintf("go vet passed in %s on %s, the tree exported in %s, %s",
		integrateJobSeconds(time.Since(vetStarted)), vetted, exported, sumsSaid), unchecked, "", nil
}

// preflightOnlySumsListed is the template the sums check's go list prints each package with: nothing for a package
// that loaded, and the errors of one that didn't, its own after its path and its dependencies' after, one a line, so a
// module this machine's cache lacks is read from what go said of the packages it couldn't load.
const preflightOnlySumsListed = `{{with .Error}}{{$.ImportPath}}: {{.Err}}{{"\n"}}{{end}}` +
	`{{range .DepsErrors}}{{.Err}}{{"\n"}}{{end}}`

// preflightOnlyCacheGap is how go says, offline, that a module isn't in this machine's module cache.
var preflightOnlyCacheGap = regexp.MustCompile(`module lookup disabled by GOPROXY=off|cannot find module|: not found`)

// preflightOnlyGapModule is where go names the module a cache gap is of: the module it went to download, its
// `module@version` before the lookup it couldn't make, or the package no module it holds provides.
var preflightOnlyGapModule = regexp.MustCompile(`(?m)^go: downloading (\S+) (\S+)$|` +
	`(\S+@v\S+): module lookup disabled|cannot find module providing package (\S+)`)

// preflightOnlySums holds the module sums of tree, merged's exported, to what the integrate job's build will need of
// them, in environment, the type-check's offline one, within bounded: #491 passed every test and went red after 40
// minutes, since the build's `go list -export -deps -test` extracted modules whose zip sums go.work.sum didn't hold
// and go wrote them in, and the job's tree guard refuses a tree that moved during the run. So the sum files the
// workspace holds are read, go.work.sum beside go.work and go.sum beside each module's go.mod outside a submodule, then
// every package of every module go.work uses outside a submodule is listed with its dependencies and tests, with -e so
// a package that doesn't load still lists the rest, which has go verify each module zip it extracts and write any sum
// the files lack; and then the files are read again. One that changed or appeared is refused, naming each line go
// wrote. A listing that fails on a module this machine's cache lacks can't say, and returns that as unchecked; one
// that fails any other way is go vet's to say, which fails it in the same words. A root go.mod that go can't load with
// the workspace off is refused too (rootModuleRefused). It returns what it says on the type-check's line, what it
// couldn't check, and the refusal.
func preflightOnlySums(bounded context.Context, repository string, merged preflightOnlyMerged, tree string,
	environment []string,
) (string, string, string, error) {
	started := time.Now()
	entries, entriesError := readTreeListing(repository, merged.merge)
	if entriesError != nil {
		return "", "", "", entriesError
	}
	submodules := []string{}
	for entryPath, mode := range entries.modes {
		if mode == git_tree.ModeGitlink {
			submodules = append(submodules, entryPath)
		}
	}
	owned, ownedError := preflightOnlyOwnedWorkspace(tree, submodules)
	if ownedError != nil {
		return "", "", "", ownedError
	}
	sumFiles := []string{}
	if owned.FromWorkspace {
		sumFiles = append(sumFiles, "go.work.sum")
	}
	for _, module := range owned.Modules {
		sumFiles = append(sumFiles, path.Join(module.Directory, "go.sum"))
	}
	before, beforeError := preflightOnlyReadSums(tree, sumFiles)
	if beforeError != nil {
		return "", "", "", beforeError
	}
	loading := exec.CommandContext(bounded, "go", slices.Concat([]string{"list", "-e", "-deps", "-test", "-f",
		preflightOnlySumsListed}, owned.Patterns())...)
	loading.Dir, loading.Env = tree, environment
	var listed bytes.Buffer
	var loadingErrors bytes.Buffer
	loading.Stdout, loading.Stderr = &listed, &loadingErrors
	loadingError := loading.Run()
	if errors.Is(bounded.Err(), context.DeadlineExceeded) {
		return "", "", fmt.Sprintf("the merge's module sums weren't checked: go list of every module go.work uses ran "+
			"past the type-check's bound of %s and was stopped, so the preflight can't say the integrate job would "+
			"pass it", preflightOnlyVetBound), nil
	}
	after, afterError := preflightOnlyReadSums(tree, sumFiles)
	if afterError != nil {
		return "", "", "", afterError
	}
	written := []string{}
	for _, sumFile := range sumFiles {
		held, wasHeld := before[sumFile]
		now, isHeld := after[sumFile]
		if now == held && isHeld == wasHeld {
			continue
		}
		heldLines := strings.Split(held, "\n")
		added := []string{}
		for line := range strings.SplitSeq(strings.TrimSpace(now), "\n") {
			if line != "" && !slices.Contains(heldLines, line) {
				added = append(added, "    "+line)
			}
		}
		named := sumFile
		if !wasHeld {
			named += ", which the merge doesn't hold,"
		}
		if len(added) == 0 {
			written = append(written, named+" rewritten by go with no line added")
			continue
		}
		written = append(written, named+" gained:\n"+strings.Join(added, "\n"))
	}
	if len(written) > 0 {
		return "", "", fmt.Sprintf("the merge's module sums are incomplete: go list of every module go.work uses, "+
			"offline, wrote what the integrate job's build would write mid-run, and its tree guard refuses a tree "+
			"that moved, after every test passed (#491):\n  %s\nCommit those lines: `go mod download` of the modules "+
			"named and `go work sync`, or the lines themselves, under the `go.work` area for go.work.sum",
			strings.Join(written, "\n  ")), nil
	}
	alone := ""
	if owned.FromWorkspace {
		unchecked, refusal, listError := rootModuleRefused(bounded, tree, environment)
		if listError != nil || refusal != "" {
			return "", "", refusal, listError
		}
		alone = unchecked
	}
	said := listed.String() + loadingErrors.String()
	if preflightOnlyCacheGap.MatchString(said) {
		lacked := []string{}
		for _, match := range preflightOnlyGapModule.FindAllStringSubmatch(said, -1) {
			module := match[1] + "@" + match[2]
			switch {
			case match[3] != "":
				module = match[3]
			case match[4] != "":
				module = match[4]
			}
			if !slices.Contains(lacked, module) {
				lacked = append(lacked, module)
			}
		}
		slices.Sort(lacked)
		if len(lacked) == 0 {
			lacked = append(lacked, "a module go named no path of")
		}
		unchecked := "the module sums (this machine's module cache lacks " + strings.Join(lacked, ", ") + ")"
		if alone != "" {
			unchecked += " and " + alone
		}
		return "its module sums unchecked", unchecked, "", nil
	}
	if loadingError != nil {
		return fmt.Sprintf("its module sums held as far as go list loaded in %s, which go vet says the rest of",
			integrateJobSeconds(time.Since(started))), alone, "", nil
	}
	return "its module sums held in " + integrateJobSeconds(time.Since(started)), alone, "", nil
}

// preflightOnlyReadSums reads each of sumFiles, relative to tree, into what it returns by its name, leaving out a file
// tree doesn't hold, so one go writes afresh is told from one it left empty.
func preflightOnlyReadSums(tree string, sumFiles []string) (map[string]string, error) {
	sums := map[string]string{}
	for _, sumFile := range sumFiles {
		contents, readError := os.ReadFile(filepath.Join(tree, filepath.FromSlash(sumFile)))
		if errors.Is(readError, os.ErrNotExist) {
			continue
		}
		if readError != nil {
			return nil, fmt.Errorf("reading the merge's %s: %w", sumFile, readError)
		}
		sums[sumFile] = string(contents)
	}
	return sums, nil
}

// preflightOnlyOwnedWorkspace is the workspace the gate reads in tree, an export of a merge, refusing a module go.work
// doesn't use as the gate does (readGatedWorkspace), with every module inside one of submodules, the merge's gitlinks,
// left out: an export holds no index for the workspace's reader to find them in, and a module inside one is its
// upstream's.
func preflightOnlyOwnedWorkspace(tree string, submodules []string) (project.Workspace, error) {
	covered, readError := readGatedWorkspace(tree)
	if readError != nil {
		return project.Workspace{}, readError
	}
	owned := project.Workspace{Root: covered.Root, FromWorkspace: covered.FromWorkspace}
	for _, module := range covered.Modules {
		if !slices.ContainsFunc(submodules, func(submodule string) bool {
			return module.Directory == submodule || strings.HasPrefix(module.Directory, submodule+"/")
		}) {
			owned.Modules = append(owned.Modules, module)
		}
	}
	return owned, nil
}

// preflightOnlyGoEnvironment is environment, a pool token's, as the preflight's go commands run in it, the gate's
// (gateEnvironment): the tree's own go.work is the workspace, never one the account names, and the proxy and the
// checksum database are off, as the integrate job's go commands run on its installed module set. The preflight reads no
// network, so a module this machine lacks fails naming it rather than being fetched.
func preflightOnlyGoEnvironment(environment []string) []string {
	return append(gateEnvironment(slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, "GOWORK=") || strings.HasPrefix(variable, "GOPROXY=") ||
			strings.HasPrefix(variable, "GOSUMDB=")
	})), "GOPROXY=off", "GOSUMDB=off")
}

// exportTree writes commit's tree into directory through index, an index of its own, never the repository's: `git
// read-tree` then `git checkout-index`, every file as a checkout writes it (.gitattributes). Each submodule the tree
// pins is written by exportSubmodule, or refused when this machine doesn't hold its pin.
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
		refusal, exportError := exportSubmodule(filepath.Join(top, filepath.FromSlash(submodule)),
			listing.objects[submodule], filepath.Join(directory, filepath.FromSlash(submodule)),
			index+"-"+strings.ReplaceAll(submodule, "/", "-"))
		if exportError != nil || refusal != "" {
			return refusal, exportError
		}
	}
	return "", nil
}

// exportSubmodule makes the submodule pinned at pin readable at place in the export, from checkout, this repository's
// own checkout of it: linked, as most of our worktrees link TypeScript, when checkout's `HEAD` is the pin, so
// its files are read as they are there; else the pin's tree exported from checkout's repository through index, when it
// holds the pin. One it doesn't hold is refused, since the preflight reads no network.
func exportSubmodule(checkout string, pin string, place string, index string) (string, error) {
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
	mainObjects, mainError := copiedTreeObjects(repository, merged.onto)
	if mainError != nil {
		return nil, "", mainError
	}
	mergeObjects, mergeError := copiedTreeObjects(repository, merged.merge)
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
		owned, ownedError := preflightOnlyOwnedWorkspace(tree, submodules)
		if ownedError != nil {
			return nil, "", ownedError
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

// preflightOnlyReplayDirectory is the documentation check's replay store, the preflight's own under the user cache.
func preflightOnlyReplayDirectory() (string, error) {
	cache, cacheError := os.UserCacheDir()
	if cacheError != nil {
		return "", fmt.Errorf("finding the user cache for the preflight's documentation check: %w", cacheError)
	}
	return filepath.Join(cache, "cohere", "preflight-only", "replay"), nil
}

// preflightOnlyDocumentation runs the integrate job's documentation check (checkDocumentation) in tree, merged's
// exported, in environment, the pool token's, and says whether it ran or replayed and its seconds, or refuses: reorg
// C's merge spent 40 minutes of an integration on Shackler to learn its rules.json was stale, which the check says
// here in the job's own words. A pass is recorded under the user cache, keyed as the job keys it (documentationKeyAt),
// and a later preflight whose merge reads the same inputs replays it, as the job's store does. A tree with no
// generator checks nothing and passes, as the job's does.
func preflightOnlyDocumentation(repository string, merged preflightOnlyMerged, tree string, environment []string) (
	string, string, error,
) {
	started := time.Now()
	directory, directoryError := preflightOnlyReplayDirectory()
	if directoryError != nil {
		return "", "", directoryError
	}
	// Set by the check alone, which a replay never calls.
	ran := false
	store := integrateJobReplay{directory: directory, by: merged.merge,
		say: func(line string) { fmt.Fprintf(streams.Errors, "steward: %s\n", line) }}
	code, said := store.run(streams.Errors, "documentation", func(string) (string, []string, error) {
		return documentationKeyAt(repository, merged.merge)
	}, repository, func() (int, string) {
		checkCode, checked := checkDocumentation(tree, func() []string {
			return preflightOnlyGoEnvironment(environment)
		}, nil)
		ran = checked
		return checkCode, map[bool]string{true: "the documentation"}[checked]
	})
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
