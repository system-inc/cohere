package go_language

import (
	"fmt"
	"io"
	"maps"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/duplicate_functions"
	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/format"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/build_intermediate_representation"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_long_line"
	"github.com/system-inc/cohere/internal/go_language/rules/dispatch"
	"github.com/system-inc/cohere/internal/go_language/settings"
	"github.com/system-inc/cohere/internal/go_language/timing"
)

// detailNotRequested is the one skip detail that means nobody asked for the phase, which is not a gap.
const detailNotRequested = "not requested"

// noFormatScope is the fix record's formatScope when `--no-format` left formatting out.
const noFormatScope = "formatting was left out, by --no-format"

// noFormatNotChecked is the fix record's formattingNotChecked when `--no-format` left formatting out, so the footer
// marks formatting not checked as it does for a cohere-swift or TypeScript `--no-format` run (#yy6zrs0), in
// cohere-swift's words.
const noFormatNotChecked = "formatting was turned off by --no-format"

// pipeline is one checking run, from the provenance record to the summary. It counts what it writes, so the
// summary's findings are the finding records written, and it remembers every gap, so the summary can never
// call complete a run whose own records show what it did not check.
type pipeline struct {
	request       invocation
	described     *describedProject
	settings      settings.Settings
	registered    []rule.Rule
	writer        *contract.Writer
	standardError io.Writer

	// memory is what Main decided about the process's memory limit (decideMemory), written on the types record and
	// read by the builds' width (buildsWidth), nil in a test.
	memory *contract.Memory

	// writeError is the first record that could not be written. Every write after it is skipped, and the run
	// ends as a broken stream.
	writeError error

	// findingsWritten counts the finding records written.
	findingsWritten int

	// incomplete is set by every gap: a requested phase not reached, an unreadable file, a file without a
	// compiler record, a file the formatter could not format, a rule that crashed, a finding unaccounted for.
	incomplete bool

	// findingsAccount is what became of every finding the lint phase's rules made, every build's and placed package's
	// (#p34jyy2), nil until the phase has written its findings, and in a run whose lint phase did not run. Only the
	// round that stands is in it: a pass a reload, a rename or a type error drops goes with its own account. The lint
	// record writes it settled over the census (findingsAccountRecord), and a finding it can't place makes the run
	// incomplete.
	findingsAccount *findings_account.Account

	// censusMissed is each file the load reached that the census never counted (missedByCensus), read once after the
	// load, for the types record and the run's completeness alike.
	censusMissed []contract.CensusMissedFile

	// session is the findings cache the load and the lint phase share, nil when the cache sat the run out, under
	// `--no-cache` unless the run keeps a system cache, whose standard-library tables a session without a store reads,
	// and always under `--timing`, whose every figure must be of work that ran (cacheSession).
	session *check.CacheSession

	// systemCache is the run's system cache, found once before any build reads it (openSystemCache, #syscache): the
	// description's, which its early start kept each build's build context in.
	systemCache *systemCache

	// shardStamps are the run's stamps of its stores' shard directories, which every extra build's packs read, each
	// shard once a run (#b2t9xmf), and which every store the run opens holds, so a write through any of them marks its
	// shard moved (cache.Open). A test replaces them with stamps judged by a clock of its own, and opens the system
	// cache again with them.
	shardStamps *cache.ShardStamps

	// keepsHostRestoreOff, set only by a test, has every extra build check every package itself rather than restore any
	// from the host's run, so a test can compare the two (#b2t9xmf), and in a run that takes no share gate the builds
	// run one at a time, as builds that restore nothing do there (fixedBuildsWidth).
	//
	// censusKeepsHostRestoreOff turns the same restore off in a run judging each build's dependence, for the facts
	// census alone (#0ghk7vj): a build's facts must be its own to be compared with the host's, and a package restored
	// from the host's run carries the host's. Such a run checks every build from source, so a cold one is far slower
	// than a plain one. It turns off the restore and nothing else: the builds' width is decided as a plain run's
	// (wouldRestoreFromHost, hostMostlyHitStore), since a warm run's builds each hit their own store whatever the
	// restore, and one at a time cost such a run 1.0 to 1.5 s of wall over a plain warm run for the same CPU
	// (#f9br7sg).
	keepsHostRestoreOff       bool
	censusKeepsHostRestoreOff bool

	// keepsWalkOff, set only by a test, has every extra build visit and judge every package it restores from the host's
	// run, as it did before the walk, rather than leave untouched the ones that import nothing that changed (#qbvtkfm),
	// so the test can compare the two.
	keepsWalkOff bool

	// identifiesAs, set only by a test, is cohere-go's identity in place of the running executable's
	// (executableIdentity), so a test can run two executables over one root (#s8e6z0n). typesLoaded, a test's too, is
	// told the load the types phase reads, before its record, so a test can see what that load restored.
	identifiesAs string
	typesLoaded  func(loaded *load.Loaded)

	// judgedSkipped, set only by a test, has every extra build also judge each package it skips without judging, as
	// the plain path judges a visited one, and is told, with the build, each it judged, by which judgment, and why it
	// declines, empty where it holds: a package the build must never have skipped when why is not (#wcwx8vf,
	// check.CacheSession's JudgeSkipped). skippedAtLoad, set only by a test beside it, is told each package a load of
	// the build skips, as it skips it, once a load. Both are called from the builds' loads, side by side.
	judgedSkipped func(build project.Build, identifier string, judgment check.SkippedJudgment, why string)
	skippedAtLoad func(build project.Build, identifier string)

	// forcedThrough, set only by a test beside judgedSkipped, is the ID of the package every extra build's late
	// decision lets through whatever TypesHold says, the miss the package differential must report
	// (check.CacheSession's ForceThrough). Without judgedSkipped it forces nothing.
	forcedThrough string

	// extraBuildLoads, set only by a test and by no run, is told each load of an extra build as it starts, the first
	// and every one again, so the test counts a build's loads itself, one that skips nothing among them, which
	// skippedAtLoad never tells of (#tfvrsf3). It is called from the builds' own goroutines, side by side.
	extraBuildLoads func(extra project.Build)

	// declinedAtLoad, set only by a test and by no run, is told each package a load of an extra build declines, with
	// why, as it declines it (check.CacheSession's TellDeclinesAtLoad), so the test reads every load's declines and not
	// the last load's alone (#78tynz4). It is called from the builds' loads, side by side.
	declinedAtLoad func(extra project.Build, identifier string, why string)

	// keepsInheritanceOff, set only by a test, has every extra build run its syntax-only rules on every file it checks
	// rather than take the host's findings on the files the host checked (#y6q1x2j), so the test can compare the two.
	keepsInheritanceOff bool

	// hostSuppressed, set only by a test, is called each time a lint pass applies the //cohere:ignore comments to its
	// own findings (lintPass.outcome), so a test can count that a run whose builds merge never does.
	hostSuppressed func()

	// suppressionIndexes are each file's //cohere:ignore comments, indexed once for the run and read by every suppress
	// of it (#qqyq61s).
	suppressionIndexes suppressionIndexes

	// buildsAtOnce is how many extra builds otherBuilds ran side by side, decided once (fixedBuildsWidth, or at the
	// share gate, hostLiveBuildsWidth or measuredBuildsWidth as the first build's load ends), 0 until it was, for the
	// lint record, and buildsWidthLiveBytes and buildsWidthBuildBytes the host's live heap that decision was given and
	// the holding it budgeted each build beyond it (budgetedHolding), 0 when it needed none, and buildsWidthSlack
	// whether the slack added the width's last build (buildsWidth). buildsWidthForced, set only by a test, is the width
	// in place of that decision for builds that restore from the host, and buildsWidthUnguarded, a test's too, lets it
	// apply to builds that restore nothing, so a test can show the width reaches no key with builds that each check
	// every package. extraBuildEnds, also a test's alone, is called as each extra build's run ends with the build's own
	// notes, and fails the build when it returns an error, so a test can note from a build and fail one by name.
	// extraBuildStarts, a test's alone too, is called as each extra build's run starts, on the build's own goroutine,
	// before the build makes its session or reads anything of the run's stores, so a test can hold a build there until
	// another has ended, and so decide which of two builds side by side asks first for what the run reads once, as a
	// shard's stamp (cache.ShardStamps).
	// writesRenamed, a test's alone too, writes a rename's set in place of format.WriteAllAtomically, so a test can
	// leave one half written.
	// lintSteps, a test's alone too, is told each step of an extra build's lint at the gate with the weight it takes
	// (lintStep), on the build's own goroutine, so a test can count the lints holding weight and hold a build at a
	// step.
	//
	// buildsWidthFromHostLive is whether the share gate decided the width from the host's live heap, every build's
	// share low (hostLiveBuildsWidth), for the lint record. buildsWidthAtGateForced, set only by a test and never by a
	// switch or the environment, is the width in place of the share gate's decision, from the host's live heap or its
	// fallback's measure, so a test can hold builds at the share gate at a width it knows. shareGateSteps, a test's
	// alone too, is told each step of an extra build at the share gate (shareGateStep), with its position in start
	// order, so a test can see the order builds pass and hold one. buildLoadTimes, a test's alone too, is told as each
	// extra build ends without failing its loads' whole wall time, its wait at the share gate included, and that
	// wait, so a test can check the record splits the one into its load time and its wait.
	buildsAtOnce            int
	buildsWidthLiveBytes    uint64
	buildsWidthBuildBytes   uint64
	buildsWidthSlack        bool
	buildsWidthFromHostLive bool
	buildsWidthForced       int
	buildsWidthAtGateForced int
	buildsWidthUnguarded    bool
	extraBuildStarts        func(extra project.Build)
	writesRenamed           func(root write_root.WriteRoot, rewrites map[string]format.Rewrite) ([]string, error)
	// placedLoaded is a test's hold on each placed package's load before its files are held to what it compiled
	// (lintOnePlaced), nil in every run but a test's.
	placedLoaded   func(loaded *load.Loaded)
	extraBuildEnds func(extra project.Build, notes io.Writer) error
	lintSteps      func(extra project.Build, step lintStep, weight int)
	shareGateSteps func(extra project.Build, position int, step shareGateStep)
	buildLoadTimes func(extra project.Build, loadWall time.Duration, shareGateWait time.Duration)

	// timedHostLiveBytes is the host's live heap as the extra builds start under `--timing`, measured by a forced
	// collection, which each build's holdings are measured beyond (extraBuildRun), 0 in any other run.
	timedHostLiveBytes uint64

	// buildGoEnvironments are each extra build's go env, by the build's name (project.Build.String), started with its
	// lister state before the host's first load (startChildrenFirst), which the build's run reads in place of asking
	// again, waiting there for one whose go env runs on (extraBuildRun), nil in a run that checks no extra build.
	// Written before any build starts and only read after.
	buildGoEnvironments map[string]*buildGoEnvironment

	// pool is the run's one set of slots, every load and check of the run sharing it, the host's and every extra
	// build's (#ckm0hsp), made on first use (workPool). poolSizeForced, set only by a test, is its size in place of one
	// per core, and poolObserve, a test's too, is told of each slot taken, +1, and each given back, -1.
	pool           *bounded.Pool
	poolMaking     sync.Once
	poolSizeForced int
	poolObserve    func(change int)

	// poolsMade counts the pools the run made, one, which a test reads.
	poolsMade int

	// hostLoading and hostLinting are the host's build's wall time loading the workspace and running the rules over it,
	// in nanoseconds, over every load and pass, its build record's (buildRun). A load or a pass beside another runs on
	// a goroutine of its own, so each is added when it ends.
	hostLoading atomic.Int64
	hostLinting atomic.Int64

	// hostLoads counts the host's loads of the workspace as each starts, every one through loadWorkspacePackages, so
	// under `--timeline` each load's stamps, and the stamps of the lint pass over it (lintPackages), carry its round, 0
	// for the first, and no two stamps of the run are alike (#3v2zp7g). A pass beside the load reads it on a goroutine
	// of its own, once the load that begins it has counted itself, and before any other load starts.
	hostLoads atomic.Int32

	// reads are the directory and file reads every in-process listing of the run shares, the host's and each extra
	// build's, so an extra build's listing reads nothing the host's already did (#yyvstj6). Every load of the run may
	// share them: each reads a file the run holds from its held bytes, which follow every write, and the run adds or
	// removes no file.
	//
	// That is the one invariant every table of the run that a load before a write may fill rests on, these reads'
	// directory entries, walks and moduleRootWalks: no write of a run leaves a directory made, removed or renamed, nor
	// a file, a go.mod among them, outside a directory whose name starts with a dot, which no listing and no walk
	// enters. Every write of a project file replaces one existing file's bytes under its own name, through a temporary
	// file beside it, named with a dot and renamed over it (format's stage and putInPlace), and the findings store
	// writes only below the root's `.cache`. TestAFixingRunLeavesItsDirectoriesAndModuleFilesAsTheyWere holds a run
	// that writes to it.
	reads *load.SharedReads

	// fingerprints are the kept listing's directory fingerprints every load of the run shares, the host's and each
	// extra build's, each directory hashed once for the run (#5jpss95, #t7h2sm4), and each set of inputs' steady
	// fingerprint, each root's walk and each steady module file's digest beside them (#qqyq61s). A fingerprint is of
	// the bytes the run held when it was read, so every change to those bytes, a fix written or held, a wrap, a
	// rename, starts them over (heldChanged), and a load after the change reads the bytes it left. The host's last
	// load is after the run's last write, and cohere-go writes nothing once the builds start (extraBuildRun), so the
	// builds take the fingerprints of the bytes they read. A build's own go list still may write, go.work.sum when the
	// workspace's guard runs it in the tree, and go.mod and go.sum under -mod=mod, so those are never held, and every
	// load reads them again (load.Fingerprints). One a run, the description's (openedFingerprints), which has the
	// folders of the host's kept listing read into it (startReadingFolders), so nothing is carried to the next.
	fingerprints *load.Fingerprints

	// walks are the package directories each pattern's walk finds, which every load of the run shares, the host's and
	// each extra build's, each pattern walked once (#tb538na, #vnb7btx). They start over with the fingerprints, at
	// every change to the bytes the run holds (heldChanged), so the builds take the walks read since the run last
	// changed those bytes: the host's last load's, but where the host listed nothing, its listing kept, and the builds
	// walk among themselves. That is the stricter of two reasons, each enough: a walk reads directory names and the
	// presence of a go.mod alone, which no write of the run changes (reads' invariant).
	//
	// Each build reads this field as its run starts (extraBuildRun), and every heldChanged is on the pipeline's own
	// goroutine before any extra build starts, so no build meets a swap. A unit that starts a build's listing before
	// the host's last write must hand the build its walks, never have it read the field.
	walks *load.PackageWalks

	// clauses says where each Go file is by its package clause, which every build's keys and the inputs record read,
	// each file read for it once. It starts over with the fingerprints (heldChanged).
	clauses *clauseFiles

	// moduleRootWalks are the walks of the module roots every load's inputs name, the host's and each extra build's,
	// each root walked once for the run (#ybjbqm2): a walk reads directory entries alone, which no write of the run
	// changes (reads' invariant), so the host's load may share them as the builds' do.
	moduleRootWalks *load.ModuleRootWalks

	// renamed is set once a rename has written, after which the run loads and lints what it wrote as any run does. Only
	// a test reads it, to know that the run it made renamed.
	renamed bool

	// unlisted is set once the run has decided its root holds nothing to list (nothingToList), so no go list runs, and
	// the types record says so.
	unlisted bool

	// fix is the fix phase's record, held unwritten from gofmt until the long-line wrap and the rename after the load
	// have added to it, nil when the phase was not requested.
	fix *heldFix

	// writeRoot is where the fix phase may write: the root the run was given, resolved once by runFix in a run that
	// writes, and the zero WriteRoot, which refuses every write, in one that does not (#hwz114g).
	writeRoot write_root.WriteRoot

	// withheld are the files gofmt, the wrap or a rename would have written and did not, since each is reached
	// through a link to a real path outside the root, by file with that real path. writeFix names them on the fix
	// record, and each is a gap.
	withheld map[string]string

	// refusedRenames are the renames refused so far, by file, old name and new name, so a rename a round refused and
	// whose finding still stands is not asked for, and counted, again by the next.
	refusedRenames map[[3]string]bool

	// renameKeptBy are the build files that kept a name from a rename, by their paths (global_rename.Result.KeptBy).
	renameKeptBy []string

	// dependence is the host's graph of its package-level declarations under `--build-dependence` in a run of every
	// build (#qkq4gx5), which every extra build is judged on, nil in any other run, so a run without the switch builds
	// no graph and judges nothing (buildDependenceGraph).
	dependence *hostDependence

	// bodyReachCensus is the file the body reach census is written to, from `COHERE_BODY_REACH_CENSUS`, empty for a
	// run that writes none; bodyDifferential whether each body the reach leaves unreached is compared with the host's,
	// from `COHERE_BODY_DIFFERENTIAL=1` (build_body_differential.go); and bodyReachHost the census's side of the host,
	// made as the extra builds start in a run that judges their dependence and asked for either, nil in any other
	// (body_reach_host.go, #w72zxtq).
	bodyReachCensus  string
	bodyDifferential bool
	bodyReachHost    *bodyReachHost
	// bodyDifferentialCensus, a test's alone, hands the body differential another census than the reach's, so a test
	// can show it failing on bodies the reach would wrongly leave unreached.
	bodyDifferentialCensus func(*buildBodyReach) *buildBodyReach

	// factReachSides are the host's side of each package for the facts' reach, made beside bodyReachHost from what the
	// host's lint captured of its facts, and nil whenever it is (fact_reach_sides.go, #aswfm7a).
	factReachSides *factReachSides

	// standingBodies is whether an extra build on the census path leaves the bodies that stand to the host's findings,
	// from `COHERE_STANDING_BODIES=1`, off by default (pipeline_standing_bodies.go, #e4rd5dw), and standingConfined the
	// rules confined there, by name, made once as the extra builds start in a run that leaves bodies standing, nil in
	// any other. plantedInputs, a test's alone, are inputs declared for rules it planted, which the table never names.
	standingBodies   bool
	standingConfined map[string]bool
	plantedInputs    map[string]rules.Declared

	// bodyReachFromSourceRecord is the directory each extra build's from-source packages are recorded into, and
	// bodyReachFromSource the one the census reads them back from, each empty unless asked
	// (pipeline_body_reach_from_source.go).
	bodyReachFromSourceRecord string
	bodyReachFromSource       string

	// mustCheckCensus is the directory each extra build's must-check set is written into, from
	// `COHERE_MUST_CHECK_CENSUS`, empty for a run that writes none (pipeline_must_check_census.go, #anfjtr3); and
	// plainBits what a plain run judges each extra build on for it, made from the host's lint pass as the builds start,
	// nil in any other run (pipeline_plain_bits.go).
	mustCheckCensus string
	plainBits       *plainBits
	// mustCheckSets are each extra build's must-check set, by its build's name, its judgment's under
	// `--build-dependence` or the plain bits' on a plain run, written only under the census and under
	// mustCheckSetsLock, since extra builds run at once. They live here and not on buildRun, which every run with extra
	// builds makes one of per build, so the census leaves buildRun's size as it was (pipeline_build_run_size_test.go).
	mustCheckSetsLock sync.Mutex
	mustCheckSets     map[string]*mustCheckSet
	// declarationsSteps, a test's alone, is told of each step of a plain run's declarations graph at the builds'
	// start, in order (declarationsStepped). sideLoadRefused, a test's alone too, fails a plain run's standard-library
	// side load with itself in place of the load, as a load that failed would (sideLoadStandardLibrary).
	declarationsSteps func(declarationsStep)
	sideLoadRefused   error

	// buildRuns are the runs mergeBuildRuns was handed, the host's first, nil under `--host-build-only` and when the
	// run found no build beside the host's to check.
	buildRuns []buildRun

	// placedLoads are what each placed package's load read in its module (lintOnePlaced, #hkd0np1), at the paths on
	// the disk, which the inputs record names beside the builds' loads. lintPlaced runs on the lint phase's goroutine
	// alone, before the record is taken.
	placedLoads []load.Inputs
	// placedChecked is how many placed packages lintPlaced loaded and judged, on the same goroutine, for the summary.
	placedChecked int

	// overlaps is whether a run whose findings cache has no store may start the lint phase's rules beside the load,
	// which only a test turns off, to hold a run that does to one that does not; speculation is that pass once started
	// (see pipeline_speculative_lint.go).
	overlaps    bool
	speculation *speculativeLint

	// timing collects what the run's CPU goes to under `--timing`, for the timing record, and is nil otherwise, which
	// every measurement reads as a run that did not ask (#3apgjer).
	timing *timing.Collector

	// duplicates is the duplicates report the lint phase built, nil until it has, and duplicatesNotRun why it never
	// did, under `--duplicates` (see pipeline_duplicates.go).
	duplicates       *duplicate_functions.Report
	duplicatesNotRun string

	// watchPrelude is a test's look at the run's prelude, nil outside a test: told as each load of the workspace
	// begins, as runFix starts and returns, and as the lint pass beside a load is abandoned, each on the goroutine that
	// does it (see pipeline_load_beside_fix.go).
	watchPrelude func(step preludeStep)

	// diagnosedOf, nil outside a test, stands in for the load's Overlap.Diagnosed in the pass beside the load
	// (beginSpeculativeLint), so a test can stop the pass on a diagnosis the load then never returns.
	diagnosedOf func(overlap *load.Overlap) <-chan struct{}

	// watchJoin is a test's look at the run's join of the go commands it started before its first load, nil outside a
	// test: told as the join begins (joinChildren).
	watchJoin func()

	// unguardedSums are the go.work.sum files a load's go list ran beside with no side copy of the go.work, so go may
	// have rewritten them (load.Loaded.UnguardedWorkspaceSum), under unguardedSumsLock, since extra builds load at
	// once. The summary names them.
	unguardedSumsLock sync.Mutex
	unguardedSums     map[string]bool

	// goVersionsDiffer is the go command's version and cohere-go's when a load listed its packages through go list
	// because the two differ (load.Loaded.GoVersionsDiffer), under goVersionsDifferLock, since extra builds load at
	// once. The summary says it. One go command answers every load, so the first load to say it says it for all.
	goVersionsDifferLock sync.Mutex
	goVersionsDiffer     *load.GoVersionsDiffer
}

