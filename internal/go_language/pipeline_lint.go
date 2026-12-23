package go_language

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/duplicate_functions"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/canonical_function_hash"
	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules"
	"github.com/system-inc/cohere/internal/go_language/rules/standing_presence"
	"github.com/system-inc/cohere/internal/go_language/suppression"
	"github.com/system-inc/cohere/internal/go_language/timeline"
)

// lintSuppressionRules are suppression's two rules, which run in the lint phase on the directives themselves.
var lintSuppressionRules = []string{suppression.RuleNoUnusedIgnore, suppression.RuleRequireIgnoreReason}

// runLint is the lint phase: the rules the settings leave on, over the analyzed packages, after a load with no
// type error. Findings outside the scope or in an excluded file are dropped, then the //cohere:ignore comments
// in the files in scope withhold what they cover and report what is wrong with them. A generated file is in
// scope like any other: the driver itself withholds our own rules' findings there and counts them, and a vet or
// tools finding there is still a bug in what ships, so it is written. earlier is the pass the rename already ran
// over this load, written as it is, or nil to run one here. It returns the load its pass ran over: loaded, or the last
// a reload loaded again (reloadedPass), which the inputs record reads.
//
// Unless `--host-build-only` narrows the run to the host's build, every other build the census needs checks what can
// differ from the host's, read beside the host's pass before anything is written, and the phase writes the merge of
// every build's findings (#72n9mq0, #qqyq61s): the findings, the withheld counts and the crashes are every build's,
// merged; another build's type errors are written as the compiler's findings, since the host's lint ran only on a host
// load without any; and the lint record names each build.
func (pipeline *pipeline) runLint(loaded *load.Loaded, loadError error, earlier *lintPass) *load.Loaded {
	if !pipeline.request.requests(contract.PhaseLint) {
		pipeline.phase(contract.PhaseLint, contract.OutcomeSkipped, 0, detailNotRequested)
		return loaded
	}
	if loadError != nil {
		pipeline.abandonSpeculation()
		pipeline.phase(contract.PhaseLint, contract.OutcomeNotReached, 0, "the load failed: "+oneLine(loadError))
		return loaded
	}
	if count := len(loaded.Diagnostics); count > 0 {
		// Whatever the rules beside the load found is dropped unread, as main never ran them. No extra build runs
		// either, so none writes its packs, and a host that read its store cold for packs missing reads it cold again
		// each run until it is clean (hostReadColdReason). That costs only the restore of its export data: a host with
		// type errors runs no rule and saves nothing either way.
		pipeline.abandonSpeculation()
		detail := fmt.Sprintf("types bailed: %d type errors, so lint findings against wrong semantics would be noise",
			count)
		if !pipeline.request.requests(contract.PhaseTypes) {
			detail = fmt.Sprintf("the load found %d type errors, so lint findings against wrong semantics would be "+
				"noise; run with --types to see them", count)
		}
		pipeline.phase(contract.PhaseLint, contract.OutcomeNotReached, 0, detail)
		return loaded
	}

	started := time.Now()
	pass := earlier
	if pass == nil && pipeline.speculation != nil {
		ran := pipeline.speculativePass()
		pass = &ran
	}
	if pass == nil {
		ran := pipeline.lint(loaded)
		pass = &ran
		// The pass ran here, so its own time is this phase's; one beside the load is counted only from here, so the
		// phases still follow one another as they read.
		started = time.Now()
	}
	// The load the pass ran over: loaded, or the last a reload loaded again (reloadedPass).
	reloaded, lintedLoad := pipeline.reloadedPass(*pass, loaded)
	pass = &reloaded
	if pass.checkError != nil {
		pipeline.note("the rules could not run: %v", pass.checkError)
		pipeline.phase(contract.PhaseLint, contract.OutcomeNotReached, 0,
			"the rules could not run: "+oneLine(pass.checkError))
		return lintedLoad
	}
	result := pass.result
	var verdict *buildsVerdict
	var outcome suppressedFindings
	if pipeline.request.checksEveryBuild() {
		// The host's reads, pass.result.Reads, are what an extra build will restore a package by (#b2t9xmf). Their
		// type-read walks run beside the host's lint and past its end, so otherBuilds waits for every one before any
		// build decides anything (wholeReads); a run with no extra builds never waits, so the host's verdict never
		// pays for them. A build started while the host's walks run would wait on each package's walk the same way.
		if runs := pipeline.otherBuilds(lintedLoad, pass); len(runs) > 0 {
			ran := make([]string, 0, len(pass.enabled))
			for _, enabledRule := range pass.enabled {
				ran = append(ran, enabledRule.Name)
			}
			verdict = pipeline.mergeBuildRuns(runs, ran)
			pipeline.request.timeline.Stamp("merge.end")
			outcome = suppressedFindings{
				account:           verdict.merged.account,
				kept:              verdict.merged.kept,
				directiveFindings: verdict.merged.directiveFindings,
				withheldByRule:    verdict.merged.withheldByRule,
			}
			for _, typeError := range verdict.merged.typeErrors {
				pipeline.write(pipeline.compilerFinding(typeError))
			}
		}
	}
	// With no builds merged, none ran or they failed, the host's own suppression is the phase's.
	if verdict == nil {
		outcome = pass.outcome()
	}
	// Each placed package's build checks its files where they compile, and its findings join the phase's (#hkd0np1).
	var placed placedOutcome
	if len(pipeline.described.placed) > 0 {
		ran := make([]string, 0, len(pass.enabled))
		for _, enabledRule := range pass.enabled {
			ran = append(ran, enabledRule.Name)
		}
		placed = pipeline.lintPlaced(ran)
		outcome.kept = append(slices.Clone(outcome.kept), placed.suppressed.kept...)
		outcome.directiveFindings = append(slices.Clone(outcome.directiveFindings),
			placed.suppressed.directiveFindings...)
		withheld := maps.Clone(outcome.withheldByRule)
		if withheld == nil {
			withheld = map[string]int{}
		}
		for name, count := range placed.suppressed.withheldByRule {
			withheld[name] += count
		}
		outcome.withheldByRule = withheld
		for _, compiler := range placed.compiler {
			pipeline.write(compiler)
		}
	}

	// The run's account is its own, since the outcome's may be the host's pass's, which a rename read too.
	account := findings_account.New()
	account.Join(outcome.account)
	account.Join(placed.suppressed.account)
	findings := make([]contract.FindingRecord, 0, len(outcome.kept)+len(outcome.directiveFindings))
	for _, kept := range outcome.kept {
		severity, _ := pipeline.severityOf(kept.Rule)
		findings = append(findings, ruleFinding(kept, severity))
	}
	for _, directiveFinding := range outcome.directiveFindings {
		severity, on := pipeline.severityOf(directiveFinding.Rule)
		if !on {
			account.Dropped(findings_account.RuleOff, directiveFinding.Rule, directiveFinding.File, 1)
			continue
		}
		findings = append(findings, contract.FindingRecord{
			Source:      contract.SourceRule,
			File:        directiveFinding.File,
			Line:        directiveFinding.Line,
			Column:      directiveFinding.Column,
			Severity:    severity,
			Rule:        directiveFinding.Rule,
			MessageId:   directiveFinding.MessageId,
			Message:     directiveFinding.Message,
			Fixes:       []contract.Edit{},
			Suggestions: []contract.Suggestion{},
		})
	}
	slices.SortStableFunc(findings, func(left contract.FindingRecord, right contract.FindingRecord) int {
		return cmp.Or(
			cmp.Compare(left.File, right.File),
			cmp.Compare(left.Line, right.Line),
			cmp.Compare(left.Column, right.Column),
			cmp.Compare(left.Rule, right.Rule),
		)
	})
	for _, finding := range findings {
		pipeline.write(finding)
		account.Printed(finding.Rule, finding.File, 1)
	}
	pipeline.findingsAccount = account

	pipeline.systemCache.failedAt(pipeline.session)
	// Every build has read and written the system cache's store by now, so a trim takes nothing from under a build of
	// this run. A run under `--timing` reads no cache, so it trims none either, and has no system cache to say it
	// did not keep.
	systemCacheNotKept := ""
	if pipeline.timing == nil {
		pipeline.systemCache.trim()
		systemCacheNotKept = pipeline.systemCache.notKeptReason()
	}
	record := pipeline.lintCoverage(result, findings, pass.turnedOff, notConfigured(pass.enabled))
	if verdict != nil {
		// Written above as compiler findings, so the record counts every finding record of the phase (#rw6tg3a).
		record.TypeErrors = len(verdict.merged.typeErrors)
	}
	record.WithheldBySuppression = outcome.withheldByRule
	record.WithheldAsGenerated = withPlacedCounts(result.WithheldAsGenerated, placed.withheldAsGenerated)
	record.WithheldAsCopied = withPlacedCounts(result.WithheldAsCopied, placed.withheldAsCopied)
	settled := account.Settle(pipeline.described.inCensus)
	record.FindingsAccount = findingsAccountRecord(settled)
	if len(settled.Unaccounted) > 0 {
		pipeline.incomplete = true
	}
	// The placed builds' compiler findings were written above, so the record counts every finding record of the phase.
	record.TypeErrors += len(placed.compiler)
	record.Cache = contract.LintCache{
		On:              result.Cache.On,
		Hit:             result.Cache.Hit,
		FromSystemCache: result.Cache.FromSystemCache,
		Missed:          result.Cache.Missed,
		Written:         result.Cache.Written,
		Unstorable:      result.Cache.Unstorable,
		FactsDropped:    result.Cache.FactsDropped,
		FactsSkipped:    result.Cache.FactsSkipped,
		Waves:           result.Cache.Waves,
		Reloads:         result.Cache.Reloads,
		ReloadRounds:    result.Cache.ReloadRounds,
		Replays:         result.Replays,
		Problems:        len(result.Cache.Problems),
		WriteFailed:     result.Cache.WriteFailed,

		SystemCacheWritten: result.Cache.SystemCacheWritten,
		SystemCacheOff:     pipeline.systemCache.off,
		SystemCacheNotKept: systemCacheNotKept,

		HostReadCold: contract.HostReadColdReason(result.Cache.HostReadCold),
	}
	if record.Cache.SystemCacheNotKept != "" {
		pipeline.note("the system cache was not kept: %s", record.Cache.SystemCacheNotKept)
	}
	if counted := result.Cache.DependenceRecords; counted != nil {
		record.Cache.DependenceRecords = &contract.DependenceRecords{Read: counted.Read, Written: counted.Written,
			Backfilled: counted.Backfilled, AliasSkipped: counted.AliasSkipped, Unreadable: counted.Unreadable,
			DroppedAfterBackfill: counted.DroppedAfterBackfill, AliasRead: counted.AliasRead,
			StandardLibraryRead:       counted.StandardLibraryRead,
			StandardLibraryWritten:    counted.StandardLibraryWritten,
			StandardLibraryUnreadable: counted.StandardLibraryUnreadable}
	}
	// The standard library's records are written once its side load has ended, after the host's counts were taken
	// (awaitStandardLibrary), so their failed writes, and the note of the first, are counted here.
	if pipeline.dependence != nil && pipeline.dependence.standardLibrary != nil &&
		pipeline.dependence.standardLibrary.writeFailed > 0 {
		record.Cache.WriteFailed += pipeline.dependence.standardLibrary.writeFailed
		record.Cache.Problems++
	}
	for _, problem := range result.Cache.Problems {
		pipeline.note("the findings cache: %s", problem)
	}
	if verdict != nil {
		record.Crashes = make([]contract.Crash, 0, len(verdict.merged.crashes))
		for _, crash := range verdict.merged.crashes {
			record.Crashes = append(record.Crashes, contract.Crash{File: crash.File, Error: crash.Error})
		}
		record.Builds = verdict.records
		// The host's problems and failed writes are counted above, from its result, the first run's; each other
		// build's problems are noted under its name as it ends (extraBuildRun), and they and its failed writes are
		// counted here, so the record holds every note the cache made and every write it lost.
		for _, run := range pipeline.buildRuns[1:] {
			if run.result != nil {
				record.Cache.Problems += len(run.result.Cache.Problems)
				record.Cache.WriteFailed += run.result.Cache.WriteFailed
				record.Cache.FromSystemCache += run.result.Cache.FromSystemCache
				record.Cache.SystemCacheWritten += run.result.Cache.SystemCacheWritten
				record.Cache.Packs = summedPacks(record.Cache.Packs, run.result.Cache.Packs)
			}
		}
		record.BuildsAtOnce = pipeline.buildsAtOnce
		record.BuildsPoolSize = pipeline.workPool().Size()
		record.BuildsWidthLiveBytes = pipeline.buildsWidthLiveBytes
		record.BuildsWidthBuildBytes = pipeline.buildsWidthBuildBytes
		if pipeline.buildsWidthBuildBytes > 0 {
			record.BuildsWidthPeakFactor = pipeline.buildPeakFactor()
		}
		record.BuildsWidthSlack = pipeline.buildsWidthSlack
		record.BuildsWidthFromHostLive = pipeline.buildsWidthFromHostLive
		pipeline.recordBuildsPeakProblems(&record)
	}
	// A rule that did not finish on a placed package leaves it unchecked, as one on the host's does.
	for _, crash := range placed.crashes {
		record.Crashes = append(record.Crashes, contract.Crash{File: crash.File, Error: crash.Error})
	}
	if len(record.Crashes) > 0 {
		pipeline.incomplete = true
	}
	elapsed := pass.elapsed + time.Since(started)
	if pipeline.duplicatesRequested() {
		pipeline.duplicates = pipeline.duplicatesReport(result)
	}
	record.ElapsedMilliseconds = int(elapsed.Milliseconds())
	record.MemoryLimitRaisedTo = raisedMemoryLimit(pipeline.memory, currentMemoryLimit())
	// Every load of the run has ended, the builds' too, so every go command a load started is counted.
	record.ChildProcessesAfterLoadNamed = pipeline.described.children.Late()
	record.ChildProcessesAfterLoad = len(record.ChildProcessesAfterLoadNamed)
	pipeline.write(record)
	pipeline.phase(contract.PhaseLint, contract.OutcomeRan, elapsed, "")
	return lintedLoad
}

