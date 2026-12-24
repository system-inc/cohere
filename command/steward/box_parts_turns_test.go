//go:build darwin || linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// turnsGo stands in for a box's go whose three parts, the module's run, the plain -race run and the narrowed one, say
// in GATE_LOG when each starts and ends. A part named in GATE_MEETS ends only once another ran beside it, so a pass
// proves the two overlapped, and one that never does fails after a minute. The part GATE_FAILS names fails, a second
// after another runs beside it when GATE_MEETS names it too, and GATE_LASTS never ends by itself.
const turnsGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  case " $* " in
  *" -race -run "*) part=race-runs ;;
  *" -race "*) part=race ;;
  *) part=tests ;;
  esac
  package="example.com/$part"
  # met says whether another part ran at any moment since this one started, so one that ended fast isn't missed.
  met() {
    awk -v me="$part" '$2 == me { mine = 1; for (name in on) found = 1; next } mine { found = 1 }
      $1 == "start" { on[$2] = 1 } $1 == "end" { delete on[$2] } END { exit !found }' "$GATE_LOG"
  }
  echo "start $part" >> "$GATE_LOG"
  case " ${GATE_MEETS:-} " in *" $part "*)
    waited=0
    until met; do
      sleep 0.1; waited=$((waited + 1))
      [ "$waited" -lt 600 ] || { echo '{"Action":"fail","Package":"example.com/never-met"}'; exit 1; }
    done ;;
  esac
  [ "${GATE_LASTS:-}" != "$part" ] || sleep 300
  if [ "${GATE_FAILS:-}" = "$part" ]; then
    echo '{"Action":"fail","Package":"'"$package"'","Test":"TestPlanted"}'
    echo '{"Action":"fail","Package":"'"$package"'","Elapsed":0.1}'
    echo "end $part" >> "$GATE_LOG"; exit 1
  fi
  sleep 0.2
  echo "end $part" >> "$GATE_LOG"
  echo '{"Action":"pass","Package":"'"$package"'","Elapsed":0.1}' ;;
esac
`

// turnsRun runs the gate over turnsGo with the parts asked atOnce at a time on a box with available GiB of memory, or
// none it can read when empty, and returns what it said, the parts' starts and ends in order, and how it ended, once
// what it left running was stopped as the integrate job stops it.
func turnsRun(test *testing.T, atOnce int, available string, variables ...string) (string, []string, error) {
	test.Helper()
	return turnsRunInOrder(test, boxPartsLongestFirst, atOnce, available, variables...)
}

// turnsRunInOrder is turnsRun with the parts' order longestFirst in place of boxPartsLongestFirst.
func turnsRunInOrder(test *testing.T, longestFirst string, atOnce int, available string,
	variables ...string) (string, []string, error) {
	test.Helper()
	return turnsRunOf(test, sharedBoxGate, longestFirst, atOnce, available, variables...)
}

// turnsRunOf is turnsRunInOrder over gate, sharedBoxGate or one a test changed.
func turnsRunOf(test *testing.T, gate string, longestFirst string, atOnce int, available string,
	variables ...string) (string, []string, error) {
	test.Helper()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(turnsGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	digest := toolchainDigest(test, goroot)
	tree, log := test.TempDir(), filepath.Join(test.TempDir(), "log")
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	writeFixtureFile(test, log, "")
	environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
		"TMPDIR="+test.TempDir(), "integrateJob=1", "GATE_LOG="+log)
	gateScript := strings.Replace(gate, boxAvailableMemoryLine,
		`availableMemory() { printf '%s' "$available"; }`, 1)
	if gateScript == gate {
		test.Fatal("the gate holds no line reading the memory available")
	}
	ordered := `partsLongestFirst="` + boxPartsLongestFirst + `"`
	if strings.Count(gateScript, ordered) != 1 {
		test.Fatal("the gate holds no line saying the parts' order")
	}
	gateScript = strings.Replace(gateScript, ordered, `partsLongestFirst="$longestFirst"`, 1)
	script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; ` +
		`partsAtOnce="$6"; available="$7"; longestFirst="$8"; ` + "shift 8\nbesideAsked=off\n" + gateScript
	installedNode, installedNodeDigest := standInNode(test)
	// Handed on its input, as an integrate job hands its own (runIntegrateJobScript).
	running := exec.Command("bash", "-s", "--", goroot, digest, installedNode, installedNodeDigest,
		"./internal/edit,./internal/go_language@AtOnce", strconv.Itoa(atOnce), available, longestFirst,
		"./...")
	running.Stdin = strings.NewReader(script)
	running.Dir, running.Env, running.SysProcAttr = tree, withTestsKept(append(environment, variables...)), ownGroup()
	var output bytes.Buffer
	running.Stdout, running.Stderr = &output, &output
	if startError := running.Start(); startError != nil {
		test.Fatal(startError)
	}
	group := running.Process.Pid
	gateError := running.Wait()
	stopLeftInGroup(group, discarded())
	if groupAlive(group, discarded()) {
		test.Errorf("the script's group still runs after the integrate job stopped what it left")
	}
	return output.String(), strings.Split(strings.TrimSpace(string(readMaybeMissing(test, log))), "\n"), gateError
}

