package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/steward-go/source/gotest"
)

// loomCountsName is the file in the runner's notes folder, the verdict-cache program's third argument
// (runnerVerdictCacheForm), its verdict-cache program appends a line to as it answers each go process's close:
// `<snapshot> <local> <missed>`, three decimals, the gets the snapshot Loom hands the job answered, the gets the shared
// folder answered and the gets neither did. The program asks the job's own go cache, the shared folder, first and the
// snapshot only on its miss (loom-node's getVerdictCache in verdict_cache.go and get in owned_verdict_cache.go, as of
// its main at bbc5fa49), so every get the snapshot column counts is one the shared folder couldn't answer. The snapshot
// holds test results alone (loom-node's recorder keeps only a test log or a passing package's output,
// verdictsMaybeTestShaped), so its column counts test-result gets, about two for each package go replays from it: its
// test log, then its output. It is no count of packages, and the line says which it is. A job's own lines are those
// past the file's size before its tests: a Mac runs one job at a time, of any kind (loom-node's jobRangeQuiet refuses a
// start while any job account's process lives), and the runner removes the notes folder at a job's end, so the file
// holds this job's lines alone, and the offset guards against any it doesn't. steward-go reads the file
// (gotest.ReadVerdictCounts); where it is, the runner's, is cohere's to know.
const loomCountsName = ".loom-counts"

// verdictCountsStart is where the tests' test-result cache gets are counted, read before the tests' script runs:
// program is the runner's verdict-cache program when it serves the tests' Go cache and empty when none does, snapshot
// its snapshot, `-` when Loom hands none, and counts the notes folder's loomCountsName with its size then, 0 when it
// wasn't there yet (gotest.VerdictCountsBefore). saved is the same of the loomSavedName beside it. unread is why either
// size couldn't be read.
type verdictCountsStart struct {
	program  string
	snapshot string
	counts   gotest.VerdictCountsStart
	saved    gotest.VerdictCountsStart
	unread   error
}

// verdictCountsBefore reads where the tests' test-result cache gets are counted, before the tests' script runs.
func (job *integrateJobRun) verdictCountsBefore() verdictCountsStart {
	return verdictCountsBeforeProgram(job.verdictProgram)
}

// verdictCountsBeforeProgram is verdictCountsBefore of program, the runner's verdict-cache program's command line or
// empty, the counts file's size read now.
func verdictCountsBeforeProgram(program string) verdictCountsStart {
	match := runnerVerdictCacheProgram.FindStringSubmatch(program)
	if match == nil {
		return verdictCountsStart{}
	}
	start := verdictCountsStart{program: program, snapshot: match[1]}
	counts, countsError := gotest.VerdictCountsBefore(filepath.Join(match[3], loomCountsName))
	saved, savedError := gotest.VerdictCountsBefore(filepath.Join(match[3], loomSavedName))
	start.counts, start.saved, start.unread = counts, saved, errors.Join(countsError, savedError)
	return start
}

