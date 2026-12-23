package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// recordedCountsBefore is a notes folder's loomCountsName as earlier jobs left it, and recordedCountsDuring the lines
// this job's tests appended after it, as the runner's verdict-cache program writes them: `<snapshot> <local> <missed>`.
const (
	recordedCountsBefore = "100 5 3\n900 1 1\n"
	recordedCountsDuring = "7 2 1\n12 0 4\n0 3 0\n"
)

// recordedSavedBefore and recordedSavedDuring are the same of its loomSavedName, `<import path> <seconds>`: 90 seconds
// over three package runs in this job, two of them one package's plain and -race.
const (
	recordedSavedBefore = "example.com/earlier 600\n"
	recordedSavedDuring = "example.com/a 12.5\nexample.com/b 7\nexample.com/a 70.5\n"
)

// verdictProgramOver is the runner's verdict-cache program's command line with snapshot behind it and notes as its
// notes folder, in the form runnerVerdictCacheForm matches.
func verdictProgramOver(snapshot string, notes string) string {
	return "/usr/local/sbin/loom-job-runner verdict-cache " + snapshot +
		" --owned /var/lib/loom/jobs/integrate/home/caches/go/1 " + notes
}

// startedOver writes recordedCountsBefore into a fresh notes folder, reads the start of the tests' counts there with
// snapshot behind the program, then appends during, as the tests' go processes would.
// The runner's saved file beside it holds recordedSavedBefore, then recordedSavedDuring.
func startedOver(test *testing.T, snapshot string, during string) verdictCountsStart {
	test.Helper()
	return startedSaving(test, snapshot, during, recordedSavedDuring)
}

// startedSaving is startedOver with savedDuring as what the runner appends to its saved file during the tests.
func startedSaving(test *testing.T, snapshot string, during string, savedDuring string) verdictCountsStart {
	test.Helper()
	notes := test.TempDir()
	counts := filepath.Join(notes, loomCountsName)
	saved := filepath.Join(notes, loomSavedName)
	for path, before := range map[string]string{counts: recordedCountsBefore, saved: recordedSavedBefore} {
		if writeError := os.WriteFile(path, []byte(before), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	start := verdictCountsBeforeProgram(verdictProgramOver(snapshot, notes))
	if start.unread != nil || start.counts.Offset != int64(len(recordedCountsBefore)) || start.counts.Path != counts {
		test.Fatalf("the start read %+v, want %s at offset %d", start, counts, len(recordedCountsBefore))
	}
	for path, appended := range map[string]string{counts: during, saved: savedDuring} {
		file, openError := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
		if openError != nil {
			test.Fatal(openError)
		}
		_, writeError := file.WriteString(appended)
		if closeError := file.Close(); writeError != nil || closeError != nil {
			test.Fatalf("appending to %s: %v, %v", path, writeError, closeError)
		}
	}
	return start
}

// The verdicts line says each source it can: the snapshot's, the shared folder's and the missed gets, as steward-go
// sums them over the lines past the file's size before the tests, beside the packages that ran here; that the program
// was handed no snapshot; that there was no program, a stranger's among them; and a counts file steward-go can't read
// as unread, once, never as a count.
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
				"5 from the shared folder, 5 from neither (about two gets a package), 3 test packages ran here, " +
				"about 1.5 minutes saved by Loom's snapshot, the time its 3 package runs took when recorded"},
		{name: "a snapshot that answered nothing", ran: 3, read: true,
			start: func(test *testing.T) verdictCountsStart {
				return startedSaving(test, "/snapshots/main", "0 5 5\n", "")
			},
			want: "verdicts: test-result cache gets: 0 from Loom's snapshot, each one the shared folder missed, " +
				"5 from the shared folder, 5 from neither (about two gets a package), 3 test packages ran here, " +
				"no package run saved by Loom's snapshot"},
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
			said, counts := verdictsSaid(row.start(test), row.ran, row.read)
			if !strings.HasPrefix(said, row.want) {
				test.Errorf("the verdicts line says %q, want %q", said, row.want)
			}
			saysGets := strings.HasPrefix(row.want, "verdicts: test-result cache gets: ")
			if (counts != nil) != saysGets {
				test.Errorf("the verdicts line %q hands back the gets %+v, want them exactly when it says them",
					said, counts)
			}
			if strings.HasPrefix(row.want, "verdicts: test-result cache gets unread") &&
				(strings.Contains(said, " 0 from") || strings.Contains(said, " 7 from") ||
					!strings.HasSuffix(said, ", 3 test packages ran here")) {
				test.Errorf("an unread counts file is said as a count, or without what ran here: %q", said)
			}
		})
	}
}