// lintPass is the lint phase's rules over one load before any record is written: what they found, the findings in
// scope the //cohere:ignore comments left, and how long that took, or why the rules could not run.
type lintPass struct {
	result    *check.Result
	enabled   []rule.Rule
	turnedOff []string

	// outcome applies the //cohere:ignore comments to the findings in scope the first time it is called, and returns
	// that each time after. It is computed only when read, since a run whose builds merge suppresses the host's
	// findings again in the merge (outcomeOf) and never reads this one.
	outcome func() suppressedFindings

	checkError error
	elapsed    time.Duration

	// declarations is the pass's declarations-only graph for the must-check census on a plain run, built in its walks
	// (plainDeclarations), nil in any other run.
	declarations *plainDeclarations
}

// lint runs the rules the settings leave on over loaded's packages with a file in scope, through the findings cache
// when the run has one and has not renamed, keeps the findings in scope, and applies the //cohere:ignore comments to
// them. The run's own loads analyze only those already (loadWorkspace); the rename's cannot, since its plan reads
// every reference, so a load it proved, which the lint phase reads after it wrote, is narrowed here, and with no
// findings cache, which a renamed run reads none of.
func (pipeline *pipeline) lint(loaded *load.Loaded) lintPass {
	analyzed := slices.DeleteFunc(slices.Clone(loaded.Packages), func(each *packages.Package) bool {
		return !pipeline.described.hasFileInScope(each)
	})
	// The host's reads, recorded only when the run has extra builds to restore packages into, collects the standard
	// library's table or keeps a system cache (recordsReadsOf), walked in the load's slots below its work.
	return pipeline.lintPackages(analyzed, loaded.Rewritten,
		func(each *packages.Package) []string { return loaded.Withheld[each].Declarations },
		check.Options{Withheld: loaded.Withheld, Bodiless: loaded.Bodiless, Reads: loaded.Reads,
			WalkSlots: loaded.WalkSlots, FolderPackages: loaded.FolderPackages, Translations: loaded.Translations})
}