func newPipeline(
	request invocation,
	described *describedProject,
	ruleSettings settings.Settings,
	registered []rule.Rule,
	standardOutput io.Writer,
	standardError io.Writer,
	memory *contract.Memory,
) *pipeline {
	// The description's, opened before the go commands it started, with the shard stamps its store holds, as every
	// store the run opens holds them (cache.Open).
	systemCache, shardStamps := described.openedSystemCache(request)
	var held map[string][]byte
	if described != nil {
		held = described.contents
	}
	return &pipeline{
		request:       request,
		described:     described,
		settings:      ruleSettings,
		registered:    registered,
		writer:        contract.NewWriter(standardOutput),
		standardError: standardError,
		memory:        memory,
		overlaps:      true,
		// The facts census reads each build's own facts, which a restore from the host's run would replace.
		censusKeepsHostRestoreOff: request.judgesDependence(),
		timing:                    newTiming(request),
		systemCache:               systemCache,
		shardStamps:               shardStamps,
		reads:                     runSharedReads(request.standardLibrary),
		fingerprints:              described.openedFingerprints(),
		walks:                     load.NewPackageWalks(),
		clauses:                   newClauseFiles(held, request.switches["single-threaded"]),
		moduleRootWalks:           load.NewModuleRootWalks(),
	}
}

