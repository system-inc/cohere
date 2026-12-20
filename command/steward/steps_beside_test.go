//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// barrierGo stands in for a shared box's go whose test runs wait for each other: each go test it is asked for leaves
// a file in GATE_BARRIER and waits up to 20 seconds for GATE_BARRIER_COUNT of them, so the runs pass only when they
// run at once, and a run asked after another ended waits out its time and fails. GATE_MODULE_FAILS fails the
// module's own run, its package `example.com/module`, after the wait.
const barrierGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  [ -z "${GATE_ENVIRONMENT:-}" ] || env > "$GATE_ENVIRONMENT"
  # A job whose end is planted unwritable, a directory in the end file's place, ends before it says how it ended.
  case " $* " in
  *" -race -run "*|*" -race -exec "*) ;;
  *" -race "*) [ "${GATE_UNSPOKEN:-}" != race ] || mkdir "$(echo "$TMPDIR"/cohere-gate-beside.*)/race.end" ;;
  *) [ "${GATE_UNSPOKEN:-}" != tests ] || mkdir "$(echo "$TMPDIR"/cohere-gate-beside.*)/tests.end" ;;
  esac
  # With GATE_ALONE, a run that finds another in flight beside it says so and fails, so runs one after another pass.
  if [ -n "${GATE_ALONE:-}" ]; then
    mkdir "$GATE_BARRIER/running.$$"; sleep 0.5
    if [ "$(ls -d "$GATE_BARRIER"/running.* | wc -l)" -gt 1 ]; then
      echo '{"Action":"fail","Package":"example.com/beside"}'; rmdir "$GATE_BARRIER/running.$$"; exit 1
    fi
    rmdir "$GATE_BARRIER/running.$$"
  fi
  touch "$GATE_BARRIER/$$"
  waited=0
  while [ "$(ls "$GATE_BARRIER" | grep -cv '^running\.')" -lt "$GATE_BARRIER_COUNT" ]; do
    sleep 0.1; waited=$((waited + 1))
    if [ "$waited" -ge 200 ]; then echo '{"Action":"fail","Package":"example.com/alone"}'; exit 1; fi
  done
  # A run through a wrapper names the wrapper it was handed, so a test tells the plain wrapper from the -race one.
  wrapper=""; previous=""
  for argument in "$@"; do [ "$previous" != -exec ] || wrapper="$argument"; previous="$argument"; done
  case " $* " in
  *" -race -exec "*)
    echo '{"Action":"output","Package":"example.com/wholeraced","Output":"wrapper '"$wrapper"'"}'
    if [ -n "${GATE_WHOLE_RACE_FAILS:-}" ]; then echo '{"Action":"fail","Package":"example.com/wholeraced"}'; exit 1; fi
    echo '{"Action":"pass","Package":"example.com/wholeraced"}' ;;
  *" -race "*) echo '{"Action":"pass","Package":"example.com/raced"}' ;;
  *" -exec "*)
    echo '{"Action":"output","Package":"example.com/whole","Output":"wrapper '"$wrapper"'"}'
    echo '{"Action":"pass","Package":"example.com/whole"}' ;;
  *)
    if [ -n "${GATE_MODULE_FAILS:-}" ]; then echo '{"Action":"fail","Package":"example.com/module"}'; exit 1; fi
    echo '{"Action":"pass","Package":"example.com/module"}' ;;
  esac ;;