// lintPackages is lint over the packages to analyze, with what the load gives the run in options: its Withheld once
// it has returned, or the Ready and Abandon of a pass beside it. rewritten is the load's rewritten cgo outputs, which
// the rules read in place of the build cache's (see sourceReader), and withheldOf what the load withheld of a package
// once it is final, which a plain run's must-check census reads (plainDeclarations).
func (pipeline *pipeline) lintPackages(
	analyzed []*packages.Package,
	rewritten *load.Rewritten,
	withheldOf func(*packages.Package) []string,
	options check.Options,
) lintPass {
	started := time.Now()
	enabled, turnedOff := pipeline.enabledRules()
	session := pipeline.session
	if pipeline.renamed {
		session = nil
	}
	options.SingleThreaded = pipeline.request.switches["single-threaded"]
	options.Cache = session
	// A generated file our own generator writes is judged, and one another party's tool writes withheld (#fbvjw2m).
	options.Root = pipeline.described.workspace.Root
	options.DiskReads = pipeline.described.diskReads
	// The host's run keeps its packages' entries for the extra builds to restore from, only when there are any.
	options.KeepForBuilds = session != nil && options.Reads != nil && pipeline.keepsForBuilds()
	options.Pool = pipeline.workPool()
	options.Platform = platformOf(pipeline.described.goEnvironment)
	options.KeptDependence, options.DependenceJoining = pipeline.keptDependence, pipeline.dependenceJoining
	// The lint pass is the load's last reader of the packages' syntax: a rename loads the tree again to plan over,
	// and what follows reads the files' contents the project description holds, and the types.
	options.ReleaseAnalyzed = true
	options.ReadFile = pipeline.sourceReader(nil, rewritten)
	options.Timing = pipeline.timing
	// Under `--build-dependence` the host's facts are the ones every extra build's are compared with (#0ghk7vj).
	options.ExportFacts = pipeline.dependence != nil
	// What the host's run held of its facts, read while its resolver is alive, which each package's host's side for the
	// facts' reach is made of, only in a run whose extra builds start with the body reach's host side (#aswfm7a).
	options.FactReach = pipeline.keepsForBuilds() && pipeline.takesBodyReach()
	// And U1000's record of each body it walks, which an extra build's U1000 splices in place of walking a body it
	// leaves standing (#xeafx79), only in a run whose builds leave any: no other run records a body.
	options.RecordBodies = options.FactReach && pipeline.leavesBodiesStanding()
	// Read off U1000's action by U1000's own reader, which check takes and never imports (#f5g7ym6).
	options.BodyRecorder = unusedBodyRecorder
	// And what its bodies hold that the presence rows read, by standing_presence's reader, which check takes and never
	// imports (#f5g7ym6). A run without FactReach never calls it.
	options.FactReachPresence = standing_presence.ReadPackage
	options.Counted = pipeline.described.countedAsWalked
	if pipeline.duplicatesRequested() {
		options.Report = canonical_function_hash.Analyzer
	}
	// A plain run asked for the must-check census builds its declarations-only graph in the pass's walks, where every
	// package's syntax is whole (#anfjtr3); one under `--build-dependence` has its whole graph, and any other none.
	var declarations *plainDeclarations
	if pipeline.mustCheckCensus != "" && !pipeline.request.judgesDependence() && options.Reads != nil {
		declarations = newPlainDeclarations(pipeline.described.hasFileInScope, withheldOf)
		options.Declarations = declarations.add
		// The session has restored by now, beside the load or within it, so every record it read is final here.
		if session != nil {
			for each := range options.Reads {
				if record, isRecorded := session.DependenceRecord(each); isRecorded {
					declarations.addRecord(each.ID, record)
				} else if record, isRecorded := session.StandardLibraryRecord(each); isRecorded {
					declarations.addRecord(each.ID, record)
				}
			}
		}
	}
	// Under `--timeline` the host's check stamps its analysis and its save, and its end below, in the round of the load
	// it runs over, as a build's check does, so a reader joins a check to its load by round: the host's last load, the
	// one a pass beside the load is begun inside and every other pass follows, a rename's counted though it stamps
	// nothing (hostLoads).
	options.Timeline = pipeline.request.timeline.Hook(nil, int(pipeline.hostLoads.Load()-1), "host.")
	result, checkError := check.Run(analyzed, enabled, options)
	timeline.Tell(options.Timeline, "lint.check.end")
	defer func() { pipeline.hostLinting.Add(int64(time.Since(started))) }()
	if checkError != nil {
		return lintPass{checkError: checkError, elapsed: time.Since(started)}
	}
	ran := make([]string, 0, len(enabled))
	for _, enabledRule := range enabled {
		ran = append(ran, enabledRule.Name)
	}
	return lintPass{
		result:    result,
		enabled:   enabled,
		turnedOff: turnedOff,
		// The contents it reads are final by now: the fix phase holds what it wrote before any load, and a rename that
		// writes drops this pass and loads again.
		outcome: sync.OnceValue(func() suppressedFindings {
			if pipeline.hostSuppressed != nil {
				pipeline.hostSuppressed()
			}
			return pipeline.suppress(ran, pipeline.inScope(result),
				append(pipeline.described.readableWithAssembly(), pipeline.described.foreignJudgedIn(analyzed)...),
				pipeline.described.leftOutJudgedIn(analyzed))
		}),
		elapsed:      time.Since(started),
		declarations: declarations,
	}
}

