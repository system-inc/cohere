package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/steward-go/source/report"
)

// The runner's go-test verb (#stewverb): a proof whose script runs as a pool Mac's second account, B, has its tests'
// verdicts recorded only when the runner's own go ran them, which the script asks for as
// `loom-job-runner go-test [-race] [-run=<pattern>] <pattern>...` on the end the runner names in goTestFileVariable
// (loom-node job_wrapper/go_test_client.go). Root runs `go test -json` with the job kind's own flags and environment
// in a fresh copy of the job's work, one verb at a time, and streams go's output and exit back. So when the job hands
// steward that end, and only then, the gate's recorded runs, the module's, each shard's and the -race runs, go through
// the verb, one after another (throughGoTestVerb); the shard listing, the test binaries' builds, the checks' own go
// tests and the tests the verb can't carry (goTestVerbUncarried) stay on the account's own go; and the keyed whole tree
// readers are asked of root, which runs steward whole-tree for them as the job account, before any test
// (wholeTreeAsked).
// The verb tests a pristine tree root lays at a commit from the job's signed body, never the tree the job copies, and
// names that commit in goTestTreeVariable, where the job can't set it (#stewverb, road (c) by commit). Steward runs its
// tests through the verb only when that commit is the one it judges (treeHeldToMerge), so the verb's verdicts are that
// commit's, and refuses the verb while a whole tree reader's tests would run in the recorded runs
// (wholeTreeReadersInRecordedRuns).

// goTestFileVariable names the descriptor of the runner's go-test verb, which the runner sets in a second account's
// script alone.
const goTestFileVariable = "LOOM_GO_TEST_FD"

// goTestTreeVariable names the commit whose tree the runner's go-test verb tests, by its whole sha. The runner sets it
// from the job's signed body (the merge for an integration, the test merge for a proof), in the environment the job
// can't override, so it says what the verb's verdicts are of.
const goTestTreeVariable = "LOOM_GO_TEST_TREE"

// goTestRunner is where loom-node's release installs the runner, root:root 0755, on Linux and on a Mac alike: its
// runnerPath (loom-node job_wrapper/jobwrapper.go), the path every job's sudoers line and a Mac's LaunchDaemon run
// it by. goTestRunnerVariable names another in its place, for a test.
const (
	goTestRunner         = "/usr/local/sbin/loom-job-runner"
	goTestRunnerVariable = "COHERE_DEV_INTEGRATE_JOB_RUNNER"
)

// goTestEndInScript is the descriptor the verb's end lands at in the tests' script, past the few a tool opens of its
// own, which only goTestVerb lends at 3 (goTestVerbBlock).
const goTestEndInScript = 9

// goTestVerbSwiftPackage is the package whose darwin pin the account's own go runs under the verb
// (goTestVerbSwiftShard).
const goTestVerbSwiftPackage = "github.com/system-inc/cohere/internal/driver"

// goTestVerbUncarried is every package whose tests the verb can't carry, and why: the account's own go runs them
// beside the verb, in the copied tree with today's environment, recorded nowhere, and the account names them
// (goTestVerbUnrecordedSaid). The verb's go reads root's environment alone and a copy of the work with no `.git` at
// any depth, so a test that reads what only the script's environment or the repository's git holds would skip green
// or fail red there. darwinPin says the package's darwin pin's shard alone is the account's (goTestVerbSwiftShard),
// and its other shards go through the verb; else the whole package is, taken out of the module's run (goTestModule in
// goTestVerbBlock). A whole package here is no race token, which TestTheVerbsUncarriedPackagesAreTheOnesTheCensusNamed
// holds, since the -race runs hand none to the account's go.
var goTestVerbUncarried = []struct {
	importPath string
	darwinPin  bool
	why        string
}{
	{goTestVerbSwiftPackage, true, "its real Swift tests read " + needs.SwiftToolchainVariable + " and " +
		release.SwiftResolvedVariable + ", the Mac's own and the merge's, which the verb's environment can't carry"},
	{"github.com/system-inc/cohere/internal/release/changelog", false, "TestSetsAtACommitMatchTheTree reads the " +
		"module's git status, which the verb's copy lacks, and skips green on any git error"},
	{"github.com/system-inc/cohere/internal/release/notices", false, "TestNoGplFileIsTracked greps the module's " +
		"tracked files with git, which the verb's copy lacks, and fails red without it"},
}

// goTestVerbUnrecordedOpening opens the account's line of the tests run unrecorded beside the verb
// (goTestVerbUnrecordedSaid, testsUnrecordedSaid).
const goTestVerbUnrecordedOpening = "tests unrecorded, run on the account's own go beside the verb: "

// goTestVerbUncarriedPackages is the whole packages of goTestVerbUncarried, each once.
func goTestVerbUncarriedPackages() []string {
	packages := []string{}
	for _, uncarried := range goTestVerbUncarried {
		if !uncarried.darwinPin {
			packages = append(packages, uncarried.importPath)
		}
	}
	return packages
}

