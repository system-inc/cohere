//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The measurement waits for her CPU to settle before its runs (#s7esk3t, #x9a988v): the integrate job's own build of
// steward and the script's own build of cohere load her just before. It samples her CPU, as the runs' sampler does,
// until her busy cores are at or under performanceQuietShare of her cores, the bound performanceBusy holds a record to,
// and a box still busy is given up on at settleMost. Her one-minute load still reads the build, as it read about 16
// after J-3sh86rd's build, and the block never waits on it. A busy share just past the bound is busy, so the block's
// quarter and performanceQuietShare can't drift apart, and a sample that fails or holds no figures never ends the
// script nor reads as quiet. A block that reaches settleMost says it gave up, with its seconds and her last busy
// cores, which marks her record unsettled, and one that settled never says so. After a sample that doesn't read it
// waits settlePause before the next, so a missing iostat, which fails at once, never spins.
func TestTheMeasurementWaitsForItsOwnBuildToSettle(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the measurement is a bash script")
	const cores = 16
	// sample is iostat's last line as cpuSample says it, its idle share the fourth field from the end.
	sample := func(idle string) string { return "3 7 " + idle + " 1.00 1.00 1.00" }
	for _, row := range []struct {
		name    string
		samples []string
		// looks is how many samples the block takes and pauses how many settlePause waits it took between them, on
		// a clock of one second a look and one a pause; said is the idle share it says as her cpu before, and gaveUp
		// what it says after `settle gave up after`, nothing when it settled.
		looks, pauses int
		said, gaveUp  string
	}{
		// 14.4, 8 and then 4 of her 16 cores busy, the last the bound itself.
		{"a build's busy share falling to the bound", []string{sample("10"), sample("50"), sample("75")}, 3, 0,
			"75", ""},
		{"quiet at once", []string{sample("97")}, 1, 0, "97", ""},
		// 4.016 of her 16 cores busy, read at seconds 1, 2 and 3, the last at settleMost.
		{"a busy share just past the bound, never settling", []string{sample("74.9")}, 3, 0, "74.9",
			"3 s, busy 4.02 of 16"},
		// Read at second 1, a pause to 2, and read again at 3.
		{"a sample that fails", []string{"fail"}, 2, 1, "unread", "3 s, busy unread of 16"},
		{"a report with no figures", []string{"us sy id 1m 5m 15m"}, 2, 1, "unread", "3 s, busy unread of 16"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			bin := filepath.Join(directory, "bin")
			if makeError := os.MkdirAll(bin, 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			samples, looked, paused := filepath.Join(directory, "samples"), filepath.Join(directory, "looked"),
				filepath.Join(directory, "paused")
			writeFixtureFile(test, samples, strings.Join(row.samples, "\n")+"\n")
			writeFixtureFile(test, looked, "")
			writeFixtureFile(test, paused, "")
			// The block's clock is its looks and its pauses, a second each, so settleMost is reached at an exact look
			// whatever this box is doing, and nothing waits: date says the seconds so far, and sleep, which the block
			// calls only for settlePause, says the pause it was asked for and returns.
			for name, contents := range map[string]string{
				"sysctl": fmt.Sprintf("#!/bin/sh\n[ \"$2\" = hw.ncpu ] && echo %d\n", cores),
				"date":   "#!/bin/sh\ncat \"$looked\" \"$paused\" | wc -l | tr -d ' '\n",
				"sleep":  "#!/bin/sh\necho \"$1\" >> \"$paused\"\n",
			} {
				if writeError := executable_testing.WriteFile(filepath.Join(bin, name), []byte(contents),
					0o755); writeError != nil {
					test.Fatal(writeError)
				}
			}
			// The last sample stands for every later look, so a box that never settles reads it until settleMost, and
			// one of "fail" fails at once, as a missing iostat does. Past 50 looks it reads quiet, so a block that
			// never gives up ends, its count saying so, rather than hanging the test.
			script := `loadNow() { echo "16.00 9.00 4.00"; }
cpuSample() {
  echo x >> "$looked"
  count=$(wc -l < "$looked" | tr -d ' ')
  [ "$count" -le 50 ] || { echo "3 7 97 1.00 1.00 1.00"; return 0; }
  line=$(sed -n "${count}p" "$samples"); [ -n "$line" ] || line=$(tail -n 1 "$samples")
  [ "$line" != fail ] || return 1
  echo "$line"
}
phase() { echo "phase $1"; }
say() { echo "said $*"; }
` + performanceSettleBlock
			bash := exec.Command("bash", "-c", "set -euo pipefail\n"+script)
			// Only what the block reads: nothing of the machine's own settings, a BASH_ENV or a settle of its own,
			// reaches it.
			bash.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "TMPDIR=" + test.TempDir(), "samples=" + samples,
				"looked=" + looked, "paused=" + paused, "settlePause=7", "settleMost=3"}
			output, bashError := bash.CombinedOutput()
			if bashError != nil || !strings.Contains(string(output), "phase settle\n") {
				test.Fatalf("the block failed or said no settle phase (%v):\n%s", bashError, output)
			}
			looks := strings.Count(string(readMaybeMissing(test, looked)), "x")
			pauses := strings.Fields(string(readMaybeMissing(test, paused)))
			if looks != row.looks || len(pauses) != row.pauses || slices.ContainsFunc(pauses, func(pause string) bool {
				return pause != "7"
			}) {
				test.Errorf("the block sampled %d times with pauses %q and said %q, want %d samples and %d pauses of "+
					"settlePause, 7", looks, pauses, output, row.looks, row.pauses)
			}
			if want := "said cpu before " + row.said + "\n"; !strings.Contains(string(output), want) {
				test.Errorf("the block said %q, want it to say %q", output, want)
			}
			gaveUp := ""
			if _, after, found := strings.Cut(string(output), "said settle gave up after "); found {
				gaveUp, _, _ = strings.Cut(after, "\n")
			}
			if gaveUp != row.gaveUp {
				test.Errorf("the block said it gave up after %q, want %q:\n%s", gaveUp, row.gaveUp, output)
			}
		})
	}
}

