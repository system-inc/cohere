//go:build darwin || linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// redGo stands in for a shared box's go whose test runs pass after GATE_SLOW seconds, but the module's run fails at
// once with GATE_MODULE_FAILS, and each -race run with GATE_RACE_FAILS, a test's failure and then its package's.
const redGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  case " $* " in
  *" -race "*) package=example.com/raced; fails="${GATE_RACE_FAILS:-}" ;;
  *) package=example.com/module; fails="${GATE_MODULE_FAILS:-}" ;;
  esac
  if [ -n "$fails" ]; then
    echo '{"Action":"output","Package":"'"$package"'","Test":"TestPlanted","Output":"planted: it fails\n"}'
    echo '{"Action":"fail","Package":"'"$package"'","Test":"TestPlanted"}'
    echo '{"Action":"fail","Package":"'"$package"'","Elapsed":0.1}'
    exit 1
  fi
  sleep "${GATE_SLOW:-0}"
  echo '{"Action":"pass","Package":"'"$package"'","Elapsed":0.1}' ;;
esac
`

// An integrate job's stage stops at its first red (#1j7qd09, lever 3): with its jobs beside each other, a red in one
// ends the stage within seconds while the others still sleep, the jobs still running named stopped and never printed,
// and the run red whichever half held the red, its verdict that red's. What the script left running is stopped by the
// integrate job once the script ends (stopLeftInGroup), so its group is empty after. Off an integrate job, the stage
// waits for every job, as a gate box's always has.
func TestAnIntegrateJobsStageStopsAtItsFirstRed(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name      string
		variables []string
		integrate bool
		stopped   []string
		race      bool
	}{
		{"the module red", []string{"GATE_MODULE_FAILS=1", "GATE_SLOW=60"}, true, []string{"race", "race-runs"},
			false},
		{"a -race run red", []string{"GATE_RACE_FAILS=1", "GATE_SLOW=60"}, true, []string{"tests"}, true},
		{"the module red off an integrate job", []string{"GATE_MODULE_FAILS=1", "GATE_SLOW=2"}, false, nil, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(redGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"TMPDIR="+test.TempDir())
			environment = append(environment, row.variables...)
			// The integrate job's own line, read from the environment as bash reads any variable.
			if row.integrate {
				environment = append(environment, "integrateJob=1")
			}
			script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
				"shift 5\nbesideAsked=on\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, "./internal/edit,./internal/go_language@AtOnce", "./...")
			gate.Dir, gate.Env, gate.SysProcAttr = tree, withTestsKept(environment), ownGroup()
			var output bytes.Buffer
			gate.Stdout, gate.Stderr = &output, &output
			if startError := gate.Start(); startError != nil {
				test.Fatal(startError)
			}
			group := gate.Process.Pid
			gateError := gate.Wait()
			stopLeftInGroup(group, discarded())
			said := output.String()
			if gateError == nil {
				test.Fatalf("the gate passed a red run:\n%s", said)
			}
			if groupAlive(group, discarded()) {
				test.Errorf("the script's group still runs after the integrate job stopped what it left")
			}
			// Off an integrate job every job is waited for: the stage stops nothing, and the module's red ends it.
			if !row.integrate {
				if strings.Contains(said, boxStoppedMarker) {
					test.Errorf("off an integrate job the stage stopped a job:\n%s", said)
				}
				return
			}
			// The jobs still sleeping when the red came are named stopped, which only a stage that stopped waiting
			// for them can say, since each would have ended and passed.
			for _, stopped := range row.stopped {
				want := boxStoppedMarker + stopped + " at the first red, example.com/"
				if !strings.Contains(said, want) {
					test.Errorf("the run doesn't say %q:\n%s", want, said)
				}
			}
			// The fixture's tree is no repository, so its marker names no commit: one is named for the verdict to read.
			marked := strings.Replace(said, boxMarker+" on ", boxMarker+"0123abcd on ", 1)
			races := []string{"./internal/edit", "./internal/go_language@AtOnce"}
			verdict, unavailable := readBoxRun([]byte(marked), gateError, "Shackler", "0123abcd", races)
			if unavailable != "" || !(verdict.failed() || (verdict.race != nil && verdict.race.failed())) {
				test.Errorf("the stopped run reads as no failure (unavailable %q):\n%s", unavailable, said)
			}
			if row.race && verdict.race == nil {
				test.Errorf("a red in the -race half wasn't read as the -race run's:\n%s", said)
			}
			// A stopped job's packages ran in part or not at all, so none is counted, passed or otherwise: the module's
			// job was stopped at the -race run's red, so its half reports no package.
			if row.race && (len(verdict.packagesReported) != 0 || verdict.packagesPassed != 0) {
				test.Errorf("the stopped module's packages were counted: %q, %d passed", verdict.packagesReported,
					verdict.packagesPassed)
			}
			if strings.Contains(said, `"Action":"pass","Package":"example.com/`+map[bool]string{true: "module",
				false: "raced"}[row.race]+`"`) {
				test.Errorf("a stopped job's output was printed:\n%s", said)
			}
		})
	}
}

// A stop is only ever for a red, so a run that names a job stopped and prints no failure can't be read, whatever it
// passed: never a green (the Go Square's must on #577). A red job whose output a filter or the stage dropped would read
// so, its stop said and its failure lost, so the verdict refuses it, naming what was stopped, in either half.
func TestAStopWithNoFailurePrintedIsNoVerdict(test *testing.T) {
	test.Parallel()
	passed := `{"Action":"pass","Package":"example.com/module","Elapsed":0.1}`
	for _, row := range []struct {
		name   string
		output string
		races  []string
	}{
		{"stopped in the module's half", boxMarker + "0123abcd on darwin/arm64\n" + passed + "\n" +
			boxStoppedMarker + "race at the first red, example.com/module\n", nil},
		{"stopped in the -race half", boxMarker + "0123abcd on darwin/arm64\n" + passed + "\n" + boxRaceMarker +
			"\n" + `{"Action":"pass","Package":"example.com/raced","Elapsed":0.1}` + "\n" + boxStoppedMarker +
			"race-runs at the first red, example.com/raced\n", []string{"./raced"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			verdict, unavailable := readBoxRun([]byte(row.output), nil, "Shackler", "0123abcd", row.races)
			if !strings.Contains(unavailable, "stopped") || !strings.Contains(unavailable, "printed no failure") {
				test.Errorf("a stop with no failure printed read as %q, failed %t, want it unreadable",
					unavailable, verdict.failed())
			}
		})
	}
}
