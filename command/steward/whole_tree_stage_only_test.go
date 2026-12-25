//go:build unix

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/test_log"
	"github.com/system-inc/steward-go/source/gotest"
)

// wholeTreeOnlyDue is a plain run due for one reader and a -race run due for another, under a token with a run.
func wholeTreeOnlyDue() []dueWholeTreeReader {
	return []dueWholeTreeReader{
		{importPath: "example.com/module/internal/reader"},
		{importPath: "example.com/module/internal/racer", race: true, token: "./internal/racer@TestRace"},
	}
}

// A run of the due whole tree readers alone is the tests' script with three lines set and nothing else moved: its
// mode (macBoxWholeTreeOnlySetting), its two jobs beside each other, and the due readers' line as the integrate job's
// tests name them (wholeTreeDueLine). With nothing due, or a script whose lines are already set, there is no such run.
func TestARunOfTheDueReadersAloneSetsItsModeAndTheirLineAndNothingElse(test *testing.T) {
	test.Parallel()
	stage := &wholeTreeStage{scratch: "/scratch"}
	due := wholeTreeOnlyDue()
	script, scriptError := stage.wholeTreeOnlyScript(macBoxScript, due)
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	line := wholeTreeDueLine(stage, due)
	for _, want := range []string{"wholeTreeDue='example.com/module/internal/reader'",
		"wholeTreeRaceDue='./internal/racer@TestRace'", "wholeTreeExec='/scratch/" + wholeTreeWrapperName + "'"} {
		if !strings.Contains(line, want) {
			test.Errorf("the due readers' line %q lacks %q", line, want)
		}
	}
	back := script
	for _, set := range [][2]string{{macBoxWholeTreeOnlySetting, macBoxWholeTreeOnlyLine},
		{"besideAsked=on", macBoxBesideLine}, {line, macBoxWholeTreeLine}} {
		if strings.Count(back, "\n"+set[0]+"\n") != 1 {
			test.Errorf("the run's script doesn't set %q once:\n%s", set[0], script)
		}
		back = strings.Replace(back, "\n"+set[0]+"\n", "\n"+set[1]+"\n", 1)
	}
	if back != macBoxScript {
		test.Errorf("the run's script moved more than its three lines:\n%s", script)
	}
	if _, noneError := stage.wholeTreeOnlyScript(macBoxScript, nil); noneError == nil {
		test.Error("a run of no due reader was scripted")
	}
	if _, setError := stage.wholeTreeOnlyScript(script, due); setError == nil {
		test.Error("a script already set for the run was set again")
	}
}

// wholeTreeOnlyShell stands in for bash (integrateJobShellVariable) in a run of the due whole tree readers alone: it
// keeps the script it was handed and its arguments in `SEEN`, leaves in `TEST_WORK` the work directories go test
// would, one for the plain reader's run and one for the -race reader's, each holding its test log, and prints the run
// as the script would, the plain reader passing, its log reaching its end, and the -race reader failing, its log with
// no end, as a failed run's has none. Each event whose output holds an escape is printed by printf, since a POSIX sh's
// echo reads `\n` as a newline.
const wholeTreeOnlyShell = `#!/bin/sh
cat > "$SEEN/script"
printf '%s\n' "$@" > "$SEEN/arguments"
logged() {
  mkdir -p "$TEST_WORK/$1/b001"
  printf 'packagefile %s.test=x\n' "$2" > "$TEST_WORK/$1/b001/importcfg.link"
  printf '%s\n' "$3" ${4:+"$4"} > "$TEST_WORK/$1/b001/` + wholeTreeTestLogName + `"
}
logged go-build1 example.com/module/internal/reader "getenv PWD" ` + test_log.EndLine + `
logged go-build2 example.com/module/internal/racer "open ../.."
echo "` + boxMarker + `$COMMIT on darwin/arm64"
echo "` + boxApartMarker + `"
printf '%s\n' '{"Action":"build-output","Output":"WORK=/work/go-build1\n"}'
echo '{"Action":"pass","Package":"example.com/module/internal/reader"}'
echo "` + boxStepMarker + wholeTreeJobStep + ` 1"
echo "` + boxRaceMarker + `"
printf '%s\n' '{"Action":"build-output","Output":"WORK=/work/go-build2\n"}'
echo '{"Action":"fail","Package":"example.com/module/internal/racer"}'
echo "` + boxStepMarker + wholeTreeRaceJobStep + ` 1"
exit 1
`

