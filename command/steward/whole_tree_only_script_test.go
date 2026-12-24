//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
)

// macBoxScriptPinned is the sha256 of macBoxScript with the whole tree readers' run alone taken out
// (withoutWholeTreeOnly): the integrate job's script as every pass and every verdict it keeps was run by. Every mode
// the job runs it in, its tests, its build, its build of the whole tree readers and its run through the runner's
// go-test verb, is a line of this text replaced or a part of it rewritten, never a line of that run's own, so the one
// sum holds every one of them.
const macBoxScriptPinned = "bbacde64a186d3fb5dbfae3d5e557418882fcaad64e57b2255571adde3b1758e"

// wholeTreeOnlyGuard opens each guard line of the whole tree readers' run alone that sharedBoxGate holds, and
// wholeTreeOnlyComment the comment above each.
const (
	wholeTreeOnlyGuard   = `if [ -z "${wholeTreeOnly:-}" ]; then`
	wholeTreeOnlyComment = "# In the whole tree readers' run alone"
)

// withoutWholeTreeOnly is script with the whole tree readers' run alone taken out, the lines it adds removed and the
// lines its guards wrap given back their indentation, and how many of each it took out: the mode's own line
// (macBoxWholeTreeOnlyLine), each comment that opens with wholeTreeOnlyComment and the comment lines after it, each
// guard that skips a line of the module's jobs, and each guard that wraps a block, its closing `fi` and two spaces of
// each line between.
func withoutWholeTreeOnly(script string) (string, map[string]int) {
	taken := map[string]int{}
	kept := []string{}
	lines := strings.Split(script, "\n")
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		switch {
		case line == macBoxWholeTreeOnlyLine:
			taken["line"]++
		case strings.HasPrefix(trimmed, wholeTreeOnlyComment):
			taken["comment"]++
			for index+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[index+1]), "#") {
				index++
			}
		case strings.HasPrefix(trimmed, `[ -z "${wholeTreeOnly:-}" ] || `):
			taken["skip"]++
		case line == wholeTreeOnlyGuard:
			taken["wrap"]++
			for index++; index < len(lines) && lines[index] != "fi"; index++ {
				kept = append(kept, strings.TrimPrefix(lines[index], "  "))
			}
		default:
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n"), taken
}

// The integrate job's script runs as it did before the whole tree readers' run alone was added, byte for byte, in
// every mode it runs in: with that run's lines taken out it is the text macBoxScriptPinned sums, and the lines taken
// out are exactly that run's, each guard reading a variable the integrate job never sets, so with the mode unset each
// does nothing. A change to the script moves the sum, and moves it here on purpose.
func TestTheIntegrateJobsScriptIsUnmovedByTheWholeTreeOnlyMode(test *testing.T) {
	test.Parallel()
	before, taken := withoutWholeTreeOnly(macBoxScript)
	sum := sha256.Sum256([]byte(before))
	if got := hex.EncodeToString(sum[:]); got != macBoxScriptPinned {
		test.Errorf("the integrate job's script, the whole tree readers' run alone taken out, sums to %s, not the "+
			"pinned %s", got, macBoxScriptPinned)
	}
	want := map[string]int{"line": 1, "comment": 4, "skip": 3, "wrap": 2}
	if fmt.Sprint(taken) != fmt.Sprint(want) {
		test.Errorf("the whole tree readers' run alone added %v to the script, want %v", taken, want)
	}
}

// The gate in the whole tree readers' run alone (macBoxWholeTreeOnlyLine), run with bash against a planted toolchain
// whose go records what it is asked, still checks the toolchain and node, downloads and verifies the modules, and runs
// the due readers' go tests, the plain one and the -race one, each through its wrapper; and runs nothing else, though
// it is handed the module's patterns and race tokens: not the module's run, nor either token's -race run. Its output
// reads as that run's verdict (readWholeTreeOnlyRun). With the mode unset, the same gate runs every one of them.
func TestTheGateRunsTheDueWholeTreeReadersAloneInTheirOwnMode(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	const dueLine = "wholeTreeDue='example.com/module'; wholeTreeExec='/whole-tree-run'; " +
		"wholeTreeRaceDue='./reader'; wholeTreeRaceExec='/whole-tree-race-run'"
	const asked = "test test -count=1 -timeout " + sharedBoxTestTimeout + " -json "
	readers := []string{asked + "-exec /whole-tree-run example.com/module",
		asked + "-race -exec /whole-tree-race-run -run  ./reader"}
	for _, row := range []struct {
		name    string
		setting string
		want    []string
	}{
		{name: "the mode set", setting: macBoxWholeTreeOnlySetting, want: readers},
		{name: "the mode unset", setting: macBoxWholeTreeOnlyLine, want: append([]string{asked + "./...",
			asked + "-race ./internal/edit", asked + "-race -run AtOnce ./internal/go_language"}, readers...)},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			log := filepath.Join(test.TempDir(), "asked")
			hold := func(_ string, bash *exec.Cmd) {
				bash.Args[2] = strings.Replace(bash.Args[2], "shift 5\n", "shift 5\n"+row.setting+"\n"+dueLine+"\n", 1)
			}
			commit, output, gateError := gateRunWithGo(test, plantedGo, "./internal/edit,./internal/go_language@AtOnce",
				hold, "GATE_LOG="+log)
			if gateError != nil {
				test.Fatalf("the gate failed: %v\n%s", gateError, output)
			}
			ran := []string{}
			for line := range strings.SplitSeq(string(readMaybeMissing(test, log)), "\n") {
				if strings.HasPrefix(line, "test ") {
					ran = append(ran, strings.TrimSpace(strings.Split(line, " | ")[0]))
				} else if line != "" && !strings.HasPrefix(line, "download ") && !strings.HasPrefix(line, "verify ") {
					test.Errorf("the gate asked go for %q", line)
				}
			}
			slices.Sort(ran)
			want := slices.Sorted(slices.Values(row.want))
			if !slices.Equal(ran, want) {
				test.Errorf("the gate ran\n  %s\nwant\n  %s\n%s", strings.Join(ran, "\n  "), strings.Join(want, "\n  "),
					output)
			}
			for _, step := range []string{"toolchain", "modules"} {
				if !strings.Contains(string(output), boxStepMarker+step+" ") {
					test.Errorf("the gate said no %s step:\n%s", step, output)
				}
			}
			if row.setting != macBoxWholeTreeOnlySetting {
				return
			}
			if _, refusal := readWholeTreeOnlyRun(output, gateError, "the box", commit,
				[]string{"example.com/module"}, []string{"example.com/module"}); refusal != "" {
				test.Errorf("the run was refused: %s\n%s", refusal, output)
			}
		})
	}
}
