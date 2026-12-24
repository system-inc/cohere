package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/tagged_tests"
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

// submitBoxAsk is what submitBox is asked: the merge, the task it is for, whether the tree tests' gates open, the
// packages a Mac tests (submitMacPackages), whether a red may be asked again with main where it was, and whether
// nothing may be asked, a dry run.
type submitBoxAsk struct {
	merged      preflightOnlyMerged
	task        string
	opensGates  bool
	macPackages []string
	again       bool
	askNone     bool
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
	// Mac is the job asked of a Mac beside this one.
	Mac submitMacRecord `json:"mac,omitzero"`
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

// submitBoxPlace is where a box's job runs: 64 cores at the least, since every test of the module runs there.
var submitBoxPlace = submitLoomPlace{kind: "proof", more: []string{"--size", "F64"}}

// submitBoxLogMost is how many lines of a red job's log are said here; the whole log is one command away.
const submitBoxLogMost = 120

// submitBox is how the merge's checks on a box stand: the job asked for its head before, when there was one, and
// otherwise one asked now. Kept is where the head's job is written down. A job that ended without a verdict, stopped or
// lost with its machine, is asked again, and so is a red already said once main has moved, or one ask says to. A Mac is
// asked beside every box, and its red is the head's as the box's is. With askNone nothing is asked or written, and a
// head with no job is submitBoxAsked with no job named.
func submitBox(loom submitLoom, kept string, ask submitBoxAsk) (submitBoxAnswer, error) {
	merged := ask.merged
	record, recordError := readSubmitBoxRecord(kept, merged.head)
	if recordError != nil {
		return submitBoxAnswer{}, recordError
	}
	reds := record.Reds
	if record.Job != "" {
		answer, isVerdict, readError := submitBoxRead(loom, record)
		if readError == nil {
			answer.mac, readError = submitMacRead(loom, record)
		}
		isRed := answer.isRed()
		isAskedAgain := isRed && (ask.again || record.RedSaid && record.Onto != merged.onto)
		if readError != nil || (isVerdict || isRed) && (!isAskedAgain || ask.askNone) {
			if isRed && !record.RedSaid && !ask.askNone {
				record.RedSaid = true
				readError = errors.Join(readError, writeSubmitBoxRecord(kept, record))
			}
			return answer, readError
		}
		if isRed {
			reds = append(slices.Clone(reds), answer.redJobs()...)
		}
	}
	if ask.askNone {
		return submitBoxAnswer{state: submitBoxAsked, onto: merged.onto,
			mac: submitMacAnswer{submitMacRecord: submitMacRecord{Packages: ask.macPackages}}}, nil
	}
	command := submitBoxOpening + " " + merged.merge
	if ask.opensGates {
		command += " " + submitOpenGatesFlag
	}
	job, askError := loom.ask(submitBoxPlace, command, ask.task, merged.merge, "submit's checks of "+
		shortCommit(merged.head)+" merged with main at "+shortCommit(merged.onto))
	if askError != nil {
		return submitBoxAnswer{state: submitBoxUnavailable, why: askError.Error()}, nil
	}
	record = submitBoxRecord{Head: merged.head, Merge: merged.merge, Onto: merged.onto, Job: job, Reds: reds}
	if writeError := writeSubmitBoxRecord(kept, record); writeError != nil {
		return submitBoxAnswer{}, fmt.Errorf("%s is asked, and writing it down failed: %w", job, writeError)
	}
	// After the box and never beside it, since two asks at once for a merge Loom doesn't hold yet collide pushing it.
	record.Mac = submitMacAsk(loom, merged, ask.task, ask.macPackages)
	if writeError := writeSubmitBoxRecord(kept, record); writeError != nil {
		return submitBoxAnswer{}, fmt.Errorf("%s is asked, and writing the Mac's down failed: %w", job, writeError)
	}
	return submitBoxAnswer{state: submitBoxAsked, job: job, onto: merged.onto, reds: reds,
		mac: submitMacAnswer{submitMacRecord: record.Mac, state: submitBoxAsked}}, nil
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
	state, said, verdictError := submitLoomVerdict(loom, record.Job, *job.Exit, record.Merge)
	answer.state, answer.said = state, said
	if state == submitBoxUnavailable {
		answer.why = record.Job + " couldn't run them: " + strings.Join(said, " ")
	}
	return answer, verdictError == nil, verdictError
}

// submitLoomVerdict is what a job that ended with exit says of merge: a green and each line it marked, a red and the
// end of its log, or submitBoxUnavailable and its last line, for a machine that couldn't run it.
func submitLoomVerdict(loom submitLoom, job string, exit int, merge string) (submitBoxState, []string, error) {
	log, logError := loom.run(submitLoomReadMost, job, "--log")
	if logError != nil {
		return "", nil, fmt.Errorf("%s ended, and reading its log failed: %w", job, logError)
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	switch exit {
	case 0:
		// An exit alone proves nothing: the machine has to say it passed this very merge.
		if !slices.Contains(lines, submitBoxPassed(merge)) {
			return submitBoxRed, append([]string{"the job exited 0 and never said every check passed on " +
				shortCommit(merge)}, lastOf(lines, submitBoxLogMost)...), nil
		}
		marked := []string{}
		for _, line := range lines {
			said, isSaid := strings.CutPrefix(line, submitBoxMarker)
			if isSaid && line != submitBoxPassed(merge) {
				marked = append(marked, said)
			}
		}
		return submitBoxGreen, marked, nil
	case submitBoxNoVerdict:
		return submitBoxUnavailable, lines[len(lines)-1:], nil
	}
	return submitBoxRed, lastOf(lines, submitBoxLogMost), nil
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

// submitLeftToTheJob names what of changed neither the box nor the Mac checks, each kind with its files, so the pull
// request says it: Swift files, which need a toolchain neither sets up, and test files no run on Linux compiles, which
// it leaves out without a word, but for those a Mac ran when isMacGreen.
func submitLeftToTheJob(worktree string, changed []string, isMacGreen bool) ([]string, error) {
	swift := slices.DeleteFunc(slices.Clone(changed), func(changedPath string) bool {
		return !strings.HasSuffix(changedPath, ".swift")
	})
	tests, testsError := tagged_tests.Unbuilt(worktree, changed, tagged_tests.Rows, "linux", "amd64")
	where := "Linux"
	if testsError == nil && isMacGreen {
		where = "Linux or a Mac"
		system, architecture, _ := strings.Cut(macBoxPlatform, "/")
		tests, testsError = tagged_tests.Unbuilt(worktree, tests, tagged_tests.Rows, system, architecture)
	}
	if testsError != nil {
		return nil, testsError
	}
	left := []string{}
	if len(swift) > 0 {
		left = append(left, "its Swift files: "+strings.Join(swift, ", "))
	}
	if len(tests) > 0 {
		left = append(left, "its test files that compile in no run on "+where+": "+strings.Join(tests, ", "))
	}
	return left, nil
}
