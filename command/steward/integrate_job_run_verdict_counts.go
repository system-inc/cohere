package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/system-inc/steward-go/source/steward"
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
// holds this job's lines alone, and the offset guards against any it doesn't.
const loomCountsName = ".loom-counts"

// The Counts the Tests step reports of loomCountsName's columns summed (countVerdicts), named as Loom's framed report
// reader reads them, exactly these, on the Tests step or none (IntegrateJobFramedReport.ts on loom main). The reader
// leaves the whole group out when a name comes twice, so each goes out once.
const (
	verdictsSnapshotCount = "VerdictsSnapshot"
	verdictsLocalCount    = "VerdictsLocal"
	verdictsMissedCount   = "VerdictsMissed"
)

// verdictCountsStart is where the tests' test-result cache gets are counted, read before the tests' script runs:
// program is the runner's verdict-cache program when it serves the tests' Go cache and empty when none does, snapshot
// its snapshot, `-` when Loom hands none, counts the notes folder's loomCountsName and offset its size then, 0 when it
// wasn't there yet. unread is why its size couldn't be read.
type verdictCountsStart struct {
	program  string
	snapshot string
	counts   string
	offset   int64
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
	start := verdictCountsStart{program: program, snapshot: match[1], counts: filepath.Join(match[3], loomCountsName)}
	information, statError := os.Stat(start.counts)
	switch {
	case errors.Is(statError, fs.ErrNotExist):
	case statError != nil:
		start.unread = statError
	default:
		start.offset = information.Size()
	}
	return start
}

// verdictCounts is a loomCountsName file's three columns, each summed over its lines.
type verdictCounts struct {
	snapshot uint64
	local    uint64
	missed   uint64
}

// readVerdictCounts is each column of counts, a loomCountsName file, summed over its lines past offset, its size
// before the tests: the gets Loom's snapshot answered during them, those the shared folder answered and those neither
// did. A line that isn't three decimals makes the sums unread, the error naming the first such line and how many there
// were, never a sum of the rest: the program writes every line whole, so one that isn't is a writer this reader
// doesn't know. So does a file shorter than offset, or one with no line past it, since every go process the tests ran
// writes one.
func readVerdictCounts(counts string, offset int64) (verdictCounts, error) {
	file, openError := os.Open(counts)
	if openError != nil {
		return verdictCounts{}, openError
	}
	// Ignored: the file is only read.
	defer file.Close()
	information, statError := file.Stat()
	if statError != nil {
		return verdictCounts{}, statError
	}
	if information.Size() < offset {
		return verdictCounts{}, fmt.Errorf("%s is %d bytes, shorter than the %d it was before the tests", counts,
			information.Size(), offset)
	}
	if _, seekError := file.Seek(offset, io.SeekStart); seekError != nil {
		return verdictCounts{}, seekError
	}
	written, readError := io.ReadAll(file)
	if readError != nil {
		return verdictCounts{}, readError
	}
	if len(written) == 0 {
		return verdictCounts{}, fmt.Errorf("%s has no line past byte %d, the tests' go processes wrote none", counts,
			offset)
	}
	// Every line ends in a newline, so the text after the last one is empty, and anything else is a line cut short.
	lines := strings.Split(string(written), "\n")
	cut := lines[len(lines)-1]
	lines = lines[:len(lines)-1]
	sum, malformed := verdictCounts{}, []string{}
	for _, line := range lines {
		columns, isCounts := countsColumns(line)
		if !isCounts {
			malformed = append(malformed, line)
			continue
		}
		sum.snapshot += columns.snapshot
		sum.local += columns.local
		sum.missed += columns.missed
	}
	if cut != "" {
		lines, malformed = append(lines, cut), append(malformed, cut)
	}
	if len(malformed) > 0 {
		return verdictCounts{}, fmt.Errorf(
			"%d of the %d lines of %s past byte %d aren't three decimals and a newline, the first %q",
			len(malformed), len(lines), counts, offset, malformed[0])
	}
	return sum, nil
}

// countsColumns is line's three columns, the gets Loom's snapshot answered, those the shared folder answered and those
// neither did, and whether line is a loomCountsName line: three decimals with one space between each.
func countsColumns(line string) (verdictCounts, bool) {
	columns := strings.Split(line, " ")
	if len(columns) != 3 {
		return verdictCounts{}, false
	}
	figures := []uint64{}
	for _, column := range columns {
		// ParseUint takes only digits in base 10, never a sign, a space or an underscore.
		figure, parseError := strconv.ParseUint(column, 10, 63)
		if parseError != nil {
			return verdictCounts{}, false
		}
		figures = append(figures, figure)
	}
	return verdictCounts{snapshot: figures[0], local: figures[1], missed: figures[2]}, true
}

// verdictsSaid is the integrate job's line of where its tests' results came from, without integrateJobAccount: the
// test-result cache gets Loom's snapshot answered, each one the shared folder missed since it is asked only then,
// those the shared folder answered and those neither did (readVerdictCounts), beside ran, the test packages the
// tests' go test ran here rather than replayed, plain and -race (sayPackages), or, when read is false, that those are
// unread. With no snapshot program, or one handed no snapshot, it says which, never a 0 in place of either. counts
// are the gets it says, nil when it says none.
func verdictsSaid(start verdictCountsStart, ran int, read bool) (said string, counts *verdictCounts) {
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
		return fmt.Sprintf(
			"verdicts: test-result cache gets unread: %v before the tests, %s",
			start.unread,
			ranHere,
		), nil
	}
	gets, getsError := readVerdictCounts(start.counts, start.offset)
	if getsError != nil {
		return fmt.Sprintf(
			"verdicts: test-result cache gets unread: %v, %s",
			getsError,
			ranHere,
		), nil
	}
	return fmt.Sprintf(
		"verdicts: test-result cache gets: %d from Loom's snapshot, each one the shared folder missed, "+
			"%d from the shared folder, %d from neither (about two gets a package), %s",
		gets.snapshot,
		gets.local,
		gets.missed,
		ranHere,
	), &gets
}

// sayVerdicts says verdictsSaid on the integrate job's account, beside its packages lines, and keeps the gets it
// says for the Tests step's Counts (countVerdicts).
func (job *integrateJobRun) sayVerdicts(start verdictCountsStart, ran int, read bool) {
	said, counts := verdictsSaid(start, ran, read)
	job.say("%s", said)
	job.verdictCounts = counts
}

// countVerdicts reports the gets the verdicts line said, each column once as its Count on stepContext, the Tests
// step's, and nothing when the line said none: no snapshot program, no snapshot, or the counts unread. The first
// Count the report couldn't take is the error, and none is written after it.
func (job *integrateJobRun) countVerdicts(stepContext *steward.Context) error {
	if job.verdictCounts == nil {
		return nil
	}
	for _, count := range []struct {
		name  string
		value uint64
	}{
		{name: verdictsSnapshotCount, value: job.verdictCounts.snapshot},
		{name: verdictsLocalCount, value: job.verdictCounts.local},
		{name: verdictsMissedCount, value: job.verdictCounts.missed},
	} {
		if countError := stepContext.Count(count.name, count.value); countError != nil {
			return fmt.Errorf("the Tests step's %s count couldn't be reported: %w", count.name, countError)
		}
	}
	return nil
}