// A run of the due whole tree readers alone hands back what proving them needs: it runs their script, handed the
// merge, its pin and where it holds TypeScript and no package or race token, on a tests' work folder emptied first,
// and reads the plain run's logs and the -race run's by import path, the reader that failed under -race, and the run's
// verdict, which says it.
//
// Not parallel: it sets integrateJobShellVariable, which runIntegrateJobScript reads from this process's environment.
func TestARunOfTheDueReadersAloneHandsBackWhatTheirProofNeeds(test *testing.T) {
	needs.Tool(test, "sh", "the stand-in for bash is a shell script")
	scratch := test.TempDir()
	shell := filepath.Join(scratch, "shell")
	if writeError := executable_testing.WriteFile(shell, []byte(wholeTreeOnlyShell), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(integrateJobShellVariable, shell)
	seen, testWork := test.TempDir(), filepath.Join(scratch, "test-work")
	// A log a run before this one left, which the run's own folder never holds.
	writeFixtureFile(test, filepath.Join(testWork, "go-build0", "b001", wholeTreeTestLogName), "open /stale\n")
	writeFixtureFile(test, filepath.Join(testWork, "go-build0", "b001", "importcfg.link"),
		"packagefile example.com/module/internal/reader.test=x\n")
	commit := strings.Repeat("c", 40)
	stage := &wholeTreeStage{scratch: scratch, merge: commit, account: func(string) {
		// The run says nothing to the account: its verdict and its logs are what the test reads.
	}}
	runs, verdict, runError := stage.runWholeTreeOnly(macBoxScript, "pin", "TypeScript", testWork,
		wholeTreeOnlyDue(), []string{"SEEN=" + seen, "TEST_WORK=" + testWork, "COMMIT=" + commit}, discarded())
	if runError != nil {
		test.Fatal(runError)
	}
	if script := string(readMaybeMissing(test, filepath.Join(seen, "script"))); !strings.Contains(script,
		"\n"+macBoxWholeTreeOnlySetting+"\n") || !strings.Contains(script,
		"\n"+wholeTreeDueLine(stage, wholeTreeOnlyDue())+"\n") {
		test.Errorf("the run's script was not the readers' alone:\n%s", script)
	}
	if arguments := string(readMaybeMissing(test, filepath.Join(seen, "arguments"))); arguments !=
		"-s\n--\n"+commit+"\npin\n\nTypeScript\n" {
		test.Errorf("the run was handed %q, want the merge, its pin, no race token, TypeScript and no package",
			arguments)
	}
	const reader = "example.com/module/internal/reader"
	const racer = "example.com/module/internal/racer"
	if log := runs.reads[reader]; !slices.Equal(log, []string{gotest.LogHeaderLine, "getenv PWD",
		test_log.EndLine}) {
		test.Errorf("the plain reader's log reads %q", log)
	}
	if log := runs.raceReads[racer]; !slices.Equal(log, []string{gotest.LogHeaderLine, "open ../.."}) {
		test.Errorf("the -race reader's log reads %q", log)
	}
	if len(runs.failed) != 0 || !slices.Equal(runs.raceFailed, []string{racer}) {
		test.Errorf("the run failed %q and under -race %q, want only %s under -race", runs.failed, runs.raceFailed,
			racer)
	}
	if verdict.commit != commit || verdict.race == nil || !verdict.race.failed() {
		test.Errorf("the verdict names %s and its -race half %+v, want the commit and the -race failure",
			verdict.commit, verdict.race)
	}
	if _, statError := os.Stat(filepath.Join(testWork, "go-build0")); statError == nil {
		test.Error("the tests' work folder kept a run before this one's")
	}
}

// wholeTreeOnlyEndShell is wholeTreeOnlyShell keeping in `SEEN` what the script was handed of test-exec's end: the
// variable naming it, `unset` when there is none, and `end` written to the descriptor it names.
var wholeTreeOnlyEndShell = strings.Replace(wholeTreeOnlyShell, "cat > \"$SEEN/script\"\n", "cat > \"$SEEN/script\"\n"+
	"printf '%s\\n' \"${"+testExecFdVariable+":-unset}\" > \"$SEEN/variable\"\n"+
	"[ -z \"${"+testExecFdVariable+":-}\" ] || printf end >&\"$"+testExecFdVariable+"\"\n", 1)

// A run of the due readers alone behind the runner's test-exec hands the script test-exec's end at
// testExecEndInScript, named in its variable, and keeps that variable through the script's taking out of the
// runner's variables, so a reader's wrapper finds it. With no exec prefix the script and its environment are what
// they were: no end, no variable, and the script's runner variables all taken out. A prefix with no end to hand is
// no run at all.
//
// Not parallel: it sets integrateJobShellVariable, which runIntegrateJobScript reads from this process's environment.
func TestARunOfTheReadersAloneThroughTheRunnerHandsTheScriptTestExecsEnd(test *testing.T) {
	needs.Tool(test, "sh", "the stand-in for bash is a shell script")
	shell := filepath.Join(test.TempDir(), "shell")
	if writeError := executable_testing.WriteFile(shell, []byte(wholeTreeOnlyEndShell), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(integrateJobShellVariable, shell)
	commit := strings.Repeat("c", 40)
	run := func(stage *wholeTreeStage) (string, string, error) {
		seen, scratch := test.TempDir(), test.TempDir()
		stage.scratch, stage.merge = scratch, commit
		stage.account = func(string) {
			// The run says nothing to the account: what the script was handed is what the test reads.
		}
		_, _, runError := stage.runWholeTreeOnly(macBoxScript, "pin", "TypeScript", testWorkIn(scratch),
			wholeTreeOnlyDue(), []string{"SEEN=" + seen, "TEST_WORK=" + testWorkIn(scratch), "COMMIT=" + commit},
			discarded())
		return string(readMaybeMissing(test, filepath.Join(seen, "script"))),
			strings.TrimSpace(string(readMaybeMissing(test, filepath.Join(seen, "variable")))), runError
	}
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test has read what it reads, and the pipe goes with it
	defer writer.Close() // Ignored: closed already once the script ended, or the test failed before
	script, variable, runError := run(&wholeTreeStage{execPrefix: wholeTreeThroughRunner, testExecEnd: writer})
	if runError != nil {
		test.Fatal(runError)
	}
	if closeError := writer.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	if reached, readError := io.ReadAll(reader); readError != nil || string(reached) != "end" {
		test.Errorf("test-exec's end read %q (%v), want the script's write", reached, readError)
	}
	if variable != strconv.Itoa(testExecEndInScript) {
		test.Errorf("the script's %s is %q, want %d", testExecFdVariable, variable, testExecEndInScript)
	}
	if kept, keptError := withTestExecKept(macBoxScript); keptError != nil || !strings.Contains(script,
		sharedBoxTestsVariables+" "+testExecFdVariable) || strings.Count(kept, testExecFdVariable) != 1 {
		test.Errorf("the script doesn't keep %s among the tests' variables (%v):\n%s", testExecFdVariable,
			keptError, script)
	}
	direct := &wholeTreeStage{}
	script, variable, runError = run(direct)
	if runError != nil {
		test.Fatal(runError)
	}
	if want, wantError := direct.wholeTreeOnlyScript(macBoxScript, wholeTreeOnlyDue()); wantError != nil ||
		script != want || strings.Contains(script, testExecFdVariable) || variable != "unset" {
		test.Errorf("with no exec prefix the script was handed %s=%s, and its script moved (%v):\n%s",
			testExecFdVariable, variable, wantError, script)
	}
	if _, _, endless := run(&wholeTreeStage{execPrefix: wholeTreeThroughRunner}); endless == nil {
		test.Error("a run behind the runner's test-exec with no end to hand it ran")
	}
}

// wholeTreeEndGo stands in for the pinned go in the due readers' run alone behind test-exec: each call records in
// END_CALLS whether it holds test-exec's end at testExecEndInScript, and answers as the gate asks, a go test passing
// the package it was handed last.
const wholeTreeEndGo = `#!/bin/bash
if { true >&8; } 2>/dev/null; then held=held; else held=closed; fi
echo "$held: $*" >> "$END_CALLS"
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test) echo '{"Action":"pass","Package":"'"${!#}"'","Elapsed":0.1}'; exit 0 ;;
esac
exit 0
`

// In the due readers' run alone behind test-exec its end is lent to the readers' go tests alone, plain and -race,
// whose wrappers run test-exec: the gate's script, run whole with a stand-in go, starts every other go, `go env`, `go
// mod download` and `go mod verify` among them, with the end closed. Without the lending every go held it.
func TestInTheReadersRunAloneOnlyTheirGoTestsHoldTestExecsEnd(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(wholeTreeEndGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	digest := toolchainDigest(test, goroot)
	tree := test.TempDir()
	commitFixture(test, tree, map[string]string{"go.mod": "module example.com/module\n\ngo 1.27\n"})
	installedNode, installedNodeDigest := standInNode(test)
	stage := &wholeTreeStage{scratch: test.TempDir(), execPrefix: wholeTreeThroughRunner}
	kept, keptError := withTestExecKept(sharedBoxGate)
	gate, lentError := withTestExecLent(kept)
	if failure := errors.Join(keptError, lentError); failure != nil {
		test.Fatal(failure)
	}
	script := "set -euo pipefail\n" + `goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races=""; shift 4` +
		"\n" + macBoxWholeTreeOnlySetting + "\n" + wholeTreeDueLine(stage, wholeTreeOnlyDue()) + "\n" + gate
	calls := filepath.Join(test.TempDir(), "calls")
	inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_")
	})
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test reads nothing of it
	defer writer.Close() // Ignored: closed already once the script ended, or the test failed before
	handedEnvironment, handed := (&wholeTreeStage{testExecEnd: writer}).testExecHanded(append(
		own_go_cache.Environment(inherited, test.TempDir()), "TMPDIR="+test.TempDir(), "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "END_CALLS="+calls, boxBesideVariable+"=on"))
	output, gateError := runIntegrateJobScriptHanding(tree, script, []string{goroot, digest, installedNode,
		installedNodeDigest}, withTestsKept(handedEnvironment), handed, discarded())
	if gateError != nil {
		test.Fatalf("the gate failed (%v):\n%s", gateError, output)
	}
	held, closed := []string{}, []string{}
	for _, call := range strings.Split(strings.TrimSpace(string(readMaybeMissing(test, calls))), "\n") {
		if said, isHeld := strings.CutPrefix(call, "held: "); isHeld {
			held = append(held, said)
		} else {
			closed = append(closed, call)
		}
	}
	// The two jobs run beside each other, so either may call first.
	holds := func(part string) bool {
		return slices.ContainsFunc(held, func(call string) bool { return strings.Contains(call, part) })
	}
	if len(held) != 2 || !holds(`-json -exec `+stage.wholeTreeWrapperPath(false)) ||
		!holds(`-race -exec `+stage.wholeTreeWrapperPath(true)) {
		test.Errorf("the go calls holding test-exec's end were\n%s\nwant the readers' two go tests alone",
			strings.Join(held, "\n"))
	}
	for _, want := range []string{"closed: env", "closed: mod download", "closed: mod verify"} {
		if !slices.ContainsFunc(closed, func(call string) bool { return strings.HasPrefix(call, want) }) {
			test.Errorf("no go call read %q; the closed ones were\n%s", want, strings.Join(closed, "\n"))
		}
	}
}

// Test-exec's end, handed to the script, reaches a reader's wrapper: its variable stays through the script's taking
// out of the runner's variables (sharedBoxRunnerVariablesBlock), kept there for the exec prefix (withTestExecKept),
// and its descriptor stays open through what starts the wrapper, a go test, whose stand-in here starts the wrapper's
// as its child. Without the keep the block takes the variable out, and the wrapper finds no end.
func TestTestExecsEndReachesAReadersWrapperThroughTheScript(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the tests' script runs in bash")
	stand := test.TempDir()
	records := filepath.Join(stand, "records")
	wrapper, goStandIn := filepath.Join(stand, "wrapper"), filepath.Join(stand, "go")
	for place, contents := range map[string]string{
		wrapper: "#!/bin/sh\nprintf '%s\\n' \"${" + testExecFdVariable + ":-unset}\" >> " + shellQuoted(records) +
			"\n[ -z \"${" + testExecFdVariable + ":-}\" ] || printf wrapper >&\"$" + testExecFdVariable + "\"\n",
		goStandIn: "#!/bin/sh\n" + shellQuoted(wrapper) + "\n",
	} {
		if writeError := executable_testing.WriteFile(place, []byte(contents), 0o755); writeError != nil {
			test.Fatal(writeError)
		}
	}
	kept, keptError := withTestExecKept(sharedBoxRunnerVariablesBlock)
	if keptError != nil {
		test.Fatal(keptError)
	}
	environment := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_") || strings.HasPrefix(variable, integrateJobShellVariable+"=")
	})
	for _, block := range []struct {
		text string
		want string
	}{{text: kept, want: "wrapper"}, {text: sharedBoxRunnerVariablesBlock, want: ""}} {
		reader, writer, pipeError := os.Pipe()
		if pipeError != nil {
			test.Fatal(pipeError)
		}
		handedEnvironment, handed := (&wholeTreeStage{testExecEnd: writer}).testExecHanded(environment)
		output, runError := runIntegrateJobScriptHanding(stand, "set -euo pipefail\n"+block.text+
			shellQuoted(goStandIn)+"\n", nil, handedEnvironment, handed, discarded())
		closeError := writer.Close()
		reached, readError := io.ReadAll(reader)
		if failure := errors.Join(runError, closeError, readError, reader.Close()); failure != nil {
			test.Fatalf("the script failed (%v):\n%s", failure, output)
		}
		if string(reached) != block.want {
			test.Errorf("the wrapper wrote %q to test-exec's end, want %q, its variable as it saw it:\n%s", reached,
				block.want, readMaybeMissing(test, records))
		}
	}
}
