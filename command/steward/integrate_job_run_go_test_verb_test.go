//go:build unix

package main

import (
	"io"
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
)

// verbRunner stands in for loom-job-runner's go-test verb (loom-node job_wrapper/go_test_client.go): it appends each
// call's arguments and the end it was handed to VERB_CALLS, fails a call made while another runs, as root's verb
// answers GoTestBusy, refuses any flag but -race and a joined -run=, as root does, and refuses every call in the word
// VERB_REFUSES names, when it names one, as the client says root's refusal. Then it replays what root's
// `go test -json` streams back for a passing run: each named test's events under a -run of `^(...)$`, and each
// pattern's package passing, a module directory read under example.com/module.
const verbRunner = `#!/bin/bash
[ "$1" = go-test ] || { echo "loom-job-runner: no such word $1" >&2; exit 1; }
shift
printf '%s fd=%s\n' "$*" "${LOOM_GO_TEST_FD:-unset}" >> "$VERB_CALLS"
if ! mkdir "$VERB_LOCK" 2>/dev/null; then
  echo "overlapped: $*" >> "$VERB_CALLS"
  echo "loom-job-runner: go-test: GoTestBusy a verb of the job's runs, and one runs at a time" >&2
  exit 1
fi
sleep 0.2
if [ -n "${VERB_REFUSES:-}" ]; then
  echo "loom-job-runner: go-test: $VERB_REFUSES a verb of the job's runs, and one runs at a time" >&2
  rmdir "$VERB_LOCK"
  exit 1
fi
run=""; patterns=()
for argument in "$@"; do
  case "$argument" in
  -race) ;;
  -run=*) run="${argument#-run=}" ;;
  -*) echo "loom-job-runner: go-test: GoTestFlagsRefused $argument" >&2; rmdir "$VERB_LOCK"; exit 1 ;;
  *) patterns+=("$argument") ;;
  esac
done
for pattern in "${patterns[@]}"; do
  case "$pattern" in
  ./...) package=example.com/module ;;
  ./*) package="example.com/module/${pattern#./}" ;;
  *) package="$pattern" ;;
  esac
  echo '{"Time":"2026-12-06T10:00:00Z","Action":"start","Package":"'"$package"'"}'
  case "$run" in
  "^("*")\$")
    for name in $(printf '%s' "$run" | sed 's/^\^(//; s/)\$$//' | tr '|' ' '); do
      echo '{"Time":"2026-12-06T10:00:00Z","Action":"run","Package":"'"$package"'","Test":"'"$name"'"}'
      echo '{"Time":"2026-12-06T10:00:01Z","Action":"pass","Package":"'"$package"'","Test":"'"$name"'","Elapsed":0.1}'
    done ;;
  esac
  ok='"Output":"ok  \t'"$package"'\t0.2s\n"'
  echo '{"Time":"2026-12-06T10:00:01Z","Action":"output","Package":"'"$package"'",'"$ok"'}'
  echo '{"Time":"2026-12-06T10:00:01Z","Action":"pass","Package":"'"$package"'","Elapsed":0.2}'
done
rmdir "$VERB_LOCK"
`

