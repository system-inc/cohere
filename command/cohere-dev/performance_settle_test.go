//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
)

// The measurement waits for her one-minute load to settle before it reads her load before (#s7esk3t): the integrate
// job's own build of cohere-dev and the script's own build of cohere load her just before, so read at once she read as
// loaded with nothing else on her (J-ttynkm3). It looks until a load at or under performanceQuietShare of her cores,
// the bound performanceBusy holds a record to, and a box still loaded is given up on at settleMost. A load just past
// the bound is loaded, so the block's quarter and performanceQuietShare can't drift apart.
func TestTheMeasurementWaitsForItsOwnBuildToSettle(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the measurement is a bash script")
	const cores = 16
	bound := performanceQuietShare * cores
	for _, row := range []struct {
		name  string
		loads []float64
		// looks is how many loads the block reads, settled whether it stopped on a quiet one.
		looks   int
		settled bool
	}{
		{"a build's load decaying to the bound", []float64{10.62, 7.4, bound}, 3, true},
		{"quiet at once", []float64{1.1}, 1, true},
		{"a load just past the bound, never settling", []float64{bound + 0.01}, 0, false},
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
			lines := []string{}
			for _, load := range row.loads {
				lines = append(lines, fmt.Sprintf("%.2f 1.00 1.00", load))
			}
			loads, looked := filepath.Join(directory, "loads"), filepath.Join(directory, "looked")
			writeFixtureFile(test, loads, strings.Join(lines, "\n")+"\n")
			// The last load stands for every later look, so a box that never settles reads it until settleMost.
			script := `loadNow() {
  echo x >> "$looked"
  line=$(sed -n "$(wc -l < "$looked" | tr -d ' ')p" "$loads"); [ -n "$line" ] || line=$(tail -n 1 "$loads")
  echo "$line"
}
phase() { echo "phase $1"; }
` + performanceSettleBlock + `echo "settled $one"
`
			bash := exec.Command("bash", "-c", "set -euo pipefail\n"+script)
			bash.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				// settleMost is read against `date +%s`, whole seconds, so 3 leaves at least 2 for looks on a loaded
				// box, where 2 left as little as 1 and a mutant run saw 2 looks (#s7esk3t).
				"loads="+loads, "looked="+looked, "settlePause=0.01", "settleMost=3")
			output, bashError := bash.CombinedOutput()
			if bashError != nil || !strings.Contains(string(output), "phase settle\n") {
				test.Fatalf("the block failed or said no settle phase (%v):\n%s", bashError, output)
			}
			looks := strings.Count(string(readMaybeMissing(test, looked)), "x")
			last := fmt.Sprintf("%.2f", row.loads[len(row.loads)-1])
			if row.settled && (looks != row.looks || !strings.Contains(string(output), "settled "+last)) {
				test.Errorf("the block looked %d times and said %q, want %d looks stopping on %s", looks, output,
					row.looks, last)
			}
			if !row.settled && looks < 3 {
				test.Errorf("the block gave up on a loaded box after %d looks, want it to keep looking to settleMost",
					looks)
			}
		})
	}
}