// reloadedPass is pass over loaded, or, when a question of a fact computed on demand reached a package the findings
// cache restored and no store answered it, the pass over a load that checks each such package from source, so the
// question is answered as a run without the cache answers it, again for as long as a pass asks of another such package
// (#w7zmvat wave 3). A pass that asked is no result: it ran on placeholders, handed for every question it asked of
// such a package, so one round names them all. Each round only adds packages to load from source, so it ends; one
// whose every reload was loaded from source already stands, its crashes naming the reload that failed. The load
// returned is the one the pass ran over.
func (pipeline *pipeline) reloadedPass(pass lintPass, loaded *load.Loaded) (lintPass, *load.Loaded) {
	// Only pass's time outlives the first round, so nothing of the round a reload drops is held while it loads again.
	elapsed := pass.elapsed
	current, currentLoad := pass, loaded
	for current.checkError == nil && len(current.result.Reloads) > 0 && pipeline.session != nil &&
		pipeline.session.Reload(current.result.Reloads) {
		reloads := strings.Join(current.result.Reloads, ", ")
		var loadError error
		currentLoad, loadError = pipeline.loadWorkspace(true)
		switch {
		case loadError != nil:
			pipeline.abandonSpeculation()
			current = lintPass{checkError: fmt.Errorf("loading again to check %s from source: %w", reloads,
				loadError)}
		case len(currentLoad.Diagnostics) > 0:
			pipeline.abandonSpeculation()
			current = lintPass{checkError: fmt.Errorf("loading again to check %s from source found %d type errors "+
				"the first load did not", reloads, len(currentLoad.Diagnostics))}
		case pipeline.speculation != nil:
			current = pipeline.speculativePass()
		default:
			current = pipeline.lint(currentLoad)
		}
	}
	// Every round ran after the phase's clock started, which counts it: the pass keeps the time it had.
	current.elapsed = elapsed
	return current, currentLoad
}