// goTestVerbRunner is the runner whose go-test verb the tests run through, read from lookup, the job's environment:
// empty when goTestFileVariable is empty or unset, so the tests run as they always have, and else goTestRunner, or
// the one goTestRunnerVariable names, which must stand there as an executable file, or why it doesn't, naming both.
func goTestVerbRunner(lookup func(string) string) (string, error) {
	if strings.TrimSpace(lookup(goTestFileVariable)) == "" {
		return "", nil
	}
	runner := goTestRunner
	if standIn := strings.TrimSpace(lookup(goTestRunnerVariable)); standIn != "" {
		runner = standIn
	}
	information, statError := os.Stat(runner)
	switch {
	case statError != nil:
		return "", fmt.Errorf("%s is set, so the tests run through the runner's go-test verb, and the runner "+
			"isn't at %s: %w", goTestFileVariable, runner, statError)
	case !information.Mode().IsRegular() || information.Mode().Perm()&0o111 == 0:
		return "", fmt.Errorf("%s is set, so the tests run through the runner's go-test verb, and %s is no "+
			"executable file but %s", goTestFileVariable, runner, information.Mode())
	}
	return runner, nil
}

// treeHeldToMerge is the preflight's last part when the job hands the tests the runner's go-test verb
// (goTestVerbRunner, read from lookup), and nothing otherwise: the verb's end read as a descriptor's number
// (runnerEndNumber), the commit the verb tests (goTestTreeVariable) held to the one the job judges (treeHeld), and
// then the runner kept as the one the tests run through (gateScript) and the end taken as the file their script is
// handed (takeRunnerEnd, goTestHanded). The commit the job judges is job.merge on every road: an integration's merge,
// a proof's test merge, a fill's own commit. The job's work is never read here: the verb tests the tree root lays at
// the named commit, whatever the work holds, so a work at the base can't vouch for the merge's verdicts, nor a work at
// the merge for a tree laid at the base. A runner that isn't there, an end that isn't a descriptor's number, or a
// tree that isn't the judged commit refuses the job before any test, saying why, and nothing falls back to the work.
func (job *integrateJobRun) treeHeldToMerge(lookup func(string) string) (string, int) {
	runner, runnerError := goTestVerbRunner(lookup)
	if runnerError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test runs\n", runnerError)
		return "", 1
	}
	if runner == "" {
		return "", 0
	}
	number, numberError := runnerEndNumber(goTestFileVariable, lookup(goTestFileVariable))
	if numberError != nil {
		fmt.Fprintf(job.errorStream, "steward: %v, so no test runs\n", numberError)
		return "", 1
	}
	if refusal := treeHeld(lookup(goTestTreeVariable), job.merge); refusal != "" {
		fmt.Fprintf(job.errorStream, "steward: %s, so no test runs\n", refusal)
		return "", 1
	}
	job.goTestRunner, job.goTestEnd = runner, takeRunnerEnd(number, "the runner's go-test verb's end")
	return "the tests through " + runner + "'s go-test verb, which tests the merge " + shortCommit(job.merge) +
		", as " + goTestTreeVariable + " names it", 0
}

// treeHeld is why tree, goTestTreeVariable's value, isn't the commit merge the job judges, empty when it is: it must
// be a commit's whole sha, 40 lowercase hex, and merge exactly. Unset, or any other spelling, is refused rather than
// matched loosely, since the verb's verdicts are recorded as tree's. Each refusal names both.
func treeHeld(tree string, merge string) string {
	switch {
	case tree == "":
		return fmt.Sprintf("%s is unset, so the commit the runner's go-test verb tests is unknown, and the job "+
			"judges %s", goTestTreeVariable, merge)
	case !isWholeCommit(tree):
		return fmt.Sprintf("%s is %q, not a commit's whole sha, and the job judges %s", goTestTreeVariable, tree,
			merge)
	case tree != merge:
		return fmt.Sprintf("the runner's go-test verb tests %s, as %s names it, and the job judges %s: its "+
			"verdicts would be another tree's", tree, goTestTreeVariable, merge)
	}
	return ""
}

// isWholeCommit is whether said is a commit's whole sha as git prints it, 40 lowercase hex digits.
func isWholeCommit(said string) bool {
	if len(said) != 40 {
		return false
	}
	for _, digit := range said {
		if (digit < '0' || digit > '9') && (digit < 'a' || digit > 'f') {
			return false
		}
	}
	return true
}

// goTestVerbPreviewThreads is the verb's own threads on a Preview. Root's go gets no `GOMAXPROCS` from the box, only
// `HOME`, `TMPDIR`, `GOCACHE`, `GOCACHEPROG` and what the job's signed body carries (loom-node
// job_wrapper/go_test_job.go, goTestEnvironment), and Loom's body carries `GOMAXPROCS=2` on an integrate-proof run, a
// Preview, a pull request's proof on a pool Mac, and on no other kind (loom source/jobs/JobGoTest.ts:132, applied at
// :362 for that kind alone). An integrate run and a verdict seed carry none, so there the verb runs on every core.
const goTestVerbPreviewThreads = 2