// newTiming is a run's collector under `--timing`, and nil for a run that did not ask.
func newTiming(request invocation) *timing.Collector {
	if !request.switches["timing"] {
		return nil
	}
	return timing.New()
}

// timingKinds is the timing record's answer to which analyzer is which rule's, read from registered, the one place
// that knows: each registered rule's analyzer is its rule's; staticcheck's buildir and cohere-go's own intermediate
// representation build are the intermediate representation builds; a dispatcher's analyzer, found among what the
// rules require and known by its result as the checker knows it (dispatch.IsDispatcher), is a dispatcher's walk; and
// any other analyzer, inspect or ctrlflow, is one several rules read.
func timingKinds(registered []rule.Rule) timing.Kinds {
	rules := make(map[string]string, len(registered))
	dispatchers := map[string]bool{}
	visited := map[*analysis.Analyzer]bool{}
	var visit func(analyzer *analysis.Analyzer)
	visit = func(analyzer *analysis.Analyzer) {
		if visited[analyzer] {
			return
		}
		visited[analyzer] = true
		if dispatch.IsDispatcher(analyzer) {
			dispatchers[analyzer.Name] = true
		}
		for _, required := range analyzer.Requires {
			visit(required)
		}
	}
	for _, registeredRule := range registered {
		// A rule without an analyzer never runs (check.Run refuses it), so it has no row to name.
		if registeredRule.Analyzer == nil {
			continue
		}
		rules[registeredRule.Analyzer.Name] = registeredRule.Name
		visit(registeredRule.Analyzer)
	}
	builds := map[string]bool{
		build_intermediate_representation.Analyzer.Name: true,
	}
	return func(analyzer string) (string, contract.SharedKind) {
		if ruleName, isRule := rules[analyzer]; isRule {
			return ruleName, ""
		}
		if builds[analyzer] {
			return "", contract.SharedIntermediateRepresentation
		}
		if dispatchers[analyzer] {
			return "", contract.SharedDispatcher
		}
		return "", contract.SharedAnalyzer
	}
}