// platformOf is the target go env answered, zero when it was never asked, a run whose census judged no file.
func platformOf(goEnvironment *load.GoEnvironment) rule.Platform {
	if goEnvironment == nil {
		return rule.Platform{}
	}
	buildContext, _ := goEnvironment.Target()
	return rule.Platform{OperatingSystem: buildContext.GOOS, Architecture: buildContext.GOARCH}
}

// inScope are the host's findings in a file in scope, in order (writesFindingsIn): those in a file its build compiles,
// and those of vet's buildtag and directive in one its build leaves out or another language's, which they judge there.
func (pipeline *pipeline) inScope(result *check.Result) scopedFindings {
	return scopeFindings(result, pipeline.described.writesFindingsIn, pipeline.described.reasonOutOfScope)
}

// enabledRules are the registered rules the settings leave on, which run, and the names of those they turn off.
func (pipeline *pipeline) enabledRules() (enabled []rule.Rule, turnedOff []string) {
	for _, registeredRule := range pipeline.registered {
		if _, on := pipeline.severityOf(registeredRule.Name); on {
			enabled = append(enabled, registeredRule)
			continue
		}
		turnedOff = append(turnedOff, registeredRule.Name)
	}
	return enabled, turnedOff
}

// executableIdentity is cohere-go's identity, which every key of the project's store and of the system cache folds in
// (cache.ExecutableIdentity), or a test's identifiesAs in its place, so a test can run two executables over one root.
func (pipeline *pipeline) executableIdentity() (string, error) {
	if pipeline.identifiesAs != "" {
		return pipeline.identifiesAs, nil
	}
	return cache.ExecutableIdentity()
}