// ownGoLaneLeast is the fewest threads the account's lane runs the Swift pin on, a shard's least (sharedBoxShards).
// Few cost the pin little: its time is cohere-swift's build and its runs, which `GOMAXPROCS` doesn't bound.
const ownGoLaneLeast = 2

// ownGoLaneThreads is the threads, `GOMAXPROCS`, the account's own go runs the Swift pin on beside the verb
// (goTestVerbLaneBlock), which the threads marker says under the verb, and why. together is the threads each of the
// pin's plain and -race runs takes when the lane runs them beside each other, so the two share what the lane holds.
type ownGoLaneThreads struct {
	threads  int
	together int
	why      string
}

// ownGoLaneThreadsFor is the lane's threads on a box of cores in a run of runReason: the cores the verb leaves, those
// less goTestVerbPreviewThreads, on a Preview, and else ownGoLaneLeast, since the verb runs on every core; never fewer
// than ownGoLaneLeast. Its runs beside each other take half of those each, never fewer than ownGoLaneLeast either.
func ownGoLaneThreadsFor(runReason report.RunReason, cores int) ownGoLaneThreads {
	lane := ownGoLaneThreads{
		threads: ownGoLaneLeast,
		why:     "beside the runner's go-test verb, whose go runs on every core",
	}
	if runReason == report.RunReasonPreview {
		lane = ownGoLaneThreads{
			threads: max(cores-goTestVerbPreviewThreads, ownGoLaneLeast),
			why: fmt.Sprintf("the box's %d cores less the %d the runner's go-test verb runs on in a Preview", cores,
				goTestVerbPreviewThreads),
		}
	}
	lane.together = max(lane.threads/2, ownGoLaneLeast)
	return lane
}

// goTestVerbLaneStartsBefore and goTestVerbLaneEndsBefore are the lines of the gate's script the account's lane is
// started and waited for just before: the module's run, the stage's first job, and the end of the stage's jobs.
const (
	goTestVerbLaneStartsBefore = "# In the whole tree readers' run alone (macBoxWholeTreeOnlyLine) the module's run " +
		"never starts, and is never printed.\n"
	goTestVerbLaneEndsBefore = "# The test jobs have ended, or the stage stopped waiting at a red: from here the " +
		"exit trap says the step after-parts.\n"
)

// goTestVerbBlock is the part of the gate's script, before sharedBoxRunnerVariablesBlock, that defines goTestVerb, the
// one call that holds the verb's end: runner's go-test verb, handed its arguments, the end lent at 3 from
// goTestEndInScript, where the tests' script alone is handed it (goTestHanded), and named in its own environment
// alone. bash 3.2 can't mark a descriptor close-on-exec, so every go the script starts from this block on runs with
// the end closed, and so does every test, listing and reader binary, the merge's own code. That go is the pinned
// toolchain's by its path, as the gate's own function names it (sharedBoxPinnedGo), never `command go`, which passes
// over that function to the path's first go, the system's on a Linux box whose git lies beside one. What runs before
// the block holds the end at goTestEndInScript, `go env`, `go mod download` and `go mod verify`, and `git rev-parse`:
// the pinned toolchain and git, never the merge's code. And goTestShard, each shard's run: through the verb, but the
// Swift pin, swiftPackage's shard of swiftRun (goTestVerbSwiftShard), on the account's own go, read from the account's
// own lane when the lane runs it (goTestVerbLaneBlock) and else run in place as every shard ran before; and
// goTestModule, the module's run: through the verb, but wholePackages, the whole packages the verb can't carry
// (goTestVerbUncarried), on the account's own go after it. lane is the threads the account's lane runs on, and why.
func goTestVerbBlock(runner string, swiftPackage string, swiftRun string, wholePackages []string,
	lane ownGoLaneThreads) string {
	end := strconv.Itoa(goTestEndInScript)
	return `# The runner's go-test verb (#stewverb): its end lent at 3 to the verb's own call alone, and closed for
# every go started from here, so no test, listing or reader binary, the merge's code, holds it.
goTestRunner=` + shellQuoted(runner) + `
goTestVerb() { ` + goTestFileVariable + `=3 "$goTestRunner" go-test "$@" 3<&` + end + ` ` + end + `<&-; }
if { true <&` + end + `; } 2>/dev/null; then go() { "$goroot/bin/go" "$@" ` + end + `<&-; }; fi
# The Swift pin the account's own go runs, its package and its tests' run.
ownGoPackage=` + shellQuoted(swiftPackage) + `; ownGoRun=` + shellQuoted(swiftRun) + `
# The threads the account's own lane runs it on, each of its two runs' when they run beside each other, and why
# (ownGoLaneThreadsFor).
ownGoThreads=` + strconv.Itoa(lane.threads) + `; ownGoThreadsTogether=` + strconv.Itoa(lane.together) +
		`; ownGoThreadsWhy=` + shellQuoted(lane.why) + `
# goTestShard runs one shard, its tests' run $1 and its package $2, through the verb, but internal/driver's Swift
# pin, whose tests read what the verb's environment can't carry, on the account's own go, recorded nowhere. When the
# account's own lane runs the pin under this shard's flag, the shard runs nothing and leaves its flag beside its output,
# so its package's job reads the lane's run in its place once its shards through the verb have run.
goTestShard() {
  if [ "$2" = "$ownGoPackage" ] && [ "$1" = "$ownGoRun" ]; then
    ownGoFlag=plain; [ -z "${raceFlag:-}" ] || ownGoFlag=race
    if [ -n "${beside:-}" ] && [ -e "$beside/own-go-$ownGoFlag.planned" ]; then
      echo "$ownGoFlag" > "$shards/$shard.own-go"
      return 0
    fi
    GOMAXPROCS=$shardThreads go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json -run "$1" "$2"
  else
    goTestVerb ${raceFlag:-} -run="$1" "$2"
  fi
}
# goTestModule runs the module's packages, its arguments, through the verb, but those the verb can't carry, which run
# on the account's own go after them, recorded nowhere; either failing fails it.
goTestUncarried=' ` + strings.Join(wholePackages, " ") + ` '
goTestModule() {
  verbPackages=(); ownPackages=(); moduleFailed=0
  for package in "$@"; do
    case "$goTestUncarried" in *" $package "*) ownPackages+=("$package") ;; *) verbPackages+=("$package") ;; esac
  done
  [ "${#verbPackages[@]}" = 0 ] || goTestVerb "${verbPackages[@]}" || moduleFailed=1
  [ "${#ownPackages[@]}" = 0 ] ||
    go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json "${ownPackages[@]}" || moduleFailed=1
  return "$moduleFailed"
}
`
}

