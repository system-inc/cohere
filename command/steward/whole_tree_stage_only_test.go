//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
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
// as the script would, the plain reader passing and the -race reader failing. Each event whose output holds an escape
// is printed by printf, since a POSIX sh's echo reads `\n` as a newline.
const wholeTreeOnlyShell = `#!/bin/sh
cat > "$SEEN/script"
printf '%s\n' "$@" > "$SEEN/arguments"
logged() {
  mkdir -p "$TEST_WORK/$1/b001"
  printf 'packagefile %s.test=x\n' "$2" > "$TEST_WORK/$1/b001/importcfg.link"
  printf '%s\n' "$3" > "$TEST_WORK/$1/b001/` + wholeTreeTestLogName + `"
}
logged go-build1 example.com/module/internal/reader "getenv PWD"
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
	if log := runs.reads[reader]; !slices.Equal(log, []string{gotest.LogHeaderLine, "getenv PWD"}) {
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