// cacheSession is the findings cache for the run's enabled rules over a load under environment, whose go env answer
// is goEnvironment, the one the load reads (lintCache), made before the load so the load restores what it holds, whose
// keys read files' digests rather than hashing those files again, and nil when lintCache gives none, as under
// `--no-cache` in a run that keeps no system cache, or when what every key shares cannot be read, which the
// run says on stderr, and always under `--timing`. A run with extra builds gets a
// session without a store when lintCache gives none, since the host's keeps its packages' entries for the extra
// builds and theirs restore from them (#b2t9xmf); under `--timing` it gets none, so nothing is restored from the host.
// files must be of the files as they are on disk when the load runs (see extraBuildRun). Why the cache sat out is
// noted to notes: stderr for the host's build, and an extra build's own buffer for one (extraBuildRuns). Every build
// reads its standard library from the run's system cache and writes it there under its own keys, the host's and each
// extra build's, in a run judging each build's dependence as in any other (#wzre5eg).
func (pipeline *pipeline) cacheSession(
	environment []string,
	goEnvironment *load.GoEnvironment,
	files cache.FileDigests,
	notes io.Writer,
) *check.CacheSession {
	// A run under `--timing` is a measurement, and a package the cache restores, its load's or its rules', runs
	// nothing, so a table over it would read as measured where it is not. Such a run reads and writes no cache at all,
	// the system cache's standard-library entries included (#3apgjer).
	if pipeline.timing != nil {
		return nil
	}
	enabled, _ := pipeline.enabledRules()
	caching, cachingError := lintCache(pipeline.request, pipeline.described.workspace, environment, goEnvironment,
		enabled, pipeline.described.children, pipeline.systemCache, pipeline.shardStamps, pipeline.executableIdentity)
	if cachingError != nil {
		noteTo(notes, "the findings cache sat this run out: %v", cachingError)
	}
	if caching == nil && cachingError == nil && pipeline.keepsForBuilds() {
		// Nothing is stored or read from a store: the session keeps entries in memory for the extra builds alone.
		caching = &check.Caching{ExtraInputs: newStaticcheckConfigurationInputs().inputs}
	}
	if caching == nil {
		return nil
	}
	caching.Files = files
	caching.Platform = platformOf(goEnvironment)
	// The session's own work on every core runs under the run's one pool's slots, as its loads and checks do.
	caching.Pool = pipeline.workPool()
	// Every run keys the bytes it holds for a file in scope (held), the bytes its load parsed, rather than open the
	// file again (#1sxhadk). A run's held bytes are the disk's as described read them, each write after reread before
	// the next load, so its keys are of what it checked by construction, and a file changed on disk mid-run is keyed as
	// it was checked, never as the changed file. The editor's save holds its buffer in place of the file, so its keys
	// are of the buffer: keyed by the disk's bytes, its entries would be restored by the next run over the file on disk
	// as what that file holds. The one time held runs ahead of the disk, inside the rename (askedOver), no key is
	// taken: the rename runs its rules without the findings cache, and a run that renamed reads none. A file the run
	// holds nothing for, outside the scope or a dependency's, is hashed from disk.
	caching.Held = pipeline.held
	// A test process's reads of the Go installation, which the keys hash each file there through once for the process,
	// nil in every real run (check.Caching.ToolchainReads).
	caching.ToolchainReads = pipeline.request.standardLibrary.toolchainReads
	if pipeline.duplicatesRequested() {
		return check.NewCacheSession(caching, enabled, canonical_function_hash.Analyzer)
	}
	return check.NewCacheSession(caching, enabled)
}