// goTestVerbLaneBlock starts the account's own lane beside the verb's (#m69cgj3), just before the stage's first job.
// Under the verb the test jobs run one after another, since root's verb takes one call at a time, and the Swift pin
// (goTestShard) ran inside its package's job among them, on the account's own go, which never calls the verb. So it
// runs here instead, from the stage's start, beside every job through the verb: its plain run when its package is a
// row of the shard table among the arguments, and its -race run when a plain race token is that row's package, found
// as the -race shards find it, each only on darwin, the one platform the pin holds on. Each planned run is marked
// before the lane starts, so a shard that joins it (goTestShard) never asks before the lane has begun. Within the lane
// its two runs keep the forecast's choice: beside each other when it asks and the box holds no core budget, sharing
// the lane's threads (ownGoLaneThreads.together), and else the plain run first. The plain run opens the Tests run's
// gates (macBoxTestsGatesLine), as the plain shards it stands in for do, and the -race run none, as no -race run does.
// The lane's run of each writes its end once whole, whether it failed and its seconds, and the lane's own end is a
// job's (ended), its CPU among it, written only once both runs have returned. A lane that exits without it, at a
// signal it can catch or an early exit under set -e, writes it on its way out, failed and with no CPU, so the shard
// that joins it (goTestVerbLaneJoin) still stops waiting; only an uncatchable kill writes nothing, and the integrate
// job's own stop ends the job then. The library's road (testsThroughLibrary) runs its own plan of the tests and never
// this script, so it has no such lane.
const goTestVerbLaneBlock = `# The account's own lane (#m69cgj3): the Swift pin, on the account's own go, beside
# the verb's lane.
ownGoLane=""; ownGoPlain=""; ownGoRace=""
if [ -z "${wholeTreeOnly:-}" ] && tabled "$ownGoPackage" && [ "$(go env GOOS)" = darwin ]; then
  for package in "$@"; do [ "$package" != "$ownGoPackage" ] || ownGoPlain=1; done
  if [ -n "$races" ]; then
    IFS=, read -r -a ownGoTokens < <(printf '%s\n' "$races")
    for race in "${ownGoTokens[@]}"; do
      case "$race" in *` + raceRunSeparator + `*) continue ;; esac
      case "$ownGoPackage" in */"${race#./}")
        [ "$(go list -f '{{.ImportPath}}' "$race" 2>/dev/null || true)" != "$ownGoPackage" ] || ownGoRace=1 ;;
      esac
    done
  fi
fi
# Beside each other the two runs share the lane's threads, half each and never fewer than 2, so together they hold
# what the lane holds; one after another each takes the lane's whole threads.
ownGoTogether=""
if [ "${besideAsked:-}" = on ] && [ -z "${` + boxCoreBudgetVariable + `:-}" ] && [ -n "$ownGoPlain" ] &&
  [ -n "$ownGoRace" ]; then
  ownGoTogether=1; ownGoThreads=$ownGoThreadsTogether
  ownGoThreadsWhy="$ownGoThreadsWhy, halved between its plain and -race runs beside each other"
fi
# ownGoPin runs the pin under the flag $1, empty or -race, into the lane's file named by $2, and writes its end,
# whether it failed and its seconds, moved into place whole, so the shard that joins it never reads half of one. Its
# go runs in a subshell of its own, so the gates the plain run opens never reach the -race run after it.
ownGoPin() {
  local pinStarted pinFailed=0
  pinStarted=$(date +%s)
  (
    [ -n "$1" ] || [ -z "${testsGates:-}" ] || export ${testsGates}
    GOMAXPROCS=$ownGoThreads go test $countFlag $1 -timeout ` + sharedBoxTestTimeout +
	` -json -run "$ownGoRun" "$ownGoPackage"
  ) > "$beside/own-go-$2" 2>&1 || pinFailed=1
  echo "$pinFailed $(($(date +%s) - pinStarted))" > "$beside/own-go-$2.ending"
  mv "$beside/own-go-$2.ending" "$beside/own-go-$2.end"
  return "$pinFailed"
}
if [ -n "$ownGoPlain$ownGoRace" ]; then
  [ -z "$ownGoPlain" ] || touch "$beside/own-go-plain.planned"
  [ -z "$ownGoRace" ] || touch "$beside/own-go-race.planned"
  (
    started=$(date +%s); failed=0
    # The lane's end, failed, moved into place whole, when the lane exits without having written its own. A caught
    # signal exits, so the exit trap runs for it too; the pins' subshells keep no trap of the lane's.
    ownGoLaneUnended() {
      [ ! -e "$beside/own-go.end" ] || return 0
      echo "1 $(($(date +%s) - started))" > "$beside/own-go.ending"
      mv "$beside/own-go.ending" "$beside/own-go.end"
    }
    trap ownGoLaneUnended EXIT
    trap 'exit 1' HUP INT TERM
    if [ -n "$ownGoTogether" ]; then
      ownGoPin "" plain & ownGoPlainPin=$!
      ownGoPin -race race & ownGoRacePin=$!
      wait "$ownGoPlainPin" || failed=1
      wait "$ownGoRacePin" || failed=1
    else
      [ -z "$ownGoPlain" ] || ownGoPin "" plain || failed=1
      [ -z "$ownGoRace" ] || ownGoPin -race race || failed=1
    fi
    ended "$failed" "$started" own-go
  ) < /dev/null > "$beside/own-go" 2>&1 &
  ownGoLane=$!
fi
`