// run writes the whole stream, every phase once and in order, and returns the exit code the summary states.
func (pipeline *pipeline) run() int {
	pipeline.write(provenanceRecord())
	pipeline.write(pipeline.described.record)
	// An overlay entry outside the workspace's modules makes go compile other bytes for a file there, or none, where
	// the load parses the disk's, so the run names each in words (#81c012z).
	for _, file := range pipeline.described.flagsOverlay.Outside {
		if file.Real == "" {
			pipeline.note("the overlay %s the go flags name removes %s, outside the workspace's modules, which go "+
				"then never compiles, and cohere-go checks the workspace against it as the disk holds it",
				pipeline.described.flagsOverlay.File, file.Virtual)
			continue
		}
		pipeline.note("the overlay %s the go flags name replaces %s, outside the workspace's modules, with %s, which "+
			"go compiles in its place, and cohere-go checks the workspace against it as the disk holds it",
			pipeline.described.flagsOverlay.File, file.Virtual, file.Real)
	}
	for _, unreadable := range pipeline.described.unreadable {
		pipeline.write(unreadable)
		pipeline.incomplete = true
	}

	needsTypes := pipeline.request.requests(contract.PhaseTypes) || pipeline.request.requests(contract.PhaseLint)
	// The long-line wrap waits for a load that finds the types sound, so a run that wraps loads even when no phase
	// reads the types.
	wraps := pipeline.wrapsLongLines()
	if (needsTypes || wraps) && pipeline.nothingToList() {
		pipeline.unlisted = true
		pipeline.checkNothingOurs()
		return pipeline.finish(nil)
	}
	if needsTypes || wraps {
		pipeline.session = pipeline.cacheSession(pipeline.described.workspace.Environment(),
			pipeline.described.goEnvironment, cache.FileDigests{}, pipeline.standardError)
		// The host's build keeps its packages' entries for the extra builds to restore from (#b2t9xmf).
		if pipeline.session != nil && pipeline.keepsForBuilds() {
			pipeline.session.KeepForBuilds()
			// Under `--build-dependence` the host's graph is read from the records the store keeps of the packages it
			// restores, and the records of those it checks are written beside their entries (#6a3kjvz).
			if pipeline.request.judgesDependence() && pipeline.request.requests(contract.PhaseLint) {
				pipeline.session.KeepDependenceRecords(decodeWholeRecord)
			}
			// A plain run asked for the must-check census reads its declarations-only graph's records of the packages
			// it restores instead, and writes those it builds once its walks end (#anfjtr3).
			if pipeline.mustCheckCensus != "" && !pipeline.request.judgesDependence() &&
				pipeline.request.requests(contract.PhaseLint) {
				pipeline.session.KeepDeclarationsRecords(decodeDeclarationsRecord)
			}
		}
		// Asked at the host's first restore whatever the builds, so the reason's own judgment of them is the one that
		// decides whether the host reads its store cold (#s8e6z0n).
		if pipeline.session != nil {
			pipeline.session.ReadColdWhen(pipeline.hostReadColdReason)
		}
	}
	// Every go command the run's builds need starts now, before the first load grows the heap (#sktb2y8), and is joined
	// on every way out, a return or a panic, so none outlives the run.
	defer pipeline.joinChildren()
	pipeline.startChildrenFirst()
	var loaded *load.Loaded
	var loadError error
	if (needsTypes || wraps) && pipeline.loadsBesideFix() {
		// Under `--no-fix` the first load runs beside gofmt's check, which writes nothing the load reads.
		loaded, loadError = pipeline.loadBesideFix(wraps, needsTypes)
	} else {
		pipeline.runFix(wraps)
		// The load runs after gofmt, so it reads the formatted tree, and again only when the wrap wrote a file and a
		// phase reads the types.
		if needsTypes || wraps {
			loaded, loadError = pipeline.loadWorkspace(needsTypes)
		}
	}
	loaded, loadError = pipeline.wrapAfterLoad(loaded, loadError, needsTypes)
	// The host's graph is built from the load's syntax before any rules let go of it, the rename's first pass's
	// included, for the extra builds to be judged on under `--build-dependence`.
	pipeline.buildDependenceGraph(loaded, loadError)
	// The rename reads the wrapped tree, and needs a sound load as the wrap does. When it writes, a load of what it
	// wrote is the one the types and lint phases read in place of this one.
	var linted *lintPass
	loaded, linted, loadError = pipeline.runRename(loaded, loadError)
	// The fix phase's records come before any of the types phase's, so the stream reads in phase order.
	pipeline.writeFix()
	if !needsTypes {
		// A load made for the wrap alone feeds no phase, and writes no inputs, as a run that asked for no types never
		// has.
		loaded, loadError = nil, nil
	}
	pipeline.censusMissed = pipeline.missedByCensus(loaded)
	if pipeline.typesLoaded != nil && loaded != nil {
		pipeline.typesLoaded(loaded)
	}
	pipeline.runTypes(loaded, loadError)
	pipeline.checkCensusAgainstLoad()
	// A rename that wrote loaded the written tree again, which the lint phase reads, so the graph is built again from
	// it.
	pipeline.buildDependenceGraph(loaded, loadError)
	// The inputs are those of the load the lint ran over, the final round's when a reload ran it again, and the first
	// load is let go before a reload loads again.
	loaded = pipeline.runLint(loaded, loadError, linted)
	return pipeline.finish(loaded)
}

// nothingToList reports whether the root holds no Go file of ours, by two witnesses that must both read none
// (#td4wp62): the census, which walked each module, and the index of each module's repository, read in process and
// judged by the rules go reads a tree by (project.TrackedGoFile). A root either says holds a file is listed as any root
// with files is. The census alone would turn a walk that wrongly counted nothing into a green over Go never checked,
// and no load would follow to show it (missedByCensus), so with no index to read, a module in no repository or a
// repository whose index cannot be read, the root is listed too, as it always was. When the index tracks a file go
// would read that the census never counted, the two read one tree, so one of them is wrong: the run says so as cohere's
// bug and falls short, whatever the listing then finds.
func (pipeline *pipeline) nothingToList() bool {
	if len(pipeline.described.census.OursWithAssembly()) > 0 {
		return false
	}
	tracked, witnessError := project.TrackedGoFile(pipeline.described.workspace, pipeline.described.ignores)
	if witnessError != nil {
		return false
	}
	if tracked != "" {
		pipeline.incomplete = true
		pipeline.note("the census counted no Go file of ours in the %s at %s, and the repository's index tracks %s, "+
			"which go reads, so the %s is listed as one with files; the two read one tree, so this is a bug in cohere "+
			"to report", pipeline.described.container(), pipeline.described.record.Root, tracked,
			pipeline.described.container())
		return false
	}
	return true
}

