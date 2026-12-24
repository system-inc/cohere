package main

import (
	release "github.com/system-inc/cohere/internal/release/packaging"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// A shared box is one where every job runs as one account and writes one Go cache: our Macs, every org there
// running as loom, Shackler among them, where the integrate job runs. There a candidate's tests could leave a test
// result, a module or a toolchain file that a later landing's gate trusts, and Go's test cache would answer "ok" for a
// test that landing never ran. So a gate there trusts nothing the box kept (#adbkt5t, on Loom Security's terms on
// #1v2shq7):
//
//   - The Go toolchain is the one pinned here, by a digest of its whole tree, read before anything of it runs. A
//     swapped `go`, `compile` or standard-library source differs from the Go project's own archive.
//   - The account's Go settings are never read, but for the module set an integrate job is handed (below): no env.sh,
//     no go env file, no toolchain switch, the path set here.
//   - `go mod download` has every module the workspace names, other platforms' included, and `go mod verify` passes
//     before any test runs, so the module cache is whole and matches go.sum. A box that never held a module only
//     another platform needs failed the tests that list for that platform, though its own build never asked
//     (TestEveryDirectoryReadsAsGoBuildReadsItOnCoheresBuilds' windows listing on Sun2, Nov 16, #rr818c8). An integrate
//     job has no network, by design, so Loom installs the module set it needs and names it in `GOMODCACHE`, which the
//     gate keeps in the integrate job alone (the one run whose integrateJob is set, integrateJobLine), and reads with
//     `GOPROXY=off` and `GOSUMDB=off`: the download then only confirms each module is there, and offline it fails
//     naming the one that isn't. The checksum database is off because offline it can't answer: go asks it for a module
//     whose zip hash go.sum doesn't hold (J-r0b69ca, a module go.work.sum names only by its go.mod), and a line go.sum
//     does hold still binds, and verify fails a module whose bytes changed since the box installed it; one go.sum
//     doesn't hold is trusted as the box installed it. Outside the integrate job, or with no set named, the download
//     fetches from the proxy into Go's default cache.
//   - Every test runs with -count=1 and a Go cache made empty for this job and removed after it, but in the integrate
//     job (below).
//
// It is the exception to our rule against -count=1 in a gate. That rule holds because Go's test cache is
// keyed honestly, and on a cache any job can write it isn't. Kirk's Mac's own runs keep the cache, and so does the
// integrate job on Shackler (integrate_job_run.go, #s50bcnr), whose cache is its runner's, which no gate box's job
// writes: there sharedBoxGate runs on that cache and without -count=1 (sharedBoxCacheBlock), so a package nothing
// changed replays.

// runnerSharedCacheVariable is Loom's runner's name for the one Go cache folder every integrate job shares on Shackler
// (#ntrewm3), set to the same path as `GOCACHE`, with no `GOCACHEPROG`. The two agreeing is what says `GOCACHE` is
// that folder and no account's stray setting. The runner's trim at the job's start says the folder's size in the
// three after it, each unset when its walk stopped at its bound.
const (
	runnerSharedCacheVariable            = "LOOM_CACHE_GO_SHARED"
	runnerSharedCacheBytesBeforeVariable = "LOOM_CACHE_GO_BYTES_BEFORE"
	runnerSharedCacheBytesVariable       = "LOOM_CACHE_GO_BYTES"
	runnerSharedCacheRemovedVariable     = "LOOM_CACHE_GO_REMOVED"
)

// testsGoCacheOwn is the folder an integrate job's tests make their own Go cache in, inside their temporary directory,
// when the runner keeps none for them (sharedBoxCacheBlock, readTestsGoCache).
const testsGoCacheOwn = "cohere-gate-gocache"

// sharedBoxCacheBlock is sharedBoxGate's choice of Go cache, read from the runner's variables in an integrate job alone
// (integrateJobLine), so a box's environment never keeps a cache there. In an integrate job whose runner declared a Go
// cache (runnerCacheProgram, #e94a6r4), the cache is the runner's: its writable layer as `GOCACHE` and its program,
// `GOCACHEPROG`, serving a get from the layer, then from a shared folder only the cold fill at main's tip writes, and
// every put to the layer alone. It is a cache no candidate shares, so countFlag is empty and Go's honest keys replay
// every package whose inputs didn't change as "(cached)", and keepCache says the cache stays. In an integrate job whose
// runner shares one Go cache across every job (#ntrewm3), `GOCACHE` alone and the same path in
// runnerSharedCacheVariable, with no program or with the runner's verdict-cache program over that folder
// (runnerVerdictCacheForm, #dbtrzt6), which stays in force to record the job's verdicts and replay main's snapshot, the
// cache is that folder, read and written in place, and kept as well. Otherwise the cache is made empty for this job
// and removed after it, and countFlag is -count=1, which every go test the gate runs carries: the cold, correct run of
// a shared box.
//
// That cache is a new folder each run on a gate box, where one temporary directory may hold several gates at once. In
// an integrate job it is one fixed folder in the job's temporary directory, which every run of the script there names
// alike (macBoxTemporaryBlock): the build of the whole tree readers and the tests are separate runs, and the read
// proof vouches for the cache the build said (wholeTreeGoBlock), so the tests must name that one. A folder made anew
// each run left every open the guard reader made in the tests' cache outside it, on J-vgyzp0t.
//
// The tests share it, named in own_go_cache.TestsGoCacheVariable, wherever it is a plain directory, and build with the
// flags go test does (own_go_cache.TestsGoFlags), so a package go test compiled is found there: a second copy of the
// tests' own filled an F16's 31.4 GiB disk (#m47c5vb). Where a program serves it, which no test may inherit, the tests
// keep the folder macBoxTemporaryBlock names.
//
// The job's own cache is named testsGoCacheOwn, which the library's test run reads too (readTestsGoCache).
const sharedBoxCacheBlock = `# The Go cache: the runner's declared one, the runner's shared one, or this job's own.
countFlag=-count=1
keepCache=""
if [ -n "$runnerCacheProgram" ]; then
  gocache="$runnerCache"
  export GOCACHEPROG="$runnerCacheProgram"
  countFlag=""; keepCache=1
elif [ -n "$runnerSharedCache" ]; then
  gocache="$runnerSharedCache"
  [ -z "$runnerSharedCacheProgram" ] || export GOCACHEPROG="$runnerSharedCacheProgram"
  countFlag=""; keepCache=1
elif [ -n "${integrateJob:-}" ]; then
  # One folder for every run of the job, so the build and the tests, separate runs, name one cache. It lies only in the
  # job's own temporary directory, never a shared one, and is never a link: a fixed name anywhere another account can
  # write is a cache someone else could fill, and a cache that answers is a pass it hands back.
  [ -n "${TMPDIR:-}" ] || refuse "an integrate job's Go cache lies in its own temporary directory, and none is set"
  gocache="$TMPDIR/` + testsGoCacheOwn + `"
  [ ! -L "$gocache" ] || refuse "an integrate job's Go cache $gocache is a link, not a folder of the job's own"
  mkdir -p "$gocache"
else
  gocache=$(mktemp -d "${TMPDIR:-/tmp}/cohere-gate-gocache.XXXXXX")
fi
# The tests' Go cache (own_go_cache.Seal): this one wherever no program serves it, so what go test compiled the tests'
# builds find, and else the folder the temporary block kept beside it, or none.
[ -n "${GOCACHEPROG:-}" ] || export ` + own_go_cache.TestsGoCacheVariable + `="$gocache"
`

// sharedBoxUnsetGoVariables are the account's Go settings sharedBoxGate takes out of the environment before it sets
// the tests' own, so none is ever read, and which the library's test run takes out too (testsPlanEnvironment).
const sharedBoxUnsetGoVariables = "GOFLAGS GOCACHEPROG GOCACHE GOMODCACHE GOPATH GOWORK GOPROXY GONOSUMDB " +
	"GONOSUMCHECK GOPRIVATE GOINSECURE GOSUMDB"

// sharedBoxRefusedMarker opens the line a shared box's gate prints when it refuses to run the tests at all, for a
// toolchain that isn't the pinned one or a module cache that doesn't match go.sum. The integrate job reads it as a
// refusal of the landing in the box's own words, never as a box that gave no verdict.
const sharedBoxRefusedMarker = "steward-gate: refused "

// macBoxGoroot is where Machines installs the Go toolchain on our Macs, root-owned, outside loom's home, and
// macBoxToolchainDigest is sharedBoxGate's digest of it: the Go CHANGELOG.md's `Built with` line names, darwin/arm64
// as go.dev ships it, at a path of its own per version. Kirk's rule is the newest Go always, so `steward go-bump` moves
// both, with every other pin that names the Go, once go.dev lists a newer stable one, digesting as this gate does the
// tarball whose sha256 matches go.dev's listing (#c5e2s7p). A path per version lets one change move the path and the
// digest together while main's own judge still reads the old one. A Mac on another Go refuses until this moves.
// macBoxPlatform is the platform that toolchain builds for, which the digest vouches for, so the two move together: it
// is the platform the gate's tests and its -race run compile under, which the race guard reads test files by
// (raceGateContext, #f3m0x6j).
const (
	macBoxGoroot          = "/opt/loom-tools/go1.27.5"
	macBoxToolchainDigest = "b5713f3d527308e4ddcad5c10de5494c20e2bb48bed9ef3e63b495e6e2a870da"
	macBoxPlatform        = "darwin/arm64"
)

// macBoxNode is where Machines installs node on our Macs, beside the toolchain, and macBoxNodeDigest is the
// sha256 of its bin/node: node v24.19.0 darwin-arm64 as nodejs.org ships it (node-v24.19.0-darwin-arm64.tar.gz, sha256
// 3f1cf157..., matching its SHASUMS256.txt), read on Sun2 and on Marin (#rr818c8, Nov 16). macOS's /sbin/sha256sum
// prints the digests Linux's does, so sharedBoxGate reads both the same way.
const (
	macBoxNode       = "/opt/loom-tools/node-v24.19.0"
	macBoxNodeDigest = "27db838bb204ef7c21df2931f5656e4c8fb32e6e947f363a402b49714d32b5b1"
)

// boxWorkUnmovedMarker opens the line a box's run prints of a test work directory it couldn't move into testWork, its
// path after it: the job then names nothing that test read, and the verdict is the tests' as ever.
const boxWorkUnmovedMarker = "steward-gate: work unmoved "

// sharedBoxTestTimeout is how long one package's tests may run on a shared box, past go test's default of 10 minutes:
// there every package builds and runs on an empty cache beside every other, and internal/go_language alone took 484s on
// an idle Sun2, so in the whole run it crossed 600s and failed a landing that changed none of it (#er5mbvc, Nov 16).
// It also ends a test binary that hangs. It bounds each package's binary alone, never the whole stage.
const sharedBoxTestTimeout = "30m"

// sharedBoxSystemPath is the system's own directories on the tests' path, after the pinned toolchain and node: the
// sbin directories too, since macOS keeps tools a test runs there, sha256sum in /sbin and lsof in /usr/sbin, and
// without them three tests skipped on every gate Mac and ran nowhere (#5r0vrte, Nov 16). Nothing there is the
// account's to change, so it trusts nothing the box kept any more than /usr/bin does.
const sharedBoxSystemPath = "/usr/bin:/bin:/usr/sbin:/sbin"

// sharedBoxPathLine is sharedBoxGate's line setting the tests' path: the pinned toolchain's bin, node's and the
// system's own directories, every one of them always, so the path is the one constant a proof's row names too (Loom's
// ruling on #39ywbwp) and go keys the tests that read it alike on both. The integrate job alone puts the real git's
// directory first on it (withIntegrateJobGit), so its tests never run macOS's /usr/bin/git, whose xcrun can't write its
// cache there.
const sharedBoxPathLine = `export PATH="$goroot/bin:$node/bin:` + sharedBoxSystemPath + `"`

// sharedBoxPinnedGo is the line, just after a script's path line (sharedBoxPathLine, performancePathLine), that makes
// every go the script runs itself the pinned toolchain's at goroot, named by its full path, never looked up on the
// path: the integrate job puts its git's directory first on that path (withIntegrateJobGit), and on a Linux box that
// directory can hold the system's own go too, as /usr/bin does on ubuntu 26.04, whose older go then refused `go mod
// download` (#hpnn1c7). The path keeps its order, since a proof's row names it. The function is never exported, so
// no test's environment holds it, and a test that starts go finds the pinned one anyway: go test puts `$GOROOT/bin`
// first on the path of what it starts (Go 1.19's release notes, go.dev/doc/go1.19).
const sharedBoxPinnedGo = `go() { "$goroot/bin/go" "$@"; }`

// sharedBoxSystemPathAfter is sharedBoxGate's first line: the system's own directories put last on the path the gate
// was handed, so the digests of the toolchain and of node, which run before sharedBoxPathLine, find sha256sum, find,
// sort and the rest on a path that leaves them out. An integrate job in Shackler's sandbox is handed a path without
// /sbin, where macOS keeps sha256sum, and under set -e a check that can't find it ends the script with no refusal said
// (#5wj23dd). The path line that follows names its own directories whole, so nothing after it reads this one.
const sharedBoxSystemPathAfter = `export PATH="$PATH:` + sharedBoxSystemPath + `"`

// sharedBoxToolchainCheck refuses, through the refuse its script defines first, a Go toolchain at goroot that isn't the
// one digest pins: none there, one holding a link, or one whose files digest to another. It runs before anything of the
// toolchain does, in the gate (sharedBoxGate) and in the landing's measurement on Shackler (performance.go), which
// builds the binary it times with it. The first link is found by find alone, never through a pipe to head, which
// under pipefail ended the script with find's broken pipe before the refusal was said (#zhkwys7).
const sharedBoxToolchainCheck = `[ -x "$goroot/bin/go" ] || refuse "there is no go at $goroot"
link=$(find -P "$goroot" -type l -print -quit)
[ -z "$link" ] || refuse "the Go toolchain at $goroot holds a link, $link, which its digest can't vouch for"
found=$(cd "$goroot" && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum | sha256sum | cut -d' ' -f1)
[ "$found" = "$digest" ] || refuse "the Go toolchain at $goroot digests to $found, not the pinned $digest"
`

// boxDroppedMarker opens the line a box's run prints of the variables it took out of the tests' environment
// (sharedBoxRunnerVariablesBlock), their names after it.
const boxDroppedMarker = "steward-gate: dropped "

// swiftEngineSharedVariable and swiftEngineLayerVariable are the Swift engine's shared folder and the job's layer, as
// the runner names them for dispatch (TestTheTestsStartWithTheNamedVariablesAlone holds them to dispatch's).
const (
	swiftEngineSharedVariable = "LOOM_CACHE_SWIFT_SHARED"
	swiftEngineLayerVariable  = "LOOM_CACHE_SWIFT_LAYER"
)

// sharedBoxTestsRunnerVariables are the runner's variables a test reads, which its environment keeps: the Swift
// engine's shared folder and layer, read by the release's dispatch when a test resolves cohere-swift
// (internal/release/dispatch's SwiftEngineSharedVariable and SwiftEngineLayerVariable, which
// TestTheTestsStartWithTheNamedVariablesAlone holds these to).
const sharedBoxTestsRunnerVariables = swiftEngineSharedVariable + " " + swiftEngineLayerVariable

// sharedBoxTestsVariables are the variables the tests start with, each named once, the script's and the library's
// alike (sharedBoxRunnerVariablesBlock, testsPlanEnvironment). Every other variable the script was handed stays out of
// the tests' environment, so a variable a runner adds reaches no test until it is named here. A variable that moves
// every job has rerun every package whose tests start processes, though no test read it: the Go cache's size and the
// job's commit (#d49qcjg) and the measure's baseline (#a4amf0j) each did, by a key not yet named (#eamnw9x).
const sharedBoxTestsVariables = "GOROOT" + // the pinned toolchain the script names
	" GOTOOLCHAIN" + // local, so go never fetches another toolchain
	" GOENV" + // off, so no account's go env file is read
	" GOFLAGS" + // the tests' build flags (own_go_cache.TestsGoFlags), a core budget's -p among them
	" GOMODCACHE" + // the module set the box installed for an integrate job
	" GOPROXY" + // off beside that set
	" GOSUMDB" + // off beside that set
	" GOMAXPROCS" + // each test binary's threads under a core budget
	" GOCACHE" + // the tests' Go cache (sharedBoxCacheBlock)
	" GOCACHEPROG" + // the runner's program serving that cache, when it declares one
	" " + own_go_cache.TestsGoCacheVariable + // the tests' share of that cache
	" PATH" + // the tests' path (sharedBoxPathLine)
	" PWD" + // the tree the tests run in
	" TMPDIR" + // the tests' temporary directory
	" HOME" + // the account's home, which the tests and the tools they start read
	" USER" + // the account's name, which tools a test starts read
	" LOGNAME" + // the account's name as login programs set it
	" " + homeVariable + // the pool home steward hands its tests
	" " + release.SwiftResolvedVariable + // the box's installed set of Swift packages
	" " + needs.SwiftToolchainVariable + // the Swift toolchain steward hands its tests
	" " + sharedBoxTestsRunnerVariables // the runner's two a test reads

// testsKeptVariable names more variables for the tests' environment to keep, space-separated, beside
// sharedBoxTestsVariables. It is a test's alone: a fixture that starts the script names its own environment's
// variables in it, so its stand-ins read what it handed them. No runner sets it, and the script refuses it in a job
// of Loom's (runnerKindFolderVariable).
const testsKeptVariable = "COHERE_DEV_TESTS_KEPT"

// runnerKindFolderVariable is the folder of its kind Loom's runner sets in every job's environment, and no test sets:
// the script and the library refuse to start the tests when it is set beside testsKeptVariable, so a fixture's escape
// can never widen a real job's tests.
const runnerKindFolderVariable = "LOOM_KIND_FOLDER"

// sharedBoxRunnerVariablesBlock takes every variable but those sharedBoxTestsVariables and testsKeptVariable name out
// of the environment the tests start in, and says which it took, refusing first when testsKeptVariable is set in a
// job of Loom's (runnerKindFolderVariable). Each is taken out of the environment and kept as the script's own
// variable, never unset, so the script still reads what it was handed after this, the core budget and the box's
// beside among them (boxCoreBudgetVariable, boxBesideVariable), and a variable bash holds read-only, which unset
// refuses under set -e, is taken out as any other. The script's own Go settings, exported before this, are named, and
// the gates it exports after it (macBoxTestsGatesLine) reach the tests as it exports them.
const sharedBoxRunnerVariablesBlock = `if [ -n "${` + testsKeptVariable + `+set}" ] &&
  [ -n "${` + runnerKindFolderVariable + `+set}" ]; then
  refuse "` + testsKeptVariable + ` keeps variables for a test's own fixture, and ` + runnerKindFolderVariable +
	` says this is a job of Loom's runner, whose tests start with the named variables alone"
fi
dropped=""
for name in $(compgen -e | LC_ALL=C sort); do
  case " ` + sharedBoxTestsVariables + ` ${` + testsKeptVariable + `:-} " in *" $name "*) continue ;; esac
  export -n "$name"; dropped="$dropped $name"
done
[ -z "$dropped" ] || echo "` + boxDroppedMarker + `${dropped# }"
`

// boxStoppedMarker opens the line an integrate job's stage prints for each job it stopped at the first red rather than
// print (#1j7qd09): the job's name, then the package whose red stopped it. Its packages read as not run.
const boxStoppedMarker = "steward-gate: stopped "

// boxCpuMarker opens the line the tests' stage prints of a test part's own CPU, just before its step line (#ca09g8n):
// the part's name as its step names it, its wall in whole seconds, then the user and the system seconds of every
// process it waited for, each to the tenth, `sharded:<package> 181 2010.3 140.2`. The step line stays as Loom reads
// it, and the integrate job's account says how many of the box's cores the parts kept busy (partsCpuLines), which says
// whether running more of them at once could pay. A part stopped before it started, or whose end said no CPU, prints
// none.
const boxCpuMarker = "steward-gate: cpu "

// boxCpuSeconds is the stage's function that reads one of the times builtin's figures, minutes and seconds to the
// thousandth, `2m3.500s`, as seconds to the tenth, rounded, `123.5`, and fails, saying nothing, on any other shape.
// Bash prints its locale's decimal point there, so a comma reads as a point; each number is read in base 10, since a
// figure like `08` would otherwise read as a bad octal number. It runs on bash 3.2, a gate Mac's, with no tool.
const boxCpuSeconds = `cpuSeconds() {
  case "$1" in *m*[.,][0-9][0-9][0-9]s) ;; *) return 1 ;; esac
  local figure="${1%s}" minutes seconds thousandths tenths number
  minutes="${figure%%m*}"; seconds="${figure#*m}"
  thousandths="${seconds#*[.,]}"; seconds="${seconds%%[.,]*}"
  for number in "$minutes" "$seconds" "$thousandths"; do
    case "$number" in "" | *[!0-9]*) return 1 ;; esac
  done
  tenths=$(( ((10#$minutes * 60 + 10#$seconds) * 1000 + 10#$thousandths + 50) / 100 ))
  echo "$((tenths / 10)).$((tenths % 10))"
}
`

// boxScriptEndedMarker opens the line the tests' run prints last, from its exit trap, once everything else it does
// has ended: `date +%s`, the moment it ended in whole seconds of this machine's wall clock. The integrate job cuts it
// from the output before any reader sees it (cutScriptEnd) and says how long after it the script's run returned, which
// is what a child left holding the output costs (#8p2wqhg). The builds that run the same script end before the tests'
// stage begins, so they never print it.
const boxScriptEndedMarker = "steward-gate: script ended "

// boxSeriesMarker opens the line a box's run prints when it runs its test jobs one after another rather than beside
// each other (#df7s7ej), the reason after it.
const boxSeriesMarker = "steward-gate: series "

// boxBesideVariable, set to on, runs a gate box's test jobs beside each other, unless she holds a core budget. Unset,
// they run one after another, as they did before #df7s7ej: on Shackler the jobs at once took 24m19s and 24m17s against
// 22m52s in series, since she was CPU-bound with 51 and 59 packages rerunning, and the load turned timing tests red
// (J-bacpn4p and #62's run, Nov 28). system_cohere ruled series until the rerun set is small, then beside tried again
// with numbers. An integrate job's own forecast of its rerun set decides there instead (testsForecast, #ca09g8n).
const boxBesideVariable = "COHERE_DEV_GATE_BESIDE"

// boxCoreBudgetVariable carries a box's core budget to her script, unset for a box with none.
const boxCoreBudgetVariable = "COHERE_DEV_GATE_CORES"

// boxCoreBudgetThreads is how many threads each test binary runs on under a core budget, its `GOMAXPROCS`, and so what
// the budget is divided by for how many binaries run at once, go test's -p: the script's budget block reads it, and so
// does the library's test plan (testsCoreBudget).
const boxCoreBudgetThreads = "2"

// boxBudgetMarker opens the line a gate box's run prints when it kept to a core budget, the budget after it.
const boxBudgetMarker = "steward-gate: budget "

// boxModulesMarker opens the line a shared box's run prints of where its modules come from: the set the box installed
// for the job, read offline, or Go's default cache, filled from the proxy. It is for the run's own account, and
// readTestJson passes over it as it does any line it doesn't read.
const boxModulesMarker = "steward-gate: modules "

// boxEnvironmentMarker opens each line an integrate job's run prints of the environment its tests start with: a
// variable's name, then its value for a variable naming a path (boxEnvironmentPaths), or the first 12 hex of its
// value's sha256 for any other, so no secret reaches a log. go test's cache keys a test on the value of each variable
// it reads, and two jobs' lines name one whose value moved between them (#ntrewm3), which no setting of `GODEBUG` can
// show without moving every test's key, since go test keys every test on `GODEBUG` too.
const boxEnvironmentMarker = "steward-gate: environment "

// boxBuiltMarker opens the line the integrate job's build (macBoxBuildOnlyLine) prints once it has compiled what the
// tests will run: how many packages its listing compiled, how many were up to date in the Go cache and how many test
// mains it compiled, for the plain packages, then the same of the -race build or `-race none`. Or, on a Go cache the
// run removes when it ends, that it compiled nothing, since the tests' run would compile it all again.
const boxBuiltMarker = "steward-gate: built "

// boxBuiltCached is the reason go list gives a command it found compiled in the Go cache, which it calls stale since
// no binary of it is installed: the build counts such a package up to date, as it is.
const boxBuiltCached = "not installed but available in build cache"

// wholeTreeTestLine is the go test of the due whole tree readers (macBoxWholeTreeLine), each one's binary run through
// the integrate job's wrapper (wholeTreeWrapper), which every reader's key holds as how it runs (wholeTreeRunner).
const wholeTreeTestLine = `go test $countFlag -timeout ` + sharedBoxTestTimeout +
	` -json -exec "$wholeTreeExec" $wholeTreeDue`

// wholeTreeRaceTestLine is the go test of one due whole tree reader's -race run (wholeTreeRaceDue), a job of its own
// per race token, whose binary runs through the integrate job's -race wrapper (wholeTreeRaceWrapper). The token's run,
// empty for a plain token, selects its tests, and its directory is its package. Every reader's -race key holds the line
// with the run's pattern as how it runs (wholeTreeRaceRunner).
const wholeTreeRaceTestLine = `go test $countFlag -timeout ` + sharedBoxTestTimeout +
	` -json -race -exec "$wholeTreeRaceExec" -run "$run" "${race%%` + raceRunSeparator + `*}"`

// wholeTreeGoFound finds, in a build of the whole tree readers, the one go that builds every reader and that a reader
// which starts go runs (#a7n5308): the go the script runs, asked for its own root, whose bin's go must be that very
// file, compared by sha256, or the build refuses. So the bin a reader's `PATH` names alone (wholeTreeWrapper) holds the
// go that built its binary, and no other go can be found first. The go the script runs is the pinned toolchain's where
// the script names it by a function (sharedBoxPinnedGo), which `command -v` answers as the bare name go, and else the
// one the `PATH` names first.
const wholeTreeGoFound = `  wholeTreeGo=$(command -v go) || refuse "no go on the build's PATH"
  [ "$wholeTreeGo" != go ] || wholeTreeGo="$goroot/bin/go"
  wholeTreeRoot=$("$wholeTreeGo" env GOROOT) || refuse "go env GOROOT failed for $wholeTreeGo"
  [ "$(sha256sum < "$wholeTreeGo" | cut -c1-64)" = "$(sha256sum < "$wholeTreeRoot/bin/go" | cut -c1-64)" ] ||
    refuse "the go that builds the whole tree readers, $wholeTreeGo, isn't its root's own $wholeTreeRoot/bin/go"`

// wholeTreeGoBlock says, in a build of the whole tree readers, the go the readers' tests start and the environment they
// read, as this build has them, which their run will (wholeTreeGo): the root wholeTreeGoFound found, and when that is
// the pinned toolchain's root the digest the script checked it against before anything ran
// (sharedBoxToolchainCheck), which a key holds in place of its path (goRootDigest); that go's caches and settings,
// the `CGO_ENABLED` it answers under this whole `PATH`, which a reader's go child is held at, and each `GO` and `CGO_`
// variable and each name the build was asked of (wholeTreeVariables), each value in base64.
const wholeTreeGoBlock = `  echo "` + boxWholeTreeGoMarker + `root $wholeTreeRoot"
  if [ "$wholeTreeRoot" = "${goroot:-}" ] && [ -n "${digest:-}" ]; then
    echo "` + boxWholeTreeGoMarker + `toolchain $digest"
  fi
  echo "` + boxWholeTreeGoMarker + `modules $("$wholeTreeGo" env GOMODCACHE)"
  echo "` + boxWholeTreeGoMarker + `cache $("$wholeTreeGo" env GOCACHE)"
  echo "` + boxWholeTreeGoMarker + `cgo $("$wholeTreeGo" env CGO_ENABLED)"
  echo "` + boxWholeTreeGoMarker + `environment $("$wholeTreeGo" env -json | base64 | tr -d '\n')"
  for name in $(env | grep -E '^(GO|CGO_)[A-Za-z0-9_]*=' | cut -d= -f1) ${wholeTreeVariables:-}; do
    echo "` + boxWholeTreeGoMarker + `variable $name $(printenv "$name" | base64 | tr -d '\n')"
  done`

// wholeTreeGitBlock says, in a build of the whole tree readers, the git a reader that starts git runs (#tbhxvrw): the
// one the build's `PATH` finds, which is the run's, its version and the host's system, and on darwin the developer
// directory and the real git xcrun finds with its version, which stands for macOS's /usr/bin stand-in
// (boxWholeTreeGitMarker). A `PATH` with no git says no path, which keys no reader that starts one and leaves the
// others as they are.
const wholeTreeGitBlock = `  if wholeTreeGit=$(command -v git); then
    echo "` + boxWholeTreeGitMarker + `path $wholeTreeGit"
    echo "` + boxWholeTreeGitMarker + `version $("$wholeTreeGit" --version)"
  fi
  wholeTreeSystem=$("$wholeTreeGo" env GOHOSTOS) || wholeTreeSystem=""
  echo "` + boxWholeTreeGitMarker + `system $wholeTreeSystem"
  if [ "$wholeTreeSystem" = darwin ]; then
    echo "` + boxWholeTreeGitMarker + `developer $(xcode-select -p)"
    if wholeTreeGitFound=$(xcrun --find git); then
      echo "` + boxWholeTreeGitMarker + `xcrun $wholeTreeGitFound"
      echo "` + boxWholeTreeGitMarker + `xcrun-version $("$wholeTreeGitFound" --version)"
    fi
  fi`

// wholeTreeCcBlock says, in a build of the whole tree readers, the cc a reader's go child runs to build its cgo
// fixtures (#tbhxvrw): the name `go env CC` answers, where this `PATH` finds it, or on darwin the real cc
// `xcrun --find` names, never /usr/bin's stand-in, the host's system, and on darwin the developer directory, the SDK's
// path, version and build number, which an SDK-only update moves while cc stays the same file, and the linker cc runs
// (boxWholeTreeCcMarker). A CC not found says no path, which keys no reader that starts cc.
const wholeTreeCcBlock = `  wholeTreeCc=$("$wholeTreeGo" env CC) || wholeTreeCc=""
  wholeTreeSystem=$("$wholeTreeGo" env GOHOSTOS) || wholeTreeSystem=""
  echo "` + boxWholeTreeCcMarker + `name $wholeTreeCc"
  echo "` + boxWholeTreeCcMarker + `system $wholeTreeSystem"
  if [ "$wholeTreeSystem" = darwin ]; then
    if [ -n "$wholeTreeCc" ] && wholeTreeCcFound=$(xcrun --find "$wholeTreeCc"); then
      echo "` + boxWholeTreeCcMarker + `path $wholeTreeCcFound"
    fi
    echo "` + boxWholeTreeCcMarker + `developer $(xcode-select -p)"
    echo "` + boxWholeTreeCcMarker + `sdk-path $(xcrun --show-sdk-path)"
    echo "` + boxWholeTreeCcMarker + `sdk-version $(xcrun --show-sdk-version)"
    echo "` + boxWholeTreeCcMarker + `sdk-build $(xcrun --show-sdk-build-version)"
    echo "` + boxWholeTreeCcMarker + `linker $(xcrun --find ld)"
    echo "` + boxWholeTreeCcMarker + `dsymutil $(xcrun --find dsymutil)"
    echo "` + boxWholeTreeCcMarker + `strip $(xcrun --find strip)"
  elif [ -n "$wholeTreeCc" ] && wholeTreeCcFound=$(command -v "$wholeTreeCc"); then
    echo "` + boxWholeTreeCcMarker + `path $wholeTreeCcFound"
  fi`

// boxWholeTreeHostMarker opens the line a build of the whole tree readers says of the machine it ran on: `os` followed
// by its operating system's build, `sw_vers -buildVersion` on darwin and `uname -sr` elsewhere, which every keyed
// reader's key holds (wholeTreeKey).
const boxWholeTreeHostMarker = "steward-gate: whole tree host "

// wholeTreeHostBlock says, in a build of the whole tree readers, the operating system's build it ran on
// (boxWholeTreeHostMarker).
const wholeTreeHostBlock = `  echo "` + boxWholeTreeHostMarker + `os $(sw_vers -buildVersion 2>/dev/null || uname -sr)"`

// boxWholeTreeBinaryMarker opens each line of a build of the whole tree readers (macBoxWholeTreeLine): a reader's
// import path, the sha256 of the test binary built for it, and that binary's path.
const boxWholeTreeBinaryMarker = "steward-gate: whole tree binary "

// boxWholeTreeRaceBinaryMarker opens each line of a build of the whole tree readers for the -race binary built beside a
// reader's plain one, said as boxWholeTreeBinaryMarker says its own: an import path, the sha256 and the path.
const boxWholeTreeRaceBinaryMarker = "steward-gate: whole tree race binary "

// boxEnvironmentPaths are the variables boxEnvironmentMarker's lines say the value of: paths, which hold no secret and
// move when a job's tree is copied elsewhere, the tests' kept Go cache among them (macBoxTemporaryBlock).
const boxEnvironmentPaths = "PATH|HOME|TMPDIR|PWD|GOROOT|GOFLAGS|GOCACHE|GOMODCACHE|" +
	own_go_cache.TestsGoCacheVariable

// sharedBoxGate is the gate's run inside a tree checked out at the commit being landed, on a shared box. It takes
// goroot, digest, node, nodeDigest, races (racePatterns' tokens, comma-separated), integrateJob (integrateJobLine,
// which says whether sharedBoxCacheBlock reads the runner's Go cache) and besideAsked (macBoxBesideLine) as variables,
// and the packages to test as its arguments: the module's patterns, or import paths, which a gate Mac is handed. It
// prints boxMarker before the tests, boxRaceMarker before the -race run once the module passes, and
// sharedBoxRefusedMarker, ending the run, when it won't trust the box. When packages of boxShardTable are among its
// arguments, the plain go test runs the rest, and each of them runs in shards of its own (sharedBoxShards), the run
// failing once all have when any failed. The -race run is one go test of the plain tokens, then one of each token's
// package with its run, every one through the same filter so the run after the marker reads as one stream, and a
// failure of any is the run's, after the rest have run. With buildOnly set (macBoxBuildOnlyLine) it compiles what those
// runs would test, prints boxBuiltMarker, and ends before any test. With wholeTreeOnly set (macBoxWholeTreeOnlyLine)
// it runs the due whole tree readers' jobs alone, after the same checks, and none of the module's.
const sharedBoxGate = sharedBoxSystemPathAfter + `
refuse() { echo "` + sharedBoxRefusedMarker + `$*"; exit 1; }
# step says how many seconds the step it names took, from the end of the one before it (#bc8nf0r).
stepStarted=$(date +%s)
step() { stepEnded=$(date +%s); echo "` + boxStepMarker + `$1 $((stepEnded - stepStarted))"; stepStarted=$stepEnded; }
` + sharedBoxToolchainCheck + `# node is on the tests' path on every box, so a box without it refuses
# rather than run the tests on a shorter path, which keys every test that reads the path apart from a proof's.
[ -f "$node/bin/node" ] ||
  refuse "no node is at $node/bin/node, and the tests' path names its directory on every box"
nodeFound=$(sha256sum "$node/bin/node" | cut -d' ' -f1)
[ "$nodeFound" = "$nodeDigest" ] ||
  refuse "the node at $node/bin/node digests to $nodeFound, not the pinned $nodeDigest"
# The module set the box installed for an integrate job, the one run whose integrateJob is set, kept before the
# account's Go settings go. Anywhere else a GOMODCACHE is the account's own, never read.
installedModules=""
[ -z "${integrateJob:-}" ] || installedModules="${GOMODCACHE:-}"
# The Go cache the runner declared for an integrate job, its layer and its program, both or neither, or the one
# folder it shares across every job, GOCACHE with no program and the same path in the runner's own name for it,
# kept before the account's Go settings go (sharedBoxCacheBlock). Anywhere else they are never read.
# The shared folder may be served through the runner's verdict-cache program (runnerVerdictCacheProgram), its --owned
# folder the same path, which then stays in force over the folder.
runnerCache=""; runnerCacheProgram=""; runnerSharedCache=""; runnerSharedCacheProgram=""
verdictCacheForm='` + runnerVerdictCacheForm + `'
if [ -n "${integrateJob:-}" ] && [ -n "${GOCACHE:-}" ] && [ "${` + runnerSharedCacheVariable + `:-}" = "$GOCACHE" ] &&
  [[ "${GOCACHEPROG:-}" =~ $verdictCacheForm ]] && [ "${BASH_REMATCH[2]}" = "$GOCACHE" ]; then
  runnerSharedCache="$GOCACHE"; runnerSharedCacheProgram="$GOCACHEPROG"
elif [ -n "${integrateJob:-}" ] && [ -n "${GOCACHEPROG:-}" ] && [ -n "${GOCACHE:-}" ]; then
  runnerCache="$GOCACHE"; runnerCacheProgram="$GOCACHEPROG"
elif [ -n "${integrateJob:-}" ] && [ -z "${GOCACHEPROG:-}" ] && [ -n "${GOCACHE:-}" ] &&
  [ "${` + runnerSharedCacheVariable + `:-}" = "$GOCACHE" ]; then
  runnerSharedCache="$GOCACHE"
fi
unset ` + sharedBoxUnsetGoVariables + `
` + sharedBoxPathLine + `
` + sharedBoxPinnedGo + `
export GOROOT="$goroot" GOTOOLCHAIN=local GOENV=off GOFLAGS="` + own_go_cache.TestsGoFlags + `"
# An integrate job has no network, so the set the box installed is read with the proxy and the checksum database off,
# go.sum holding what it names and go mod verify below what the box installed. With none installed, the modules come
# from the proxy into Go's default cache.
if [ -n "$installedModules" ]; then
  export GOMODCACHE="$installedModules" GOPROXY=off GOSUMDB=off
  echo "` + boxModulesMarker + `the box's installed modules at $installedModules, offline"
else
  echo "` + boxModulesMarker + `Go's default cache, from the proxy"
fi
# A box that shares herself with other work gives the gate a budget of cores (boxCoreBudgetVariable): two threads a test
# binary, and half the budget's binaries at once, so the gate's Go work holds that many threads. macOS caps no job's
# cores, so it is a budget, kept by Go's own settings, and the run says it held one.
if [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then
  budgetPackages=$(( ` + boxCoreBudgetVariable + ` / ` + boxCoreBudgetThreads + ` ))
  [ "$budgetPackages" -ge 1 ] || refuse "a core budget of ${` + boxCoreBudgetVariable + `} holds no test binary"
  # -p=N as one word: go splits GOFLAGS on spaces, so "-p 5" reached it as -p and a stray 5, and refused every run.
  export GOMAXPROCS=` + boxCoreBudgetThreads + ` GOFLAGS="$GOFLAGS -p=$budgetPackages"
  echo "` + boxBudgetMarker + `${` + boxCoreBudgetVariable + `} cores, go test -p $budgetPackages on ` +
	boxCoreBudgetThreads + ` threads each"
fi
` + sharedBoxCacheBlock + `# The shards' outputs and the run's own temporary directory, when the script before this
# made one, go with the cache, and a kept cache stays. An integrate job's temporary directory stays for the job, which
# sets it aside once it has read the tests and removes it beside its checks, off the Tests step (setAsideLeftovers).
# Once the test jobs have ended (partsEnded), what follows them, moving the work directories, printing each job and
# this removal, is said as the step after-parts, and the tests' stage, once begun (besideStarted), says last when the
# script ended (boxScriptEndedMarker), so the integrate job can time what passes between that and its run's return.
leaving() {
  [ -n "${keepCache:-}" ] || rm -rf "$gocache"
  [ -z "${shards:-}" ] || rm -rf "$shards"
  [ -z "${beside:-}" ] || rm -rf "$beside"
  [ -z "${gatetemp:-}" ] || [ -n "${integrateJob:-}" ] || { chmod -R u+w "$gatetemp" 2>/dev/null; rm -rf "$gatetemp"; }
  [ -z "${partsEnded:-}" ] || { stepStarted=$partsEnded; step after-parts; }
  [ -z "${besideStarted:-}" ] || echo "` + boxScriptEndedMarker + `$(date +%s)"
}
trap leaving EXIT
export GOCACHE="$gocache"
echo "` + boxMarker + `$(git rev-parse HEAD) on $(go env GOOS)/$(go env GOARCH)"
step toolchain
downloaded=$(go mod download 2>&1) || refuse "go mod download failed: $(echo "$downloaded" | tail -n 1)"
verified=$(go mod verify 2>&1) || refuse "go mod verify failed: $(echo "$verified" | tail -n 1)"
step modules
` + sharedBoxRunnerVariablesBlock + `# In an integrate job each go test keeps its work directory, its test logs
# among it, which the script moves into testWork (macBoxTestWorkLine) once the tests end, for the job to read what each
# test that ran opened. -work names no input of a test's key, so it moves none. Go makes its work directory under
# TMPDIR, the tests' own temporary directory, never under a GOTMPDIR the script sets: go hands its own environment to
# every test binary, and Go's testing.T.TempDir makes its directory under GOTMPDIR when it is set, so a test that moves
# TMPDIR to steer its own temporary directories no longer could (#132, J-ntn32ae, internal/go_language's user cache
# test). The work directories there before the tests are named, so only the ones the tests made are moved.
workBefore=""
if [ -n "${testWork:-}" ]; then
  [ -n "${TMPDIR:-}" ] || refuse "an integrate job's tests keep their work directories under TMPDIR, and it is unset"
  unset GOTMPDIR
  countFlag="$countFlag -work"
  for work in "$TMPDIR"/go-build*; do [ ! -d "$work" ] || workBefore="$workBefore ${work##*/}"; done
fi
# In an integrate job, the environment the tests start with, a line a variable
# (boxEnvironmentMarker).
if [ -n "${integrateJob:-}" ]; then
  for name in $(compgen -e | LC_ALL=C sort); do
    case "$name" in
      ` + boxEnvironmentPaths + `) said="${!name}" ;;
      *) said="sha256 $(printf '%s' "${!name}" | sha256sum | cut -c1-12)" ;;
    esac
    echo "` + boxEnvironmentMarker + `$name $said"
  done
fi
# The integrate job's build (macBoxBuildOnlyLine), here, with the environment every go test below starts in set whole,
# compiles what the tests will run into their Go cache and tests nothing (#kyrtfvq): go list -export -deps -test of
# the packages the plain run and its shards are handed, then under -race of each race token's package, its run cut
# off. Never go test -c: go caches no test binary's link, so the tests would link everything a second time. Each
# package go lists is counted compiled, up to date, or a test main, which go compiles anew every run. On a Go cache
# this run removes when it ends, nothing is compiled, since the tests' own run would compile it all again.
if [ -n "${buildOnly:-}" ]; then
  if [ -z "$keepCache" ]; then
    echo "` + boxBuiltMarker + `nothing, since this run's Go cache goes when it ends and the tests would compile it" \
      "all again"
    exit 0
  fi
  listed='{{.Stale}} {{if eq .StaleReason "` + boxBuiltCached + `"}}cached{{else}}built{{end}} {{.ImportPath}}'
  # counted reads go list's lines, each the package's staleness, whether go found it in the cache, and its import path,
  # and says how many it compiled, how many were up to date and how many test mains it compiled. A test variant's path
  # holds a space, and a test main's, which has none, ends in .test.
  counted() {
    compiled=0; current=0; mains=0
    while read -r stale how importPath; do
      [ -n "$stale" ] || continue
      if [ "$stale" = false ] || [ "$how" = cached ]; then current=$((current + 1)); continue; fi
      case "$importPath" in
      *" "*) compiled=$((compiled + 1)) ;;
      *.test) mains=$((mains + 1)) ;;
      *) compiled=$((compiled + 1)) ;;
      esac
    done < <(printf '%s\n' "$1")
    echo "$compiled compiled, $current up to date, $mains test mains"
  }
  # Go's own words of a package that doesn't compile reach the output on their own, before the refusal.
  plainBuilt=$(go list -export -deps -test -f "$listed" "$@") ||
    refuse "the build's go list -export -deps -test failed, in go's words before this"
  builtSaid=$(counted "$plainBuilt")
  raceSaid="-race none"
  if [ -n "$races" ]; then
    IFS=, read -r -a raceTokens < <(printf '%s\n' "$races")
    racePackages=()
    for race in "${raceTokens[@]}"; do racePackages+=("${race%%` + raceRunSeparator + `*}"); done
    raceBuilt=$(go list -race -export -deps -test -f "$listed" "${racePackages[@]}") ||
      refuse "the build's go list -race -export -deps -test failed, in go's words before this"
    raceSaid="-race $(counted "$raceBuilt")"
  fi
  step build
  echo "` + boxBuiltMarker + `$builtSaid; $raceSaid"
  exit 0
fi
# A build of the whole tree readers alone (macBoxWholeTreeLine): each one's test binary built here, under the go, the
# flags and the environment its run will have, by go test -c, beside its sha256, which the line says, and then the
# script ends, testing nothing. The integrate job keys each reader by that binary, which holds every input of its
# build, an embedded file and a module version go.work picks among them, and its wrapper runs that one file.
if [ -n "${wholeTreeBuild:-}" ]; then
` + wholeTreeGoFound + `
  for package in "$@"; do
    directory=$("$wholeTreeGo" list -f '{{.Dir}}' "$package") || refuse "go list found no whole tree reader $package"
    binary="$wholeTreeBuild/$(printf '%s' "$directory" | sha256sum | cut -c1-16).test"
    "$wholeTreeGo" test -c -o "$binary" "$package" || refuse "the whole tree reader $package didn't build"
    sum=$(sha256sum "$binary" | cut -c1-64)
    printf '%s\n' "$sum" > "$binary.sum"
    echo "` + boxWholeTreeBinaryMarker + `$package $sum $binary"
  done
  # The -race binary of each package named, beside its plain one (wholeTreeRaceBuild), for a reader whose -race run is
  # keyed. Unquoted, so each is its own word: an import path, which holds no space or glob.
  for package in ${wholeTreeRaceBuild:-}; do
    directory=$("$wholeTreeGo" list -f '{{.Dir}}' "$package") || refuse "go list found no whole tree reader $package"
    binary="$wholeTreeBuild/$(printf '%s' "$directory" | sha256sum | cut -c1-16).race.test"
    "$wholeTreeGo" test -c -race -o "$binary" "$package" || refuse "the whole tree reader $package didn't build under -race"
    sum=$(sha256sum "$binary" | cut -c1-64)
    printf '%s\n' "$sum" > "$binary.sum"
    echo "` + boxWholeTreeRaceBinaryMarker + `$package $sum $binary"
  done
` + wholeTreeGoBlock + `
` + wholeTreeGitBlock + `
` + wholeTreeCcBlock + `
` + wholeTreeHostBlock + `
  exit 0
fi
# The packages of the shard table among the arguments run apart from the rest, each in shards (sharedBoxShards).
` + boxShardTableLine + `
# tabled says whether a package is a row of the shard table, its import path the row's first word.
#
# The script never uses a here-string or a here-document, only process substitution
# (TestTheGateScriptMakesNoTemporaryFileOfBashsOwn): the bash 3.2 a gate Mac runs makes a here-string's temporary file
# in /tmp, /var/tmp or else the current directory, never in TMPDIR, so in Shackler's sandbox, which denies /tmp, each
# one was made and removed in the copied tree's root, moving its time (#d49qcjg), and under the tests' read-only hold
# the script failed there (J-me06cyr).
tabled() {
  while read -r tablePath tableRest; do [ "$tablePath" != "$1" ] || return 0; done < <(printf '%s\n' "$shardTable")
  return 1
}
anyTabled=""; others=""
for package in "$@"; do
  if tabled "$package"; then anyTabled=1; else others="$others $package"; fi
done
# The tests, each sharded package's shards, the -race run and its narrowed runs each run beside the others, a background
# job apiece writing its JSON to a file of its own and its end, its failure and its seconds, to another, so the stage
# takes about as long as its longest job (#df7s7ej), once the box asks for it (boxBesideVariable), or in an integrate
# job once its forecast asks (besideAsked, macBoxBesideLine, #ca09g8n), which there is the one choice. Unasked, they run
# one after another. A box with a core budget runs them one after another even when asked: each job sizes its go to the
# whole budget, so several at once would hold several budgets' threads, and a budgeted box shares herself with other
# work (the Go Square's must on #df7s7ej). Each job's output is printed whole once all have ended: the module's run,
# each sharded package's in the table's order, then the race marker and the -race runs. A -race run beside a module run
# that failed is never printed, as it never ran then, so the verdict is what it was.
#
# What ran since the modules, the runner's variables, the environment's lines and sorting the packages from the shard
# table's, is said as its own step before any job starts, so it names no job's output (testParts).
step before-parts
beside=$(mktemp -d "${TMPDIR:-/tmp}/cohere-gate-beside.XXXXXX")
besideStarted=$(date +%s)
inTurns=""
besideAtOnce=""
if [ -n "${` + boxCoreBudgetVariable + `:-}" ]; then
  echo "` + boxSeriesMarker + `a core budget of ${` + boxCoreBudgetVariable + `} cores runs the test jobs" \
    "one after another"
elif [ "${besideAsked:-}" = on ]; then
  besideAtOnce=1
elif [ "${besideAsked:-}" = off ]; then
` + boxPartsTurnsChosen + `
elif [ "${` + boxBesideVariable + `:-}" = on ]; then
  besideAtOnce=1
else
  echo "` + boxSeriesMarker + `the test jobs run one after another, since ` + boxBesideVariable + ` is not on"
fi
# Set when parts run beside others at all, every one at once or a few in turn, so each step is marked and the stage's
# wall is said once.
partsBeside="$besideAtOnce$inTurns"
besideJobs=""; partNames=""
# besideJob keeps a job's pid, its name and the name its step is said by, and run one after another waits for it before
# the next starts, a red stopping every job after it (stoppedBefore). In turns it waits for nothing: each job waits for
# its own turn (stoppedBefore, boxPartsTurns).
besideJob() {
  besideJobs="$besideJobs $1:$2"; partNames="$partNames $2=${3:-$2}"
  if [ -z "$besideAtOnce$inTurns" ]; then
    wait "$1" || true
    [ -z "${integrateJob:-}" ] || ! redSeen || touch "$beside/stop"
  fi
}
# ended writes a job's end: whether it failed, its own seconds from when it started, and its own CPU, the user and the
# system seconds of every process the job waited for, each to the tenth (cpuSeconds, #ca09g8n). They are the second
# line of the times builtin, run in the job's own subshell, whose counts a fork starts at zero, so they are the job's
# go tests, their test binaries and their filters alone. times writes to a file and is read back by redirection, never
# through a command substitution, whose own subshell would count none of the job's children. An end whose CPU didn't
# read says none, and the job is printed as before.
` + boxCpuSeconds + `# endSaid writes $2, the end of the job $1, beside its name and
# moves it there whole: the shell empties a file before it writes it, so an end written in its place could be read empty
# by a stage looking for it, and a job that passed taken for one that failed. Its name is no other writer's, so what
# stops this one never stops another job's fallback from writing its end.
endSaid() { echo "$2" > "$beside/$1.said" && mv "$beside/$1.said" "$beside/$1.end"; }
ended() {
  local said cpuShell cpuUser cpuSystem
  said="$1 $(($(date +%s) - $2))"
  if times > "$beside/$3.times" && { read -r cpuShell && read -r cpuUser cpuSystem; } < "$beside/$3.times" &&
    cpuUser=$(cpuSeconds "$cpuUser") && cpuSystem=$(cpuSeconds "$cpuSystem"); then
    said="$said $cpuUser $cpuSystem"
  fi
  endSaid "$3" "$said"
}
# An integrate job's stage stops at the first red package (#1j7qd09, lever 3). besideFiltered passes a job's go test
# -json on, its start, run, pause and cont events left out, and writes the first package-level fail it passes, a fail
# naming no test, which a package that doesn't build says too, to the job's red file. redSeen says whether any job has
# written one. A sharded package's shards print only once all have ended, so a red in one stops nothing early.
besideFiltered() {
  awk -v red="$beside/red-$1" '
    /"Action":"(start|run|pause|cont)"/ { next }
    { print; fflush() }
    !seen && /"Action":"fail"/ && !/"Test":/ { print > red; close(red); seen = 1 }'
}
redSeen() { for red in "$beside"/red-*; do [ ! -s "$red" ] || return 0; done; return 1; }
# stoppedBefore is each job's first line: in turns it waits there for its turn, before its clock starts, and ends if the
# stage's folder goes. One after another or in turns, a job that would start after a red writes its end as stopped and
# starts nothing.
stoppedBefore() {
  if [ -n "$inTurns" ]; then
    while [ ! -e "$beside/turn-$1" ]; do [ -d "$beside" ] || exit 0; sleep 0.5; done
  fi
  [ -e "$beside/stop" ] || return 1; endSaid "$1" "stopped 0"
}
` + taggedMarkerFunction + `
# In the whole tree readers' run alone (macBoxWholeTreeOnlyLine) the module's run never starts, and is never printed.
if [ -z "${wholeTreeOnly:-}" ]; then
  (
    ! stoppedBefore tests || exit 0
    started=$(date +%s); failed=0
    # The gates of the whole tree readers that failed closed into Tests (macBoxTestsGatesLine), unquoted so each
    # setting is its own word: a variable's name and 1, which hold no space or glob.
    [ -z "${testsGates:-}" ] || export ${testsGates}
    # A failing go test is remembered rather than ending the job under set -e, so its end is always written.
    if [ -z "$anyTabled" ]; then
      go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json "$@" | besideFiltered tests || failed=1
    elif [ -n "$others" ]; then
      # Unquoted, so each package is its own argument: an import path, which holds no space or glob.
      go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json $others | besideFiltered tests || failed=1
    fi
    ended "$failed" "$started" tests
  ) > "$beside/tests" 2>&1 &
  besideJob "$!" tests
fi
# The whole tree readers an integrate job found due (macBoxWholeTreeLine), in a go test of their own whose binaries
# run through the job's wrapper, with no PATH, so a child a test starts fails rather than reading what no test log
# shows, and writing the test log go test writes only without -exec, which the job holds to each reader's key. A job of
# its own beside the module's run, never after it in that run's job, so a reader whose key missed costs its own seconds
# beside the others rather than adding them to the stage's (#24pasb6: load's 207 s ran after the module's on
# J-x4ca4ts). Unquoted, so each is its own argument, an import path holding no space or glob.
wholeTreeJob=""; wholeTreeRaceJob=""
if [ -n "${wholeTreeDue:-}" ]; then
  (
    ! stoppedBefore whole-tree || exit 0
    started=$(date +%s); failed=0
    ` + wholeTreeTestLine + ` | besideFiltered whole-tree || failed=1
    ended "$failed" "$started" whole-tree
  ) > "$beside/whole-tree" 2>&1 &
  besideJob "$!" whole-tree
  wholeTreeJob=1
fi
# The due readers' -race runs (wholeTreeRaceDue), each race token a go test of its own in one job beside the others,
# through the -race wrapper, printed after the race marker beside the other -race jobs (#24pasb6). Split on commas
# alone, as the race tokens are, and each run quoted, so nothing of it globs.
if [ -n "${wholeTreeRaceDue:-}" ]; then
  (
    ! stoppedBefore whole-tree-race || exit 0
    started=$(date +%s); failed=0
    IFS=, read -r -a wholeTreeRaceTokens < <(printf '%s\n' "$wholeTreeRaceDue")
    for race in "${wholeTreeRaceTokens[@]}"; do
      run=""; case "$race" in *` + raceRunSeparator + `*) run="${race#*` + raceRunSeparator + `}" ;; esac
      ` + wholeTreeRaceTestLine + ` | besideFiltered whole-tree-race || failed=1
    done
    ended "$failed" "$started" whole-tree-race
  ) > "$beside/whole-tree-race" 2>&1 &
  besideJob "$!" whole-tree-race
  wholeTreeRaceJob=1
fi
# shardJobs is each sharded package's job, its number, a colon and its import path, in the table's order. A row's job
# reads nothing from the table it is started in, so its input is none.
shardJobs=""; shardJob=0
while read -r sharded shardsAsked shardPins; do
  # In the whole tree readers' run alone no package of the module runs in shards.
  [ -z "${wholeTreeOnly:-}" ] || continue
  among=""
  for package in "$@"; do [ "$package" != "$sharded" ] || among=1; done
  [ -n "$among" ] || continue
  shardJob=$((shardJob + 1))
  (
    ! stoppedBefore "sharded-$shardJob" || exit 0
    started=$(date +%s); testsFailed=0; raceFlag=""; shardRed="sharded-$shardJob"
    [ -z "${testsGates:-}" ] || export ${testsGates}
    trap '[ -z "${shards:-}" ] || rm -rf "$shards"' EXIT
` + sharedBoxShards + `    ended "$testsFailed" "$started" "sharded-$shardJob"
  ) < /dev/null > "$beside/sharded-$shardJob" 2>&1 &
  besideJob "$!" "sharded-$shardJob" "sharded:$sharded"
  shardJobs="$shardJobs $shardJob:$sharded"
done < <(printf '%s\n' "$shardTable")
# Each tagged package's tests run in a go test of their own with the tag (taggedTests): its tagged binary, whose -run
# is exactly the tests only the tag builds, beside the package's plain run, which never holds them. A job's number, a
# colon, the directory, a colon and the tag are kept for printing, and the package is the argument that is the
# directory, in the plain run's own spelling.
taggedJobList=""; taggedJob=0
while read -r taggedDirectory taggedTag taggedRun taggedRaceRun; do
  [ -z "${wholeTreeOnly:-}" ] || continue
  [ -n "$taggedDirectory" ] || continue
  taggedPackage=""
  for package in "$@"; do
    case "$package" in "./$taggedDirectory" | */"$taggedDirectory") taggedPackage="$package" ;; esac
  done
  [ -n "$taggedPackage" ] || continue
  taggedJob=$((taggedJob + 1))
  (
    ! stoppedBefore "tagged-$taggedJob" || exit 0
    started=$(date +%s); failed=0
    [ -z "${testsGates:-}" ] || export ${testsGates}
    taggedMarker plain "" "$taggedTag" "$taggedRun" "$taggedPackage" "$taggedDirectory"
    go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -tags "$taggedTag" -run "$taggedRun" \
      "$taggedPackage" | besideFiltered "tagged-$taggedJob" || failed=1
    ended "$failed" "$started" "tagged-$taggedJob"
  ) < /dev/null > "$beside/tagged-$taggedJob" 2>&1 &
  besideJob "$!" "tagged-$taggedJob" "tagged:$taggedDirectory:$taggedTag"
  taggedJobList="$taggedJobList $taggedJob:$taggedDirectory:$taggedTag"
done < <(printf '%s\n' "${taggedJobs:-}")
# In the whole tree readers' run alone no race token runs: its -race runs are the due readers' own, after the marker.
[ -z "${wholeTreeOnly:-}" ] || races=""
if [ -n "$races" ]; then
  # Split on commas alone, never on a run's characters, and each run quoted, so nothing of it globs.
  IFS=, read -r -a raceTokens < <(printf '%s\n' "$races")
  plainRaces=""; raceShardJobs=""; raceShardJob=0; raceShardRows=0
  for race in "${raceTokens[@]}"; do
    case "$race" in *` + raceRunSeparator + `*) continue ;; esac
    # A plain token whose package is a row of the shard table runs in that row's shards under -race, as the plain run
    # does, so command/cohere's -race run isn't one 5-minute binary (#9b9d4x3). A row is looked for by the token's
    # directory ending its import path, then confirmed by go list, so only a row's own package is ever sharded. Each go
    # list's seconds are added to raceShardRows, said once the -race jobs have started: run one after another, a row's
    # shards run inside this loop, so only the go lists are timed.
    raceRow=""
    while read -r sharded shardsAsked shardPins; do
      case "$sharded" in */"${race#./}")
        rowStarted=$(date +%s)
        [ "$(go list -f '{{.ImportPath}}' "$race" 2>/dev/null || true)" != "$sharded" ] ||
          raceRow="$sharded $shardsAsked $shardPins"
        raceShardRows=$((raceShardRows + $(date +%s) - rowStarted)) ;;
      esac
    done < <(printf '%s\n' "$shardTable")
    if [ -z "$raceRow" ]; then plainRaces="$plainRaces $race"; continue; fi
    raceShardJob=$((raceShardJob + 1))
    (
      ! stoppedBefore "race-sharded-$raceShardJob" || exit 0
      read -r sharded shardsAsked shardPins < <(printf '%s\n' "$raceRow")
      started=$(date +%s); testsFailed=0; raceFlag=-race; shardRed="race-sharded-$raceShardJob"
      trap '[ -z "${shards:-}" ] || rm -rf "$shards"' EXIT
` + sharedBoxShards + `      ended "$testsFailed" "$started" "race-sharded-$raceShardJob"
    ) < /dev/null > "$beside/race-sharded-$raceShardJob" 2>&1 &
    besideJob "$!" "race-sharded-$raceShardJob" "race-sharded:${raceRow%% *}"
    raceShardJobs="$raceShardJobs $raceShardJob:${raceRow%% *}"
  done
  (
    ! stoppedBefore race || exit 0
    started=$(date +%s); failed=0
    # Unquoted, so each plain token is its own argument: a directory of the module, which holds no space or glob.
    if [ -n "$plainRaces" ]; then
      go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race $plainRaces | besideFiltered race || failed=1
    fi
    ended "$failed" "$started" race
  ) > "$beside/race" 2>&1 &
  besideJob "$!" race
  (
    ! stoppedBefore race-runs || exit 0
    started=$(date +%s); failed=0
    # A failing go test is remembered rather than ending the job under set -e, so every token still runs.
    for race in "${raceTokens[@]}"; do
      case "$race" in
      *` + raceRunSeparator + `*)
        go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race -run "${race#*` + raceRunSeparator + `}" \
          "${race%%` + raceRunSeparator + `*}" | besideFiltered race-runs || failed=1 ;;
      esac
    done
    ended "$failed" "$started" race-runs
  ) > "$beside/race-runs" 2>&1 &
  besideJob "$!" race-runs
  # A tagged package's -race run, when its plain race token is among them: its tagged binary under -race, its own job.
  raceTaggedJobList=""; raceTaggedJob=0
  while read -r taggedDirectory taggedTag taggedRun taggedRaceRun; do
    [ -n "$taggedDirectory" ] || continue
    [ "$taggedRaceRun" != - ] || continue
    taggedPackage=""
    for race in "${raceTokens[@]}"; do
      case "$race" in *` + raceRunSeparator + `*) continue ;; esac
      case "$race" in "./$taggedDirectory" | */"$taggedDirectory") taggedPackage="$race" ;; esac
    done
    [ -n "$taggedPackage" ] || continue
    raceTaggedJob=$((raceTaggedJob + 1))
    (
      ! stoppedBefore "race-tagged-$raceTaggedJob" || exit 0
      started=$(date +%s); failed=0
      taggedMarker race -race "$taggedTag" "$taggedRaceRun" "$taggedPackage" "$taggedDirectory"
      go test $countFlag -timeout ` + sharedBoxTestTimeout + ` -json -race -tags "$taggedTag" -run "$taggedRaceRun" \
        "$taggedPackage" | besideFiltered "race-tagged-$raceTaggedJob" || failed=1
      ended "$failed" "$started" "race-tagged-$raceTaggedJob"
    ) < /dev/null > "$beside/race-tagged-$raceTaggedJob" 2>&1 &
    besideJob "$!" "race-tagged-$raceTaggedJob" "race-tagged:$taggedDirectory:$taggedTag"
    raceTaggedJobList="$raceTaggedJobList $raceTaggedJob:$taggedDirectory:$taggedTag"
  done < <(printf '%s\n' "${taggedJobs:-}")
  # Printed as it is said, before any job's output, so it names no job's (testParts).
  echo "` + boxStepMarker + `race-shard-rows $raceShardRows"
fi
# Each job's own exit is its end file, so the waits never end the script, and every job is waited for. In an
# integrate job whose jobs run beside each other, the stage looks once a second for a red, bash 3.2 having no wait -n,
# and at the first stops waiting: the jobs still running are named stopped and never printed, and the integrate job,
# which started this script in a process group of its own, stops what they left once it exits (stopLeftInGroup).
stoppedJobs=" "; firstRed=""
` + boxPartsTurns + `if [ -n "$besideAtOnce" ] && [ -n "${integrateJob:-}" ]; then
  while :; do
    unended=""
    for besideJob in $besideJobs; do [ -e "$beside/${besideJob#*:}.end" ] || unended="$unended ${besideJob#*:}"; done
    [ -n "$unended" ] || break
    if redSeen; then
      stoppedJobs="$stoppedJobs${unended# } "
      for red in "$beside"/red-*; do
        [ -s "$red" ] && firstRed=$(sed -n 's/.*"Package":"\([^"]*\)".*/\1/p' "$red") && break
      done
      break
    fi
    sleep 1
  done
fi
if [ "$stoppedJobs" = " " ]; then
  for besideJob in $besideJobs; do wait "${besideJob%%:*}" || true; done
fi
# The test jobs have ended, or the stage stopped waiting at a red: from here the exit trap says the step after-parts.
partsEnded=$(date +%s)
# Each job stopped at the red is named once, here, so a stop is said whichever half then ends the run. The red's own
# job, stopped once it said its red, is printed as a failure in its turn, never named here.
for stoppedJob in $stoppedJobs; do
  [ ! -s "$beside/red-$stoppedJob" ] || continue
  echo "` + boxStoppedMarker + `$stoppedJob at the first red, ${firstRed:-a package}"
done
# The work directories the tests made, moved into testWork, where the integrate job reads their test logs.
if [ -n "${testWork:-}" ]; then
  for work in "$TMPDIR"/go-build*; do
    [ -d "$work" ] || continue
    case " $workBefore " in *" ${work##*/} "*) continue ;; esac
    mv "$work" "$testWork/" || echo "` + boxWorkUnmovedMarker + `$work"
  done
fi
# printJob prints a job's output and its step, named by its second argument when it has one, its own seconds marked
# beside, which the stage's wall counts once, and just before the step the job's own CPU when its end says it
# (boxCpuMarker). A job whose end isn't a regular file holding a 0 or a 1 and its whole
# seconds ended before saying how it ended: it fails, and is named in unspoken, which the script refuses on once the
# jobs before the next marker are printed, so the refusal is the last line the reader of that part sees.
unspoken=""
printJob() {
  case "$stoppedJobs" in
  *" $1 "*)
    jobSeconds=$(($(date +%s) - besideStarted))
    if [ -s "$beside/red-$1" ]; then
      # The red job itself, stopped with the rest once it said its red: its output up to now, and a failure.
      cat "$beside/$1"; jobFailed=1
    else
      # Named once already, after the wait, and printed never.
      jobFailed=0
    fi
    echo "` + boxStepMarker + `${2:-$1} $jobSeconds${partsBeside:+ ` + boxStepBeside + `}"
    return ;;
  esac
  cat "$beside/$1"
  jobFailed=""; jobSeconds=""; jobUser=""; jobSystem=""
  if [ -f "$beside/$1.end" ]; then
    read -r jobFailed jobSeconds jobUser jobSystem < "$beside/$1.end" || true
  fi
  case "$jobFailed:$jobSeconds" in
  stopped:*)
    echo "` + boxStoppedMarker + `${2:-$1} at the first red, before it started"; jobFailed=0; jobSeconds=0 ;;
  [01]:[0-9]*)
    case "$jobSeconds" in
    *[!0-9]*) jobFailed=1; jobSeconds=0; unspoken="${2:-$1}" ;;
    # The job's own CPU, said only when its end held both figures as cpuSeconds writes them (boxCpuMarker).
    *)
      case "$jobUser:$jobSystem" in
      *[!0-9.:]* | *.*.*:* | *:*.*.*) ;;
      [0-9]*.[0-9]:[0-9]*.[0-9]) echo "` + boxCpuMarker + `${2:-$1} $jobSeconds $jobUser $jobSystem" ;;
      esac ;;
    esac ;;
  *) jobFailed=1; jobSeconds=0; unspoken="${2:-$1}" ;;
  esac
  # Marked beside only when the jobs ran at once: run one after another, each job's seconds are the stage's, summed.
  echo "` + boxStepMarker + `${2:-$1} $jobSeconds${partsBeside:+ ` + boxStepBeside + `}"
}
testsFailed=0
# In the whole tree readers' run alone there is no module's run to print.
if [ -z "${wholeTreeOnly:-}" ]; then
  printJob tests; [ "$jobFailed" = 0 ] || testsFailed=1
fi
for shardJob in $shardJobs; do
  printJob "sharded-${shardJob%%:*}" "sharded:${shardJob#*:}"; [ "$jobFailed" = 0 ] || testsFailed=1
done
for taggedJobEntry in $taggedJobList; do
  printJob "tagged-${taggedJobEntry%%:*}" "tagged:${taggedJobEntry#*:}"; [ "$jobFailed" = 0 ] || testsFailed=1
done
# The readers' own run follows boxApartMarker, so none of its events reads as a shard's.
if [ -n "$wholeTreeJob" ]; then
  echo "` + boxApartMarker + `"; printJob whole-tree; [ "$jobFailed" = 0 ] || testsFailed=1
fi
# The stage's wall, counted once, is said only of jobs that ran beside each other: in series their own steps add to it.
if [ -n "$partsBeside" ]; then stepStarted=$besideStarted; step beside; fi
[ -z "$unspoken" ] || refuse "the $unspoken run ended before it said how it ended"
[ "$testsFailed" = 0 ] || exit 1
if [ -n "$races" ] || [ -n "$wholeTreeRaceJob" ]; then
  echo "` + boxRaceMarker + `"
  raceFailed=0
  if [ -n "$races" ]; then
    printJob race; [ "$jobFailed" = 0 ] || raceFailed=1
    for raceShardJob in $raceShardJobs; do
      printJob "race-sharded-${raceShardJob%%:*}" "race-sharded:${raceShardJob#*:}"
      [ "$jobFailed" = 0 ] || raceFailed=1
    done
    printJob race-runs; [ "$jobFailed" = 0 ] || raceFailed=1
    for raceTaggedJobEntry in $raceTaggedJobList; do
      printJob "race-tagged-${raceTaggedJobEntry%%:*}" "race-tagged:${raceTaggedJobEntry#*:}"
      [ "$jobFailed" = 0 ] || raceFailed=1
    done
  fi
  if [ -n "$wholeTreeRaceJob" ]; then printJob whole-tree-race; [ "$jobFailed" = 0 ] || raceFailed=1; fi
  [ -z "$unspoken" ] || refuse "the $unspoken run ended before it said how it ended"
  [ "$raceFailed" = 0 ] || exit 1
fi
# A stage stopped at a red is red, whichever of its jobs said it.
[ "$stoppedJobs" = " " ] || exit 1
`