// goTestVerbLaneJoin is the account's lane joined in its pin's package's job, after the shards through the verb have
// run, so the verb's lane runs them while the pin may still run: each shard that left its flag (goTestShard) takes the
// lane's run of that flag, its output, its wall and its end, waited for once a second, since bash 3.2 can't wait for
// a process its own shell didn't start. The wait is bounded by the lane's own end (ended, or its exit trap's):
// ownGoPin moves the pin's end into place before it returns, and the lane writes its own only after both its runs have
// returned or as it exits, so the lane's end standing without the pin's means the pin's never comes, a run whose end
// didn't write or whose subshell died, or a lane that exited before it. The
// shard then reads red with no test of its own ended, saying so, within a second of the lane's end, which comes within
// the pin's own go test timeout, rather than holding the package's job to the integrate job's ceiling. The lane's end
// is looked for before the pin's, so a pin's end moved in between is never missed.
const goTestVerbLaneJoin = `  for ownGoShard in "$shards"/*.own-go; do
    [ -e "$ownGoShard" ] || continue
    read -r ownGoFlag < "$ownGoShard"
    ownGoUnended=""
    until [ -e "$beside/own-go-$ownGoFlag.end" ]; do
      if [ -e "$beside/own-go.end" ] && [ ! -e "$beside/own-go-$ownGoFlag.end" ]; then ownGoUnended=1; break; fi
      sleep 1
    done
    if [ -n "$ownGoUnended" ]; then
      echo "the account's own lane ended without the Swift pin's $ownGoFlag end, so the pin's run is none" \
        > "${ownGoShard%.own-go}"
      shardsFailedInSeries=1
      continue
    fi
    read -r ownGoFailed ownGoWall < "$beside/own-go-$ownGoFlag.end"
    cp "$beside/own-go-$ownGoFlag" "${ownGoShard%.own-go}"
    echo "$ownGoWall" > "${ownGoShard%.own-go}.wall"
    [ "$ownGoFailed" = 0 ] || shardsFailedInSeries=1
  done
`