// checkNothingOurs is the fix, types and lint phases of a root with no Go file of ours (nothingToList), which never
// lists, so no go list runs and no findings cache is opened, whose keys go env answers. The fix phase
// formats no file, and the types and lint phases run over a load of no package, as they run over one go list answered
// with none at a module with no file, so the run reports them the same way: ran, over no file. The go commands the
// description started beside its census are joined, though nothing reads them.
func (pipeline *pipeline) checkNothingOurs() {
	defer pipeline.joinChildren()
	// No wrap: it waits for a load, and there is no file to wrap.
	pipeline.runFix(false)
	pipeline.writeFix()
	unlisted := &load.Loaded{}
	pipeline.runTypes(unlisted, nil)
	pipeline.runLint(unlisted, nil, nil)
}

// finish writes what follows the phases that load, the unused phase, the duplicates report, the timing record, the
// inputs record of loaded, the load the lint ran over, and the summary, and returns the exit code the summary states.
// It sweeps the project's findings store once every finding is written, so no finding waits for it, and before the
// records that say what the run spent, the timeline's end and the summary, which says what the sweep did.
// A loaded of nil, a load that failed or that no phase asked for, or a root never listed (checkNothingOurs), writes no
// inputs record.
func (pipeline *pipeline) finish(loaded *load.Loaded) int {
	pipeline.phase(contract.PhaseUnused, contract.OutcomeSkipped, 0, detailNotRequested)
	pipeline.writeDuplicates()
	storeSweep := pipeline.sweepStore()
	// The timing record, under `--timing`, once every phase that measures has run, so it holds all they spent.
	if pipeline.timing != nil {
		record := pipeline.timing.Record(timingKinds(pipeline.registered))
		record.ExtraBuildsFromSource = extraBuildsFromSource(pipeline.buildRuns)
		pipeline.write(record)
	}
	// The inputs come last before the summary, once every phase has read what it reads. A run whose load failed, or
	// that asked for none, writes no inputs, so the driver records nothing to replay for it: what a failed load
	// read is not known. Nor does a root never listed: no load named the directories a Go file added later would
	// appear in, so a record of it would replay "nothing to check" over that file; such a run, which lists nothing, is
	// cheap to run again.
	if loaded != nil {
		pipeline.write(pipeline.inputsRecord(loaded))
	}

	exitCode := exitClean
	if pipeline.findingsWritten > 0 || pipeline.incomplete {
		exitCode = exitFindings
	}
	// The timeline, under `--timeline`, is the last record before the summary, so its last stamp is the run's end. A
	// run also under `--timing` says so, since its shape is a timed run's: no cache, and the builds one at a time.
	if pipeline.request.timeline != nil {
		pipeline.request.timeline.Stamp("run.end")
		pipeline.write(pipeline.request.timeline.Record(pipeline.timing != nil))
	}
	pipeline.write(contract.SummaryRecord{
		Findings: pipeline.findingsWritten, Complete: !pipeline.incomplete, ExitCode: exitCode,
		UnguardedWorkspaceSums: pipeline.unguardedWorkspaceSums(),
		GoVersionsDiffer:       pipeline.goVersionsDifferRecord(),
		PlacedPackages:         pipeline.placedLabels(),
		PlacedPackagesChecked:  pipeline.placedChecked,
		StoreSweep:             storeSweep,
	})
	if pipeline.writeError != nil {
		return broken(pipeline.standardError, pipeline.writeError)
	}
	return exitCode
}

// extraBuildsFromSource is how many of runs' extra builds, every run after the host's, took nothing from the host's
// run, read from what each says it restored and left untouched, so the timing record's sentence can only say what
// happened (#4y4qd3z). A timed run keeps nothing for its builds (cacheSession), so each counts today; were a later
// change to let one restore, it would drop out of the count rather than be printed as checked from source. A build
// whose run has no result, which failed, is not counted.
func extraBuildsFromSource(runs []buildRun) int {
	count := 0
	for index, run := range runs {
		if index == 0 || run.result == nil {
			continue
		}
		if len(run.result.FromHost.Restored) == 0 && len(run.result.FromHost.Untouched) == 0 {
			count++
		}
	}
	return count
}

// missedByCensus is each file a package the load reached holds that the census never counted, with that package, once
// and sorted by file (#hd5bsqh): every Go file a root of the load holds, a test variant's included, and every one its
// build constraints left out, is a file go reads in the workspace, and the census counts every such file, those git
// ignores and those for another platform included, so one it never counted is one nothing of the run accounts for. The
// files left out count too, so a module whose every file builds only elsewhere, which holds no file here, is seen. A
// census of nothing beside a load of something, as at a root reached through a symbolic link, misses every file
// (#yyv7nr2). A load that failed, or that no phase asked for, has nothing to set beside the census.
func (pipeline *pipeline) missedByCensus(loaded *load.Loaded) []contract.CensusMissedFile {
	if loaded == nil {
		return nil
	}
	counted := make(map[string]bool, len(pipeline.described.census.Files))
	for _, file := range pipeline.described.census.Files {
		counted[file] = true
	}
	var missed []contract.CensusMissedFile
	for _, root := range loaded.Roots {
		// IgnoredFiles holds the package's other files the constraints left out too, a C or assembly file under cgo
		// off, which the census, of Go files alone, never counts.
		for _, file := range slices.Concat(root.GoFiles, root.IgnoredFiles) {
			if !strings.HasSuffix(file, ".go") || counted[file] {
				continue
			}
			// Marked counted, so a file several variants hold is named once, under the first that holds it.
			counted[file] = true
			missed = append(missed, contract.CensusMissedFile{Package: root.PkgPath, File: file})
		}
	}
	slices.SortFunc(missed, func(left contract.CensusMissedFile, right contract.CensusMissedFile) int {
		return strings.Compare(left.File, right.File)
	})
	return missed
}

// checkCensusAgainstLoad marks the run incomplete, and says why, when the load reached a file the census never counted
// (missedByCensus), so such a run never calls itself complete.
func (pipeline *pipeline) checkCensusAgainstLoad() {
	if len(pipeline.censusMissed) == 0 {
		return
	}
	pipeline.incomplete = true
	pipeline.note("the load reached %d Go files in the workspace at %s that its census never counted, %s in %s first, "+
		"so the run checked none of them", len(pipeline.censusMissed), pipeline.described.record.Root,
		pipeline.censusMissed[0].File, pipeline.censusMissed[0].Package)
}

// write writes one record, counting findings, unless an earlier record already could not be written.
func (pipeline *pipeline) write(record contract.Record) {
	if pipeline.writeError != nil {
		return
	}
	if writeError := pipeline.writer.Write(record); writeError != nil {
		pipeline.writeError = writeError
		return
	}
	if _, isFinding := record.(contract.FindingRecord); isFinding {
		pipeline.findingsWritten++
	}
}

// phase writes a phase record. A phase not reached is always a gap, since only a requested phase can be.
func (pipeline *pipeline) phase(
	name contract.PhaseName, outcome contract.Outcome, elapsed time.Duration, detail string,
) {
	if outcome == contract.OutcomeNotReached {
		pipeline.incomplete = true
	}
	// The duplicates report reads the lint phase's pass, so a lint phase that did not run says why the report did not.
	if name == contract.PhaseLint && outcome != contract.OutcomeRan {
		pipeline.duplicatesNotRun = "the lint phase did not run (" + detail + "), and the report reads its pass"
	}
	pipeline.write(contract.PhaseRecord{
		Name: name, Outcome: outcome, ElapsedMilliseconds: int(elapsed.Milliseconds()), Detail: detail,
	})
}