// A box whose runs were sampled is judged by what other processes used of her cores while the runs ran, alone
// (#x9a988v): her one-minute load before mostly reads the measurement's own build, about 16 on her 16 cores after
// J-3sh86rd's, so with others quiet she is quiet, and with others busy she is busy. A record with no samples, as every
// record from before them, is still judged by her load before and after, so a high load before reads busy. A record
// whose settle gave up on her busy cores is busy however little others used across the runs, as a job holding 8 of
// her cores that stops 20 s into them averages 2 (the Go Square's must on #239), and one whose settle read no sample
// is judged by her load before as well, read once the settle's wait has let the build's load decay.
func TestABoxIsJudgedByWhatOthersUsedWhileTheRunsRan(test *testing.T) {
	test.Parallel()
	// Half a core of others, and more than the 4 of her 16 cores her bound gives them, and 8 of her cores still busy
	// when the settle gave up.
	quietOthers, busyOthers, stillBusy := 0.5, 5.1, 8.0
	averagedOthers := 2.0
	for _, row := range []struct {
		name    string
		machine performanceMachine
		busy    string
	}{
		{"sampled, others quiet, a build's load before", performanceMachine{Name: performanceBox, Cores: 16,
			LoadBefore: []float64{16.2, 9.1, 4.3}, LoadAfter: []float64{8.8, 7.0, 4.9}, OthersCores: &quietOthers}, ""},
		{"sampled, others busy, a quiet load before", performanceMachine{Name: performanceBox, Cores: 16,
			LoadBefore: []float64{1.1, 1.0, 1.0}, LoadAfter: []float64{3.0, 2.0, 1.5}, OthersCores: &busyOthers},
			"other processes used 5.10 of her 16 cores on average while it ran, where a quiet box gives them at " +
				"most 4.00"},
		{"unsampled, a high load before", performanceMachine{Name: performanceBox, Cores: 16,
			LoadBefore: []float64{16.2, 9.1, 4.3}, LoadAfter: []float64{1.0, 1.0, 1.0}},
			"her one-minute load 16.20 before and 1.00 after on 16 cores, where a quiet box stays at or under 4.00"},
		{"sampled with no report, a high load before", performanceMachine{Name: performanceBox, Cores: 16,
			LoadBefore: []float64{16.2, 9.1, 4.3}, LoadAfter: []float64{1.0, 1.0, 1.0}, Unsampled: true},
			"nothing was sampled of what ran during it (iostat gave no report), so her load before and after judge " +
				"her: her one-minute load 16.20 before and 1.00 after on 16 cores, where a quiet box stays at or " +
				"under 4.00"},
		{"sampled, others under the bound on average, a settle that gave up busy", performanceMachine{
			Name: performanceBox, Cores: 16, LoadBefore: []float64{8.1, 8.0, 6.2}, LoadAfter: []float64{3.0, 2.0, 1.5},
			OthersCores: &averagedOthers, Unsettled: &performanceUnsettled{Seconds: 182, BusyCores: &stillBusy}},
			"her CPU never settled before the runs: 8.00 of her 16 cores were still busy after 182 s, where a quiet " +
				"box settles at or under 4.00"},
		{"sampled, others quiet, a settle that read nothing and a high load before", performanceMachine{
			Name: performanceBox, Cores: 16, LoadBefore: []float64{9.1, 8.0, 6.2}, LoadAfter: []float64{3.0, 2.0, 1.5},
			OthersCores: &quietOthers, Unsettled: &performanceUnsettled{Seconds: 180}},
			"her settle read no sample in 180 s, so her load before judges her: her one-minute load 9.10 before on " +
				"16 cores, where a quiet box stays at or under 4.00"},
		{"sampled, others quiet, a settle that read nothing and a quiet load before", performanceMachine{
			Name: performanceBox, Cores: 16, LoadBefore: []float64{1.1, 1.0, 1.0}, LoadAfter: []float64{3.0, 2.0, 1.5},
			OthersCores: &quietOthers, Unsettled: &performanceUnsettled{Seconds: 180}}, ""},
	} {
		if busy := performanceBusy(row.machine); busy != row.busy {
			test.Errorf("%s: performanceBusy reads %q, want %q", row.name, busy, row.busy)
		}
	}
}