// goTestVerbLaneEnd waits for the account's lane before the stage moves the work directories, so nothing of it runs
// then, unless a red stopped the stage: then a job that would join it may never have run, and the lane is left to the
// integrate job's stop of the script's group (stopLeftInGroup), as the jobs stopped beside each other are. It then says
// the lane's own CPU as each job's is said (boxCpuMarker), so the parts' CPU summed holds it.
const goTestVerbLaneEnd = `# The account's own lane, waited for but after a red, and its CPU said.
if [ -n "${ownGoLane:-}" ] && [ ! -e "$beside/stop" ] && [ "$stoppedJobs" = " " ]; then
  wait "$ownGoLane" || true
fi
if [ -n "${ownGoLane:-}" ] && [ -f "$beside/own-go.end" ]; then
  ownGoFailed=""; ownGoSeconds=""; ownGoUser=""; ownGoSystem=""
  read -r ownGoFailed ownGoSeconds ownGoUser ownGoSystem < "$beside/own-go.end" || true
  case "$ownGoSeconds" in
  "" | *[!0-9]*) ;;
  *)
    case "$ownGoUser:$ownGoSystem" in
    *[!0-9.:]* | *.*.*:* | *:*.*.*) ;;
    [0-9]*.[0-9]:[0-9]*.[0-9]) echo "` + boxCpuMarker + `own-go $ownGoSeconds $ownGoUser $ownGoSystem" ;;
    esac ;;
  esac
fi
`

// goTestVerbSeriesMarker is the series line the gate's script says when its test jobs run one after another because
// the verb runs one go test at a time (boxSeriesMarker).
const goTestVerbSeriesMarker = boxSeriesMarker + "the runner's go-test verb runs one go test at a time, so the " +
	"test jobs run one after another"

