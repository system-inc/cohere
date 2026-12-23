package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// submit's heavy checks run on a box Loom chooses, so opening a pull request never waits in line for this machine
// (#zg9frgh). On Dec 22 a submit's checks waited a median of 18 minutes for a token here, and an hour at the most,
// while a box started a job within a minute. What runs there is submit_box_run.go; this is the asking and the reading.
//
// submit asks for one job at the merge the preflight makes, writes down which, says its id and exits, since a job takes
// minutes and nothing here should have to stay awake for it. Loom posts the job's ending on the task, which wakes the
// mind that asked, and the same submit line run again finds the job by the head: green opens the pull request, red says
// what failed. A red is said once and then stands while main does: once main has moved, or with submitAgainFlag, the
// same line asks again, since a red can be a flake's, a box's or main's own. Every red a head had is named in what
// follows it, so a flake is never washed away. When main moved meanwhile the merge is made again and its quick checks
// run again, and the job isn't: the queue tests the real merge, and the pull request says which main the box tested.
//
// Everything about Loom is behind submitLoom (submit_loom.go), so submitBox takes a merge and answers for it.

// submitBoxState is how a merge's checks on a box stand.
type submitBoxState string

const (
	// submitBoxAsked is a job asked just now.
	submitBoxAsked submitBoxState = "Asked"
	// submitBoxRunning is a job asked before that hasn't ended.
	submitBoxRunning submitBoxState = "Running"
	// submitBoxGreen is a job that passed every check and says so of the merge asked about.
	submitBoxGreen submitBoxState = "Green"
	// submitBoxRed is a job a check failed on.
	submitBoxRed submitBoxState = "Red"
	// submitBoxUnavailable is Loom not taking the job, or a box that couldn't run it: the checks run here.
	submitBoxUnavailable submitBoxState = "Unavailable"
)

// submitBoxAnswer is a merge's checks on a box: how they stand, the job, the main its merge was made on, what the box
// said, and why it is unavailable.
type submitBoxAnswer struct {
	state submitBoxState
	job   string
	onto  string
	// reds are the head's earlier jobs that ended red, first to last.
	reds []string
	// said is each check's verdict on a green, and the box's own words on a red.
	said []string
	why  string
}

// submitBoxAsk is what submitBox is asked: the merge, the task it is for, whether the tree tests' gates open, whether a
// red may be asked again with main where it was, and whether nothing may be asked, a dry run.
type submitBoxAsk struct {
	merged     preflightOnlyMerged
	task       string
	opensGates bool
	again      bool
	askNone    bool
}

// submitBoxRecord is the job asked for a head, kept in the user cache by the head's name.
type submitBoxRecord struct {
	Head  string `json:"head"`
	Merge string `json:"merge"`
	Onto  string `json:"onto"`
	Job   string `json:"job"`
	// RedSaid is whether the job's red has been said, without which main moving would replace a red nobody read.
	RedSaid bool `json:"redSaid,omitempty"`
	// Reds are the head's earlier jobs that ended red.
	Reds []string `json:"reds,omitempty"`
}

// submitBoxOpening is the shell a box's job opens with: the proof image's Go, the modules the runner filled for this
// commit, and caches on the machine's disk, since a job's `/tmp` is memory. The job holds its box, so its go commands
// take no token (heldTokenVariable). steward is built and then run, since `go run` exits 1 for any failure and the
// exit says which kind this was.
const submitBoxOpening = `source /opt/loom-proof/environment.sh && export GOPROXY=off GOSUMDB=off GOFLAGS= ` +
	`GOMODCACHE="$LOOM_JOB_GOMODCACHE" TMPDIR="$LOOM_JOB_SCRATCH/tmp" GOCACHE="$LOOM_JOB_SCRATCH/gocache" ` +
	heldTokenVariable + `=` + heldTokenValue + ` && mkdir -p "$TMPDIR" || { echo "` + submitBoxMarker +
	`the box lacks what a proof opens with"; exit 3; }; go build -buildvcs=false -o "$TMPDIR/steward" ` +
	`./command/steward || exit 1; "$TMPDIR/steward" submit ` + submitOnBoxFlag

// submitBoxSize is the least machine a job is placed on: 64 cores, since every test of the module runs there.
const submitBoxSize = "F64"

// submitBoxLogMost is how many lines of a red job's log are said here; the whole log is one command away.
const submitBoxLogMost = 120

