package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The gate runs internal/go_language's tests as several 2-thread processes rather than one (#78xwy8k). Its test process
// starts about 6,450 children, and on darwin each fork write-protects the whole heap, so the faults grow with the heap
// and with the threads faulting together: one process on 8 threads took 426s wall and 2,143s of system time, and four
// processes of 2 threads ran the same 431 top-level tests in 127s wall and about 440s of system time (#2htryg8). In
// the last split gate Sun2's half was go_language alone, 707s.
//
// The box runs each package of boxShardTable it is handed as a job of its own (sharedBoxGate): it lists the package's
// top-level tests, deals each of its row's pins a shard of its own and the rest round-robin over the shards its row
// leaves, runs every shard at once and prints each one's JSON after the marker naming its wall and its tests
// (sharedBoxShards). The integrate job reads each package's shards as one package result, and proves, on the Square's
// terms, that its shards covered its listing exactly once: every listed test in one shard's marker and ending once
// across them all, none missing, none in two. A gap refuses the landing, naming each test and its package, after any
// failing test, which is said first. The verdict reads the markers and finishes each package's one result in
// box_verdict.go, with the rest of a run's reading, and says each shard's wall, so the 3-minute bar on a test binary is
// read off every landing (#d80tydg).

// boxShardTable is the packages the gate runs in shards, a line each: `<import path> <shards> <pin>...`. The shards
// are how many its tests are dealt into, 0 for a shard per two of the box's cores, bounded by the tests listed. Each
// pin is a top-level test, or several joined by `+`, dealt a shard of its own together, so tests that share a costly
// build share it once (#9b9d4x3), counted among the shards, and a pin its package's listing doesn't hold refuses the
// landing. A pin opening with `<goos>:` holds on that platform alone and is set aside on any other. The script
// shards a package only when its path is among its arguments, which the integrate job's listed packages are, and a
// pattern such as `./...` never names one, so a run handed patterns runs every package unsharded. The script reads it
// through boxShardTableLine, and TestTheShardTableReads holds it to its grammar.
const boxShardTable = "github.com/system-inc/cohere/internal/go_language 0\n" +
	// The engine's rows (#bd5j7v0, #wrpcag3): each package's work is 65 to 88 s on 2 threads alone on Shackler, so 4
	// shards put each near 20 to 30 s, and no test is slow alone, so none is pinned.
	"github.com/system-inc/cohere/internal/go_language/check 4\n" +
	"github.com/system-inc/cohere/internal/go_language/load 4\n" +
	// The driver's row (#9b9d4x3): 3 shards on 2 threads each ran 30.9, 32.5 and 20.7 s on Sun1 with Swift warm,
	// and no test is slow alone. It holds only once every serial test puts the package's run state back (#76). The
	// three real Swift tests, darwin's alone, share one shard, so one cohere-swift build serves them (#9b9d4x3).
	"github.com/system-inc/cohere/internal/driver 3 darwin:TestARealSwiftRunThatExcludedEveryFileFails+" +
	"TestASwiftRunReplaysThroughAGitStatusAndNotThroughAGitAddForce+" +
	"TestASwiftRunInAWorktreeMissesOnAGitAddForceOfAFileOnlyItsSharedExcludeIgnores\n" +
	// Steward's own row (#8p2wqhg): its one process was the Tests step's long pole on Shackler, 160 to 305 s, and its
	// time is mostly the fork faults above, 170 s wall on 285 s of user and 563 s of system time on Kirk's Mac at
	// parallel 8. Dealt round-robin, 4 shards of 4 threads ran it there in 94 s. It pins no slow test: its two slowest
	// sharing a pin ran 98 s, and a shard each left the other 644 tests two shards, 141 s. Its pin is for what the
	// tests read, not how long they take: these alone judge the live tree, the changelog, the release workflow, the
	// driver and each package a list of steward's names, so they share a shard of about 5 s, and a change to what they
	// judge replays the four dealt from the rest (#73spc1r). A test outside it that reads the live tree fails its
	// shard (heldToItsShard).
	"github.com/system-inc/cohere/command/steward 5 " +
	"TestEveryPathAReleasedPartIsComparedByIsHere+TestCohereHasTheDocumentationGeneratorTheGateRuns+" +
	"TestCohereHasTheRuleCpuCheckTheGateRuns+TestTheGateRunsTheIsolationTestThatExists+" +
	"TestEveryIntegrateJobOnlyEntryIsRecordedAboveTheBudget+TestTheShardTableReads+" +
	"TestEveryRaceGatedEntryIsAPackageThatSaysWhy+TestTheParsedRaceListIsTheOneTheGateRuns+" +
	"TestEveryRaceRunSelectsItsPackagesConcurrencyTests+TestConcurrencyTestsAreFoundByNameAndFile+" +
	"TestEveryNarrowedRaceRunKeepsItsPackagesConcurrency+" +
	"TestANarrowedRaceRunIsRefusedForEachChildOnlySiteItGetsWrong+" +
	"TestANarrowedRaceRunIsRefusedForEachWayItFailsItsPackage+" +
	"TestASkipAfterARaceBranchThatReturnsIsNoneUnderRace+" +
	"TestConcurrencySitesAndBodyConcurrentTestsAreReadFromTheCode+" +
	"TestEveryWholeTreeReaderIsATestPackageThatSaysWhy+" +
	"TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables+" +
	"TestEveryReaderThatJudgesExtensionsJudgesTheListItsWalkReadsBy+TestTheParsedGatesAreTheReadersGates"