esac
`

// The module's run, the -race run of the plain tokens and the narrowed -race run run beside each other (#df7s7ej):
// each waits for the others to start, so run one after another the first would wait out its time and fail. Each job
// says its own step, marked beside, and the stage's wall is said once, as the step beside. Their output is printed in
// the order they ran one after another before, the race marker between, so the verdict reads as it did. And a module
// run that fails prints no -race run, which never ran then, so the gate fails on the module alone.
func TestTheGatesTestRunsRunBesideEachOther(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name        string
		moduleFails bool
	}{{"all passing", false}, {"the module failing", true}} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(barrierGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			barrier := test.TempDir()
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"TMPDIR="+test.TempDir(), "GATE_BARRIER="+barrier, "GATE_BARRIER_COUNT=3", boxBesideVariable+"=on")
			if row.moduleFails {
				environment = append(environment, "GATE_MODULE_FAILS=1")
			}
			script := "set -euo pipefail\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, "./internal/edit,./internal/go_language@AtOnce", "./...")
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			started := time.Now()
			output, gateError := gate.CombinedOutput()
			said := string(output)
			if strings.Contains(said, "example.com/alone") {
				test.Fatalf("a run waited out its time alone, so the runs ran one after another (%s):\n%s",
					time.Since(started).Round(time.Second), said)
			}
			if (gateError != nil) != row.moduleFails {
				test.Fatalf("the gate ended %v, want it failed %t:\n%s", gateError, row.moduleFails, said)
			}
			module := strings.Index(said, `"Package":"example.com/module"`)
			marker := strings.Index(said, boxRaceMarker+"\n")
			raced := strings.Index(said, `"Package":"example.com/raced"`)
			if module < 0 {
				test.Fatalf("the module's run wasn't printed:\n%s", said)
			}
			if row.moduleFails {
				if marker >= 0 || raced >= 0 {
					test.Errorf("a failed module's run printed its -race run:\n%s", said)
				}
				return
			}
			if marker < module || raced < marker {
				test.Errorf("the runs aren't printed module, marker, -race:\n%s", said)
			}
			for _, step := range []string{"tests", "race", "race-runs"} {
				if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(boxStepMarker+step) + ` [0-9]+ ` +
					boxStepBeside + `$`).MatchString(said) {
					test.Errorf("the run doesn't say the step %s beside the others:\n%s", step, said)
				}
			}
			if !strings.Contains(said, boxStepMarker+"beside ") {
				test.Errorf("the run doesn't say the stage's own wall:\n%s", said)
			}
		})
	}
}

// The whole tree readers an integrate job found due run in a job of their own beside the module's run, never after it
// in the module's job (#24pasb6): with the barrier at four, the module's run, the readers', the -race run and the
// narrowed -race run each wait for the others to start, so a readers' run started only once the module's ended would
// leave the module's waiting out its time. Its output is printed after the module's and before the race marker, so
// the job reads it as a part of the plain run, and it says its own step beside the others.
func TestTheDueWholeTreeReadersRunBesideTheModulesRun(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(barrierGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	digest := toolchainDigest(test, goroot)
	tree := test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
		"TMPDIR="+test.TempDir(), "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=4", boxBesideVariable+"=on")
	script := "set -euo pipefail\n" +
		`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" +
		"wholeTreeDue=example.com/whole; wholeTreeExec=/usr/bin/true\n" + sharedBoxGate
	installedNode, installedNodeDigest := standInNode(test)
	gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
		installedNodeDigest, "./internal/edit,./internal/go_language@AtOnce", "./...")
	gate.Dir, gate.Env = tree, withTestsKept(environment)
	output, gateError := gate.CombinedOutput()
	said := string(output)
	if strings.Contains(said, "example.com/alone") || gateError != nil {
		test.Fatalf("a run waited out its time alone, so the readers' run didn't start beside the module's (%v):\n%s",
			gateError, said)
	}
	module := strings.Index(said, `"Package":"example.com/module"`)
	whole := strings.Index(said, `"Package":"example.com/whole"`)
	marker := strings.Index(said, boxRaceMarker+"\n")
	if module < 0 || whole < module || marker < whole {
		test.Errorf("the runs aren't printed module, readers, race marker:\n%s", said)
	}
	if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(boxStepMarker+"whole-tree") + ` [0-9]+ ` + boxStepBeside +
		`$`).MatchString(said) {
		test.Errorf("the readers' run doesn't say its own step beside the others:\n%s", said)
	}
}

// A step said beside others is listed with its own time and never added to the run's wall: the stage's step, said
// once, holds it (#df7s7ej).
func TestAStepBesideOthersIsListedAndNotAddedToTheWall(test *testing.T) {
	test.Parallel()
	verdict := readTestJson([]byte(boxStepMarker + "toolchain 1\n" + boxStepMarker + "tests 700 " + boxStepBeside +
		"\n" + boxStepMarker + "sharded 280 " + boxStepBeside + "\n" + boxStepMarker + "beside 705\n"))
	if verdict.stepsWall != 706*time.Second {
		test.Errorf("the run's wall is %s, want 11m46s, the toolchain's and the stage's", verdict.stepsWall)
	}
	want := []string{"toolchain 1s", "tests 11m40s " + boxStepBeside, "sharded 4m40s " + boxStepBeside,
		"beside 11m45s"}
	if strings.Join(verdict.steps, "|") != strings.Join(want, "|") {
		test.Errorf("the steps read %q, want %q", verdict.steps, want)
	}
}