// submitBox is how the merge's checks on a box stand: the job asked for its head before, when there was one, and
// otherwise one asked now. Kept is where the head's job is written down. A job that ended without a verdict, stopped or
// lost with its machine, is asked again, and so is a red already said once main has moved, or one ask says to. With
// askNone nothing is asked or written, and a head with no job is submitBoxAsked with no job named.
func submitBox(loom submitLoom, kept string, ask submitBoxAsk) (submitBoxAnswer, error) {
	merged := ask.merged
	record, recordError := readSubmitBoxRecord(kept, merged.head)
	if recordError != nil {
		return submitBoxAnswer{}, recordError
	}
	reds := record.Reds
	if record.Job != "" {
		answer, isVerdict, readError := submitBoxRead(loom, record)
		isRed := answer.state == submitBoxRed
		isAskedAgain := isRed && (ask.again || record.RedSaid && record.Onto != merged.onto)
		if readError != nil || isVerdict && (!isAskedAgain || ask.askNone) {
			if isRed && !record.RedSaid && !ask.askNone {
				record.RedSaid = true
				readError = errors.Join(readError, writeSubmitBoxRecord(kept, record))
			}
			return answer, readError
		}
		if isRed {
			reds = append(slices.Clone(reds), record.Job)
		}
	}
	if ask.askNone {
		return submitBoxAnswer{state: submitBoxAsked, onto: merged.onto}, nil
	}
	command := submitBoxOpening + " " + merged.merge
	if ask.opensGates {
		command += " " + submitOpenGatesFlag
	}
	job, askError := loom.ask(command, ask.task, merged.merge, "submit's checks of "+shortCommit(merged.head)+
		" merged with main at "+shortCommit(merged.onto))
	if askError != nil {
		return submitBoxAnswer{state: submitBoxUnavailable, why: askError.Error()}, nil
	}
	record = submitBoxRecord{Head: merged.head, Merge: merged.merge, Onto: merged.onto, Job: job, Reds: reds}
	if writeError := writeSubmitBoxRecord(kept, record); writeError != nil {
		return submitBoxAnswer{}, fmt.Errorf("%s is asked, and writing it down failed: %w", job, writeError)
	}
	return submitBoxAnswer{state: submitBoxAsked, job: job, onto: merged.onto, reds: reds}, nil
}