// verdictsSaid is the integrate job's line of where its tests' results came from, without integrateJobAccount: the
// test-result cache gets Loom's snapshot answered, each one the shared folder missed since it is asked only then,
// those the shared folder answered and those neither did (gotest.ReadVerdictCounts), beside ran, the test packages
// the tests' go test ran here rather than replayed, plain and -race (sayPackagesOf), or, when read is false, that those
// are unread. With no snapshot program, or one handed no snapshot, it says which, never a 0 in place of either, and a
// counts file it couldn't read whole it says as unread, never a sum of the lines it could. The line ends on the minutes
// the snapshot's answers saved (readVerdictsSaved) and how many results it held (snapshotHeldSaid). counts are
// the gets and the savings it says, nil when it says none.
func verdictsSaid(start verdictCountsStart, ran int, read bool) (said string, counts *jobVerdictCounts) {
	ranHere := fmt.Sprintf("%d test packages ran here", ran)
	if !read {
		ranHere = "the test packages that ran here unread"
	}
	switch {
	case start.program == "":
		return "verdicts: no snapshot program, " + ranHere, nil
	case start.snapshot == "-":
		return "verdicts: no snapshot for this job, " + ranHere, nil
	case start.unread != nil:
		// The library's error says it was the size before the tests that couldn't be read.
		return fmt.Sprintf(
			"verdicts: test-result cache gets unread: %v, %s",
			start.unread,
			ranHere,
		), nil
	}
	gets, getsError := gotest.ReadVerdictCounts(start.counts)
	if getsError != nil {
		return fmt.Sprintf(
			"verdicts: test-result cache gets unread: %v, %s",
			getsError,
			ranHere,
		), nil
	}
	counts = &jobVerdictCounts{gets: gets}
	saved, savedError := readVerdictsSaved(start.saved, gets.Snapshot)
	if savedError == nil {
		counts.saved = &saved
	}
	return fmt.Sprintf(
		"verdicts: test-result cache gets: %d from Loom's snapshot, each one the shared folder missed, "+
			"%d from the shared folder, %d from neither (about two gets a package), %s, %s, %s",
		gets.Snapshot,
		gets.Local,
		gets.Missed,
		ranHere,
		verdictsSavedSaid(saved, savedError),
		snapshotHeldSaid(filepath.Join(filepath.Dir(start.counts.Path), loomSnapshotName)),
	), counts
}

// sayVerdicts says verdictsSaid on the integrate job's account, beside its packages lines, and keeps the gets and the
// savings it says for the Tests step's Counts (testsStep writes them with jobVerdictCounts.WriteCounts).
func (job *integrateJobRun) sayVerdicts(start verdictCountsStart, ran int, read bool) {
	said, counts := verdictsSaid(start, ran, read)
	job.say("%s", said)
	job.verdictCounts = counts
}

// besideNotesName is the folder under the job's scratch that holds the notes folders verdictCountsApart makes.
const besideNotesName = "beside-notes"

// verdictCountsApart is environment with the runner's verdict-cache program, when its `GOCACHEPROG` is that program
// (runnerVerdictCacheProgram), handed a notes folder of its own made under scratch in place of the runner's, its
// snapshot and its owned folder kept, and that folder, which its caller removes. So the go processes of a check beside
// the tests (startBeside) read the cache the tests read, and append their counts to a loomCountsName of their own,
// never the one the tests' counts are read from past its size before them (verdictCountsBefore): the program finds the
// file by that argument alone. Any other environment is returned as it is, with no folder.
//
// The folder lies in besideNotesName, made here and left, so neither making it nor removing it while the tests run
// changes scratch, which holds the tests' temporary directory (testsTemporary). A cohere run takes a folder on the way
// to its project for one put there mid-run when both it and the folder holding it changed since the run began
// (stepsPlacedSince), and keeps no record. The tests change their temporary directory all the time, so with scratch
// changing too, a test that waits for a run to replay is red with nothing wrong (#d8er4m1).
func verdictCountsApart(environment []string, scratch string) ([]string, string, error) {
	match := runnerVerdictCacheProgram.FindStringSubmatch(strings.TrimSpace(environmentValue(environment,
		"GOCACHEPROG")))
	if match == nil {
		return environment, "", nil
	}
	holding := filepath.Join(scratch, besideNotesName)
	if makeError := os.MkdirAll(holding, 0o755); makeError != nil {
		return environment, "", makeError
	}
	notes, makeError := os.MkdirTemp(holding, "notes-")
	if makeError != nil {
		return environment, "", makeError
	}
	// The program's command line is split at its spaces (runnerVerdictCacheForm), so its folder can hold none.
	if strings.Contains(notes, " ") {
		return environment, "", errors.Join(fmt.Errorf("its notes folder %s holds a space, which the program's "+
			"command line can't carry", notes), os.Remove(notes))
	}
	apart := slices.DeleteFunc(slices.Clone(environment), func(variable string) bool {
		return strings.HasPrefix(variable, "GOCACHEPROG=")
	})
	return append(apart, "GOCACHEPROG="+strings.TrimSuffix(match[0], match[3])+notes), notes, nil
}