// gateRun is the gate script run for real with bash against the barrier go, in a tree that is a git repository so the
// run says what it tested, with the race tokens of TestTheGatesTestRunsRunBesideEachOther and the environment given.
func gateRun(test *testing.T, environment ...string) (string, []byte, error) {
	test.Helper()
	return gateRunWith(test, nil, environment...)
}

// gateRunWith is gateRun with hold, when it isn't nil, handed the tree and the bash command before the run, to change
// how the script runs: in a read-only tree, say, or inside a sandbox.
func gateRunWith(test *testing.T, hold func(tree string, bash *exec.Cmd), environment ...string) (string, []byte,
	error,
) {
	test.Helper()
	return gateRunWithGo(test, barrierGo, "./internal/edit,./internal/go_language@AtOnce", hold, environment...)
}

// gateRunWithGo is gateRunWith against goScript, the toolchain's go, and races, the race tokens.
func gateRunWithGo(test *testing.T, goScript string, races string, hold func(tree string, bash *exec.Cmd),
	environment ...string,
) (string, []byte, error) {
	test.Helper()
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(goScript),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	digest := toolchainDigest(test, goroot)
	tree := test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	gitEnvironment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	for _, arguments := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-q", "-m", "a module"}} {
		git := exec.Command("git", arguments...)
		git.Dir, git.Env = tree, gitEnvironment
		if output, gitError := git.CombinedOutput(); gitError != nil {
			test.Fatalf("git %v: %v\n%s", arguments, gitError, output)
		}
	}
	commit := exec.Command("git", "rev-parse", "HEAD")
	commit.Dir, commit.Env = tree, gitEnvironment
	head, headError := commit.Output()
	if headError != nil {
		test.Fatal(headError)
	}
	script := "set -euo pipefail\n" +
		`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" + sharedBoxGate
	installedNode, installedNodeDigest := standInNode(test)
	gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
		installedNodeDigest, races, "./...")
	gate.Dir = tree
	// The runner's variables the test itself runs under, on Shackler inside an integrate job, are never the run's: the
	// script drops them, so a test naming what it drops would name Shackler's too (J-7dqqs66). Each test names its own,
	// of `LOOM_` and of `STEWARD_` alike.
	inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_") || strings.HasPrefix(variable, "STEWARD_")
	})
	// Every variable handed is kept for the tests (withTestsKept), so the stand-in go reads what the test handed it,
	// before hold, which may take the escape out to run the gate as a runner does.
	gate.Env = withTestsKept(append(append(own_go_cache.Environment(inherited, test.TempDir()),
		"TMPDIR="+test.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"), environment...))
	if hold != nil {
		hold(tree, gate)
	}
	output, gateError := gate.CombinedOutput()
	return strings.TrimSpace(string(head)), output, gateError
}

// The gate script makes no temporary file of bash's own (#d49qcjg): it runs to its verdict in a tree held read-only,
// as the integrate job's tests run (holdTreeStill), inside a sandbox that denies writing /tmp and /var/tmp, as
// Shackler's does. The bash 3.2 a gate Mac runs makes a here-string's temporary file in /tmp, /var/tmp or else the
// current directory, never in `TMPDIR`, so a here-string in the script failed there (J-me06cyr), and before the hold
// made and removed its file in the tree's root, moving the root's time on every landing.
func TestTheGateScriptMakesNoTemporaryFileOfBashsOwn(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	sandbox := needs.Tool(test, "sandbox-exec", "the sandbox stands in for Shackler's, which denies writing /tmp")
	// Denied: /tmp, /var/tmp and the user's temporary folder under /var/folders, which Apple's bash 3.2 also tries. The
	// test's own directories stay writable, as an integrate job's `TMPDIR` is, and nothing wider: every t.TempDir of
	// this test lies in one directory of its own, which may itself be under /tmp or /var/folders.
	temporary, resolveError := filepath.EvalSymlinks(filepath.Dir(test.TempDir()))
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	profile := `(version 1)(allow default)(deny file-write* (subpath "/private/tmp") (subpath "/private/var/tmp")` +
		` (subpath "/private/var/folders"))(allow file-write* (subpath ` + strconv.Quote(temporary) + `))`
	// A process already in a sandbox can't apply this profile: on Shackler, inside the integrate kind's own,
	// sandbox-exec exits 71 with `sandbox_apply: Operation not permitted` (J-t6q02y9), though a profile allowing
	// everything still applies. There the job's own sandbox is the real one this stands in for, so the test is skipped
	// by name, and the Mac, where the profile applies, runs it.
	if probe, probeError := exec.Command(sandbox, "-p", profile, "/usr/bin/true").CombinedOutput(); probeError != nil {
		test.Skipf("sandbox-exec can't apply the profile here, so this runs inside a sandbox already: %v: %s",
			probeError, strings.TrimSpace(string(probe)))
	}
	hold := func(tree string, bash *exec.Cmd) {
		if changeError := os.Chmod(tree, 0o555); changeError != nil {
			test.Fatal(changeError)
		}
		test.Cleanup(func() {
			if changeError := os.Chmod(tree, 0o755); changeError != nil {
				test.Error(changeError)
			}
		})
		bash.Args = append([]string{"sandbox-exec", "-p", profile}, bash.Args...)
		bash.Path = sandbox
	}
	_, output, gateError := gateRunWith(test, hold, "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=1")
	if gateError != nil || strings.Contains(string(output), "cannot create temp file") {
		test.Errorf("the gate in a read-only tree, /tmp denied, didn't reach its verdict (%v):\n%s", gateError, output)
	}
	for _, script := range []string{sharedBoxGate, macBoxScript, sharedBoxShards} {
		if strings.Contains(script, "<<") {
			test.Errorf("a gate script holds a here-string or a here-document, which bash 3.2 makes in the current " +
				"directory when /tmp is denied")
		}
	}
}

// A job that ends before it says how it ended, its end file never written, fails the run in words, for a module job as
// for a -race job, and the box's run reads as refused or as no verdict naming it, never as passed (the Go Square's
// must on #df7s7ej): read as passed, a job killed before its end would land.
func TestAJobThatNeverSaidHowItEndedRefusesTheRun(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	races := []string{"./internal/edit", "./internal/go_language@AtOnce"}
	for _, kind := range []string{"tests", "race"} {
		test.Run(kind, func(test *testing.T) {
			test.Parallel()
			commit, output, gateError := gateRun(test, "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=3",
				"GATE_UNSPOKEN="+kind, boxBesideVariable+"=on")
			want := "the " + kind + " run ended before it said how it ended"
			if gateError == nil || !strings.Contains(string(output), sharedBoxRefusedMarker+want) {
				test.Fatalf("the gate didn't fail saying %q (%v):\n%s", want, gateError, output)
			}
			verdict, unavailable := readBoxRun(output, gateError, "Shackler", commit, races)
			if !strings.Contains(verdict.refused, want) && !strings.Contains(unavailable, want) {
				test.Errorf("the box's run reads as refused %q, no verdict %q, want either to say %q", verdict.refused,
					unavailable, want)
			}
		})
	}
}

// A box with a core budget runs the test jobs one after another, saying so: each job sizes its go to the whole
// budget, so beside each other they would hold the budget several times over (the Go Square's must on #df7s7ej).
// Each go test the barrier go is asked fails when it finds another in flight beside it, so the run passes only one
// after another.
//
// A box asked for nothing runs them one after another too, saying why (system_cohere's ruling on #df7s7ej, Nov 28): on
// a CPU-bound Shackler the jobs at once bought no time and turned timing tests red. Asked to run them beside, a
// budgeted box still runs them one after another.
func TestAGateBoxRunsItsTestJobsOneAfterAnotherUnlessAsked(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	const budgeted = "a core budget of 4 cores runs the test jobs one after another"
	for _, row := range []struct {
		name        string
		environment []string
		says        string
	}{
		{"a budgeted box", []string{boxCoreBudgetVariable + "=4"}, budgeted},
		{"a budgeted box asked to run them beside", []string{boxCoreBudgetVariable + "=4", boxBesideVariable + "=on"},
			budgeted},
		{"a box asked for nothing", nil, "the test jobs run one after another, since " + boxBesideVariable +
			" is not on"},
		// The integrate job's forecast is its one choice (macBoxBesideLine, #ca09g8n): asked in series, the variable
		// on in the job's environment moves nothing.
		{"an integrate job whose forecast asks for series", []string{"besideAsked=off", boxBesideVariable + "=on"},
			"the test jobs run one after another, as the integrate job's forecast asks"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			_, output, gateError := gateRun(test, append([]string{"GATE_BARRIER=" + test.TempDir(),
				"GATE_BARRIER_COUNT=1", "GATE_ALONE=1"}, row.environment...)...)
			said := string(output)
			if gateError != nil || strings.Contains(said, "example.com/beside") {
				test.Fatalf("the run ran its jobs beside each other (%v):\n%s", gateError, said)
			}
			if !strings.Contains(said, boxSeriesMarker+row.says) {
				test.Errorf("the run doesn't say %q:\n%s", row.says, said)
			}
			// Run one after another, each step's seconds are its own and add to the run's wall, so none is marked
			// beside and the stage says no wall of its own (system_cohere's correction on #9b9d4x3).
			for _, step := range []string{"tests", "race", "race-runs"} {
				if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(boxStepMarker+step) + ` [0-9]+$`).
					MatchString(said) {
					test.Errorf("the run doesn't say the step %s, unmarked:\n%s", step, said)
				}
			}
			if strings.Contains(said, boxStepMarker+"beside ") {
				test.Errorf("a run of its jobs one after another says a stage beside:\n%s", said)
			}
		})
	}
}

// An integrate job whose forecast asks for its test parts beside each other gets them beside each other, with no
// variable of its environment asking (macBoxBesideLine, #ca09g8n): each go test the barrier go is asked waits for
// the other two, so run one after another the first waits out its time and fails. Each part's step is marked beside,
// and the verdict reads as it does in series.
func TestAnIntegrateJobsForecastRunsTheGatesTestJobsBesideEachOther(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	commit, output, gateError := gateRun(test, "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT=3",
		"besideAsked=on")
	said := string(output)
	if gateError != nil || strings.Contains(said, "example.com/alone") {
		test.Fatalf("the forecast's beside ran the jobs one after another (%v):\n%s", gateError, said)
	}
	if strings.Contains(said, boxSeriesMarker) {
		test.Errorf("a run asked beside says it ran in series:\n%s", said)
	}
	for _, step := range []string{"tests", "race", "race-runs"} {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(boxStepMarker+step) + ` [0-9]+ ` + boxStepBeside + `$`).
			MatchString(said) {
			test.Errorf("the run doesn't say the step %s beside the others:\n%s", step, said)
		}
	}
	verdict, unavailable := readBoxRun(output, gateError, "Shackler", commit,
		[]string{"./internal/edit", "./internal/go_language@AtOnce"})
	if unavailable != "" || verdict.refused != "" {
		test.Errorf("the box's run beside reads as no verdict %q, refused %q, want its verdict", unavailable,
			verdict.refused)
	}
}

// workGo stands in for a box's go whose tests keep their work directories: a test run records its environment in
// WORK_ENVIRONMENT, and asked for -work leaves a work directory under `TMPDIR` holding a test log, as go test does.
const workGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
test)
  env > "$WORK_ENVIRONMENT.$$"
  case " $* " in
  *" -work "*) mkdir -p "$TMPDIR/go-build$$/b001"; echo "# test log" > "$TMPDIR/go-build$$/b001/testlog.txt" ;;
  esac
  echo '{"Action":"pass","Package":"example.com/module","Elapsed":1}' ;;
esac
`