// submitBoxRead reads record's job, and whether it says anything: false for one that ended with no verdict.
func submitBoxRead(loom submitLoom, record submitBoxRecord) (submitBoxAnswer, bool, error) {
	answer := submitBoxAnswer{job: record.Job, onto: record.Onto, reds: record.Reds}
	job, readError := loom.read(record.Job)
	if readError != nil {
		return answer, false, fmt.Errorf("%s was asked for this head, and reading it failed: %w", record.Job, readError)
	}
	if job.State != "Ended" {
		answer.state = submitBoxRunning
		return answer, true, nil
	}
	if job.Outcome != "Exit" || job.Exit == nil {
		return answer, false, nil
	}
	log, logError := loom.run(submitLoomReadMost, record.Job, "--log")
	if logError != nil {
		return answer, false, fmt.Errorf("%s ended, and reading its log failed: %w", record.Job, logError)
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	switch *job.Exit {
	case 0:
		// An exit alone proves nothing: the box has to say it passed this very merge.
		if !slices.Contains(lines, submitBoxPassed(record.Merge)) {
			answer.state = submitBoxRed
			answer.said = append([]string{"the job exited 0 and never said every check passed on " +
				shortCommit(record.Merge)}, lastOf(lines, submitBoxLogMost)...)
			return answer, true, nil
		}
		answer.state = submitBoxGreen
		for _, line := range lines {
			said, isSaid := strings.CutPrefix(line, submitBoxMarker)
			if isSaid && line != submitBoxPassed(record.Merge) {
				answer.said = append(answer.said, said)
			}
		}
	case submitBoxNoVerdict:
		answer.state, answer.why = submitBoxUnavailable, record.Job+" couldn't run them: "+lines[len(lines)-1]
	default:
		answer.state, answer.said = submitBoxRed, lastOf(lines, submitBoxLogMost)
	}
	return answer, true, nil
}

// lastOf is the last most of lines.
func lastOf(lines []string, most int) []string {
	return lines[max(0, len(lines)-most):]
}

// submitBoxRecords is the folder the jobs asked for are written down in, under the user cache.
func submitBoxRecords() (string, error) {
	cache, cacheError := os.UserCacheDir()
	if cacheError != nil {
		return "", fmt.Errorf("finding the user cache for submit's jobs: %w", cacheError)
	}
	return filepath.Join(cache, "cohere", "submit"), nil
}

// readSubmitBoxRecord is the job written down for head in kept, and an empty record when none is.
func readSubmitBoxRecord(kept string, head string) (submitBoxRecord, error) {
	contents, readError := os.ReadFile(filepath.Join(kept, head+".json"))
	if errors.Is(readError, fs.ErrNotExist) {
		return submitBoxRecord{}, nil
	}
	if readError != nil {
		return submitBoxRecord{}, readError
	}
	var record submitBoxRecord
	if decodeError := json.Unmarshal(contents, &record); decodeError != nil || record.Head != head {
		return submitBoxRecord{}, fmt.Errorf("%s doesn't read as the job asked for %s: delete it and submit again",
			filepath.Join(kept, head+".json"), shortCommit(head))
	}
	return record, nil
}

// writeSubmitBoxRecord writes record down in kept, in place of any its head had.
func writeSubmitBoxRecord(kept string, record submitBoxRecord) error {
	contents, encodeError := json.Marshal(record)
	if encodeError != nil {
		return encodeError
	}
	if makeError := os.MkdirAll(kept, 0o755); makeError != nil {
		return makeError
	}
	return os.WriteFile(filepath.Join(kept, record.Head+".json"), append(contents, '\n'), 0o644)
}

// submitRuleFolders hold the rules of each language.
var submitRuleFolders = []string{"internal/typescript_language/rules/", "internal/go_language/rules/",
	"internal/text_rules/"}

// submitOpensGates reports whether head adds a package, or adds, moves or removes a rule's file, since onto: the
// changes the gated tree tests catch (whole_tree_readers.Reader.Gate), which skip in a plain run and still say ok.
func submitOpensGates(worktree string, onto string, head string) (bool, error) {
	base, baseError := gitOutput(worktree, "merge-base", onto, head)
	if baseError != nil {
		return false, fmt.Errorf("reading where %s leaves main: %w", shortCommit(head), baseError)
	}
	moved, diffError := gitOutput(worktree, "diff", "--name-status", "--no-renames", "--diff-filter=AD", base, head)
	if diffError != nil {
		return false, fmt.Errorf("reading what %s adds and removes: %w", shortCommit(head), diffError)
	}
	for line := range strings.SplitSeq(moved, "\n") {
		status, changedPath, _ := strings.Cut(line, "\t")
		if !strings.HasSuffix(changedPath, ".go") || slices.Contains(strings.Split(changedPath, "/"), "testdata") {
			continue
		}
		if slices.ContainsFunc(submitRuleFolders, func(folder string) bool {
			return strings.HasPrefix(changedPath, folder)
		}) {
			return true, nil
		}
		if status != "A" {
			continue
		}
		held, heldError := gitOutput(worktree, "ls-tree", "--name-only", base, path.Dir(changedPath)+"/")
		if heldError != nil {
			return false, fmt.Errorf("reading %s before the change: %w", path.Dir(changedPath), heldError)
		}
		if !strings.Contains(held, ".go") {
			return true, nil
		}
	}
	return false, nil
}

// submitLeftToTheJob names what of changed no Linux box checks, each kind with its files, so the pull request says it:
// Swift files, which need a Mac, and test files that only compile on one, which a Linux run leaves out without a word.
func submitLeftToTheJob(worktree string, changed []string) ([]string, error) {
	linux, darwin := build.Default, build.Default
	linux.GOOS, linux.GOARCH = "linux", "amd64"
	darwin.GOOS, darwin.GOARCH = "darwin", "arm64"
	swift := []string{}
	tests := []string{}
	for _, changedPath := range changed {
		if strings.HasSuffix(changedPath, ".swift") {
			swift = append(swift, changedPath)
		}
		if !strings.HasSuffix(changedPath, "_test.go") {
			continue
		}
		directory, name := filepath.Split(filepath.Join(worktree, filepath.FromSlash(changedPath)))
		onLinux, linuxError := linux.MatchFile(directory, name)
		onDarwin, darwinError := darwin.MatchFile(directory, name)
		// A test file the change deletes has nothing to run.
		if errors.Is(linuxError, fs.ErrNotExist) {
			continue
		}
		if matchError := errors.Join(linuxError, darwinError); matchError != nil {
			return nil, fmt.Errorf("reading which machines run %s: %w", changedPath, matchError)
		}
		if onDarwin && !onLinux {
			tests = append(tests, changedPath)
		}
	}
	left := []string{}
	if len(swift) > 0 {
		left = append(left, "its Swift files: "+strings.Join(swift, ", "))
	}
	if len(tests) > 0 {
		left = append(left, "its tests that run on a Mac alone: "+strings.Join(tests, ", "))
	}
	return left, nil
}
