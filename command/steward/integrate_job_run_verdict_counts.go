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
)

// loomCountsName is the file in the runner's notes folder, the verdict-cache program's third argument
// (runnerVerdictCacheForm), its verdict-cache program appends a line to as it answers each go process's close:
// `<snapshot> <local> <missed>`, three decimals, the gets the snapshot Loom hands the job answered, the gets the shared
// folder answered and the gets neither did. The snapshot holds test results alone (loom-node's recorder keeps only a
// test log or a passing package's output, verdictsMaybeTestShaped), so its column counts test-result gets, about two
// for each package go replays from it: its test log, then its output. It is no count of packages, and the line says
// which it is. A job's own lines are those past the file's size before its tests: a Mac runs one job at a time, of any
// kind (loom-node's jobRangeQuiet refuses a start while any job account's process lives), and the runner removes the
// notes folder at a job's end, so the file holds this job's lines alone, and the offset guards against any it doesn't.
const loomCountsName = ".loom-counts"

// verdictCountsStart is where the tests' answers from Loom's snapshot are counted, read before the tests' script runs:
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

// verdictCountsBefore reads where the tests' answers from Loom's snapshot are counted, before the tests' script runs.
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

// snapshotVerdicts is the sum of the snapshot column over the lines of counts, a loomCountsName file, past offset, its
// size before the tests: the gets Loom's snapshot answered during them. A line that isn't three decimals makes the sum
// unread, the error naming the first such line and how many there were, never a sum of the rest: the program writes
// every line whole, so one that isn't is a writer this reader doesn't know. So does a file shorter than offset, or
// one with no line past it, since every go process the tests ran writes one.
func snapshotVerdicts(counts string, offset int64) (int64, error) {
	file, openError := os.Open(counts)
	if openError != nil {
		return 0, openError
	}
	// Ignored: the file is only read.
	defer file.Close()
	information, statError := file.Stat()
	if statError != nil {
		return 0, statError
	}
	if information.Size() < offset {
		return 0, fmt.Errorf("%s is %d bytes, shorter than the %d it was before the tests", counts,
			information.Size(), offset)
	}
	if _, seekError := file.Seek(offset, io.SeekStart); seekError != nil {
		return 0, seekError
	}
	written, readError := io.ReadAll(file)
	if readError != nil {
		return 0, readError
	}
	if len(written) == 0 {
		return 0, fmt.Errorf("%s has no line past byte %d, the tests' go processes wrote none", counts, offset)
	}
	// Every line ends in a newline, so the text after the last one is empty, and anything else is a line cut short.
	lines := strings.Split(string(written), "\n")
	cut := lines[len(lines)-1]
	lines = lines[:len(lines)-1]
	sum, malformed := int64(0), []string{}
	for _, line := range lines {
		snapshot, isCounts := snapshotColumn(line)
		if !isCounts {
			malformed = append(malformed, line)
			continue
		}
		sum += snapshot
	}
	if cut != "" {
		lines, malformed = append(lines, cut), append(malformed, cut)
	}
	if len(malformed) > 0 {
		return 0, fmt.Errorf("%d of the %d lines of %s past byte %d aren't three decimals and a newline, the first %q",
			len(malformed), len(lines), counts, offset, malformed[0])
	}
	return sum, nil
}

// snapshotColumn is line's first column, the gets Loom's snapshot answered, and whether line is a loomCountsName line:
// three decimals with one space between each.
func snapshotColumn(line string) (int64, bool) {
	columns := strings.Split(line, " ")
	if len(columns) != 3 {
		return 0, false
	}
	figures := []int64{}
	for _, column := range columns {
		// ParseUint takes only digits in base 10, never a sign, a space or an underscore.
		figure, parseError := strconv.ParseUint(column, 10, 63)
		if parseError != nil {
			return 0, false
		}
		figures = append(figures, int64(figure))
	}
	return figures[0], true
}

// verdictsSaid is the integrate job's line of where its tests' results came from, without integrateJobAccount: the
// gets Loom's snapshot answered (snapshotVerdicts) beside ran, the test packages the tests' go test ran here rather
// than replayed, plain and -race (sayPackages), or, when read is false, that those are unread. With no snapshot
// program, or one handed no snapshot, it says which, never a 0 in place of either.
func verdictsSaid(start verdictCountsStart, ran int, read bool) string {
	ranHere := fmt.Sprintf("%d test packages ran here", ran)
	if !read {
		ranHere = "the test packages that ran here unread"
	}
	switch {
	case start.program == "":
		return "verdicts: no snapshot program, " + ranHere
	case start.snapshot == "-":
		return "verdicts: no snapshot for this job, " + ranHere
	case start.unread != nil:
		return fmt.Sprintf(
			"verdicts: test-result cache gets from Loom's snapshot unread: %v before the tests, %s",
			start.unread,
			ranHere,
		)
	}
	snapshot, snapshotError := snapshotVerdicts(start.counts, start.offset)
	if snapshotError != nil {
		return fmt.Sprintf(
			"verdicts: test-result cache gets from Loom's snapshot unread: %v, %s",
			snapshotError,
			ranHere,
		)
	}
	return fmt.Sprintf("verdicts: %d test-result cache gets from Loom's snapshot, %s", snapshot, ranHere)
}

// sayVerdicts says verdictsSaid on the integrate job's account, beside its packages lines.
func (job *integrateJobRun) sayVerdicts(start verdictCountsStart, ran int, read bool) {
	job.say("%s", verdictsSaid(start, ran, read))
}