// suppressedFindings is what the //cohere:ignore comments left of the lint phase's findings, and what they withheld,
// with the account of every finding up to here, the directives' own among them.
type suppressedFindings struct {
	account           *findings_account.Account
	kept              []check.Finding
	withheld          []check.Finding
	directiveFindings []suppression.DirectiveFinding
	withheldByRule    map[string]int
}

// suppress applies the //cohere:ignore comments of files, readable files in scope, read from the contents the project
// description read, to the findings in scope: every readable file for one build's run, and those a build has a say on
// when builds merge (see outcomeOf). leftOut are the files the build leaves out, held only to the rules that judged
// them there (rules.JudgesLeftOutFiles). ran are the analyzer rules that ran: a directive naming a rule the settings
// turned off is neither used nor unused. The files are indexed as many at once as there are cores, since each index is
// its own file's, each through the run's indexes (suppressionIndexes), so a file every build compiles is indexed once
// for the run rather than once a build (#qqyq61s). What a directive withholds is counted here, in an account of this
// outcome's own, and what is wrong with the directives themselves is made here, by no analyzer.
func (pipeline *pipeline) suppress(
	ran []string, scoped scopedFindings, files []string, leftOut []string,
) suppressedFindings {
	account := findings_account.New()
	account.Join(scoped.account)
	inScope := scoped.found
	ranOnLeftOut := slices.DeleteFunc(slices.Clone(ran), func(ruleName string) bool {
		return !rules.JudgesLeftOutFiles(ruleName)
	})
	// A file one package compiles and another leaves out is judged whole, by its first index.
	everyFile := slices.Concat(files, leftOut)
	indexes := make([]*suppression.Index, len(everyFile))
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var group sync.WaitGroup
	for index, file := range everyFile {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			indexes[index] = pipeline.suppressionIndexes.of(file, pipeline.described.contents[file])
			if index >= len(files) {
				indexes[index] = indexes[index].JudgedBy(ranOnLeftOut)
			}
		})
	}
	group.Wait()
	located := make([]suppression.Finding, 0, len(inScope))
	for _, found := range inScope {
		located = append(located, suppression.Finding{Rule: found.Rule, File: found.File, Line: found.Line})
	}
	// The duplicates report's name is known, so a suppression keeping a function in its shape is never an unknown
	// rule, and never ran here, so lint neither applies nor dead-checks it: the report does both
	// (pipeline_duplicates.go).
	known := append(knownRuleNames(pipeline.registered), duplicate_functions.GoRuleName)
	applied := suppression.Apply(known, ran, indexes, located)
	for where, count := range applied.DirectiveFindingsMade {
		account.Made(where.Rule, where.File, count)
	}

	// Kept holds the located findings no directive covered, in the order given. Whether one is withheld depends
	// only on its rule, file and line, so two findings alike in those are kept or withheld together, and walking
	// both lists in step pairs each kept one with the finding it came from.
	kept := make([]check.Finding, 0, len(applied.Kept))
	var withheld []check.Finding
	next := 0
	for index, found := range inScope {
		if next < len(applied.Kept) && applied.Kept[next] == located[index] {
			kept = append(kept, found)
			next++
			continue
		}
		withheld = append(withheld, found)
		account.Dropped(findings_account.Suppressed, found.Rule, found.File, 1)
	}
	return suppressedFindings{
		account:           account,
		kept:              kept,
		withheld:          withheld,
		directiveFindings: applied.DirectiveFindings,
		withheldByRule:    applied.WithheldByRule,
	}
}