// mostAtOnce is the most parts events, turnsGo's starts and ends in order, says ran at a time.
func mostAtOnce(events []string) int {
	running, most := 0, 0
	for _, event := range events {
		if strings.HasPrefix(event, "start ") {
			running++
		} else {
			running--
		}
		most = max(most, running)
	}
	return most
}

// Two parts run at a time and never three, the longest first and the next as one ends, each step and the stage's wall
// marked beside. At one at a time, on a box with too little memory or none it can read, and under a core budget, they
// run one after another in the script's own order, and the run says why.
func TestTestPartsTakeTurnsTheLongestFirst(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		atOnce    int
		available string
		variables []string
		most      int
		says      string
	}{
		{"two at a time", 2, "96", []string{"GATE_MEETS=race tests"}, 2, boxTurnsMarker + "2 test jobs run at a " +
			"time, the longest first, with 96 GiB of memory available"},
		{"just enough memory", 2, boxPartsMemory, []string{"GATE_MEETS=race tests"}, 2, boxTurnsMarker + "2 test jobs"},
		{"one at a time", 1, "96", nil, 1, boxSeriesMarker + "the test jobs run one after another, as the integrate " +
			"job's forecast asks"},
		{"too little memory", 2, "39", nil, 1, boxSeriesMarker + "the test jobs run one after another, since 39 GiB " +
			"of memory is available and 2 at a time ask 40"},
		{"memory that can't be read", 2, "", nil, 1, boxSeriesMarker + "the test jobs run one after another, since " +
			"the memory available can't be read"},
		{"a core budget", 2, "96", []string{boxCoreBudgetVariable + "=4"}, 1, boxSeriesMarker + "a core budget of 4"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			said, events, gateError := turnsRun(test, row.atOnce, row.available, row.variables...)
			if gateError != nil {
				test.Fatalf("the gate failed (%v):\n%s", gateError, said)
			}
			if !strings.Contains(said, "\n"+row.says) {
				test.Errorf("the run doesn't say %q:\n%s", row.says, said)
			}
			if most := mostAtOnce(events); most != row.most || len(events) != 6 {
				test.Errorf("%d parts ran at a time, want %d of three in all: %q", most, row.most, events)
			}
			starts := slices.DeleteFunc(slices.Clone(events), func(event string) bool {
				return strings.HasPrefix(event, "end ")
			})
			if row.most == 1 && !slices.Equal(starts, []string{"start tests", "start race", "start race-runs"}) {
				test.Errorf("one after another the parts started as %q, want the script's own order", starts)
			}
			// The first two start together, so either may say so first, and the shortest waits for one of them to end.
			if row.most == 2 && (len(starts) != 3 || starts[2] != "start race-runs" || events[2] == "start race-runs") {
				test.Errorf("two at a time the parts ran as %q, want race-runs last, once another ended", events)
			}
			if marked := strings.Contains(said, boxStepMarker+"beside "); marked != (row.most == 2) {
				test.Errorf("the stage's wall is said as beside %t, want %t:\n%s", marked, row.most == 2, said)
			}
			if way := partsWaySaid([]byte(said)); way == "" || !strings.Contains(said, way) {
				test.Errorf("the account says the parts ran as %q", way)
			}
		})
	}
}