// boxShardTableLine is sharedBoxGate's line setting shardTable, the table it shards by: set in the script itself, so
// no variable in a shared box's environment can move it. A test replaces the line to shard packages of its own.
const boxShardTableLine = "shardTable='" + boxShardTable + "'"

// boxShardPinElsewhereMarker opens the line a box's run prints of a pin set aside because it names another platform
// than hers, the package, the pin and the two platforms after it.
const boxShardPinElsewhereMarker = "steward-gate: pin elsewhere "

// boxShardListingMarker opens the line a box's run prints when it shards a package: the package's import path, then
// every top-level test its listing held, in the listing's order, each separated by a space.
const boxShardListingMarker = "steward-gate: listed "

// boxShardMarker opens the line a box's run prints before each shard's JSON: `<index> of <count> <import path>
// <seconds>s`, the index from 1 and the seconds the shard's wall, then the shard's tests, each separated by a space.
const boxShardMarker = "steward-gate: shard "

// boxShardThreadsMarker opens the line a box's run prints once a sharded package's shards are dealt, after its listing
// and before any shard's marker: how many shards it runs, the threads each runs on and why. It is for the run's own
// account, and readTestJson passes over it as it does any line it doesn't read. It never opens with boxShardMarker,
// which would read it as a shard's.
const boxShardThreadsMarker = "steward-gate: threads "