// verbBoxGo stands in for the account's own go on a box whose tests the verb runs: it answers the toolchain's and the
// modules' questions, finds a module directory's import path, and lists the sharded package's four tests, failing the
// listing under VERB_LISTING_FAILS. Any other go test fails, saying so in VERB_CALLS, so a recorded run that didn't go
// through the verb is red. A go that sees the verb's end in its environment says so there too.
const verbBoxGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
list)
  for argument in "$@"; do case "$argument" in ./*) echo "example.com/module/${argument#./}" ;; esac; done
  exit 0 ;;
test)
  [ -z "${LOOM_GO_TEST_FD+set}" ] || echo "the account's go saw the verb's end: $*" >> "$VERB_CALLS"
  case " $* " in
  *" -list "*)
    if [ -n "${VERB_LISTING_FAILS:-}" ]; then echo "# example.com/module/sharded"; echo "a.go:1:1: no"; exit 1; fi
    printf '%s\n' TestOne TestTwo TestThree TestFour
    printf 'ok  \t%s\t0.1s\n' example.com/module/sharded
    exit 0 ;;
  esac
  echo "the account's go ran a test: $*" >> "$VERB_CALLS"
  echo '{"Action":"fail","Package":"example.com/module/account"}'
  exit 1 ;;
esac
`

// verbShardTable is the shard table the verb's gate runs are given: one package in two shards.
const verbShardTable = "shardTable='example.com/module/sharded 2'"

// When the job hands steward the runner's go-test verb, every recorded run of the gate's script goes through it, one
// after another (#stewverb): the module's run alone or beside the shard table's packages, each shard, a sharded
// package whose listing failed run whole, the plain -race run and each narrowed one, every call carrying only -race and
// a joined -run= of its own, the end handed to it, and never to the account's own go. The same script without the verb,
// which is what main runs, calls the runner never and runs every test on the account's go, which fails here, so the
// verb's road is what turns it green.
func TestTheRecordedRunsGoThroughTheRunnersGoTestVerbOneAtATime(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	for _, row := range []struct {
		name     string
		races    string
		packages []string
		listing  string
		calls    []string
	}{
		{
			name: "the module's run", races: "./internal/edit,./internal/go_language@AtOnce",
			packages: []string{"./..."},
			calls:    []string{"./...", "-race ./internal/edit", "-race -run=AtOnce ./internal/go_language"},
		},
		{
			name: "a sharded package", races: "./sharded,./internal/edit",
			packages: []string{"example.com/module/plain", "example.com/module/sharded"},
			calls: []string{"example.com/module/plain",
				"-run=^(TestOne|TestThree)$ example.com/module/sharded",
				"-run=^(TestTwo|TestFour)$ example.com/module/sharded",
				"-race -run=^(TestOne|TestThree)$ example.com/module/sharded",
				"-race -run=^(TestTwo|TestFour)$ example.com/module/sharded",
				"-race ./internal/edit"},
		},
		{
			name: "a sharded package whose listing fails", races: "./sharded,./internal/edit",
			packages: []string{"example.com/module/plain", "example.com/module/sharded"},
			listing:  "VERB_LISTING_FAILS=1",
			calls: []string{"example.com/module/plain", "example.com/module/sharded",
				"-race example.com/module/sharded", "-race ./internal/edit"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			runner := filepath.Join(test.TempDir(), "loom-job-runner")
			if writeError := executable_testing.WriteFile(runner, []byte(verbRunner), 0o755); writeError != nil {
				test.Fatal(writeError)
			}
			gate, replaceError := replacedOnce(sharedBoxGate, boxShardTableLine, verbShardTable)
			if replaceError != nil {
				test.Fatal(replaceError)
			}
			verbGate, verbError := throughGoTestVerb(gate, runner)
			if verbError != nil {
				test.Fatal(verbError)
			}
			environment := []string{}
			if row.listing != "" {
				environment = append(environment, row.listing)
			}

			// Today's script, as main runs it with the verb's end set: the runner is never called, and the account's
			// go runs the recorded tests and fails them.
			calls, _, output, gateError := verbGateRun(test, gate, row.races, row.packages, environment)
			if gateError == nil || strings.Contains(calls, "fd=") ||
				!strings.Contains(calls, "the account's go ran a test") {
				test.Fatalf("without the verb the gate ended %v, calling\n%s\nwant it red, the runner never "+
					"called:\n%s", gateError, calls, output)
			}

			calls, head, output, gateError := verbGateRun(test, verbGate, row.races, row.packages, environment)
			if gateError != nil {
				test.Fatalf("through the verb the gate failed (%v), calling\n%s\n%s", gateError, calls, output)
			}
			want := []string{}
			for _, call := range row.calls {
				want = append(want, call+" fd=7")
			}
			if got := strings.Split(strings.TrimSpace(calls), "\n"); !slices.Equal(got, want) {
				test.Errorf("the gate called\n%s\nwant, one after another, the end handed to each\n%s",
					strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			for _, flag := range []string{"-count", "-timeout", "-json", "-work", "-run ", "GOMAXPROCS"} {
				if strings.Contains(calls, flag) {
					test.Errorf("a verb call carries %s, which the kind's row and the verb carry:\n%s", flag, calls)
				}
			}
			if !strings.Contains(string(output), goTestVerbSeriesMarker+"\n") {
				test.Errorf("the gate didn't say its test jobs run one after another for the verb:\n%s", output)
			}
			verdict, unavailable := readBoxRun(output, gateError, "the box", head, strings.Split(row.races, ","))
			if unavailable != "" || verdict.failed() || verdict.shardRefusal() != "" || verdict.race == nil ||
				verdict.race.failed() {
				test.Errorf("the verb's run read as %q, failed %v, shards %q:\n%s", unavailable, verdict.failed(),
					verdict.shardRefusal(), output)
			}
		})
	}
}

// verbGateRun runs gate, the gate's script, for real with bash, against verbBoxGo and the verbRunner stand-in the
// script names, in a tree that is a git repository, handed races and packages, with the verb's end set and
// environment beside it. It returns what the runner and the account's go said of their calls, the tree's commit, the
// gate's output and how it ended.
func verbGateRun(test *testing.T, gate string, races string, packages []string, environment []string) (string,
	string, []byte, error,
) {
	test.Helper()
	goroot := filepath.Join(test.TempDir(), "go")
	writeFixtureFile(test, filepath.Join(goroot, "src", "fmt", "print.go"), "package fmt\n")
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(verbBoxGo),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	digest := toolchainDigest(test, goroot)
	tree := test.TempDir()
	writeFixtureFile(test, filepath.Join(tree, "go.mod"), "module example.com/module\n\ngo 1.27\n")
	gitEnvironment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	fixtureGit(test, gitEnvironment, tree, "", "init", "-q")
	fixtureGit(test, gitEnvironment, tree, "", "add", ".")
	fixtureGit(test, gitEnvironment, tree, "", "commit", "-q", "-m", "a module")
	head := fixtureGit(test, gitEnvironment, tree, "", "rev-parse", "HEAD")
	installedNode, installedNodeDigest := standInNode(test)
	script := "set -euo pipefail\n" +
		`goroot="$1"; digest="$2"; node="$3"; nodeDigest="$4"; races="$5"; shift 5` + "\n" + gate
	bash := exec.Command("bash", append([]string{"-c", script, "gate", goroot, digest, installedNode,
		installedNodeDigest, races}, packages...)...)
	bash.Dir = tree
	calls := filepath.Join(test.TempDir(), "calls")
	// The runner's variables the test itself runs under are never the run's, as gateRunWithGo says; the verb's end
	// is the one this run names, a descriptor's number the stand-in runner only carries.
	inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_")
	})
	bash.Env = append(append(own_go_cache.Environment(inherited, test.TempDir()), "TMPDIR="+test.TempDir(),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", goTestFileVariable+"=7", "VERB_CALLS="+calls,
		"VERB_LOCK="+filepath.Join(test.TempDir(), "running"), boxBesideVariable+"=on"), environment...)
	output, gateError := bash.CombinedOutput()
	return string(readMaybeMissing(test, calls)), head, output, gateError
}

// Without the verb's end the integrate job's script is the one it wrote before the verb, byte for byte: macBoxScript
// with the integrate job's own lines alone, every recorded go test its own and nothing of the verb in it. With a
// runner kept, each recorded go test is the verb's call and none is left on the account's go.
func TestWithoutTheVerbsEndTheGateScriptIsTheOneItWasByteForByte(test *testing.T) {
	test.Parallel()
	job := &integrateJobRun{tree: "/scratch/tree", scratch: "/scratch", steward: "/runner/steward",
		git: "/developer/usr/bin/git"}
	script, scriptError := job.gateScript()
	if scriptError != nil {
		test.Fatal(scriptError)
	}
	today, todayError := replacedOnce(macBoxScript, macBoxCopiedTreeLine, "copiedTree='/scratch/tree'")
	for _, line := range [][2]string{
		{macBoxTestWorkLine, "testWork='/scratch/test-work'"},
		{integrateJobLine, integrateJobSetting},
		{macBoxTestsGoCacheHomeLine, "testsGoCacheHome='/runner/steward'"},
		{sharedBoxPathLine, `export PATH='/developer/usr/bin:'"$goroot/bin:$node/bin:` + sharedBoxSystemPath + `"`},
	} {
		if todayError == nil {
			today, todayError = replacedOnce(today, line[0], line[1])
		}
	}
	if todayError != nil {
		test.Fatal(todayError)
	}
	if script != today {
		test.Errorf("without the verb the script differs from the one written before it")
	}
	for _, verb := range []string{goTestFileVariable, "go-test", "goTestVerb", "shardsFailedInSeries"} {
		if strings.Contains(script, verb) {
			test.Errorf("without the verb the script names %s", verb)
		}
	}
	job.goTestRunner = goTestRunner
	verbScript, verbError := job.gateScript()
	if verbError != nil {
		test.Fatal(verbError)
	}
	if !strings.Contains(verbScript, goTestVerbBlock(goTestRunner)+sharedBoxRunnerVariablesBlock) {
		test.Errorf("through the verb the script keeps no end aside before the runner's variables go")
	}
	for _, rewrite := range goTestVerbRewrites {
		if strings.Contains(verbScript, rewrite.from) || strings.Count(verbScript, rewrite.to) < rewrite.count {
			test.Errorf("through the verb the script still holds %q, or not %d of %q", rewrite.from, rewrite.count,
				rewrite.to)
		}
	}
}

// The verb tests the job's work, so before any test the work must be the merge the job judges, by its whole sha, and
// its first parent the base the preflight read (road (c) on #stewverb). Read from a real work's `git rev-list
// --parents`, each guard refuses naming both commits, and a fill, which read no base, holds its `HEAD` alone.
func TestTheWorkIsHeldToTheMergeAndItsBaseBeforeTheVerbTestsIt(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "git", "the work's commits are read with it")
	work := test.TempDir()
	environment := append(append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com"), gitWithoutMaintenance...)
	fixtureGit(test, environment, work, "", "init", "-q")
	writeFixtureFile(test, filepath.Join(work, "a.txt"), "main\n")
	fixtureGit(test, environment, work, "", "add", ".")
	fixtureGit(test, environment, work, "", "commit", "-q", "-m", "main")
	base := fixtureGit(test, environment, work, "", "rev-parse", "HEAD")
	writeFixtureFile(test, filepath.Join(work, "a.txt"), "merged\n")
	fixtureGit(test, environment, work, "", "commit", "-q", "-am", "the merge")
	merge := fixtureGit(test, environment, work, "", "rev-parse", "HEAD")
	parents := fixtureGit(test, environment, work, "", "rev-list", "--parents", "-n", "1", "HEAD")
	other := strings.Repeat("e", 40)
	for _, row := range []struct {
		name, parents, merge, base string
		// refuses is every commit the refusal names, none when the work is held.
		refuses []string
	}{
		{name: "the work at the merge onto its base", parents: parents, merge: merge, base: base},
		{name: "a fill's work at its commit", parents: parents, merge: merge},
		{name: "the work at another commit", parents: parents, merge: other, base: base,
			refuses: []string{merge, other}},
		{name: "the work onto another base", parents: parents, merge: merge, base: other,
			refuses: []string{base, other}},
		{name: "a work whose HEAD didn't read", merge: merge, base: base, refuses: []string{"nothing", merge}},
	} {
		refusal := workHeld(row.parents, row.merge, row.base)
		if (refusal == "") != (len(row.refuses) == 0) {
			test.Errorf("%s: refused %q, want it refused %t", row.name, refusal, len(row.refuses) > 0)
		}
		for _, named := range row.refuses {
			if !strings.Contains(refusal, named) {
				test.Errorf("%s: the refusal %q doesn't name %s", row.name, refusal, named)
			}
		}
	}
}

// The verb is the job's only when the runner hands it an end, and then the runner must stand where it is named, an
// executable file, or the job refuses naming both the variable and the path. With no end, nothing is read of it.
func TestTheVerbsRunnerStandsWhereItIsNamedOrTheJobRefuses(test *testing.T) {
	test.Parallel()
	runner := filepath.Join(test.TempDir(), "loom-job-runner")
	if writeError := executable_testing.WriteFile(runner, []byte(verbRunner), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	missing := filepath.Join(test.TempDir(), "loom-job-runner")
	directory := test.TempDir()
	for _, row := range []struct {
		name      string
		variables map[string]string
		runner    string
		refused   bool
	}{
		{name: "no end", variables: map[string]string{goTestRunnerVariable: missing}},
		{name: "an empty end", variables: map[string]string{goTestFileVariable: " ", goTestRunnerVariable: missing}},
		{name: "a runner there", variables: map[string]string{goTestFileVariable: "7", goTestRunnerVariable: runner},
			runner: runner},
		{name: "no runner there", variables: map[string]string{goTestFileVariable: "7", goTestRunnerVariable: missing},
			refused: true},
		{name: "a directory", variables: map[string]string{goTestFileVariable: "7", goTestRunnerVariable: directory},
			refused: true},
	} {
		found, foundError := goTestVerbRunner(func(name string) string { return row.variables[name] })
		if found != row.runner || (foundError != nil) != row.refused {
			test.Errorf("%s: the runner read as %q (%v), want %q refused %t", row.name, found, foundError, row.runner,
				row.refused)
		}
		if foundError != nil && (!strings.Contains(foundError.Error(), goTestFileVariable) ||
			!strings.Contains(foundError.Error(), row.variables[goTestRunnerVariable])) {
			test.Errorf("%s: the refusal %q doesn't name %s and the runner's path", row.name, foundError,
				goTestFileVariable)
		}
	}
}

// A refusal of the runner's verb is the road's failure, never a test's (#stewverb): the client says
// `loom-job-runner: go-test: <word> <why>` and exits 1, and the run reads as the box refusing to test the landing,
// quoting the word and why, with no package failing, so the job blames no test and no merge.
func TestARefusalOfTheRunnersVerbReadsAsTheBoxRefusingNotAsARedTest(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	runner := filepath.Join(test.TempDir(), "loom-job-runner")
	if writeError := executable_testing.WriteFile(runner, []byte(verbRunner), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	gate, replaceError := replacedOnce(sharedBoxGate, boxShardTableLine, verbShardTable)
	if replaceError != nil {
		test.Fatal(replaceError)
	}
	verbGate, verbError := throughGoTestVerb(gate, runner)
	if verbError != nil {
		test.Fatal(verbError)
	}
	races := "./internal/edit"
	calls, head, output, gateError := verbGateRun(test, verbGate, races, []string{"./..."},
		[]string{"VERB_REFUSES=GoTestBusy"})
	if gateError == nil || !strings.Contains(calls, "./... fd=7") {
		test.Fatalf("a refused verb ended %v, calling\n%s\nwant it failed after asking the verb:\n%s", gateError,
			calls, output)
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", head, strings.Split(races, ","))
	want := goTestVerbRefusedSaid + "GoTestBusy: a verb of the job's runs, and one runs at a time"
	if unavailable != "" || verdict.refused != want || verdict.failed() {
		test.Errorf("a refused verb read as unavailable %q, refused %q, failed %v, want refused %q:\n%s",
			unavailable, verdict.refused, verdict.failed(), want, output)
	}
}

// The verb's end is handed to the tests' script as its first extra file, its descriptor 3, which the script's
// environment names in place of the number steward holds it at (#stewverb): Go's os/exec gives a child nothing but its
// standard streams and the files it is handed. A real child, writing to the descriptor its environment names, can't
// reach the end when it is only named, and reaches it when it is handed.
func TestTheTestsScriptReachesTheVerbsEndOnlyWhenItIsHanded(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the tests' script runs in bash")
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	defer reader.Close() // Ignored: the test has read what it reads, and the pipe goes with it
	defer writer.Close() // Ignored: closed already once the child wrote, or the test failed before
	script := `printf 'reached\n' >&"$` + goTestFileVariable + `"` + "\n"
	environment := append(slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_") || strings.HasPrefix(variable, integrateJobShellVariable+"=")
	}), goTestFileVariable+"="+strconv.Itoa(int(writer.Fd())))
	directory := test.TempDir()
	if output, runError := runIntegrateJobScript(directory, script, nil, environment, discarded()); runError == nil {
		test.Errorf("a script whose end is only named reached it:\n%s", output)
	}
	job := &integrateJobRun{goTestEnd: writer}
	handedEnvironment, handed := job.goTestHanded(environment)
	if !slices.Contains(handedEnvironment, goTestFileVariable+"=3") || len(handed) != 1 {
		test.Fatalf("the script is handed %d files and an environment naming %q", len(handed),
			slices.DeleteFunc(slices.Clone(handedEnvironment), func(variable string) bool {
				return !strings.HasPrefix(variable, goTestFileVariable+"=")
			}))
	}
	output, runError := runIntegrateJobScriptHanding(directory, script, nil, handedEnvironment, handed, discarded())
	if runError != nil {
		test.Fatalf("a script handed its end didn't reach it (%v):\n%s", runError, output)
	}
	if closeError := writer.Close(); closeError != nil {
		test.Fatal(closeError)
	}
	reached, readError := io.ReadAll(reader)
	if readError != nil || string(reached) != "reached\n" {
		test.Errorf("the end read %q (%v), want what the script wrote", reached, readError)
	}
	job.goTestEnd = nil
	if plain, files := job.goTestHanded(environment); !slices.Equal(plain, environment) || files != nil {
		test.Errorf("with no verb the script is handed %d files and another environment", len(files))
	}
}

// The verb's end is a descriptor's number of 3 or more, since steward's own standard streams are 0 to 2, and one that
// isn't refuses the job before any test, naming what the variable holds.
func TestTheVerbsEndIsADescriptorsNumberOrTheJobRefuses(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		named  string
		number int
	}{{named: "7", number: 7}, {named: " 12 ", number: 12}, {named: "2"}, {named: "-1"}, {named: "seven"}} {
		number, numberError := goTestEndNumber(row.named)
		if number != row.number || (numberError != nil) != (row.number == 0) {
			test.Errorf("%q read as %d (%v), want %d", row.named, number, numberError, row.number)
		}
		if numberError != nil && (!strings.Contains(numberError.Error(), goTestFileVariable) ||
			!strings.Contains(numberError.Error(), strconv.Quote(row.named))) {
			test.Errorf("the refusal %q doesn't name %s and %q", numberError, goTestFileVariable, row.named)
		}
	}
}