// ruleFinding is one analyzer finding as a record. A suggestion is offered only when every edit is in the
// finding's own file, since an edit's offsets are into the file the record names. A naming rule's rename is never
// offered: its one edit renames the declaration alone, so an editor applying it would leave every use of the old name
// broken, and cohere-go applies it at every reference itself (see renameOf). The message already names the spelling.
func ruleFinding(found check.Finding, severity contract.Severity) contract.FindingRecord {
	suggestions := []contract.Suggestion{}
	offered := found.Suggestions
	if _, renames := renameOf(found); renames {
		offered = nil
	}
	for _, suggestion := range offered {
		edits := make([]contract.Edit, 0, len(suggestion.Edits))
		for _, edit := range suggestion.Edits {
			if edit.File != found.File {
				edits = nil
				break
			}
			edits = append(edits, contract.Edit{Start: edit.Start, End: edit.End, Text: edit.Text})
		}
		if edits != nil {
			suggestions = append(suggestions, contract.Suggestion{Message: suggestion.Message, Fixes: edits})
		}
	}
	return contract.FindingRecord{
		Source:      contract.SourceRule,
		File:        found.File,
		Line:        found.Line,
		Column:      found.Column,
		EndLine:     found.EndLine,
		EndColumn:   found.EndColumn,
		Severity:    severity,
		Rule:        found.Rule,
		MessageId:   found.MessageId,
		Message:     found.Message,
		Fixes:       []contract.Edit{},
		Suggestions: suggestions,
	}
}

// notConfigured are the enabled rules missing an option without which they report nothing, sorted by name. The
// options were set from the settings before the first record, so an empty flag here is one nobody configured.
func notConfigured(enabled []rule.Rule) []string {
	names := []string{}
	for _, enabledRule := range enabled {
		for _, option := range enabledRule.ConfiguredBy {
			if flag := enabledRule.Analyzer.Flags.Lookup(option); flag == nil || flag.Value.String() == "" {
				names = append(names, enabledRule.Name)
				break
			}
		}
	}
	slices.Sort(names)
	return names
}

// lintCoverage is the lint record's counts. The rules are the analyzers and suppression's two, never the format
// rule, which belongs to the fix phase. Of them, the ones the settings turned off listened to no file and are
// named silent, off by the config for every file the rules walked; so are the ones not configured that wrote
// nothing, since a rule missing its options cannot report and is not quiet but unconfigured. The ones that ran
// and wrote no finding, whether they had nothing to say or everything they said was outside the scope or
// withheld, are watched and quiet, unless they crashed on a package; the rest found something. A crash is in
// crashes, which makes the run incomplete.
func (pipeline *pipeline) lintCoverage(
	result *check.Result, written []contract.FindingRecord, turnedOff []string, unconfigured []string,
) contract.LintRecord {
	writtenByRule := map[string]int{}
	for _, finding := range written {
		writtenByRule[finding.Rule]++
	}
	// Never nil, so a run with nothing off writes `[]` rather than `null`.
	silent := append([]string{}, turnedOff...)
	ranNames := make([]string, 0, len(result.FindingsByRule)+len(lintSuppressionRules))
	for name := range result.FindingsByRule {
		if slices.Contains(unconfigured, name) && writtenByRule[name] == 0 {
			silent = append(silent, name)
			continue
		}
		ranNames = append(ranNames, name)
	}
	for _, name := range lintSuppressionRules {
		if _, on := pipeline.severityOf(name); on {
			ranNames = append(ranNames, name)
			continue
		}
		silent = append(silent, name)
	}
	slices.Sort(silent)

	record := contract.LintRecord{
		Findings:           len(written),
		RulesRun:           len(ranNames) + len(silent),
		FilesWalked:        result.FilesWalked,
		NodesVisited:       result.NodesVisited,
		RulesSilent:        silent,
		Crashes:            []contract.Crash{},
		RulesScopedOff:     map[string]int{},
		RulesNotConfigured: unconfigured,
		ConfigurationNote:  pipeline.settings.Note,
		OffReasons:         pipeline.settings.OffReasons,
	}
	// Always written for a Go run, 0 included, so a reader tells a run that replayed none from a child that never says.
	replayed := result.FilesReplayed
	record.FilesReplayed = &replayed
	// A rule that crashed on a package did not watch all of it, so its silence there is not quiet.
	for _, name := range ranNames {
		if writtenByRule[name] == 0 && !slices.Contains(result.CrashedRules, name) {
			record.RulesWatchedAndQuiet++
		}
	}
	if result.FilesWalked > 0 {
		for _, name := range silent {
			if !slices.Contains(unconfigured, name) {
				record.RulesScopedOff[name] = result.FilesWalked
			}
		}
	}
	for _, crash := range result.Crashes {
		record.Crashes = append(record.Crashes, contract.Crash{File: crash.File, Error: crash.Error})
	}
	return record
}

// withPlacedCounts is counts with the placed builds' added by rule, counts itself when the placed builds withheld none.
func withPlacedCounts(counts map[string]int, placed map[string]int) map[string]int {
	if len(placed) == 0 {
		return counts
	}
	summed := maps.Clone(counts)
	if summed == nil {
		summed = map[string]int{}
	}
	for name, count := range placed {
		summed[name] += count
	}
	return summed
}