// note writes a line of prose to stderr, which the driver passes through untouched.
func (pipeline *pipeline) note(template string, values ...any) {
	noteTo(pipeline.standardError, template, values...)
}

// noteTo writes a line of prose to notes as note writes it to stderr, for an extra build, which notes into a buffer
// of its own that otherBuilds writes to stderr in the order the builds started once every build has ended
// (extraBuildRuns).
func noteTo(notes io.Writer, template string, values ...any) {
	// Ignored: a note that cannot reach stderr changes no record, and the records carry the verdict.
	_, _ = fmt.Fprintf(notes, "cohere-go: "+template+"\n", values...)
}

// severityOf is the severity a rule's findings carry, and false when the settings turn the rule off.
func (pipeline *pipeline) severityOf(name string) (contract.Severity, bool) {
	switch pipeline.settings.Rules[name].Severity {
	case settings.SeverityOff:
		return "", false
	case settings.SeverityWarning:
		return contract.SeverityWarning, true
	}
	return contract.SeverityError, true
}

// heldFix is the fix phase's record while the run holds it unwritten (pipeline.fix), from gofmt until the long-line
// wrap and the rename after the load have added to it, with what the wrap needs.
type heldFix struct {
	record contract.FixRecord

	// elapsed is the fix phase's own time, gofmt's, the wrap's and the rename's, never the load's between them but the
	// loads only a rename reads.
	elapsed time.Duration

	// wraps is whether the long-line wrap runs after the load: a run that writes, formats and has the rule on.
	wraps bool

	// formatted are the host build's readable files in scope that gofmt formatted or found formatted, the files the
	// wrap may change: never one gofmt could not format, nor a generated one, nor one outside the host's build.
	formatted []string

	// known is gofmt's verdicts, which the wrap reads and adds to before the run keeps them.
	known *format.KnownFiles

	// formatKnown and wrapKnown count the files gofmt and the wrap answered from known rather than formatting or
	// wrapping, each left as it was when the run last saw the same bytes. They are cohere-go's own account of what a
	// verdict spared, held beside the record rather than in it, since the fix record is the contract every language
	// writes and none reports such a count yet (#3hygsbr).
	formatKnown int
	wrapKnown   int
}

// runFix is the fix and format phase's gofmt: over every readable file of ours in scope (formatCandidates), the host
// build's, the ones another build compiles and the placed ones, written unless `--no-fix`, and under `--no-fix` one
// finding per file gofmt would change, at the first line it would change. It holds the phase's record unwritten in
// pipeline.fix, so the long-line wrap after the load (wrapAfterLoad) and the renames the naming rules ask for
// (runRename) can add to it, and writeFix writes it before the types phase. No other analyzer fix is applied.
func (pipeline *pipeline) runFix(wraps bool) {
	pipeline.watch(preludeFixBegan)
	defer pipeline.watch(preludeFixReturned)
	if !pipeline.request.requests(contract.PhaseFix) {
		pipeline.phase(contract.PhaseFix, contract.OutcomeSkipped, 0, detailNotRequested)
		return
	}
	started := time.Now()
	candidates := pipeline.described.formatCandidates()
	held := &heldFix{record: contract.FixRecord{
		FilesConsidered:     len(candidates),
		RefusalsByReason:    map[string]int{},
		NotFormattedReasons: map[string]int{},
		FormatScope:         pipeline.described.scopeWords(),
		ChangedFiles:        []contract.ChangedFile{},
		NotWritten:          []contract.NotWrittenFile{},
	}}
	pipeline.fix = held
	// A run that writes resolves its root once, before any phase writes: gofmt, the wrap and the rename, which
	// `--no-format` still runs. A check writes nothing and asks nothing of it.
	if !pipeline.request.switches["no-fix"] {
		pipeline.writeRoot = pipeline.resolveWriteRoot()
	}
	if pipeline.request.switches["no-format"] {
		held.record.FormatScope = noFormatScope
		held.record.FormattingNotChecked = noFormatNotChecked
		held.elapsed = time.Since(started)
		return
	}

	severity, reported := pipeline.severityOf(ruleRequireFormatting)
	held.known = pipeline.knownFiles()
	held.wraps = wraps
	// The editor's save formats in memory and writes nothing (runStdin).
	saves := pipeline.request.stdinPath != ""
	result := format.Run(candidates, format.Options{
		Write:          !pipeline.request.switches["no-fix"] && !saves,
		KeepOutput:     saves,
		Root:           pipeline.writeRoot,
		SingleThreaded: pipeline.request.switches["single-threaded"],
		Known:          held.known,
		Held:           pipeline.held,
	})
	held.formatKnown = result.Known
	// Another run over the tree formatted each of these first, so gofmt found nothing to do. What follows starts from
	// the bytes the run holds, so it holds these as if it had written them: a wrap made from the older bytes would be
	// refused as made from a file that changed.
	for _, file := range result.FormattedFirst {
		pipeline.reread(file)
	}
	// Neither a file gofmt could not format nor a generated one is the wrap's to change.
	skipped := map[string]bool{}
	for _, generated := range result.Generated {
		skipped[generated] = true
	}
	for _, notFormatted := range result.NotFormatted {
		skipped[notFormatted.File] = true
	}
	// Nor is a file gofmt's write was withheld from: it holds bytes gofmt would change, which the wrap must not read
	// as gofmt's output, and it is not this run's to write. Its finding is reported below, as a check reports it.
	for _, withheld := range result.Withheld {
		skipped[withheld.File] = true
		pipeline.withhold(withheld.File, withheld.RealPath)
	}
	// The wrap reads the host's load, so it is given the host build's files alone, never one only another build or a
	// placed package's build compiles.
	for _, file := range candidates {
		if !skipped[file] && pipeline.described.inScopeSet[file] {
			held.formatted = append(held.formatted, file)
		}
	}
	for _, changed := range result.Changed {
		// A save's file is rewritten in memory, as a run that writes rewrites it on disk.
		if changed.Written || changed.Output != nil {
			held.record.FilesRewritten++
			held.record.FilesReformatted++
			held.record.ChangedFiles = append(held.record.ChangedFiles,
				contract.ChangedFile{File: changed.File, FixedBy: map[string]int{}, Formatted: true})
			pipeline.hold(changed)
			continue
		}
		if reported {
			pipeline.write(contract.FindingRecord{
				Source:      contract.SourceFormat,
				File:        changed.File,
				Line:        changed.FirstDifferingLine,
				Column:      1,
				Severity:    severity,
				Rule:        ruleRequireFormatting,
				MessageId:   notFormattedMessageId,
				Message:     notFormattedMessage,
				Fixes:       []contract.Edit{},
				Suggestions: []contract.Suggestion{},
			})
		}
	}
	for _, notFormatted := range result.NotFormatted {
		// Keyed by kind ("it does not parse"), so one count reads as one fact; the file and the whole reason
		// go to stderr, where a reader can find which file it was.
		kind, _, _ := strings.Cut(notFormatted.Reason, ":")
		held.record.NotFormattedReasons[kind]++
		held.record.FilesNotFormatted++
		// A file nobody could format is one whose formatting nobody knows, so a run over it is not complete.
		pipeline.incomplete = true
		pipeline.note("%s was not formatted: %s", notFormatted.File, notFormatted.Reason)
	}
	held.elapsed = time.Since(started)
}

// writeFix writes the fix phase's record and its phase record, once the wrap and the rename after the load have added
// to them, and keeps gofmt's verdicts and the wrap's for the next run. Every file a write was withheld from is named on
// the record and on stderr, and makes the run incomplete: its fixes were not made, and a run that says nothing of
// them would read as one that fixed everything it could.
func (pipeline *pipeline) writeFix() {
	if pipeline.fix == nil {
		return
	}
	for _, file := range slices.Sorted(maps.Keys(pipeline.withheld)) {
		pipeline.fix.record.NotWritten = append(pipeline.fix.record.NotWritten,
			contract.NotWrittenFile{File: file, RealPath: pipeline.withheld[file]})
		pipeline.incomplete = true
		pipeline.note("%s was not written: it is reached through a link to %s, outside the root, so its fixes are "+
			"withheld and its findings stand", file, pipeline.withheld[file])
	}
	pipeline.keepKnownFiles(pipeline.fix.known)
	pipeline.write(pipeline.fix.record)
	pipeline.phase(contract.PhaseFix, contract.OutcomeRan, pipeline.fix.elapsed, "")
}