// goTestVerbRewrites are what throughGoTestVerb replaces in the gate's script, each from with to, and how many times
// from must stand there: each recorded go test's own flags, the count, -work, -timeout and -json, which the kind's row
// and the verb carry, left to the verb, its `-run` joined to its pattern, as the client carries only a joined one;
// the shards of a sharded package run each waiting for the one before; and the test jobs choose to run one after
// another before any other choice is read. A gate script that holds any of them another number of times is not the one
// this was written for, so the job refuses rather than run part of it beside the verb.
var goTestVerbRewrites = []struct {
	from  string
	to    string
	count int
}{
	// The module's run, handed every package (sharedBoxGate), the packages the verb can't carry on the account's go.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json "$@"`, `goTestModule "$@"`, 1},
	// The module's run beside the shard table's packages.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json $others`, `goTestModule $others`, 1},
	// The -race run of the plain race tokens.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race $plainRaces`,
		`goTestVerb -race $plainRaces`, 1},
	// Each narrowed -race run, its run joined to -run.
	{`go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race -run "${race#*` + raceRunSeparator + `}"`,
		`goTestVerb -race -run="${race#*` + raceRunSeparator + `}"`, 1},
	// A sharded package whose listing held no test, run whole, in a stage's job and alone, under the plain run's and
	// the -race run's shards each (sharedBoxShards).
	{`go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json "$sharded"`,
		`goTestVerb ${raceFlag:-} "$sharded"`, 4},
	// Each shard, its tests' run and its package handed to goTestShard: through the verb, on the root's threads
	// rather than its own shardThreads, but the Swift pin.
	{`GOMAXPROCS=$shardThreads go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json \` + "\n" +
		`        -run "^(${shardNames[shard]// /|})$"`,
		`goTestShard \` + "\n" + `        "^(${shardNames[shard]// /|})$"`, 2},
	// The shards run one after another: each is waited for as it ends, and a red one remembered.
	{"    ) &\n    shardProcesses=\"$shardProcesses $!\"", `    ) || shardsFailedInSeries=1`, 2},
	// The Swift pin's run taken from the account's lane once the shards through the verb have run.
	{`  for shardProcess in $shardProcesses; do wait "$shardProcess" || shardsFailed=1; done`,
		goTestVerbLaneJoin + `  [ -z "${shardsFailedInSeries:-}" ] || shardsFailed=1`, 2},
	// The test jobs one after another, whatever the forecast, the box or its budget asks.
	{`besideAtOnce=""` + "\n" + `if [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then`,
		`besideAtOnce=""` + "\n" + `if [ -n "${goTestRunner:-}" ]; then` + "\n" +
			`  echo "` + goTestVerbSeriesMarker + `"` + "\n" +
			`elif [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then`, 1},
	// The shards' threads beside the verb (ownGoLaneThreadsFor): the shards through it run on root's threads, and
	// the Swift pin on the account's go on these.
	{`  elif [ -n "${besideAtOnce:-}" ]; then`,
		`  elif [ -n "${goTestRunner:-}" ]; then` + "\n" +
			`    shardThreads=$ownGoThreads; shardThreadsWhy="$ownGoThreadsWhy"` + "\n" +
			`  elif [ -n "${besideAtOnce:-}" ]; then`, 2},
	// The threads marker under the verb: the shards through it run on root's threads, and only the Swift pin on the
	// account's lane's, whatever a core budget says of the shards'.
	{`    "$shardThreads threads each, $shardThreadsWhy"`,
		`    "root's threads through the runner's go-test verb, and only the Swift pin on the account's lane," \` +
			"\n" + `    "on $ownGoThreads threads, $ownGoThreadsWhy"`, 2},
	// The account's lane, started before the stage's first job (goTestVerbLaneBlock), and waited for once the jobs have
	// ended (goTestVerbLaneEnd).
	{goTestVerbLaneStartsBefore, goTestVerbLaneBlock + goTestVerbLaneStartsBefore, 1},
	{goTestVerbLaneEndsBefore, goTestVerbLaneEnd + goTestVerbLaneEndsBefore, 1},
}

// throughGoTestVerb is script, the gate's (sharedBoxGate, as macBoxScript holds it), with its recorded go tests run
// through runner's go-test verb (goTestVerbRewrites), the verb's end held for them alone (goTestVerbBlock), or why it
// can't be: a script holding a rewritten part another number of times than the verb's road expects, or a shard table
// whose Swift pin can't be read. lane is the threads the account's own lane runs the Swift pin on beside the verb
// (ownGoLaneThreadsFor).
func throughGoTestVerb(script string, runner string, lane ownGoLaneThreads) (string, error) {
	_, swiftShard, swiftError := goTestVerbSwiftShard()
	held := []error{swiftError}
	if count := strings.Count(script, sharedBoxRunnerVariablesBlock); count != 1 {
		held = append(held, fmt.Errorf("the gate's script holds the runner's variables' block %d times, not once",
			count))
	}
	for _, rewrite := range goTestVerbRewrites {
		if count := strings.Count(script, rewrite.from); count != rewrite.count {
			held = append(held, fmt.Errorf("the gate's script holds %q %d times, not %d", rewrite.from, count,
				rewrite.count))
		}
	}
	if heldError := errors.Join(held...); heldError != nil {
		return "", fmt.Errorf("the tests can't run through the runner's go-test verb: %w", heldError)
	}
	verbScript := strings.Replace(script, sharedBoxRunnerVariablesBlock,
		goTestVerbBlock(runner, goTestVerbSwiftPackage, swiftShard, goTestVerbUncarriedPackages(), lane)+
			sharedBoxRunnerVariablesBlock, 1)
	for _, rewrite := range goTestVerbRewrites {
		verbScript = strings.ReplaceAll(verbScript, rewrite.from, rewrite.to)
	}
	return verbScript, nil
}

// runnerEndNumber is the descriptor named, the value of variable, a runner's end, in steward's own process, as a
// number: one of 3 or more, since 0 to 2 are steward's standard streams, or why named isn't one, naming variable and
// quoting named.
func runnerEndNumber(variable string, named string) (int, error) {
	number, numberError := strconv.Atoi(strings.TrimSpace(named))
	if numberError != nil || number < 3 {
		return 0, fmt.Errorf("%s is %q, and the runner's end it names is a descriptor's number of 3 or more",
			variable, named)
	}
	return number, nil
}

// goTestHanded is the environment and the files the tests' script starts with: environment as it is and none with no
// verb, and with the verb its end handed at goTestEndInScript, named in goTestFileVariable (handedEnd).
func (job *integrateJobRun) goTestHanded(environment []string) ([]string, []*os.File) {
	return handedEnd(environment, job.goTestEnd, goTestFileVariable, goTestEndInScript)
}

// handedEnd is the environment and the files a script starts with when it is handed end, a runner's end: environment
// as it is and none when end is nil, and otherwise end handed at inScript, every descriptor between 3 and it closed,
// and variable naming that number in place of the one steward holds it at. os/exec hands a child its standard streams
// and its handed files alone, each at 3 and on by its place, so an end that is only named never reaches the script.
func handedEnd(environment []string, end *os.File, variable string, inScript int) ([]string, []*os.File) {
	if end == nil {
		return environment, nil
	}
	handed := make([]*os.File, inScript-3+1)
	handed[len(handed)-1] = end
	return append(release.WithoutVariable(environment, variable), variable+"="+strconv.Itoa(inScript)), handed
}

// goTestVerbRefusedMarker opens the line the client of the runner's go-test verb says on its standard error when the
// verb didn't run: refused, `loom-job-runner: go-test: <word> <why>`, unanswered, or never asked (loom-node
// job_wrapper/go_test_client.go), and goTestVerbRefusedSaid opens the box's refusal it reads as (verbRefusal).
const (
	goTestVerbRefusedMarker = "loom-job-runner: go-test"
	goTestVerbRefusedSaid   = "the runner's go-test verb refused it in "
	goTestVerbFailedSaid    = "the runner's go-test verb didn't run: "
)

// verbRefusal is the box's refusal a line of the verb's client says, and whether it is one: a refusal in its word,
// `GoTest` and the rest, said with its why, or any other way the verb didn't run, said in the client's words. Either
// is the road's failure, never a test's, so the run reads as the box refusing to test the landing (readTestJson).
func verbRefusal(line string) (string, bool) {
	said, isVerb := strings.CutPrefix(line, goTestVerbRefusedMarker)
	if !isVerb {
		return "", false
	}
	said = strings.TrimSpace(strings.TrimPrefix(said, ":"))
	word, why, _ := strings.Cut(said, " ")
	if strings.HasPrefix(word, "GoTest") {
		return goTestVerbRefusedSaid + word + ": " + why, true
	}
	return goTestVerbFailedSaid + said, true
}

// goTestVerbSwiftShard is goTestVerbSwiftPackage's row of boxShardTable and the run of its darwin pin, `^(A|B|C)$`, as
// the gate's shard reads it, or why it can't be read. That pin is the shard of the package's real Swift tests, which
// the verb can't carry (goTestVerbUncarried), so the shard runs on the account's own go, as it always has, recorded
// nowhere.
func goTestVerbSwiftShard() (string, string, error) {
	for _, row := range strings.Split(boxShardTable, "\n") {
		fields := strings.Fields(row)
		if len(fields) < 2 || fields[0] != goTestVerbSwiftPackage {
			continue
		}
		for _, pin := range fields[2:] {
			if names, darwin := strings.CutPrefix(pin, "darwin:"); darwin {
				return row, "^(" + strings.ReplaceAll(names, "+", "|") + ")$", nil
			}
		}
	}
	return "", "", fmt.Errorf("the shard table holds no darwin pin of %s, the Swift shard the account's own go runs "+
		"beside the verb", goTestVerbSwiftPackage)
}

// goTestVerbUnrecordedSaid is the account's line, under the verb, of the tests the account's own go runs unrecorded
// (goTestVerbUncarried), each of packages, the tests', the list holds, with why, and empty when packages hold none.
func goTestVerbUnrecordedSaid(packages []string) string {
	said := []string{}
	for _, uncarried := range goTestVerbUncarried {
		if !slices.Contains(packages, uncarried.importPath) {
			continue
		}
		what := uncarried.importPath
		if uncarried.darwinPin {
			what += "'s darwin pin"
		}
		said = append(said, what+", since "+uncarried.why)
	}
	if len(said) == 0 {
		return ""
	}
	return goTestVerbUnrecordedOpening + strings.Join(said, "; ")
}

// goTestVerbLogsUnread are the account's lines, under the verb, of what the tests' logs would have shown: the verb
// keeps no test log of a run it records, so nothing is read of them, and the account says so rather than read empty
// as passed.
var goTestVerbLogsUnread = []string{
	"why tests not read: the runner's go-test verb keeps no test log of the runs it records, so no rerun's cause is " +
		"read and no record is left for the next job",
	"whole tree walkers held to the readers' own runs alone: the runner's go-test verb keeps no test log, so no " +
		"package it ran is held to the list and no gated reader's Tests run to reading no root",
}

// wholeTreeReadersInRecordedRuns is each keyed whole tree reader of readers whose tests would run through the verb,
// with why, empty when none would: one whose package is among packages, the tests' after the whole tree readers left
// them, but a gated reader keyed this job (gated), whose package stays in Tests with its gate unset; and one whose
// -race token is among races, the -race run's. The verb copies the work, which holds no `.git` and no TypeScript
// testdata, where its key and the old road read the copied tree, and its go reads no gate the script opens. A reader
// never keyed is held apart (TestTheVerbRoadLetsOnlyTheWeighedReadersRunUnkeyed).
func wholeTreeReadersInRecordedRuns(readers []whole_tree_readers.Reader, packages []string, races []string,
	gated map[string]whole_tree_readers.Reader) []string {
	named := []string{}
	for _, reader := range readers {
		if !reader.Keyed {
			continue
		}
		inTests := slices.ContainsFunc(packages, func(importPath string) bool {
			_, keyedThisJob := gated[importPath]
			return strings.HasSuffix(importPath, "/"+reader.Directory) && !keyedThisJob
		})
		switch {
		case inTests && reader.Gate != "":
			named = append(named, reader.Directory+" in Tests, not keyed this job: its gate "+reader.Gate+
				" can't reach the verb's go, so its tree tests would skip")
		case inTests:
			named = append(named, reader.Directory+" in Tests, failed closed: the verb's copy of the work holds no "+
				"`.git` and no TypeScript testdata, unlike the tree its key reads")
		}
		if slices.ContainsFunc(races, func(token string) bool {
			directory, _, _ := strings.Cut(strings.TrimPrefix(token, "./"), raceRunSeparator)
			return directory == reader.Directory
		}) {
			named = append(named, reader.Directory+" under -race, failed closed: the verb's copy of the work holds "+
				"no `.git` and no TypeScript testdata, unlike the tree its key reads")
		}
	}
	return named
}