// The order said is the order the parts start in: a part named first starts first, though the script comes to it last,
// and one not named waits for all that are.
func TestThePartsStartInTheOrderSaid(test *testing.T) {
	test.Parallel()
	said, events, gateError := turnsRunInOrder(test, "race-runs tests", 2, "96", "GATE_MEETS=race-runs tests")
	if gateError != nil {
		test.Fatalf("the gate failed (%v):\n%s", gateError, said)
	}
	starts := slices.DeleteFunc(slices.Clone(events), func(event string) bool {
		return strings.HasPrefix(event, "end ")
	})
	if len(starts) != 3 || starts[2] != "start race" || events[2] == "start race" {
		test.Errorf("the parts ran as %q, want race, named by no one, last and once another ended", events)
	}
}

// An end is read whole or not at all: here each part's end stands empty for over a second before it is written, twice
// as long as the stage waits between looks, and no part that passed is taken for a red.
func TestAnEndStillBeingWrittenIsNoRed(test *testing.T) {
	test.Parallel()
	// The shell empties the file as the function starts, and the function writes it after its pause.
	const written = `endSaid() { echo "$2" > `
	paused := strings.Replace(sharedBoxGate, written,
		`endWritten() { sleep 1.2; echo "$1"; }`+"\n"+`endSaid() { endWritten "$2" > `, 1)
	if paused == sharedBoxGate {
		test.Fatalf("the gate writes no end as %q", written)
	}
	said, events, gateError := turnsRunOf(test, paused, boxPartsLongestFirst, 2, "96")
	if gateError != nil || len(events) != 6 || strings.Contains(said, boxStoppedMarker) {
		test.Errorf("three parts that passed ended %v, running as %q:\n%s", gateError, events, said)
	}
}

// Every name in the order is a part a landing can have, so one renamed or gone is found here rather than left to run
// last, and none is named twice.
func TestEveryPartInTheOrderExists(test *testing.T) {
	test.Parallel()
	parts := []string{"tests", "race", "race-runs", wholeTreeJobStep, wholeTreeRaceJobStep}
	for line := range strings.SplitSeq(boxShardTable, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			parts = append(parts, "sharded:"+fields[0], "race-sharded:"+fields[0])
		}
	}
	for _, row := range tagged_tests.Rows {
		parts = append(parts, tagged_tests.JobStep(row), tagged_tests.RaceJobStep(row))
	}
	ordered := strings.Fields(boxPartsLongestFirst)
	for index, name := range ordered {
		if !slices.Contains(parts, name) || slices.Contains(ordered[:index], name) {
			test.Errorf("the order names %s, which is no part of a landing's or is named before", name)
		}
	}
	if len(ordered) < 12 {
		test.Errorf("the order names %d parts, want the 12 that took over a minute", len(ordered))
	}
}

// The first red ends the run at once, whichever of the two holds it: the part beside it is named stopped and never
// printed, the one still waiting is said never to have started, and the red named is the failing part's own.
func TestARedInEitherOfTwoPartsStopsTheOther(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, fails, lasts string }{
		{"the longer one red", "race", "tests"},
		{"the shorter one red", "tests", "race"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			said, events, gateError := turnsRun(test, 2, "96", "GATE_MEETS="+row.fails, "GATE_FAILS="+row.fails,
				"GATE_LASTS="+row.lasts)
			if gateError == nil {
				test.Fatalf("the gate passed a red run:\n%s", said)
			}
			stopped := boxStoppedMarker + row.lasts + " at the first red, example.com/" + row.fails + "\n"
			if !strings.Contains(said, stopped) || strings.Contains(said, boxStoppedMarker+row.fails+" ") {
				test.Errorf("the run doesn't say %q, or says the red part was stopped:\n%s", stopped, said)
			}
			if slices.Contains(events, "start race-runs") {
				test.Errorf("a part started after the red: %q", events)
			}
			marked := strings.Replace(said, boxMarker+" on ", boxMarker+"0123abcd on ", 1)
			verdict, unavailable := readBoxRun([]byte(marked), gateError, "Shackler", "0123abcd",
				[]string{"./internal/edit", "./internal/go_language@AtOnce"})
			failed := slices.Clone(verdict.failedTests)
			if verdict.race != nil {
				failed = append(failed, verdict.race.failedTests...)
			}
			if unavailable != "" || len(failed) != 1 || !strings.Contains(failed[0], "example.com/"+row.fails) {
				test.Errorf("the verdict names %q (unavailable %q), want the red of %s alone:\n%s", failed, unavailable,
					row.fails, said)
			}
		})
	}
}