// sharedBoxShards is sharedBoxGate's run of one row of boxShardTable, given its import path as sharded, the shards
// its row asks for as shardsAsked and its pins as shardPins, raceFlag, `-race` for the -race run's shards and empty
// for the plain run's, its listing built under it too so the shards reuse the listing's binary, countFlag
// (sharedBoxCacheBlock) and testsFailed, which it
// sets to 1 when a shard fails or a pin names no test the listing holds. A listing that fails is a package that
// doesn't build, and one listing no test has nothing to deal, so either runs as one go test, which reports it as the
// gate always has. Otherwise each pin is a shard of its own and the rest are dealt over the shards the row leaves,
// at least one and never more than the tests left; a row asking for 0 asks for a shard per two cores, the cores being
// the box's core budget when she has one. Each shard runs on shardThreads threads: while the test parts run one after
// another, a sharded package's shards hold the box alone, so they share boxCores, the box's cores
// (macBoxCoresLine), each taking the cores over the shards, rounded down and at least 2 (#8p2wqhg). Beside the other
// parts, under a core budget, or with no cores handed to the script, as on a gate box, each keeps 2. The shards'
// outputs are printed after all have ended, each whole after its marker, so Kirk's Mac reads every event under the
// shard that ran it.
const sharedBoxShards = `listing=$(go test $countFlag ${raceFlag:-} -list '.*' "$sharded" 2>&1) || listing=""
# go test runs tests, examples and fuzz targets' seeds; a benchmark runs only under -bench, so none is dealt.
listed=$(printf '%s\n' "$listing" | grep -E '^(Test|Example|Fuzz)[^[:space:]]*$' || true)
# A pin is a test's name, or several joined by +, a group dealt one shard together, so tests that share a costly
# build share it once (the Go Square's ruling on #9b9d4x3). pinnedNames is every name the pins hold. A pin is held to
# a listing that holds tests: one that failed is a package that doesn't build, which its one go test below reports,
# and a refusal said first would hide it. Unquoted, so each name is its own word: a test's name, which holds no space
# or glob.
# A pin may say the one platform its tests are compiled on, the platform and a colon before it: elsewhere its tests aren't in the listing,
# so it is set aside and said, never refused, while on its own platform it is held to the listing like any pin
# (#9b9d4x3, the real Swift tests are darwin's alone).
pinsHere=""; pinPlatform=""
for pin in $shardPins; do
  case "$pin" in
  *:*)
    [ -n "$pinPlatform" ] || pinPlatform=$(go env GOOS)
    if [ "${pin%%:*}" = "$pinPlatform" ]; then
      pinsHere="$pinsHere ${pin#*:}"
    else
      echo "` + boxShardPinElsewhereMarker + `$sharded ${pin#*:} holds on ${pin%%:*}, not on $pinPlatform"
    fi ;;
  *) pinsHere="$pinsHere $pin" ;;
  esac
done
shardPins="${pinsHere# }"
pinnedNames="${shardPins//+/ }"
unlisted=""
if [ -n "$listed" ]; then
  # Matched in the shell, never piped to grep -q: under pipefail a grep that ends at its match fails the printf still
  # writing the listing to it, a broken pipe's 141, so a listed pin read as unlisted on a loaded box (#7qf9r15). The
  # pin is quoted, so it matches as itself, a whole line of the listing.
  for pin in $pinnedNames; do
    case $'\n'"$listed"$'\n' in *$'\n'"$pin"$'\n'*) ;; *) unlisted="$unlisted $pin" ;; esac
  done
fi
if [ -n "$unlisted" ]; then
  echo "` + sharedBoxRefusedMarker + `the shard table pins$unlisted to $sharded, whose listing holds no such test"
  testsFailed=1
elif [ -z "$listed" ]; then
  # Inside a job of the stage, its red is the job's (besideFiltered); the block run alone filters as it always has.
  if [ -n "${shardRed:-}" ]; then
    go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json "$sharded" |
      besideFiltered "$shardRed" || testsFailed=1
  else
    go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json "$sharded" |
      grep -vE '"Action":"(start|run|pause|cont)"' || testsFailed=1
  fi
else
  shardCount="${shardsAsked:-0}"
  if [ "$shardCount" = 0 ]; then
    cores="${` + boxCoreBudgetVariable + `:-}"
    [ -n "$cores" ] || cores=$(sysctl -n hw.ncpu 2>/dev/null || nproc)
    shardCount=$((cores / 2))
  fi
  listedCount=$(($(printf '%s\n' "$listed" | wc -l)))
  pinCount=0; pinnedCount=0
  for pin in $shardPins; do pinCount=$((pinCount + 1)); done
  for pin in $pinnedNames; do pinnedCount=$((pinnedCount + 1)); done
  # The pins' shards come first, one each, a group's names together, and the rest of the listing is dealt over what
  # the count leaves: at least one shard when any test is left, and never more than are left.
  restCount=$((listedCount - pinnedCount))
  restShards=$((shardCount - pinCount))
  [ "$restShards" -le "$restCount" ] || restShards=$restCount
  [ "$restShards" -ge 1 ] || restShards=1
  [ "$restCount" -gt 0 ] || restShards=0
  shardCount=$((pinCount + restShards))
  echo "` + boxShardListingMarker + `$sharded $(printf '%s' "$listed" | tr '\n' ' ')"
  # Each shard's threads (#8p2wqhg): in series a sharded package's shards hold the box alone, so they share its cores,
  # at least 2 each: check's 4 shards on Shackler's 16 cores take 4 threads apiece rather than leave half idle.
  # Beside the other parts, under a core budget, which sizes every go to the budget, or with no cores handed to the
  # script, 2.
  shardThreads=2
  if [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then
    shardThreadsWhy="under the box's core budget"
  elif [ -n "${besideAtOnce:-}" ]; then
    shardThreadsWhy="beside the other parts"
  elif [ -z "${boxCores:-}" ]; then
    shardThreadsWhy="no count of the box's cores handed to the script"
  else
    shardThreads=$((boxCores / shardCount))
    [ "$shardThreads" -ge 2 ] || shardThreads=2
    shardThreadsWhy="the box's $boxCores cores shared while the parts run in series"
    [ -z "${inTurns:-}" ] || shardThreadsWhy="the box's $boxCores cores shared as though they had it alone"
  fi
  echo "` + boxShardThreadsMarker + `$sharded's $shardCount${raceFlag:+ $raceFlag} shards run on" \
    "$shardThreads threads each, $shardThreadsWhy"
  shardNames=()
  shard=0
  for pin in $shardPins; do shardNames[shard]="${pin//+/ }"; shard=$((shard + 1)); done
  # The rest dealt round-robin in the listing's order, read a line at a time so no name is ever globbed, from a process
  # substitution, never a here-string, whose file bash 3.2 makes in the current directory when /tmp is denied (#d49qcjg).
  index=0
  while read -r name; do
    case " $pinnedNames " in *" $name "*) continue ;; esac
    shard=$((pinCount + index % restShards))
    shardNames[shard]="${shardNames[shard]:-}${shardNames[shard]:+ }$name"
    index=$((index + 1))
  done < <(printf '%s\n' "$listed")
  shards=$(mktemp -d "${TMPDIR:-/tmp}/cohere-gate-shards.XXXXXX")
  shardProcesses=""
  shard=0
  while [ "$shard" -lt "$shardCount" ]; do
    # Each shard keeps its own wall, from its start to its end, which its marker says against the bar on a binary.
    (
      shardStarted=$(date +%s); shardFailed=0
      GOMAXPROCS=$shardThreads go test $countFlag ${raceFlag:-} -timeout ` + sharedBoxTestTimeout + ` -json \
        -run "^(${shardNames[shard]// /|})$" "$sharded" > "$shards/$shard" 2>&1 || shardFailed=1
      echo "$(($(date +%s) - shardStarted))" > "$shards/$shard.wall"
      exit "$shardFailed"
    ) &
    shardProcesses="$shardProcesses $!"
    shard=$((shard + 1))
  done
  # A failing shard is remembered rather than ending the script under set -e, so every shard is waited for and read.
  shardsFailed=0
  for shardProcess in $shardProcesses; do wait "$shardProcess" || shardsFailed=1; done
  shard=0
  while [ "$shard" -lt "$shardCount" ]; do
    shardWall=0
    [ ! -s "$shards/$shard.wall" ] || read -r shardWall < "$shards/$shard.wall"
    echo "` + boxShardMarker + `$((shard + 1)) of $shardCount $sharded ${shardWall}s ${shardNames[shard]}"
    # A shard that printed nothing the filter keeps ended no test, which Kirk's Mac names as a gap.
    grep -vE '"Action":"(start|run|pause|cont)"' "$shards/$shard" || true
    shard=$((shard + 1))
  done
  [ "$shardsFailed" = 0 ] || testsFailed=1
fi
`