// resolveWriteRoot is the WriteRoot of the root the run was given, refusing every file the census left out of what is
// ours, so no writer, one added later included, writes a file the project declares not its own (#en9z6vh). A root
// that cannot be resolved, which the run has already read, leaves the zero WriteRoot, so every write is withheld and
// named rather than made blind.
func (pipeline *pipeline) resolveWriteRoot() write_root.WriteRoot {
	writeRoot, rootError := write_root.New(pipeline.described.workspace.Root)
	if rootError != nil {
		pipeline.note("the root could not be resolved, so no fix is written: %v", rootError)
		return writeRoot
	}
	excluded := make(map[string]string, len(pipeline.described.census.Excluded))
	for _, exclusion := range pipeline.described.census.Excluded {
		excluded[exclusion.File] = exclusion.Reason
	}
	return writeRoot.Excluding(excluded)
}

// withhold keeps file, a write refused since its real path is outside the root, for writeFix to name.
func (pipeline *pipeline) withhold(file string, realPath string) {
	if pipeline.withheld == nil {
		pipeline.withheld = map[string]string{}
	}
	pipeline.withheld[file] = realPath
}

// wrapsLongLines is whether the fix phase wraps the long-line rule's findings: only in a run that writes, formats and
// asks for fixes, so neither `--no-fix`, `--no-format` nor `--format-only` gets one, and only while the registry holds
// the rule and the settings leave it on, so the fix never acts for a rule that reports nothing.
func (pipeline *pipeline) wrapsLongLines() bool {
	if !pipeline.request.requests(contract.PhaseFix) || pipeline.request.switches["no-fix"] ||
		pipeline.request.switches["no-format"] || pipeline.request.switches["format-only"] {
		return false
	}
	if _, on := pipeline.severityOf(consistency_no_long_line.Name); !on {
		return false
	}
	return slices.ContainsFunc(pipeline.registered, func(registered rule.Rule) bool {
		return registered.Name == consistency_no_long_line.Name
	})
}

// knownFilesLabel names gofmt's verdicts among what the findings cache keeps.
const knownFilesLabel = "gofmt verdicts"

// knownFiles is gofmt's verdicts the findings cache kept from an earlier run, nil without the cache or its store, so
// a run under `--no-cache` neither reads nor keeps them.
func (pipeline *pipeline) knownFiles() *format.KnownFiles {
	if pipeline.session == nil || !pipeline.session.HasStore() {
		return nil
	}
	encoded, _ := pipeline.session.Kept(pipeline.session.KeyFor(knownFilesLabel))
	return format.DecodeKnownFiles(encoded)
}

// keepKnownFiles keeps gofmt's verdicts for the next run, and writes nothing when they are the ones the run read.
func (pipeline *pipeline) keepKnownFiles(known *format.KnownFiles) {
	if known == nil || !known.Changed() {
		return
	}
	encoded, encodeError := known.Encode()
	if encodeError == nil {
		encodeError = pipeline.session.Keep(pipeline.session.KeyFor(knownFilesLabel), encoded)
	}
	if encodeError != nil {
		pipeline.note("the findings cache could not keep gofmt's verdicts, so the next run formats every file: %v",
			encodeError)
	}
}

// hold makes the bytes the run holds of a file the fix phase changed the bytes the change left: the output itself for
// a save, which formats in memory (format.Options.KeepOutput), and the disk's, read again, for a run that wrote it.
func (pipeline *pipeline) hold(changed format.ChangedFile) {
	if changed.Output != nil {
		pipeline.described.contents[changed.File] = changed.Output
		pipeline.heldChanged()
		return
	}
	pipeline.reread(changed.File)
}

// reread reads a file the fix phase just rewrote, so the suppression comments lint reads are on the lines the
// load and the rules see: gofmt can join blank lines, which moves every line below.
//
// A process that refuses writes, the editor's save (format.RefuseWrites), rewrote nothing, and the file it names holds
// what the editor has not saved, so it reads nothing again: the disk's bytes would take the place of the buffer. A
// write it was asked for anyway was refused, and the bytes it holds are the ones that stand.
func (pipeline *pipeline) reread(file string) {
	if format.WritesRefused() {
		return
	}
	// Whether the read finds the file or not, the bytes the run holds of it are no longer the ones it fingerprinted.
	pipeline.heldChanged()
	contents, readError := os.ReadFile(file)
	if readError != nil {
		// Without its contents the file gets no suppression index, so its findings are kept rather than
		// withheld by directives on lines that may have moved.
		delete(pipeline.described.contents, file)
		pipeline.note("%s was rewritten and could not be read again, so its //cohere:ignore comments are not "+
			"read: %v", file, readError)
		return
	}
	pipeline.described.contents[file] = contents
}

// heldChanged starts the run's fingerprints over, since the bytes they were read from have changed: a load after it
// reads every directory again from the bytes the change left, and keeps what it reads for the loads after it. The
// pattern walks start over with them, so the builds take no walk a load made before the change (#vnb7btx), and so does
// where each file's package clause says it is.
func (pipeline *pipeline) heldChanged() {
	pipeline.fingerprints = load.NewFingerprints()
	pipeline.walks = load.NewPackageWalks()
	pipeline.clauses = newClauseFiles(pipeline.described.contents, pipeline.request.switches["single-threaded"])
}

// held is the bytes the run holds for file, as load.Held asks: described.contents, every readable file in scope as it
// is on disk, since describeProject read it and each write after was reread (reread). Every reader that would open a
// file again reads it here instead: gofmt's check, the load, a rule through sourceReader, and the findings cache's keys
// (cacheSession, #1sxhadk). The one time the map runs ahead of the disk is inside the rename, whose askedOver sets a
// file to the rewrite before writeRenamed writes and rereads it, and there the rename's loads read the disk and its
// rules read the rewrite from the overlay first. The editor's save is the other: its one file is the buffer, and
// gofmt's and the wrap's output of it, never the disk's. described.contents is written only on the main goroutine,
// between phases, and the goroutines of gofmt, the load and the rules read it only while that goroutine waits for them,
// so it is never read while it is written and takes no lock. The rules beside the load (speculativeLint) read it while
// the main goroutine runs the long-line wrap, which stops them before its first reread, and under `--no-fix` gofmt's
// check reads it on a goroutine of its own beside the first load and those rules, and writes none of it
// (loadsBesideFix).
func (pipeline *pipeline) held(file string) ([]byte, bool) {
	contents, isHeld := pipeline.described.contents[file]
	return contents, isHeld
}

// sourceReader is what a rule's pass.ReadFile reads through over a load that parsed overlay's bytes in place of the
// disk's and rewritten's in place of a cgo output's: a file's bytes in overlay, else in rewritten, else the bytes the
// run holds for it, else the disk, so a rule reads the bytes the load parsed without reading a file it holds again.
// The run holds each readable file in scope as every load after the fix phase's writes parsed it, since each write is
// reread before the next load (reread), and the rename's proof overlays its rewrite, which askedOver gives here. A
// file it holds nothing for, a dependency's, a cgo output the load did not rewrite, one outside the scope or one whose
// reread failed, is read from disk, where the load read it. The bytes are shared rather than copied, which holds while
// every reader only reads them, as every analyzer does.
func (pipeline *pipeline) sourceReader(
	overlay map[string][]byte,
	rewritten *load.Rewritten,
) func(file string) ([]byte, error) {
	return func(file string) ([]byte, error) {
		if contents, overlaid := overlay[file]; overlaid {
			return contents, nil
		}
		// A cgo output the load rewrote differs from the build cache's file in its `//line` directives' paths, so
		// the offsets its syntax holds are into the rewritten bytes alone.
		if contents, isRewritten := rewritten.Lookup(file); isRewritten {
			return contents, nil
		}
		if contents, isHeld := pipeline.held(file); isHeld {
			return contents, nil
		}
		return os.ReadFile(file)
	}
}