// The settle's last sample, its cpu before line, is said for reading and never read as one of the samples across the
// runs, which judge her, wherever it falls among the lines.
func TestTheSettlesCpuLineIsNeverASampleOfTheRuns(test *testing.T) {
	test.Parallel()
	said := strings.ReplaceAll(shacklerSays([]int64{9700, 9800, 9900}), "COMMIT", performancePreviousCommit)
	tag := measuredReference(test).Tag
	measurement, problem := readPerformance(performanceBox, []byte(said), performancePreviousCommit, tag, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	withSettle, settleProblem := readPerformance(performanceBox, []byte(said+performanceMarker+"cpu before 97\n"),
		performancePreviousCommit, tag, nil)
	if settleProblem != "" {
		test.Fatal(settleProblem)
	}
	if len(measurement.cpuIdle) == 0 || !slices.Equal(withSettle.cpuIdle, measurement.cpuIdle) ||
		withSettle.cpuInterval != measurement.cpuInterval {
		test.Errorf("with the settle's line the samples read every %v as %v, want every %v as %v",
			withSettle.cpuInterval, withSettle.cpuIdle, measurement.cpuInterval, measurement.cpuIdle)
	}
}

// The settle's give-up is read into the record (#x9a988v): its seconds and her busy cores, or none when its last
// sample didn't read, so performanceBusy refuses its numbers, and a settle that said nothing of giving up, as a quiet
// box's, leaves the record settled and its numbers kept. A give-up line that doesn't read refuses the measurement,
// since dropping it would read her as settled.
func TestASettleThatGaveUpMarksTheRecordUnsettled(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	quiet := strings.ReplaceAll(shacklerSays([]int64{9700, 9800, 9900}), "COMMIT", performancePreviousCommit)
	gaveUp := func(said string) string {
		return strings.Replace(quiet, performanceMarker+"load before ", performanceMarker+"cpu before 33\n"+
			performanceMarker+"settle gave up after "+said+"\n"+performanceMarker+"load before ", 1)
	}
	busyCores := 8.04
	for _, row := range []struct {
		name, said string
		unsettled  *performanceUnsettled
		busy       string
	}{
		{"a quiet settle", quiet, nil, ""},
		{"a settle that gave up busy", gaveUp("182 s, busy 8.04 of 12"),
			&performanceUnsettled{Seconds: 182, BusyCores: &busyCores}, "her CPU never settled before the runs: " +
				"8.04 of her 12 cores were still busy after 182 s, where a quiet box settles at or under 3.00"},
		// Her load before is the stand-in's quiet 0.89, so a settle that read nothing leaves her judged quiet.
		{"a settle that read nothing", gaveUp("180 s, busy unread of 12"), &performanceUnsettled{Seconds: 180}, ""},
	} {
		measurement, problem := readPerformance(performanceBox, []byte(row.said), performancePreviousCommit,
			reference.Tag, nil)
		if problem != "" {
			test.Fatalf("%s: %s", row.name, problem)
		}
		record := performanceFileOf(measurement, performancePreviousCommit, "", reference, time.Unix(0, 0))
		if got, want := settleNamed(record.Machine.Unsettled), settleNamed(row.unsettled); got != want {
			test.Errorf("%s: the record's settle reads %s, want %s", row.name, got, want)
		}
		if busy := performanceBusy(record.Machine); busy != row.busy {
			test.Errorf("%s: performanceBusy reads %q, want %q", row.name, busy, row.busy)
		}
	}
	for _, said := range []string{"182 s", "182 s, busy many of 12", "soon s, busy 8.04 of 12",
		"182 s, busy 13.00 of 12", "182 s, idle 8.04 of 12"} {
		if _, problem := readPerformance(performanceBox, []byte(gaveUp(said)), performancePreviousCommit,
			reference.Tag, nil); problem !=
			fmt.Sprintf("Shackler's settle line %q doesn't read as a give-up, its seconds and her busy cores",
				"gave up after "+said) {
			test.Errorf("a give-up of %q read as %q, want it refused by name", said, problem)
		}
	}
}

// settleNamed is a record's settle as a test says it: settled, or its seconds and her busy cores, unread when none.
func settleNamed(unsettled *performanceUnsettled) string {
	switch {
	case unsettled == nil:
		return "settled"
	case unsettled.BusyCores == nil:
		return fmt.Sprintf("%d s, busy unread", unsettled.Seconds)
	}
	return fmt.Sprintf("%d s, busy %.2f", unsettled.Seconds, *unsettled.BusyCores)
}

// A landing whose settle gave up on a busy box keeps no numbers, though the others eased off so the runs' samples read
// quiet (the Go Square's must on #239): the record is skipped, saying why, and never says she was held quiet, while
// the same measurement with a settle that settled keeps them.
// Not parallel: landMeasurement writes the package-wide streams.
func TestALandingWhoseSettleGaveUpKeepsNoNumbers(test *testing.T) {
	quiet := strings.ReplaceAll(shacklerSays([]int64{9700, 9800, 9900}), "COMMIT", performancePreviousCommit)
	gaveUp := strings.Replace(quiet, performanceMarker+"load before ", performanceMarker+
		"settle gave up after 182 s, busy 8.00 of 12\n"+performanceMarker+"load before ", 1)
	for _, row := range []struct {
		name, said, skipped string
	}{
		{"a settle that settled", quiet, ""},
		{"a settle that gave up", gaveUp, performanceBox + " wasn't quiet, her CPU never settled before the runs: " +
			"8.00 of her 12 cores were still busy after 182 s, where a quiet box settles at or under 3.00"},
	} {
		var record performanceFile
		var code int
		said := capturedErrors(func() {
			record, _, code = landMeasurement(performanceBox, performancePreviousCommit, performanceFixtureParent,
				performanceBaseline{}, performanceBaseline{},
				performanceTaken{output: []byte(row.said), started: time.Now()})
		})
		if code != 0 || record.Skipped != row.skipped || record.Measured != (row.skipped == "") ||
			(record.Checks == nil) != (row.skipped != "") || record.Machine.HeldQuiet != (row.skipped == "") {
			test.Errorf("%s: the landing exited %d with a record measured %t, held quiet %t, skipped %q, want "+
				"skipped %q:\n%s", row.name, code, record.Measured, record.Machine.HeldQuiet, record.Skipped,
				row.skipped, said)
		}
	}
}