// An integrate job's tests keep their work directories without Go's temporary directory moving (#d49qcjg, after #132
// sent main's judge red on J-ntn32ae): no test binary sees `GOTMPDIR`, so testing.T.TempDir makes its directory under
// `TMPDIR`, which a test may move to steer it, and each work directory the tests made under `TMPDIR` is moved into
// testWork, the one there before them left where it was.
func TestAnIntegrateJobsTestsKeepTheirWorkWithoutGoTemporaryDirectory(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	temporary, work := test.TempDir(), test.TempDir()
	recorded := filepath.Join(test.TempDir(), "environment")
	writeFixtureFile(test, filepath.Join(temporary, "go-build-before", "b001", "testlog.txt"), "# test log\n")
	_, output, gateError := gateRunWithGo(test, workGo, "", nil, "TMPDIR="+temporary, "testWork="+work,
		"WORK_ENVIRONMENT="+recorded, "GOTMPDIR="+test.TempDir())
	if gateError != nil {
		test.Fatalf("the gate failed (%v):\n%s", gateError, output)
	}
	environments, globError := filepath.Glob(recorded + ".*")
	if globError != nil || len(environments) == 0 {
		test.Fatalf("no go test recorded its environment (%v):\n%s", globError, output)
	}
	for _, environment := range environments {
		for line := range strings.SplitSeq(string(readMaybeMissing(test, environment)), "\n") {
			if strings.HasPrefix(line, "GOTMPDIR=") {
				test.Errorf("a test saw %s", line)
			}
		}
	}
	moved, movedError := filepath.Glob(filepath.Join(work, "go-build*", "b001", "testlog.txt"))
	if movedError != nil || len(moved) == 0 {
		test.Errorf("no work directory was moved into testWork:\n%s", output)
	}
	if _, statError := os.Stat(filepath.Join(work, "go-build-before")); !os.IsNotExist(statError) {
		test.Errorf("a work directory there before the tests was moved: %v", statError)
	}
}

