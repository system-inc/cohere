//go:build unix

package main

import (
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

// verbMeet is the stand-ins' meeting, which says whether two of them ran at once: meet, handed a party's name, marks
// it in the folder VERB_MEET names, then waits up to VERB_MEET_SECONDS, or 10, for the mark of the party VERB_MEETS
// pairs it with, `<party>:<other>` each, and says in VERB_CALLS `<party> met <other>` once that mark is there, or
// `<party> alone`. A party run after the other ended finds its mark at once, so two parties met each other only when
// both say they met.
const verbMeet = `meet() {
  local other="" pair waited=0
  touch "$VERB_MEET/$1"
  for pair in ${VERB_MEETS:-}; do [ "${pair%%:*}" != "$1" ] || other="${pair#*:}"; done
  [ -n "$other" ] || return 0
  until [ -e "$VERB_MEET/$other" ]; do
    if [ "$waited" -ge "$((${VERB_MEET_SECONDS:-10} * 10))" ]; then echo "$1 alone" >> "$VERB_CALLS"; return 0; fi
    sleep 0.1; waited=$((waited + 1))
  done
  echo "$1 met $other" >> "$VERB_CALLS"
}
`

// verbRunner stands in for loom-job-runner's go-test verb (loom-node job_wrapper/go_test_client.go): it appends each
// call's arguments and the end it was handed to VERB_CALLS, fails a call made while another runs, as root's verb
// answers GoTestBusy, refuses any flag but -race and a joined -run=, as root does, and refuses in the word
// VERB_REFUSES names, when it names one, as the client says root's refusal: every call, or only one whose arguments
// hold VERB_REFUSES_ON. Then it replays what root's `go test -json` streams back: each named test's events under a -run
// of `^(...)$`, and each pattern's package, a module directory read under example.com/module, passing, but the test
// VERB_FAILS names as `<package> <test>`, which fails with its package, and the call exits 1. With VERB_MEET set, its
// first call meets (verbMeet) as verb before it runs.
const verbRunner = `#!/bin/bash
` + verbMeet + `[ "$1" = go-test ] || { echo "loom-job-runner: no such word $1" >&2; exit 1; }
shift
printf '%s fd=%s\n' "$*" "${LOOM_GO_TEST_FD:-unset}" >> "$VERB_CALLS"
if [ -n "${VERB_MEET:-}" ] && mkdir "$VERB_MEET/first-verb-call" 2>/dev/null; then meet verb; fi
if ! mkdir "$VERB_LOCK" 2>/dev/null; then
  echo "overlapped: $*" >> "$VERB_CALLS"
  echo "loom-job-runner: go-test: GoTestBusy a verb of the job's runs, and one runs at a time" >&2
  exit 1
fi
sleep 0.2
if [ -n "${VERB_REFUSES:-}" ] && case " $* " in *"${VERB_REFUSES_ON:-}"*) true ;; *) false ;; esac; then
  echo "loom-job-runner: go-test: $VERB_REFUSES a verb of the job's runs, and one runs at a time" >&2
  rmdir "$VERB_LOCK"
  exit 1
fi
run=""; patterns=(); status=0
failing="${VERB_FAILS:-}"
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
  names=""; failed=""
  case "$run" in "^("*")\$") names=$(printf '%s' "$run" | sed 's/^\^(//; s/)\$$//' | tr '|' ' ') ;; esac
  [ -n "$names" ] || [ "$package" != "${failing%% *}" ] || names="${failing#* }"
  for name in $names; do
    echo '{"Time":"2026-12-06T10:00:00Z","Action":"run","Package":"'"$package"'","Test":"'"$name"'"}'
    if [ "$package $name" = "$failing" ]; then
      echo '{"Action":"output","Package":"'"$package"'","Test":"'"$name"'","Output":"planted: it fails\n"}'
      echo '{"Time":"2026-12-06T10:00:01Z","Action":"fail","Package":"'"$package"'","Test":"'"$name"'"}'
      failed=1
    else
      echo '{"Time":"2026-12-06T10:00:01Z","Action":"pass","Package":"'"$package"'","Test":"'"$name"'","Elapsed":0.1}'
    fi
  done
  if [ -n "$failed" ]; then
    echo '{"Time":"2026-12-06T10:00:01Z","Action":"fail","Package":"'"$package"'","Elapsed":0.2}'; status=1
    continue
  fi
  ok='"Output":"ok  \t'"$package"'\t0.2s\n"'
  echo '{"Time":"2026-12-06T10:00:01Z","Action":"output","Package":"'"$package"'",'"$ok"'}'
  echo '{"Time":"2026-12-06T10:00:01Z","Action":"pass","Package":"'"$package"'","Elapsed":0.2}'
done
rmdir "$VERB_LOCK"
exit "$status"
`

// verbBoxGo stands in for the account's own go on a box whose tests the verb runs: it answers the toolchain's and the
// modules' questions, finds a module directory's import path, and lists a sharded package's tests, VERB_LISTED's or
// four of its own, failing the listing under VERB_LISTING_FAILS. A go test of the -run VERB_ACCOUNT_RUN names, or of
// exactly the packages VERB_ACCOUNT_PACKAGES names with no -run, the runs the account's go keeps, passes each of its
// tests or packages, but the test VERB_ACCOUNT_FAILS names, saying so in VERB_CALLS, a -race run's line naming -race.
// Any other go test fails, saying so there, so a recorded run that didn't go through the verb is red. A go that holds
// the verb's end, in its environment or at the descriptor the script is handed it at, says so there too. Its platform
// is VERB_GOOS's, darwin unless it names another, and a module directory's import path is under VERB_MODULE's, or
// example.com/module. With VERB_MEET set, a run of VERB_ACCOUNT_RUN's says its threads, and whether VERB_GATE reached
// it, and meets (verbMeet) as plain or race. The one VERB_ACCOUNT_UNENDED names, plain or race, leaves a folder where
// the account's lane writes its end, so the end is never written, and after VERB_MEET_SECONDS, or 10, writes that end
// itself, a passing one, saying so. With VERB_LANE_UNENDED set it also leaves a link to nowhere where the lane writes
// its own end, so the lane's write of it fails and the lane exits without it.
const verbBoxGo = `#!/bin/bash
` + verbMeet + `case "$1" in
env) [ "$2" = GOOS ] && echo "${VERB_GOOS:-darwin}"; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
list)
  for argument in "$@"; do
    case "$argument" in ./*) echo "${VERB_MODULE:-example.com/module}/${argument#./}" ;; esac
  done
  exit 0 ;;
test)
  [ -z "${LOOM_GO_TEST_FD+set}" ] || echo "the account's go saw the verb's end: $*" >> "$VERB_CALLS"
  ! { true >&9; } 2>/dev/null || echo "the account's go held the verb's end: $*" >> "$VERB_CALLS"
  case " $* " in
  *" -list "*)
    if [ -n "${VERB_LISTING_FAILS:-}" ]; then echo "# example.com/module/sharded"; echo "a.go:1:1: no"; exit 1; fi
    printf '%s\n' ${VERB_LISTED:-TestOne TestTwo TestThree TestFour}
    printf 'ok  \t%s\t0.1s\n' example.com/module/sharded
    exit 0 ;;
  esac
  previous=""; run=""; package=""
  for argument in "$@"; do [ "$previous" != -run ] || run="$argument"; previous="$argument"; package="$argument"; done
  if [ -n "${VERB_ACCOUNT_PACKAGES:-}" ] && [ -z "$run" ]; then
    packages=""; previous=""
    for argument in "${@:2}"; do
      case "$previous:$argument" in -timeout:*) ;; *:-*) ;; *) packages="$packages $argument" ;; esac
      previous="$argument"
    done
    if [ "${packages# }" = "$VERB_ACCOUNT_PACKAGES" ]; then
      echo "the account's go ran${packages}" >> "$VERB_CALLS"
      for package in $packages; do echo '{"Action":"pass","Package":"'"$package"'","Elapsed":0.3}'; done
      exit 0
    fi
  fi
  if [ -n "${VERB_ACCOUNT_RUN:-}" ] && [ "$run" = "$VERB_ACCOUNT_RUN" ]; then
    race=""; case " $* " in *" -race "*) race="-race " ;; esac
    echo "the account's go ran $race$run $package" >> "$VERB_CALLS"
    party=plain; [ -z "$race" ] || party=race
    if [ -n "${VERB_MEET:-}" ]; then
      echo "$party on ${GOMAXPROCS:-unset} threads" >> "$VERB_CALLS"
      [ -z "${VERB_GATE:-}" ] || echo "$party gated" >> "$VERB_CALLS"
      meet "$party"
    fi
    if [ "${VERB_ACCOUNT_UNENDED:-}" = "$party" ]; then
      for unended in "$TMPDIR"/cohere-gate-beside.*; do
        mkdir "$unended/own-go-$party.ending"
        [ -z "${VERB_LANE_UNENDED:-}" ] || ln -s "$unended/nowhere/own-go.end" "$unended/own-go.end"
        (
          sleep "${VERB_MEET_SECONDS:-10}"
          echo "0 1" > "$unended/own-go-$party.end"
          echo "$party ended late" >> "$VERB_CALLS"
        ) < /dev/null > /dev/null 2>&1 &
      done
    fi
    accountFailed=""
    for name in $(printf '%s' "$run" | sed 's/^\^(//; s/)\$$//' | tr '|' ' '); do
      if [ "$name" = "${VERB_ACCOUNT_FAILS:-}" ]; then
        echo '{"Action":"fail","Package":"'"$package"'","Test":"'"$name"'","Elapsed":0.1}'; accountFailed=1
      else
        echo '{"Action":"pass","Package":"'"$package"'","Test":"'"$name"'","Elapsed":0.1}'
      fi
    done
    if [ -n "$accountFailed" ]; then echo '{"Action":"fail","Package":"'"$package"'","Elapsed":0.3}'; exit 1; fi
    echo '{"Action":"pass","Package":"'"$package"'","Elapsed":0.3}'
    exit 0
  fi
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
			verbGate, verbError := throughGoTestVerb(gate, runner, ownGoLaneThreadsFor("", 0))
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
				want = append(want, call+" fd=3")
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
	// os.Environ carries TestMain's seal, so this git runs without automatic maintenance (sealed_git).
	gitEnvironment := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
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
	// The runner's variables the test itself runs under are never the run's, as gateRunWithGo says.
	inherited := slices.DeleteFunc(withoutModuleCache(os.Environ()), func(variable string) bool {
		return strings.HasPrefix(variable, "LOOM_")
	})
	// The end, a file of the test's own standing for the verb's pair, handed as the tests' script is handed it
	// (goTestHanded), so the script's own descriptor and variable name it.
	end, openError := os.OpenFile(filepath.Join(test.TempDir(), "end"), os.O_CREATE|os.O_WRONLY, 0o600)
	if openError != nil {
		test.Fatal(openError)
	}
	defer end.Close() // Ignored: only the child wrote to it, and the test reads nothing of it
	handedEnvironment, handed := (&integrateJobRun{goTestEnd: end}).goTestHanded(append(append(
		own_go_cache.Environment(inherited, test.TempDir()), "TMPDIR="+test.TempDir(), "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "VERB_CALLS="+calls, "VERB_LOCK="+filepath.Join(test.TempDir(), "running"),
		boxBesideVariable+"=on"), environment...))
	bash.Env, bash.ExtraFiles = withTestsKept(handedEnvironment), handed
	// A group of its own, and what the gate leaves running in it stopped once it ends, as the integrate job's run
	// does (runIntegrateJobScriptHanding): a stage stopped at a red leaves the account's lane running.
	bash.SysProcAttr = ownGroup()
	output, gateError := bash.CombinedOutput()
	if bash.Process != nil {
		stopLeftInGroup(bash.Process.Pid, discarded())
	}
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
		{macBoxBaseLine, "base='/scratch'"},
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
	// Nothing of the account's lane beside the verb (#m69cgj3) is in it either: no lane, no join, no threads beside the
	// verb, and none of the lines any rewrite puts in.
	for _, verb := range []string{goTestFileVariable, "go-test", "goTestVerb", "shardsFailedInSeries", "ownGo",
		"own-go", ownGoLaneThreadsFor("", 0).why} {
		if strings.Contains(script, verb) {
			test.Errorf("without the verb the script names %s", verb)
		}
	}
	for _, rewrite := range goTestVerbRewrites {
		if added := strings.Replace(rewrite.to, rewrite.from, "", 1); strings.Contains(script, added) {
			test.Errorf("without the verb the script holds what the verb's road puts in:\n%s", added)
		}
	}
	job.goTestRunner = goTestRunner
	verbScript, verbError := job.gateScript()
	if verbError != nil {
		test.Fatal(verbError)
	}
	_, swiftShard, swiftError := goTestVerbSwiftShard()
	if swiftError != nil {
		test.Fatal(swiftError)
	}
	if !strings.Contains(verbScript, goTestVerbBlock(goTestRunner, goTestVerbSwiftPackage, swiftShard,
		goTestVerbUncarriedPackages(), ownGoLaneThreadsFor(job.options.RunReason, macBoxCores()))+
		sharedBoxRunnerVariablesBlock) {
		test.Errorf("through the verb the script keeps no end aside before the runner's variables go")
	}
	// A rewrite that puts its lines in before its from keeps it, the line it was put in before.
	for _, rewrite := range goTestVerbRewrites {
		if (strings.Contains(verbScript, rewrite.from) && !strings.Contains(rewrite.to, rewrite.from)) ||
			strings.Count(verbScript, rewrite.to) < rewrite.count {
			test.Errorf("through the verb the script still holds %q, or not %d of %q", rewrite.from, rewrite.count,
				rewrite.to)
		}
	}
}

// The verb tests the tree root lays at the commit LOOM_GO_TEST_TREE names, so before any test that commit must be the
// one the job judges, by its whole sha (road (c) by commit on #stewverb). Unset, a short or uppercase sha, or another
// commit refuses naming both; Loom's fourth mutant is the verb handed the base while steward judges the merge.
func TestTheVerbsTreeIsHeldToTheCommitTheJobJudges(test *testing.T) {
	test.Parallel()
	merge := strings.Repeat("a", 40)
	base := strings.Repeat("b", 40)
	for _, row := range []struct {
		name, tree string
		// refuses is every word the refusal says, none when the tree is held.
		refuses []string
	}{
		{name: "the tree at the merge", tree: merge},
		{name: "the tree at the base, the merge judged", tree: base, refuses: []string{base, merge}},
		{name: "no tree named", refuses: []string{goTestTreeVariable + " is unset", merge}},
		{name: "a short sha", tree: merge[:12], refuses: []string{merge[:12], merge}},
		{name: "an uppercase sha", tree: strings.ToUpper(merge), refuses: []string{strings.ToUpper(merge), merge}},
		{name: "a ref", tree: "HEAD", refuses: []string{`"HEAD"`, merge}},
	} {
		refusal := treeHeld(row.tree, merge)
		if (refusal == "") != (len(row.refuses) == 0) {
			test.Errorf("%s: refused %q, want it refused %t", row.name, refusal, len(row.refuses) > 0)
		}
		for _, said := range row.refuses {
			if !strings.Contains(refusal, said) {
				test.Errorf("%s: the refusal %q doesn't say %s", row.name, refusal, said)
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
	verbGate, verbError := throughGoTestVerb(gate, runner, ownGoLaneThreadsFor("", 0))
	if verbError != nil {
		test.Fatal(verbError)
	}
	races := "./internal/edit"
	calls, head, output, gateError := verbGateRun(test, verbGate, races, []string{"./..."},
		[]string{"VERB_REFUSES=GoTestBusy"})
	if gateError == nil || !strings.Contains(calls, "./... fd=3") {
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

// The verb's end is a descriptor's number of 3 or more, since steward's own standard streams are 0 to 2, and one that
// isn't refuses the job before any test, naming what the variable holds.
func TestTheVerbsEndIsADescriptorsNumberOrTheJobRefuses(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		named  string
		number int
	}{{named: "7", number: 7}, {named: " 12 ", number: 12}, {named: "2"}, {named: "-1"}, {named: "seven"}} {
		number, numberError := runnerEndNumber(goTestFileVariable, row.named)
		if number != row.number || (numberError != nil) != (row.number == 0) {
			test.Errorf("%q read as %d (%v), want %d", row.named, number, numberError, row.number)
		}
		if numberError != nil && (!strings.Contains(numberError.Error(), goTestFileVariable) ||
			!strings.Contains(numberError.Error(), strconv.Quote(row.named))) {
			test.Errorf("the refusal %q doesn't name %s and %q", numberError, goTestFileVariable, row.named)
		}
	}
}