// Savings the runner named no package for, or named in a line it never writes, are unread, with why, and never minutes.
func TestSavingsTheRunnerDidNotNameAreUnread(test *testing.T) {
	test.Parallel()
	for name, appended := range map[string]string{
		"no line":              "",
		"a line cut short":     "example.com/a 12.5",
		"seconds with a unit":  "example.com/a 12.5s\n",
		"no seconds":           "example.com/a\n",
		"one good and one not": "example.com/a 12.5\nexample.com/b -7\n",
	} {
		said, counts := verdictsSaid(startedSaving(test, "/snapshots/main", recordedCountsDuring, appended), 3, true)
		if !strings.Contains(said, "the minutes Loom's snapshot saved unread: ") ||
			strings.Contains(said, "minutes saved by") || counts == nil || counts.saved != nil {
			test.Errorf("%s: the line says %q and hands back %+v, want the savings unread beside the gets", name, said,
				counts)
		}
	}
}

// The verdicts line ends on how many results Loom's snapshot held, by the runner's note, so an empty snapshot never
// reads like one nothing was needed from. Whatever isn't a number, a missing note and an empty one still being written
// among it, is unread, never an empty snapshot.
func TestTheVerdictsLineSaysWhatTheSnapshotHeld(test *testing.T) {
	test.Parallel()
	const unread = "how many results the snapshot held unread: "
	for _, row := range []struct {
		name  string
		note  string
		noted bool
		want  string
	}{
		{name: "results", note: "1824\n", noted: true, want: "the snapshot held 1824 results"},
		{name: "none", note: "0", noted: true, want: "the snapshot was empty"},
		{name: "a snapshot that didn't open", note: "unread", noted: true,
			want: unread + `.loom-snapshot holds "unread"`},
		{name: "a note being written", noted: true, want: unread + `.loom-snapshot holds ""`},
		{name: "less than none", note: "-3", noted: true, want: unread + `.loom-snapshot holds "-3"`},
		{name: "no note", want: unread + "open "},
	} {
		start := startedSaving(test, "/snapshots/main", "0 5 5\n", "")
		if row.noted {
			note := filepath.Join(filepath.Dir(start.counts.Path), ".loom-snapshot")
			if writeError := os.WriteFile(note, []byte(row.note), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		said, counts := verdictsSaid(start, 3, true)
		if !strings.Contains(said, ", no package run saved by Loom's snapshot, "+row.want) || counts == nil ||
			strings.Contains(said, "empty") != (row.note == "0") {
			test.Errorf("%s: the line says %q, want it to end on %q", row.name, said, row.want)
		}
	}
}

// The verdicts line counts as ran here every package go test ran rather than replayed, in the plain run and the -race
// run both, as sayPackagesOf counts them, and says it on the account with the integrate job's marker.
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
	ran, read := job.sayPackagesOf(scriptTestsRun(output))
	job.sayVerdicts(verdictCountsBeforeProgram(""), ran, read)
	if flushError := job.account.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	want := integrateJobAccount + "verdicts: no snapshot program, 2 test packages ran here\n"
	if ran != 2 || !read || !strings.Contains(account.String(), want) {
		test.Errorf("sayPackagesOf counts %d ran, read %t, and the account doesn't say %q:\n%s", ran, read, want,
			account.String())
	}
}

// testsStepCounts runs run as cohere's Tests step through the library and reads the report it writes back, answering
// the Counts it holds, in the order written, and the report's text for a failure to show.
func testsStepCounts(test *testing.T, run func(stepContext *steward.Context) error) ([]report.Count, []byte) {
	test.Helper()
	project := steward.Project{Name: "cohere", Verify: &steward.Command{Steps: []steward.Step{{Name: "Tests",
		Phase: report.PhaseTest, Run: run}}}}
	var output bytes.Buffer
	environment := steward.Environment{StandardOutput: &output, StandardError: &output,
		Variables: map[string]string{}, WorkingDirectory: test.TempDir(), Now: time.Now}
	reported := filepath.Join(test.TempDir(), "report.jsonl")
	exit := steward.Run(project, []string{"verify", "--report", reported}, environment)
	if exit != 0 {
		test.Fatalf("the steps exited %d, want 0:\n%s", exit, output.String())
	}
	contents, readError := os.ReadFile(reported)
	if readError != nil {
		test.Fatal(readError)
	}
	result, readFileError := report.ReadFile(bytes.NewReader(contents), report.ReadOptions{Exit: &exit})
	if readFileError != nil || result.Answer != report.AnswerRead {
		test.Fatalf("the report doesn't read (%v, %v):\n%s", readFileError, result.Refusal, contents)
	}
	counts := []report.Count{}
	for _, object := range result.Objects {
		if count, isCount := object.Object.(report.Count); isCount {
			counts = append(counts, count)
		}
	}
	return counts, contents
}

// sameCounts reports whether got holds want's Counts in its order, each by its name, value and step.
func sameCounts(got []report.Count, want []report.Count) bool {
	return slices.EqualFunc(got, want, func(got report.Count, want report.Count) bool {
		return got.Name == want.Name && got.Value == want.Value && got.Step != nil && *got.Step == *want.Step
	})
}

// The Tests step reports the gets the verdicts line says as three Counts on the Tests step, and the whole seconds the
// snapshot saved as a fourth when those were read, each name once, since
// Loom's framed report reader leaves the group out when a name comes twice; and none when the line says none: the
// counts unread, no snapshot, or no snapshot program. The step runs what testsStep runs after the tests, the verdicts
// line and then its Counts, through the library, and the report it writes is read back.
func TestTheTestsStepReportsTheVerdictCountsOnceEach(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		start func(test *testing.T) verdictCountsStart
		want  []report.Count
	}{
		{name: "the gets read",
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", recordedCountsDuring)
			},
			want: []report.Count{
				{Name: gotest.CountVerdictsSnapshot, Value: 19, Step: new("Tests")},
				{Name: gotest.CountVerdictsLocal, Value: 5, Step: new("Tests")},
				{Name: gotest.CountVerdictsMissed, Value: 5, Step: new("Tests")},
				{Name: countVerdictsSavedSeconds, Value: 90, Step: new("Tests")},
			}},
		{name: "the gets read and the savings not",
			start: func(test *testing.T) verdictCountsStart {
				return startedSaving(test, "/snapshots/main", recordedCountsDuring, "")
			},
			want: []report.Count{
				{Name: gotest.CountVerdictsSnapshot, Value: 19, Step: new("Tests")},
				{Name: gotest.CountVerdictsLocal, Value: 5, Step: new("Tests")},
				{Name: gotest.CountVerdictsMissed, Value: 5, Step: new("Tests")},
			}},
		{name: "the counts unread",
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "/snapshots/main", "")
			},
			want: []report.Count{}},
		{name: "no snapshot",
			start: func(test *testing.T) verdictCountsStart {
				return startedOver(test, "-", recordedCountsDuring)
			},
			want: []report.Count{}},
		{name: "no snapshot program",
			start: func(*testing.T) verdictCountsStart { return verdictCountsBeforeProgram("") },
			want:  []report.Count{}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			start := row.start(test)
			job := &integrateJobRun{account: bufio.NewWriter(&bytes.Buffer{}), errorStream: discarded()}
			counts, contents := testsStepCounts(test, func(stepContext *steward.Context) error {
				job.sayVerdicts(start, 3, true)
				if job.verdictCounts == nil {
					return nil
				}
				return job.verdictCounts.WriteCounts(stepContext)
			})
			if !sameCounts(counts, row.want) {
				test.Errorf("the report holds the Counts %s, want %s:\n%s", countsSaid(counts), countsSaid(row.want),
					contents)
			}
		})
	}
}

// countsSaid is counts as a failure says them, each its name, value and step.
func countsSaid(counts []report.Count) string {
	said := []string{}
	for _, count := range counts {
		step := "no step"
		if count.Step != nil {
			step = *count.Step
		}
		said = append(said, fmt.Sprintf("%s=%d on %s", count.Name, count.Value, step))
	}
	return "[" + strings.Join(said, ", ") + "]"
}
