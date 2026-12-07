package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// recordedCountsBefore is a notes folder's loomCountsName as earlier jobs left it, and recordedCountsDuring the lines
// this job's tests appended after it, as the runner's verdict-cache program writes them: `<snapshot> <local> <missed>`.
const (
	recordedCountsBefore = "100 5 3\n900 1 1\n"
	recordedCountsDuring = "7 2 1\n12 0 4\n0 3 0\n"
)

// verdictProgramOver is the runner's verdict-cache program's command line with snapshot behind it and notes as its
// notes folder, in the form runnerVerdictCacheForm matches.
func verdictProgramOver(snapshot string, notes string) string {
	return "/usr/local/sbin/loom-job-runner verdict-cache " + snapshot +
		" --owned /var/lib/loom/jobs/integrate/home/caches/go/1 " + notes
}

// startedOver writes recordedCountsBefore into a fresh notes folder, reads the start of the tests' counts there with
// snapshot behind the program, then appends during, as the tests' go processes would.
func startedOver(test *testing.T, snapshot string, during string) verdictCountsStart {
	test.Helper()
	notes := test.TempDir()
	counts := filepath.Join(notes, loomCountsName)
	if writeError := os.WriteFile(counts, []byte(recordedCountsBefore), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	start := verdictCountsBeforeProgram(verdictProgramOver(snapshot, notes))
	if start.unread != nil || start.offset != int64(len(recordedCountsBefore)) || start.counts != counts {
		test.Fatalf("the start read %+v, want %s at offset %d", start, counts, len(recordedCountsBefore))
	}
	file, openError := os.OpenFile(counts, os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		test.Fatal(openError)
	}
	_, writeError := file.WriteString(during)
	if closeError := file.Close(); writeError != nil || closeError != nil {
		test.Fatalf("appending the tests' counts: %v, %v", writeError, closeError)
	}
	return start
}

// Each column is summed on its own over the lines the tests wrote, those past the file's size before them, never the
// lines earlier jobs left.
func TestVerdictCountsSumEachColumnPastTheOffset(test *testing.T) {
	test.Parallel()
	start := startedOver(test, "/snapshots/main", recordedCountsDuring)
	counts, countsError := readVerdictCounts(start.counts, start.offset)
	want := verdictCounts{snapshot: 19, local: 5, missed: 5}
	if countsError != nil || counts != want {
		test.Errorf("readVerdictCounts reads %+v, %v, want %+v, the columns of the three lines past the offset",
			counts, countsError, want)
	}
}

// The verdicts line says each source it can: the snapshot's, the shared folder's and the missed gets, each column
// summed on its own, beside the packages that ran here; that the program was handed no snapshot; that there was no
// program, a stranger's among them; and a counts file it can't read whole as unread, once, never a sum of the lines
// it could.
func TestTheVerdictsLineSaysWhereTheTestsResultsCameFrom(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		start func(test *testing.T) verdictCountsStart
		ran   int
		read  bool
		want  string
	}{
		{name: "snapshot hits and some ran here", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", recordedCountsDuring)
			},
			want: "verdicts: test-result cache gets: 19 from Loom's snapshot, each one the shared folder missed, " +
				"5 from the shared folder, 5 from neither (about two gets a package), 3 test packages ran here"},
		{name: "two lines summed per column", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", "3 5 1\n2 0 4\n")
			},
			want: "verdicts: test-result cache gets: 5 from Loom's snapshot, each one the shared folder missed, " +
				"5 from the shared folder, 5 from neither (about two gets a package), 3 test packages ran here"},
		{name: "a program handed no snapshot", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "-", recordedCountsDuring)
			},
			want: "verdicts: no snapshot for this job, 3 test packages ran here"},
		{name: "no program", ran: 5, read: true,
			start: func(*testing.T) verdictCountsStart { return verdictCountsBeforeProgram("") },
			want:  "verdicts: no snapshot program, 5 test packages ran here"},
		{name: "a stranger's program", ran: 5, read: true,
			start: func(*testing.T) verdictCountsStart {
				return verdictCountsBeforeProgram("loom-job-runner gocacheprog shared layer")
			},
			want: "verdicts: no snapshot program, 5 test packages ran here"},
		{name: "a malformed line", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", "7 2 1\n12 0\n4 x 1\n")
			},
			want: "verdicts: test-result cache gets unread: 2 of the 3 lines of "},
		{name: "a line cut short", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", "7 2 1\n12 0 4")
			},
			want: "verdicts: test-result cache gets unread: 1 of the 2 lines of "},
		{name: "no line past the offset", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", "")
			},
			want: "verdicts: test-result cache gets unread: "},
		{name: "the packages unread", ran: 0, read: false,
			start: func(*testing.T) verdictCountsStart { return verdictCountsBeforeProgram("") },
			want:  "verdicts: no snapshot program, the test packages that ran here unread"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			said := verdictsSaid(row.start(test), row.ran, row.read)
			if !strings.HasPrefix(said, row.want) {
				test.Errorf("the verdicts line says %q, want %q", said, row.want)
			}
			if strings.HasPrefix(row.want, "verdicts: test-result cache gets unread") &&
				(strings.Contains(said, " 0 from") || strings.Contains(said, " 7 from") ||
					!strings.HasSuffix(said, ", 3 test packages ran here")) {
				test.Errorf("an unread counts file is said as a count, or without what ran here: %q", said)
			}
		})
	}
}

// The verdicts line counts as ran here every package go test ran rather than replayed, in the plain run and the -race
// run both, as sayPackages counts them, and says it on the account with the integrate job's marker.
func TestTheVerdictsLineCountsWhatRanHereFromThePackagesLines(test *testing.T) {
	test.Parallel()
	output := []byte(strings.Join([]string{
		`{"Action":"output","Package":"example.com/replayed","Output":"ok example.com/replayed (cached)\n"}`,
		`{"Action":"pass","Package":"example.com/replayed","Elapsed":0}`,
		`{"Action":"pass","Package":"example.com/ran","Elapsed":1.5}`,
		boxRaceMarker,
		`{"Action":"pass","Package":"example.com/ran","Elapsed":3}`,
	}, "\n") + "\n")
	var account bytes.Buffer
	job := &integrateJobRun{account: bufio.NewWriter(&account), errorStream: discarded()}
	ran, read := job.sayPackages(output)
	job.sayVerdicts(verdictCountsBeforeProgram(""), ran, read)
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	want := integrateJobAccount + "verdicts: no snapshot program, 2 test packages ran here\n"
	if ran != 2 || !read || !strings.Contains(account.String(), want) {
		test.Errorf("sayPackages counts %d ran, read %t, and the account doesn't say %q:\n%s", ran, read, want,
			account.String())
	}
}