// shardedRun is what a box's run said of a package it ran in shards: the tests its listing held, each shard's tests
// by its index from 1, and what the shards' JSON ended.
type shardedRun struct {
	listed []string
	// count is how many shards the shards' markers said there were, and shards each marker's tests by its index, a
	// marker said twice holding both its lists.
	count  int
	shards map[int][][]string
	// packageEnds is how many times each shard's test binary ended, its package's pass, fail or skip, by its index,
	// failed whether any shard's failed, and slowest the slowest shard's Elapsed.
	packageEnds map[int]int
	failed      bool
	slowest     float64
	// testEnds is each top-level test's pass, fail or skip, by the index of the shard whose JSON said it, in order.
	testEnds map[string][]int
	// walls is each shard's wall, from its start to its end, by its index, as its marker said it; a marker saying none,
	// a stand-in's, adds none.
	walls map[int]time.Duration
}

// readShardEvent reads a JSON event of a sharded package, said under the shard at index, into run: a package's pass,
// fail or skip as its shard's test binary ending, and a top-level test's as that test ending. It reports whether the
// event was a package's end, which the package's one result is read from in its place (finishShardedRuns).
func (run *shardedRun) readShardEvent(event testEvent, index int) bool {
	if event.Action != "pass" && event.Action != "fail" && event.Action != "skip" {
		return false
	}
	if event.Test != "" {
		// A subtest stays with its parent, which ended in the same shard.
		if !strings.Contains(event.Test, "/") {
			run.testEnds[event.Test] = append(run.testEnds[event.Test], index)
		}
		return false
	}
	run.packageEnds[index]++
	run.failed = run.failed || event.Action == "fail"
	run.slowest = max(run.slowest, event.Elapsed)
	return true
}