// The due readers' -race runs run in a job of their own beside the other -race jobs, and are printed after the
// -race run's own (#24pasb6): with the barrier at five, the module's run, the readers' run, the -race run, the narrowed
// -race run and the readers' -race run each wait for the others to start. Their output follows the race marker and
// the narrowed run's step, and they say their own step beside the others. With no other -race token the marker is
// still printed, since the readers' -race run is the -race run then.
func TestTheDueWholeTreeReadersRaceRunsRunBesideTheOtherRaceRuns(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name     string
		races    string
		plainDue string
		count    string
		fails    bool
	}{
		{"beside other race tokens", "./internal/edit,./internal/go_language@AtOnce", "example.com/whole", "5", false},
		{"with no other race token", "", "", "2", false},
		{"failing", "./internal/edit,./internal/go_language@AtOnce", "example.com/whole", "5", true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(barrierGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree := test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"TMPDIR="+test.TempDir(), "GATE_BARRIER="+test.TempDir(), "GATE_BARRIER_COUNT="+row.count,
				boxBesideVariable+"=on")
			if row.fails {
				environment = append(environment, "GATE_WHOLE_RACE_FAILS=1")
			}
			// Two wrappers the stand-in go never runs, apart by name, so the line it names says which job used which.
			script := "set -euo pipefail\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; wholeTreeDue="$6"; ` +
				`wholeTreeRaceDue="$7"; shift 7; wholeTreeExec=/the/plain/wrapper; ` +
				"wholeTreeRaceExec=/the/race/wrapper\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, row.races, row.plainDue, "./internal/census@^TestAWalk$", "./...")
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			output, gateError := gate.CombinedOutput()
			said := string(output)
			if strings.Contains(said, "example.com/alone") {
				test.Fatalf("a run waited out its time alone, so the readers' -race run didn't start beside the "+
					"others (%v):\n%s", gateError, said)
			}
			// A readers' -race run that fails fails the -race verdict, and so the gate, as any -race run does.
			if (gateError != nil) != row.fails {
				test.Fatalf("the gate ended %v, want it failed %t:\n%s", gateError, row.fails, said)
			}
			// The -race key answers for the -race binary alone, so its run goes through the -race wrapper, and the
			// plain readers' through the plain one: a swap would keep a plain run's green as a -race pass.
			if !strings.Contains(said, `"Package":"example.com/wholeraced","Output":"wrapper /the/race/wrapper"`) {
				test.Errorf("the readers' -race run didn't run through the -race wrapper:\n%s", said)
			}
			if row.plainDue != "" &&
				!strings.Contains(said, `"Package":"example.com/whole","Output":"wrapper /the/plain/wrapper"`) {
				test.Errorf("the readers' plain run didn't run through the plain wrapper:\n%s", said)
			}
			marker := strings.Index(said, boxRaceMarker+"\n")
			wholeRaced := strings.Index(said, `"Package":"example.com/wholeraced"`)
			wholeRaceStep := strings.Index(said, boxStepMarker+"whole-tree-race ")
			if marker < 0 || wholeRaced < marker || wholeRaceStep < wholeRaced {
				test.Errorf("the readers' -race run isn't printed after the race marker, then its step:\n%s", said)
			}
			if row.races != "" {
				raceRuns := strings.Index(said, boxStepMarker+"race-runs ")
				if raceRuns < marker || wholeRaced < raceRuns {
					test.Errorf("the readers' -race run isn't printed after the narrowed -race run's step:\n%s",
						said)
				}
			}
			if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(boxStepMarker+"whole-tree-race") + ` [0-9]+ ` +
				boxStepBeside + `$`).MatchString(said) {
				test.Errorf("the readers' -race run doesn't say its own step beside the others:\n%s", said)
			}
		})
	}
}