// runTypes is the types phase: every list, parse and type error the load met is a compiler finding, but those it
// withheld in a dependency the cgo tool would translate, which the record names instead, as it counts the
// dependency's declarations the rules were given without what reaches cgo, and every file in scope that no
// analyzed package holds is a file nothing saw.
func (pipeline *pipeline) runTypes(loaded *load.Loaded, loadError error) {
	if !pipeline.request.requests(contract.PhaseTypes) {
		pipeline.phase(contract.PhaseTypes, contract.OutcomeSkipped, 0, detailNotRequested)
		return
	}
	if loadError != nil {
		pipeline.phase(contract.PhaseTypes, contract.OutcomeNotReached, 0, "the load failed: "+oneLine(loadError))
		return
	}
	for _, diagnostic := range loaded.Diagnostics {
		pipeline.write(pipeline.compilerFinding(diagnostic))
	}
	withoutRecord := pipeline.filesWithoutRecord(loaded)
	if len(withoutRecord) > 0 {
		pipeline.incomplete = true
	}
	withheld := make([]contract.WithheldFile, 0, len(loaded.WithheldInDependencyCgo))
	for _, each := range loaded.WithheldInDependencyCgo {
		if each.Errors < 1 {
			// Invariant: load's withheldErrors makes an entry only by counting an error it withheld, so a file with
			// none is a bug in the load, and written it would read as a file withheld for nothing. A panic ends the
			// stream before its summary, which the driver reports as a child that checked nothing.
			panic(fmt.Sprintf("go_language: %s is withheld with %d type errors", each.File, each.Errors))
		}
		withheld = append(withheld, contract.WithheldFile{Package: each.Package, File: each.File, Errors: each.Errors})
	}
	// The build text says what ran: go list, and for a project with cgo of its own go list -compiled, whose cgo tool
	// translated the packages with cgo files, or that nothing did, at a root never listed (checkNothingOurs). It reads
	// the same with the findings cache or without, so a run under `--no-cache` writes the same record.
	build := "go list -deps with go test's variants built here, each package type-checked from source unless the " +
		"findings cache holds its export data"
	if loaded.CgoTranslated {
		build = "go list -deps with go test's variants built here, cgo translated by go list -compiled for the " +
			"packages with cgo files, each package type-checked from source unless the findings cache holds its " +
			"export data"
	}
	build = fmt.Sprintf("%s: %d packages, %d in the workspace", build, loaded.PackagesLoaded,
		loaded.PackagesInWorkspace)
	switch {
	case pipeline.unlisted && pipeline.described.workspace.FromWorkspace:
		build = "nothing listed: no module of the workspace holds a Go file of ours, so go list never ran"
	case pipeline.unlisted:
		build = "nothing listed: the module holds no Go file of ours, so go list never ran"
	}
	pipeline.write(contract.TypesRecord{
		Diagnostics:                       len(loaded.Diagnostics),
		Files:                             pipeline.filesTypeChecked(loaded),
		ElapsedMilliseconds:               int(loaded.Elapsed.Milliseconds()),
		FilesWithoutRecord:                withoutRecord,
		Build:                             build,
		CensusMissed:                      pipeline.censusMissed,
		WithheldInDependencyCgo:           withheld,
		WithheldDependencyCgoDeclarations: loaded.WithheldDependencyCgoDeclarations,
		CgoTranslation: contract.CgoTranslation{
			Packages:     loaded.CgoTranslatedPackages,
			Milliseconds: int(loaded.CgoTranslationElapsed.Milliseconds()),
		},
		Memory:          pipeline.memory,
		HeadersUnshared: pipeline.reads.HeadersUnshared(),
	})
	pipeline.phase(contract.PhaseTypes, contract.OutcomeRan, loaded.Elapsed, "")
}

// filesTypeChecked counts the distinct files in scope that the analyzed packages hold. A file the project record names
// as excluded is type-checked with its package all the same, and never counted, so a run with none in scope reads 0
// files. It reads GoFiles, the files as written, since a translated cgo package's CompiledGoFiles are generated files
// in the build cache.
func (pipeline *pipeline) filesTypeChecked(loaded *load.Loaded) int {
	seen := map[string]bool{}
	for _, analyzedPackage := range loaded.Packages {
		for _, file := range analyzedPackage.GoFiles {
			if pipeline.described.inScopeSet[file] {
				seen[file] = true
			}
		}
	}
	return len(seen)
}

// compilerFinding is one load diagnostic as a finding. go/types has no stable public code for its errors, so
// the rule is empty and the messageId is the diagnostic's kind. A diagnostic that names no file is placed at
// the root's go.work or go.mod, and a missing line or column at 1, because the driver refuses a finding
// with no position and an error is never dropped for lack of one.
func (pipeline *pipeline) compilerFinding(diagnostic load.Diagnostic) contract.FindingRecord {
	file := diagnostic.File
	if file == "" {
		file = pipeline.described.manifest
	}
	return contract.FindingRecord{
		Source:      contract.SourceCompiler,
		File:        file,
		Line:        max(diagnostic.Line, 1),
		Column:      max(diagnostic.Column, 1),
		Severity:    contract.SeverityError,
		Rule:        "",
		MessageId:   string(diagnostic.Kind),
		Message:     diagnostic.Message,
		Fixes:       []contract.Edit{},
		Suggestions: []contract.Suggestion{},
	}
}

// filesWithoutRecord are the files in scope that the project record called ours and nothing type-checked, each
// once and sorted, from three sources that each catch what the others may not: the load's Unseen, which no package
// holds though the constraints would build them; any file the load excluded that the project record did not name,
// since the two judging a file differently must show as a gap; and any readable file in scope that no analyzed
// package holds, cohere-go's own check, which needs nothing from the load but its packages.
func (pipeline *pipeline) filesWithoutRecord(loaded *load.Loaded) []string {
	named := map[string]bool{}
	for _, excluded := range pipeline.described.record.Excluded {
		named[excluded.File] = true
	}
	held := map[string]bool{}
	for _, analyzedPackage := range loaded.Packages {
		for _, file := range analyzedPackage.GoFiles {
			held[file] = true
		}
	}
	candidates := slices.Clone(loaded.Unseen)
	for _, excluded := range loaded.Excluded {
		if !named[excluded.File] {
			candidates = append(candidates, excluded.File)
		}
	}
	for _, file := range pipeline.described.readable() {
		if !held[file] {
			candidates = append(candidates, file)
		}
	}
	withoutRecord := []string{}
	for _, file := range candidates {
		if pipeline.described.inScopeSet[file] {
			withoutRecord = append(withoutRecord, file)
		}
	}
	slices.Sort(withoutRecord)
	return slices.Compact(withoutRecord)
}

// oneLine is an error on one line, for a phase record's detail, which prints inside one line.
func oneLine(cause error) string {
	return strings.Join(strings.Fields(cause.Error()), " ")
}

// workPool is the run's one set of slots, which every load and check of the run shares, the host's and every extra
// build's, so builds side by side never run more work at once than the run has cores (#ckm0hsp): one slot per core,
// or one under `--single-threaded`, which asks for one thing at a time.
func (pipeline *pipeline) workPool() *bounded.Pool {
	pipeline.poolMaking.Do(func() {
		size := runtime.GOMAXPROCS(0)
		switch {
		case pipeline.poolSizeForced > 0:
			size = pipeline.poolSizeForced
		case pipeline.request.switches["single-threaded"]:
			size = 1
		}
		pipeline.pool = bounded.NewPool(size)
		pipeline.poolsMade++
		if pipeline.poolObserve != nil {
			pipeline.pool.Observe(pipeline.poolObserve)
		}
	})
	return pipeline.pool
}