// coverageGaps is every way run's shards fail to cover its listing exactly once, each naming its test or its shard:
// a listed test in no shard's marker or in two, a shard's test the listing doesn't hold, a shard said twice or never,
// a shard whose test binary didn't end exactly once, and a listed test that didn't end exactly once across every
// shard's JSON, or ended in a shard whose marker doesn't hold it.
func (run *shardedRun) coverageGaps(importPath string) []string {
	gaps := []string{}
	// dealt is the shards each test's markers put it in, in index order, a shard past the count among them.
	dealt := map[string][]int{}
	for _, index := range slices.Sorted(maps.Keys(run.shards)) {
		if index < 1 || index > run.count {
			gaps = append(gaps, fmt.Sprintf("shard %d of %s is past its %d shards", index, importPath, run.count))
		}
		for _, names := range run.shards[index] {
			for _, name := range names {
				dealt[name] = append(dealt[name], index)
			}
		}
	}
	for index := 1; index <= run.count; index++ {
		switch len(run.shards[index]) {
		case 0:
			gaps = append(gaps, fmt.Sprintf("shard %d of %d of %s never said its tests", index, run.count, importPath))
		case 1:
		default:
			gaps = append(gaps, fmt.Sprintf("shard %d of %d of %s was said %d times", index, run.count, importPath,
				len(run.shards[index])))
		}
		if ends := run.packageEnds[index]; ends != 1 {
			gaps = append(gaps, fmt.Sprintf("shard %d of %d of %s ended its test binary %d times", index, run.count,
				importPath, ends))
		}
	}
	for _, name := range run.listed {
		in := dealt[name]
		switch len(in) {
		case 0:
			gaps = append(gaps, fmt.Sprintf("%s (%s), which its listing holds, is in no shard", name, importPath))
		case 1:
		default:
			gaps = append(gaps, fmt.Sprintf("%s (%s) is in shards %s", name, importPath, shardIndexes(in)))
		}
		ends := run.testEnds[name]
		switch {
		case len(ends) != 1:
			gaps = append(gaps, fmt.Sprintf("%s (%s) ended %d times across its shards%s", name, importPath,
				len(ends), shardsSaid(ends)))
		case len(in) == 1 && ends[0] != in[0]:
			gaps = append(gaps, fmt.Sprintf("%s (%s) ended in shard %d, though shard %d holds it", name,
				importPath, ends[0], in[0]))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(dealt)) {
		if !slices.Contains(run.listed, name) {
			gaps = append(gaps, fmt.Sprintf("%s (%s) is in shard %s, which its listing doesn't hold", name,
				importPath, shardIndexes(dealt[name])))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(run.testEnds)) {
		if !slices.Contains(run.listed, name) {
			gaps = append(gaps, fmt.Sprintf("%s (%s) ended, which its listing doesn't hold", name, importPath))
		}
	}
	return gaps
}

// wallsSaid is the shards' walls as the timing report says them, `<import path> by shard 2m7s, 2m0s`, each by its
// index's order, empty when no marker said one.
func (run *shardedRun) wallsSaid(importPath string) string {
	if len(run.walls) == 0 {
		return ""
	}
	said := []string{}
	for _, index := range slices.Sorted(maps.Keys(run.walls)) {
		said = append(said, run.walls[index].String())
	}
	return importPath + " by shard " + strings.Join(said, ", ")
}

// shardIndexes is shard indexes as a sentence says them: `2`, `1 and 3`, `1, 2 and 3`.
func shardIndexes(indexes []int) string {
	said := []string{}
	for _, index := range indexes {
		said = append(said, strconv.Itoa(index))
	}
	if len(said) < 2 {
		return strings.Join(said, "")
	}
	return strings.Join(said[:len(said)-1], ", ") + " and " + said[len(said)-1]
}

// shardsSaid is where a test's ends were said, `, in shards 1 and 3`, empty when it never ended.
func shardsSaid(indexes []int) string {
	if len(indexes) == 0 {
		return ""
	}
	return ", in shards " + shardIndexes(indexes)
}