// buildingGo is a stand-in go for the build of the whole tree readers: it answers the script's questions, lists each
// package's directory as /readers/<package>, and writes the file go test -c is asked for, naming in it whether -race
// was.
const buildingGo = `#!/bin/bash
case "$1" in
env)
  case "$2" in
  GOROOT) echo "$GOROOT" ;;
  GOOS|GOHOSTOS) echo linux ;;
  GOARCH) echo arm64 ;;
  -json) echo '{}' ;;
  CC) echo cc ;;
  *) echo "$2" ;;
  esac
  exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
list) for last; do :; done; echo "/readers/$last" ;;
test)
  output=""; raced=plain
  for argument in "$@"; do
    [ "$argument" != -race ] || raced=race
    [ "$previous" != -o ] || output="$argument"
    previous="$argument"
  done
  echo "a $raced test binary" > "$output" ;;
esac
`

// The build of the whole tree readers builds a -race binary beside the plain one for the import paths it is asked to,
// and for no other (#24pasb6): each is built by go test -c -race into `<hash>.race.test`, beside its sum, and said on a
// marker of its own, so a repository with no race reader pays nothing and the plain binaries are said as they were.
func TestTheBuildOfTheWholeTreeReadersBuildsRaceBinariesOnlyForTheOnesNamed(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name  string
		races string
		want  []string
	}{
		{"one named", "example.com/census", []string{"example.com/census"}},
		{"none named", "", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			goroot := filepath.Join(test.TempDir(), "go")
			writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
			if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(buildingGo),
				0o755); writeError != nil {
				test.Fatal(writeError)
			}
			digest := toolchainDigest(test, goroot)
			tree, binaries := test.TempDir(), test.TempDir()
			writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
			environment := append(own_go_cache.Environment(withoutModuleCache(os.Environ()), test.TempDir()),
				"TMPDIR="+test.TempDir())
			script := "set -euo pipefail\n" +
				`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; wholeTreeBuild="$5"; wholeTreeRaceBuild="$6"; ` +
				`races=""; shift 6` + "\n" + sharedBoxGate
			installedNode, installedNodeDigest := standInNode(test)
			gate := exec.Command("bash", "-c", script, "gate", goroot, digest, installedNode,
				installedNodeDigest, binaries, row.races, "example.com/corpus", "example.com/census")
			gate.Dir, gate.Env = tree, withTestsKept(environment)
			output, gateError := gate.CombinedOutput()
			said := string(output)
			if gateError != nil {
				test.Fatalf("the build ended %v:\n%s", gateError, said)
			}
			plain := readWholeTreeBinaries(output, boxWholeTreeBinaryMarker)
			raced := readWholeTreeBinaries(output, boxWholeTreeRaceBinaryMarker)
			if len(plain) != 2 || len(raced) != len(row.want) {
				test.Fatalf("the build said %d plain binaries and %d -race, want 2 and %d:\n%s", len(plain), len(raced),
					len(row.want), said)
			}
			for _, importPath := range []string{"example.com/corpus", "example.com/census"} {
				directory := "/readers/" + importPath
				for _, built := range []struct{ path, kind string }{
					{keyedBinary(binaries, directory), "plain"}, {keyedRaceBinary(binaries, directory), "race"},
				} {
					contents, readError := os.ReadFile(built.path)
					raceAsked := slices.Contains(row.want, importPath)
					if built.kind == "race" && !raceAsked {
						if readError == nil {
							test.Errorf("%s's -race binary was built though it wasn't asked for", importPath)
						}
						continue
					}
					if readError != nil || string(contents) != "a "+built.kind+" test binary\n" {
						test.Errorf("%s's %s binary reads %q (%v), want it built by go test -c", importPath, built.kind,
							contents, readError)
						continue
					}
					sum, sumError := os.ReadFile(built.path + ".sum")
					buildSaid := plain[importPath]
					if built.kind == "race" {
						buildSaid = raced[importPath]
					}
					if sumError != nil || strings.TrimSpace(string(sum)) != buildSaid {
						test.Errorf("%s's %s binary's sum file reads %q (%v), the build said %s", importPath,
							built.kind, sum, sumError, buildSaid)
					}
				}
			}
		})
	}
}
