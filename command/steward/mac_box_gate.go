package main

import (
	"fmt"
	"runtime"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// macBoxScript is what the integrate job runs on Shackler to test a merge (integrate_job_run.go). It was the script a
// gate box ran when a landing's tests went to one of our Macs through Loom's gap (#rr818c8): the commit went into
// Loom's feed, Operations' bridge carried it to each of our Macs' root-owned /opt/loom-mirrors/cohere.git, and the box
// fetched it from there. The integrate job copies its tree itself (macBoxCopiedTreeLine), and the script now tests only
// a tree the integrate job copied; our mirrors are what `steward measure` reads on Shackler (performance.go).

// The Mac's mirrors, which Operations' bridge fills; the words a box refuses with when hers lacks the commit; the one
// directory the box's script works in, under loom's home; and the configuration file it names the mirrors safe in.
const (
	macBoxMirrors      = "/opt/loom-mirrors"
	macBoxMirrorLacks  = "this box's mirror doesn't hold "
	macBoxScratch      = "~/scratch/system_cohere_tools"
	macBoxSafeSettings = "safe-directory.gitconfig"
)

// macBoxMirrorLine is performanceScript's line naming the mirrors, how many times it asks whether one holds a commit
// and how many seconds apart: the bridge can lag the feed, so a mirror that lacks it is asked 10 times, 20 seconds
// apart, for 3 minutes, before the box refuses. A test replaces the line to point the script at mirrors of its own.
const macBoxMirrorLine = "mirrors=" + macBoxMirrors + "; tries=10; pause=20"

// integrateJobLine is the line of macBoxScript and performanceScript saying the script runs in no integrate job: set in
// the script itself, so no variable in an account's environment can make it one. The integrate job alone replaces it
// with integrateJobSetting (integrate_job_run.go), which is what lets each script read the module set Loom installed
// for the job (sharedBoxGate, performance.go).
const (
	integrateJobLine    = `integrateJob=""`
	integrateJobSetting = `integrateJob=1`
)

// macBoxCopiedTreeLine is macBoxScript's line naming the tree it tests when another copied it: empty on a gate box,
// which checks the commit out itself under its scratch, and in an integrate job the tree the job copied and stamped by
// content (treestamp.Stamp), which the job alone replaces it with (integrate_job_run.go). Tested in its own checkout,
// an integrate job's tests read files the checkout had just written, each at the moment it was written, and go test's
// cache, which keys a test on the times of the files it opens, missed nearly every package: J-hy1ttx3 stamped its
// copied tree and tested another, 328 packages run and 110 replayed (#ntrewm3).
const macBoxCopiedTreeLine = `copiedTree=""`

// macBoxBaseLine is macBoxScript's line naming the one directory it works in: macBoxScratch under loom's home on a gate
// box, and in an integrate job the job's own scratch, which the job alone replaces it with, so the tests' temporary
// directory sits as shallow as the tree they test. macOS's file policy walks every ancestor of a file on each open,
// about 15 µs an ancestor on Sun2 (#qwm3wc2), so every level above the tests' files is paid on each of their opens.
const macBoxBaseLine = "base=" + macBoxScratch

// macBoxTestWorkLine is macBoxScript's line naming where each go test keeps its work directory: empty on a gate box,
// which keeps none, and in an integrate job a folder of the job's scratch, which the job alone replaces it with and
// empties before and after the tests. There each test that ran leaves testlog.txt, the files and variables it read, or
// a whole tree reader's run wholeTreeTestLogName, which the job reads to name what a rerun reread (gotest.TestReads,
// #d49qcjg).
const macBoxTestWorkLine = `testWork=""`

// macBoxBesideLine is macBoxScript's line saying whether the integrate job's forecast asks its test parts beside each
// other or one after another (testsForecast, #ca09g8n): empty on a gate box, which runs them as boxBesideVariable
// asks, and in an integrate job `on` or `off`, which the job alone replaces it with. Set in the script itself, so in an
// integrate job no variable of its environment moves the choice, and nothing the tests' environment holds says it.
const macBoxBesideLine = `besideAsked=""`

// macBoxPartsLine is macBoxScript's line for how many test parts run at a time where the forecast doesn't ask them all
// at once: empty on a gate box, which runs them one after another, and in an integrate job boxPartsAtOnce
// (macBoxPartsSetting), which the job alone replaces it with.
const macBoxPartsLine = `partsAtOnce=""`

// macBoxPartsSetting is the line the integrate job replaces macBoxPartsLine with.
func macBoxPartsSetting() string {
	return fmt.Sprintf("partsAtOnce=%d", boxPartsAtOnce)
}

// macBoxTaggedLine is macBoxScript's line for the tagged jobs (taggedTests): empty on a gate box, which runs none, and
// in an integrate job a row a line, a package's directory, its tag and the -run of its plain job and of its -race
// job (tagged_tests.Run, in taggedJobsLine), which the job alone replaces it with.
const macBoxTaggedLine = `taggedJobs=""`

// macBoxCoresLine is macBoxScript's line saying how many cores the box has: empty on a gate box, and in an integrate
// job Go's count of the machine's cores (macBoxCoresSetting), which the job alone replaces it with. A sharded package's
// shards share them while the test parts run one after another (sharedBoxShards, #8p2wqhg); empty, each shard keeps 2
// threads.
const macBoxCoresLine = `boxCores=""`

// macBoxCoresSetting is the line the integrate job replaces macBoxCoresLine with: the box's cores (macBoxCores).
func macBoxCoresSetting() string {
	return fmt.Sprintf("boxCores=%d", macBoxCores())
}

// macBoxCores is the cores Go counts on the machine the integrate job runs on, runtime.NumCPU, which the script's
// shards share (macBoxCoresSetting) and the library's test plan shares as its Cores (testsPlan).
func macBoxCores() int {
	return runtime.NumCPU()
}

// macBoxBuildOnlyLine is macBoxScript's line saying the script runs the tests, and macBoxBuildOnlySetting the one the
// integrate job's build step alone replaces it with (integrate_job_run.go): set in the script itself, so no variable in
// an account's environment can make a run build and test nothing. Set, sharedBoxGate sets the tests' environment
// whole, compiles every package the tests would run into their Go cache, and ends before any test (#kyrtfvq).
const (
	macBoxBuildOnlyLine    = `buildOnly=""`
	macBoxBuildOnlySetting = `buildOnly=1`
)

// macBoxWholeTreeOnlyLine is macBoxScript's line saying the script runs the module's tests beside the due whole tree
// readers, and macBoxWholeTreeOnlySetting the one a run of the due readers alone replaces it with
// (wholeTreeStage.wholeTreeOnlyScript): set in the script itself, so no variable in an account's environment can make
// a run test nothing of the module. Set, sharedBoxGate keeps its checks of the toolchain, node and the modules and the
// due readers' jobs (macBoxWholeTreeLine), and starts no other: not the module's run, its shards, nor the race tokens'
// -race runs. The integrate job never sets it, so its script runs as it does with the line unset.
const (
	macBoxWholeTreeOnlyLine    = `wholeTreeOnly=""`
	macBoxWholeTreeOnlySetting = `wholeTreeOnly=1`
)

// macBoxWholeTreeLine is macBoxScript's line for the whole tree readers (whole_tree_readers.Readers): empty on a gate
// box, which runs every package in its one go test. In an integrate job it is replaced twice. Once with wholeTreeBuild,
// the folder the script builds each keyed reader's test binary into and then ends, testing nothing (wholeTreeBinaries),
// and wholeTreeRaceBuild, the import paths whose -race binary it builds beside. Then with the due readers' import paths
// and the wrapper that runs each one's keyed binary, and the due race tokens and the wrapper that runs each one's keyed
// -race binary (wholeTreeStage.plan).
const macBoxWholeTreeLine = `wholeTreeDue=""; wholeTreeExec=""; wholeTreeRaceDue=""; wholeTreeRaceExec=""; ` +
	`wholeTreeBuild=""; wholeTreeRaceBuild=""`

// macBoxTestsGoCache is the tests' Go cache an integrate job keeps across jobs, in the runner's steward folder
// (macBoxTestsGoCacheHomeLine), or else in the script's base, as macBoxTemporaryBlock names it.
const macBoxTestsGoCache = "tests-go-cache"

// macBoxTestsGoCacheHomeLine is macBoxScript's line naming the folder the tests' Go cache is kept in when it isn't the
// script's base: empty on a gate box and in an integrate job whose runner declares no steward folder, and in an
// integrate job the runner's steward folder (runnerStewardCacheVariable), which the job alone replaces it with.
// The runner empties the job's scratch, the script's base, before every job, so a tests' cache there was cold every
// time: the first test in each of command/steward's plain and -race runs built steward from nothing beside the other,
// 140 to 340 s apiece, most of the package's 136 to 540 s on Shackler (#stewtest).
const macBoxTestsGoCacheHomeLine = `testsGoCacheHome=""`

// macBoxTestsGatesLine is macBoxScript's line naming the gates the Tests run opens, each `<gate>=1`: empty on a gate
// box, and in an integrate job the gate of each gated whole tree reader that failed closed into Tests
// (testsGatesOpened), which the job alone replaces it with, so its tree tests still run there. The module's run and
// its plain shards export them, never the -race runs or the whole tree readers' own.
const macBoxTestsGatesLine = `testsGates=""`

// macBoxTemporaryBlock makes gatetemp, the tests' temporary directory: a new one each run on a gate box, under the
// account's `TMPDIR`, and in an integrate job one path every job, made empty first: under the script's base, which the
// integrate kind's fixed home holds at one path (#e94a6r4). go test's cache keys a test on the `TMPDIR` it read, which
// t.TempDir reads, so a directory named anew each job misses every package that makes one: J-5j0jbp5, on the runner's
// cache, replayed 73 of 438. Never a fixed /tmp: an integrate job in Shackler's sandbox may write its own tmp, and
// /tmp refused it (J-7dhfcty). The integrate job is serial (integrate_job_run.go), so no two runs share the path.
//
// The tests share one Go cache (own_go_cache.Seal). An integrate job names macBoxTestsGoCache in the folder
// macBoxTestsGoCacheHomeLine names, or else beside the temporary directory, never in it, so what one job's tests
// compiled the next job's read, and sharedBoxCacheBlock then names the gate's own cache in its place wherever no
// program serves that. Anywhere else the variable is unset, so a box's own environment never names the tests' cache.
const macBoxTemporaryBlock = `if [ -n "$integrateJob" ]; then
  gatetemp="$base/temporary"
  { chmod -R u+w "$gatetemp" 2>/dev/null || true; rm -rf "$gatetemp"; } || refuse "$gatetemp couldn't be emptied"
  mkdir -p "$base" && mkdir -m 700 "$gatetemp" || refuse "$gatetemp couldn't be made"
  export ` + own_go_cache.TestsGoCacheVariable + `="${testsGoCacheHome:-$base}/` + macBoxTestsGoCache + `"
else
  gatetemp=$(mktemp -d "${TMPDIR:-/tmp}/cohere-gate.XXXXXX") || refuse "no temporary directory could be made"
  unset ` + own_go_cache.TestsGoCacheVariable + `
fi
`

// macBoxMirrorReads is how a Mac's script reads her mirrors, given base, mirrors, tries, pause and refuse before it: it
// writes the configuration file naming both mirrors safe, removed when the script ends unless it is removed sooner, and
// defines held, which waits for a mirror to hold a commit. The measurement on Shackler (performance.go) reads them
// so.
//
// The mirrors are root's, and git refuses another owner's repository as dubious unless safe.directory names it. Git
// 2.43 reads that setting for a fetch's source only from global or system configuration, since `-c safe.directory`
// reaches the fetch but not the upload-pack it starts in the source (@system_cohere_go_codebase's 3ddc75cb in
// cohere-pairs, measured on Lunatic and Pupa). So the script writes a configuration file of its own naming both
// mirrors, and gives it to each git that reads them as GIT_CONFIG_GLOBAL.
const macBoxMirrorReads = `safe="$base/` + macBoxSafeSettings + `"
printf '[safe]\n\tdirectory = "%s"\n\tdirectory = "%s"\n' "$mirrors/cohere.git" "$mirrors/TypeScript.git" > "$safe"
trap 'rm -f "$safe"' EXIT
# held waits for the mirror $1 to hold the commit $2, asking again while git says only that it lacks it, and refuses
# at once when git can't read the mirror at all, in git's words.
held() {
  try=1
  while :; do
    if said=$(GIT_CONFIG_GLOBAL="$safe" git -C "$mirrors/$1" rev-parse --verify --quiet "$2^{commit}" 2>&1); then
      return 0
    else
      code=$?
    fi
    [ "$code" = 1 ] || refuse "$mirrors/$1 didn't read: $(echo "$said" | tail -n 1)"
    [ "$try" -lt "$tries" ] || return 1
    sleep "$pause"; try=$((try + 1))
  done
}
`

// macBoxScript is what the integrate job runs to test a merge, from the steward that runs it rather than from the tree
// it tests, so no branch can change what tests it. Its arguments are the commit, its TypeScript pin, racePatterns'
// tokens comma-separated, each `./<directory>` or `./<directory>@<run>`, where the commit holds TypeScript, read and
// checked by the integrate job's copy (gateArguments), and the module's test patterns. It tests the tree the integrate
// job copied (macBoxCopiedTreeLine) where it lies, once its `HEAD` is the commit and its TypeScript the pin, fetching
// and checking out nothing, and refuses without one: it once checked out a tree of its own on a gate box, and nothing
// runs it so now, so that checkout, which acted at a path the commit names, is gone rather than kept unread. It runs
// sharedBoxGate against the Mac's pinned toolchain and node, with the integrate job's own setting (integrateJobLine),
// its forecast's way for the test parts (macBoxBesideLine) and the box's cores (macBoxCoresLine). The integrate job's
// build step runs it too, in its build mode (macBoxBuildOnlyLine), handed what the tests are. A run of the due whole
// tree readers alone runs it in that mode (macBoxWholeTreeOnlyLine), handed no package.
const macBoxScript = `set -euo pipefail
commit="$1"; pin="$2"; races="$3"; typeScript="$4"; shift 4
` + integrateJobLine + `
` + macBoxTestsGoCacheHomeLine + `
` + macBoxCopiedTreeLine + `
` + macBoxTestWorkLine + `
` + macBoxBesideLine + `
` + macBoxPartsLine + `
` + macBoxTaggedLine + `
` + macBoxCoresLine + `
` + macBoxBuildOnlyLine + `
` + macBoxWholeTreeOnlyLine + `
` + macBoxWholeTreeLine + `
` + macBoxTestsGatesLine + `
` + macBoxBaseLine + `
mkdir -p "$base"; cd "$base"
refuse() { echo "` + sharedBoxRefusedMarker + `$*"; exit 1; }
# The tree the integrate job copied and stamped by content (macBoxCopiedTreeLine), tested where it lies, never checked
# out again: a checkout gives every file it writes the moment it wrote it, and go test's cache keys on those times.
[ -n "$copiedTree" ] || refuse "no copied tree to test: the integrate job copies the tree this script tests"
copiedAt=$(git -C "$copiedTree" rev-parse HEAD) || refuse "the copied tree $copiedTree has no commit checked out"
[ "$copiedAt" = "$commit" ] || refuse "the copied tree $copiedTree holds $copiedAt, not $commit"
if [ -n "$pin" ]; then
  pinnedAt=$(git -C "$copiedTree/$typeScript" rev-parse HEAD) ||
    refuse "the copied tree's TypeScript at $copiedTree/$typeScript has no commit checked out"
  [ "$pinnedAt" = "$pin" ] || refuse "the copied tree's TypeScript holds $pinnedAt, not $pin"
fi
testTree="$copiedTree"
# The tests' temporary directory, made anew under the account's TMPDIR, or one path every integrate job, and never
# under a fixed /tmp, which an integrate job in Shackler's sandbox may not write (J-7dhfcty).
` + macBoxTemporaryBlock + `trap 'chmod -R u+w "$gatetemp" 2>/dev/null; rm -rf "$gatetemp"' EXIT
export TMPDIR="$gatetemp"
cd "$testTree"
goroot="` + macBoxGoroot + `"; digest="` + macBoxToolchainDigest + `"
node="` + macBoxNode + `"; nodeDigest="` + macBoxNodeDigest + `"
` + sharedBoxGate
