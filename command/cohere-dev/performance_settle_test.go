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

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The measurement waits for her CPU to settle before its runs (#s7esk3t, #x9a988v): the integrate job's own build of
// cohere-dev and the script's own build of cohere load her just before. It samples her CPU, as the runs' sampler does,
// until her busy cores are at or under performanceQuietShare of her cores, the bound performanceBusy holds a record to,
// and a box still busy is given up on at settleMost. Her one-minute load still reads the build, as it read about 16
// after J-3sh86rd's build, and the block never waits on it. A busy share just past the bound is busy, so the block's
// quarter and performanceQuietShare can't drift apart, and a sample that fails or holds no figures never ends the
// script nor reads as quiet.
func TestTheMeasurementWaitsForItsOwnBuildToSettle(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the measurement is a bash script")
	const cores = 16
	// sample is iostat's last line as cpuSample says it, its idle share the fourth field from the end.
	sample := func(idle string) string { return "3 7 " + idle + " 1.00 1.00 1.00" }
	for _, row := range []struct {
		name    string
		samples []string
		// looks is how many samples the block takes, settled whether it stopped on a quiet one, and said the idle
		// share it says as her cpu before.
		looks   int
		settled bool
		said    string
	}{
		// 14.4, 8 and then 4 of her 16 cores busy, the last the bound itself.
		{"a build's busy share falling to the bound", []string{sample("10"), sample("50"), sample("75")}, 3, true,
			"75"},
		{"quiet at once", []string{sample("97")}, 1, true, "97"},
		// 4.016 of her 16 cores busy.
		{"a busy share just past the bound, never settling", []string{sample("74.9")}, 0, false, "74.9"},
		{"a sample that fails", []string{"fail"}, 0, false, "unread"},
		{"a report with no figures", []string{"us sy id 1m 5m 15m"}, 0, false, "unread"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			bin := filepath.Join(directory, "bin")
			if makeError := os.MkdirAll(bin, 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(bin, "sysctl"),
				[]byte(fmt.Sprintf("#!/bin/sh\n[ \"$2\" = hw.ncpu ] && echo %d\n", cores)), 0o755); writeError != nil {
				test.Fatal(writeError)
			}
			samples, looked := filepath.Join(directory, "samples"), filepath.Join(directory, "looked")
			writeFixtureFile(test, samples, strings.Join(row.samples, "\n")+"\n")
			// The last sample stands for every later look, so a box that never settles reads it until settleMost. A
			// sample takes a moment, as iostat's takes cpuInterval, and one of "fail" fails as a missing iostat does.
			script := `loadNow() { echo "16.00 9.00 4.00"; }
cpuSample() {
  echo x >> "$looked"
  line=$(sed -n "$(wc -l < "$looked" | tr -d ' ')p" "$samples"); [ -n "$line" ] || line=$(tail -n 1 "$samples")
  sleep 0.02
  [ "$line" != fail ] || return 1
  echo "$line"
}
phase() { echo "phase $1"; }
say() { echo "said $*"; }
` + performanceSettleBlock
			bash := exec.Command("bash", "-c", "set -euo pipefail\n"+script)
			bash.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				// settleMost is read against `date +%s`, whole seconds, so 3 leaves at least 2 for looks on a busy
				// box, where 2 left as little as 1 and a mutant run saw 2 looks (#s7esk3t).
				"samples="+samples, "looked="+looked, "settlePause=0.01", "settleMost=3")
			output, bashError := bash.CombinedOutput()
			if bashError != nil || !strings.Contains(string(output), "phase settle\n") {
				test.Fatalf("the block failed or said no settle phase (%v):\n%s", bashError, output)
			}
			looks := strings.Count(string(readMaybeMissing(test, looked)), "x")
			if row.settled && looks != row.looks {
				test.Errorf("the block sampled %d times and said %q, want %d samples stopping on the quiet one",
					looks, output, row.looks)
			}
			if !row.settled && looks < 3 {
				test.Errorf("the block gave up on a busy box after %d samples, want it to keep sampling to settleMost",
					looks)
			}
			if want := "said cpu before " + row.said + "\n"; !strings.Contains(string(output), want) {
				test.Errorf("the block said %q, want it to say %q", output, want)
			}
		})
	}
}

// A box whose runs were sampled is judged by what other processes used of her cores while the runs ran, alone
// (#x9a988v): her one-minute load before mostly reads the measurement's own build, about 16 on her 16 cores after
// J-3sh86rd's, so with others quiet she is quiet, and with others busy she is busy. A record with no samples, as every
// record from before them, is still judged by her load before and after, so a high load before reads busy.
func TestABoxIsJudgedByWhatOthersUsedWhileTheRunsRan(test *testing.T) {
	test.Parallel()
	// Half a core of others, and more than the 4 of her 16 cores her bound gives them.
	quietOthers, busyOthers := 0.5, 5.1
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
	measurement, problem := readPerformance([]byte(said), performancePreviousCommit, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	withSettle, settleProblem := readPerformance([]byte(said+performanceMarker+"cpu before 97\n"),
		performancePreviousCommit, nil)
	if settleProblem != "" {
		test.Fatal(settleProblem)
	}
	if len(measurement.cpuIdle) == 0 || !slices.Equal(withSettle.cpuIdle, measurement.cpuIdle) ||
		withSettle.cpuInterval != measurement.cpuInterval {
		test.Errorf("with the settle's line the samples read every %v as %v, want every %v as %v",
			withSettle.cpuInterval, withSettle.cpuIdle, measurement.cpuInterval, measurement.cpuIdle)
	}
}
