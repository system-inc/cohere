package driver

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/command_line/sentence"
	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// slowFixNotice is how long one file may spend in the fix phase before the run names it. A healthy file takes
// milliseconds and the 2.8 MB bundle that found this takes about two seconds now; a file past this is a runaway
// the run would otherwise sit in with nothing on screen, as angular/angular's deploy-docs-site bundle did for
// 26 minutes and 19 GB (#xn1k1gz).
const slowFixNotice = 30 * time.Second

// applyProposedFixes rewrites every file whose rules proposed a repair, once over the project, and returns what it did.
// A run that writes goes over the project again for what that uncovered, and says what all of it did (settleFixes).
//
// Each file converges on its own rather than the tree converging as a whole. A fix is local to the
// file it edits, so a per-file fixpoint reaches the same result as a whole-tree loop while re-linting
// only the files that actually changed, and it means one pathological file cannot force every other
// file through another pass.
//
// Only files with at least one proposal are considered. A file nobody proposed anything for is never
// opened, never re-parsed, and never written, which is what keeps a fix run proportional to the work
// rather than to the tree.
//
// With write false this is `--no-fix`: every file goes through the same fixpoint and transform and
// nothing reaches the disk, so the summary is what a writing run would do, stated as what would
// change. One function with a switch rather than a second copy, because a check that decided
// anything differently from the write would report a tree as clean that `--fix` then rewrites.
// Unused-disable warnings are advisory: a check reports them without proposing their repairs,
// while a writing run applies them. Otherwise their would-change finding would defeat warn.
//
// runtimeHoldOf reads what the runtimes judge (runtimeFixHoldBeforeFix), since this walk judges every repair under the
// project's own program alone, and a runtime's globals, lib or resolution may judge otherwise (#zbed9xx). It is read
// only when the walk proposes a repair it could hold, since reading it may build each runtime's program. In a file a
// runtime will type-check, a repair from a rule whose verdict reads the program, its checker or anything ProgramReads
// names, lands only when every runtime that type-checks the file reports the same finding with the same edits and its
// type check finds nothing new after it; in a file a runtime will lint, an unused-disable repair lands only when every
// runtime that lints the file finds the directive dead alike (askRuntimes). Otherwise it is held, and returned with
// why, for the lint phase to say beside its finding. A later pass, which no runtime is asked about, holds what the
// first pass would have asked. Decided alike when writing and when checking, so `--no-fix` names no change `--fix`
// won't make.
//
// guard judges every file a rule fixed before any of them is written, and one whose fixes would leave a type error is
// only formatted (typeGuard). Its findings are returned with the runtimes' held ones. Nil judges nothing, and a run
// with no program or no rules has nothing to judge.
//
// restated is the settings files whose restated rules are taken out with the rest (restatedSettings), each by the
// limits every repair has: only in the repository the run writes, and only where the result still parses.
//
// done names every crash the round met, whether or not it failed.
func applyProposedFixes(
	invocation *cohereInvocation,
	callerContext context.Context,
	graph *program.Graph,
	projectFiles []*ast.SourceFile,
	rules []rule.Entry,
	formatPlan func() (edit.Transform, []string),
	writable formatScope,
	repositoryRoot string,
	writeRoot write_root.WriteRoot,
	maximumPasses int,
	write bool,
	early *earlyFormat,
	runtimeHoldOf func() (runtimeFixHold, error),
	guard *typeGuard,
	restated []restatedSettings,
) (done fixOutcome, failure error) {
	// The rules whose repairs runtimeHold holds where a runtime type-checks: each that reads the program.
	readsProgram := map[string]bool{}
	typed := typedRules(rules)
	for _, subject := range rules {
		if subject.NeedsTypeChecker || subject.ProgramReads != 0 {
			readsProgram[subject.Name] = true
		}
	}
	// What the runtimes judge, read below only for a walk that proposed a repair it could hold. The zero hold holds
	// nothing.
	var runtimeHold runtimeFixHold
	heldForRuntimes := func(fileName string, ruleName string) bool {
		return readsProgram[ruleName] && runtimeHold.held[fileName] ||
			ruleName == settings.UnusedDisable && runtimeHold.linted[fileName]
	}
	// This walk is the run's first walk over the program, and it is returned so the lint phase can
	// reuse it rather than repeat it.
	//
	// An earlier version of this comment said the opposite: that a reporting walk had already
	// happened and this one merely asked again, cheaply. Both halves were wrong. Fix is phase 2 and
	// lint runs after phase 3, so nothing walks before this; and measured on a large project a run
	// costs roughly a fixed 0.9s plus 1.1s per walk, so this is about a third of a default run
	// rather than a cheap repeat. The judgment was disclosed at the call site, which is the only
	// reason it was checkable at all.
	//
	// Returning the result rather than dropping it is what lets the caller decide. That decision is
	// the caller's and not this function's, because only the caller knows whether anything was
	// rewritten afterward: a file rewritten here makes these diagnostics describe bytes that no
	// longer exist.
	//
	// No program file in scope is a run about files the program does not hold, such as
	// `cohere --fix --format notes.md`, and there are no rules to ask. Walking anyway refused the empty
	// set ("nothing to walk"), which bailed the phase before the format candidates below were ever
	// formatted, so naming a .md, .css, .json or .graphql formatted nothing. The empty result is not
	// handed on as a walk: the caller reuses it only when projectFiles is non-empty.
	// Counted on the way into the formatter, so a checkout git wrote with CRLF is named once below rather
	// than left to read as a tree of unformatted files.
	lineEndings := &crlfFiles{}
	if early != nil {
		lineEndings = early.lineEndings
	}
	// The transform and the candidates come from the format scope. Without an early pass they are needed now, to
	// start the speculation. With one, the speculation is already running from the early pass's own scope, and the
	// walk needs neither, so they are taken only once the walk is done: on a cold run of a large project the scope was
	// ready 36 to 51ms after the graph, and the walk used to wait for it (#g3046x5).
	var transform edit.Transform
	var formatCandidates []string
	planTaken := false
	takePlan := func() {
		if planTaken {
			return
		}
		planTaken = true
		transform, formatCandidates = formatPlan()
		if transform != nil {
			transform = lineEndings.observing(transform)
		}
	}
	if early == nil {
		takePlan()
	}

	// The format pass starts now, beside the walk and the type check the walk does, rather than after them (#679s763).
	// Every format candidate is formatted as if no rule proposed anything for it; after the walk, a result
	// is kept only for a file the walk proposed nothing for and whose bytes are the ones the walk read,
	// and every other file takes the path it always took. See speculateFormat.
	var speculation *formatSpeculation
	if early != nil {
		// Begun during the graph build on every idle core; the walk wants the cores now, so it keeps the share it
		// always had. See startEarlyFormat.
		early.narrow(speculationWorkers())
	} else {
		var programs programOffer
		if graph != nil {
			programs.offer(graph)
		}
		speculation = speculateFormat(formatCandidates, transform, maximumPasses, write, &programs)
	}

	var result program.Result
	crashes := &fixCrashes{}
	// Once the guard is done too, since it asks the rules again about each file it leaves a fix out of.
	defer func() { done.crashes = slices.Concat(crashesFrom(result.Coverage), crashes.sorted()) }()
	if len(projectFiles) > 0 {
		walked, walkError := graph.Walk(callerContext, projectFiles, rules)
		if walkError != nil {
			if early != nil {
				speculation = early.speculationOf()
			}
			speculation.wait()
			return fixOutcome{}, fmt.Errorf("collecting proposals: %w", walkError)
		}
		// Before anything the walk prints, so the scope's own notes come where they always came.
		takePlan()
		reportForeignCheckers(invocation, graph, walked, len(projectFiles))
		reportTestCheckers(invocation, graph)
		result = walked
	}
	takePlan()
	if early != nil {
		speculation = early.speculationOf()
	}
	// Nothing else wants the cores now on a run whose walk did the type check, and on a run with no program, which
	// has no walk to overlap and no type check beside it, so settleInParallel takes what the speculation has not
	// begun on every core. Left running, a quarter of them set the run's end: on a copy of adamic,
	// `--no-fix --no-cache --format-only` spent 61 CPU-seconds in 28 to 38s of wall (#9h6g0s3). A run with a
	// program and no fused check keeps its speculation, since its type check is still running beside it.
	if graph == nil || graph.FusedCheck != nil {
		speculation.stop()
	}

	// Group proposals by the file they belong to. A diagnostic carries its source file, so the
	// grouping is exact rather than inferred from a range.
	//
	// A proposal in a file outside the write scope is withheld here, before the file can become a
	// candidate. projectFiles is what this run checks, and that set grows past what the caller stated:
	// importers of a named file, or the whole tree past the closure limit. Checking them is honest;
	// rewriting them is not, because nobody asked for those files to change. The finding still
	// reaches the lint phase, so a withheld repair is reported rather than lost.
	//
	// A whole-tree run has no stated set to filter against, so it is bounded the way the format walk is:
	// it writes only repositoryRoot, the repository the run is in. Nothing is written inside a repository
	// of its own below it (a submodule, or any directory with its own `.git`), nor, for a run started
	// inside a library, in the project outside it. The files are still checked and their findings still
	// reported; only the write is withheld, and counted per repository so the run says what it did not
	// apply. A run that names a path has asked for it, and its stated scope admits the file as before.
	byFileName := map[string][]edit.Proposal{}
	// proposedBy is the findings those proposals are the repairs of, for the guard to say which it held.
	proposedBy := map[string][]rule.Diagnostic{}
	// measuredOn is each file's digest of the text the walk read, which its proposals carry, so the child
	// refuses them against any other text (#bxmcf34). Hashed once per file with proposals.
	measuredOn := map[string]edit.Digest{}
	withheld := map[string]struct{}{}
	outsideRepository := map[string]int{}
	collect := func(fileName string, diagnostic rule.Diagnostic) {
		digest, hashed := measuredOn[fileName]
		if !hashed {
			digest = edit.DigestOf(diagnostic.SourceFile.Text())
			measuredOn[fileName] = digest
		}
		byFileName[fileName] = append(byFileName[fileName], edit.Proposal{
			RuleName:   diagnostic.RuleName,
			Fixes:      diagnostic.Fixes,
			MeasuredOn: digest,
			AskedOnce:  typed[diagnostic.RuleName] || heldForRuntimes(fileName, diagnostic.RuleName),
		})
		proposedBy[fileName] = append(proposedBy[fileName], diagnostic)
	}
	if slices.ContainsFunc(result.Diagnostics, func(diagnostic rule.Diagnostic) bool {
		return diagnostic.SourceFile != nil && len(diagnostic.Fixes) > 0 &&
			(readsProgram[diagnostic.RuleName] || diagnostic.RuleName == settings.UnusedDisable)
	}) {
		hold, holdError := runtimeHoldOf()
		if holdError != nil {
			speculation.wait()
			return fixOutcome{}, holdError
		}
		runtimeHold = hold
	}
	// Where TypeScript's checker gave up on a type, it hands the answer it made up to every rule after with no word, so
	// a repair that may rest on types is held, or it would be on disk before anyone read that a type ran out.
	var madeUp fixHeld
	if len(projectFiles) > 0 {
		madeUp = repairsOnMadeUpTypes(callerContext, graph)
	}
	var onMadeUpTypes []heldRepair
	// The repairs the round before held for a type error, which this one leaves held.
	var carried []heldRepair
	// The repairs the runtimes are asked about, which land only if every one that judges them lets them.
	var askable []repairCandidate
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.SourceFile == nil || len(diagnostic.Fixes) == 0 {
			continue
		}
		// A warning-only directive repair is available to --fix, but must not turn --no-fix red.
		if !write && diagnostic.RuleName == settings.UnusedDisable &&
			unusedDisableSeverity(
				graph.LintConfiguration,
				diagnostic.SourceFile.FileName().AsString(),
			) == settings.SeverityWarn {
			continue
		}
		// In the form the format scope holds, since both halves of the union below are keyed by it. The
		// compiler names a file `C:/work/a.ts` and the walk `C:\work\a.ts` on Windows, and one file under
		// both names was fixed under one and formatted under the other, from the text before its fixes.
		// Clean converts the separators there and changes nothing elsewhere.
		fileName := filepath.Clean(diagnostic.SourceFile.FileName().AsString())
		if !writable.Everything && !writable.includes(fileName) {
			withheld[fileName] = struct{}{}
			continue
		}
		if writable.Everything && repositoryRoot != "" {
			if elsewhere := unwritableRepository(repositoryRoot, fileName); elsewhere != "" {
				outsideRepository[elsewhere]++
				continue
			}
		}
		if stillHeld := guard.stillHeld(diagnostic); stillHeld != (fixHeld{}) {
			carried = append(carried, heldRepairOf(
				repairCandidate{fileName: fileName, diagnostic: diagnostic}, stillHeld))
			proposedBy[fileName] = append(proposedBy[fileName], diagnostic)
			continue
		}
		if madeUp != (fixHeld{}) && restsOnTypes(diagnostic.RuleName, typed) {
			onMadeUpTypes = append(onMadeUpTypes, heldRepairOf(
				repairCandidate{fileName: fileName, diagnostic: diagnostic}, madeUp))
			continue
		}
		if heldForRuntimes(fileName, diagnostic.RuleName) {
			askable = append(askable, repairCandidate{fileName: fileName, diagnostic: diagnostic})
			continue
		}
		collect(fileName, diagnostic)
	}
	verdicts, askError := askRuntimes(callerContext, runtimeHold, askable, rules)
	if askError != nil {
		speculation.wait()
		return fixOutcome{}, askError
	}
	var held []heldRepair
	for index, candidate := range askable {
		if verdicts[index] != (fixHeld{}) {
			held = append(held, heldRepairOf(candidate, verdicts[index]))
			continue
		}
		collect(candidate.fileName, candidate.diagnostic)
	}
	for _, file := range restated {
		repair, isRepairable := file.repair()
		if !isRepairable {
			continue
		}
		if elsewhere := unwritableRepository(repositoryRoot, file.path); elsewhere != "" {
			outsideRepository[elsewhere]++
			continue
		}
		fileName := filepath.Clean(file.path)
		byFileName[fileName] = append(byFileName[fileName], repair)
	}
	outcome := fixOutcome{
		failures:          map[string]error{},
		walk:              result,
		lineEndings:       lineEndings,
		held:              slices.Concat(held, carried, onMadeUpTypes),
		withheld:          withheld,
		outsideRepository: outsideRepository,
	}

	// The file set is the union of "something proposed a fix here" and "this file can be formatted",
	// and the union rather than the intersection is the whole point. Fixing is driven by findings, so
	// it only visits files a rule complained about. Formatting is not: a file can be perfectly correct
	// and badly formatted, and a formatter that only ran where a rule had already fired would never
	// touch most of a tree while reporting a clean run.
	//
	// When no transform is configured the union collapses back to the files with proposals, so a
	// fix-only run costs exactly what it did before.
	candidates := map[string]struct{}{}
	for fileName := range byFileName {
		candidates[fileName] = struct{}{}
	}
	// The formattable half comes from the scope rather than from the program, and this is the second
	// half of the split the ruling made. A proposed fix comes from a rule that ran over the program,
	// so its candidate must be in the program. A format candidate comes from the disk.
	//
	// Taking them from projectFiles is what made css, markdown, json and yaml invisible: a tsconfig
	// enumerates TypeScript by construction, so a `.css` was never a candidate, and the coverage line
	// could not even report it as skipped. The scope already holds the right set, walked from the
	// project root with the ignore layers applied and filtered by what the child handles.
	//
	// These are not filtered against the write scope, because the caller already built the format
	// scope from it: a run with stated paths formats exactly those paths. A second filter here would
	// answer the same question twice and make neither answer observable.
	for _, fileName := range formatCandidates {
		candidates[fileName] = struct{}{}
	}

	if len(candidates) == 0 {
		speculation.wait()
		return outcome, nil
	}

	// A file a round before found under several names is one under all of them here too, whichever of them has a
	// repair, so the program over the fixes holds the same text under each.
	for link, kept := range guard.linkNames() {
		_, hasLink := candidates[link]
		_, hasKept := candidates[kept]
		if hasLink || hasKept {
			candidates[link], candidates[kept] = struct{}{}, struct{}{}
		}
	}

	// Sorted so a run is reproducible and a diff of two runs is readable.
	fileNames := make([]string, 0, len(candidates))
	for fileName := range candidates {
		fileNames = append(fileNames, fileName)
	}
	sort.Strings(fileNames)
	fileNames, aliases := oneNamePerRealFile(fileNames, writeRoot)
	guard.learnLinks(aliases)

	// linted is every file the walk ran the rules over, in the form the candidates are keyed by.
	linted := make(map[string]bool, len(projectFiles))
	for _, sourceFile := range projectFiles {
		linted[filepath.Clean(sourceFile.FileName().AsString())] = true
	}

	// propose is what a file's fixpoint asks for proposals. The first pass reuses the proposals already
	// collected; later passes re-lint the rewritten text. Reusing them for the first pass and only the
	// first pass is what keeps offsets honest: a proposal is valid exactly against the text it was
	// computed from.
	//
	// relint is how a later pass gets its proposals: the rules, asked by the worker that settles the file.
	propose := func(fileName string, relint edit.Propose) edit.Propose {
		firstPass := byFileName[fileName]
		used := false

		// A format candidate outside the repository the run writes, the project above a library the run started
		// in, is never fixed on a whole-tree run. Its first-pass proposals were withheld above, and without this its
		// later passes re-linted the formatted text and applied them anyway: formatting one file rewrote it under
		// nexus/consistency-no-multiline-arrow-function on a run that reported those fixes as not applied.
		//
		// A format candidate the walk never linted is formatted and never fixed either, for the same reason:
		// no rule ran over it, so no finding was reported for it, and a fix landing there is a repair nobody
		// was told about. It was costly as well as wrong. angular/angular's deploy-docs-site action keeps a
		// 2.8 MB esbuild bundle beside a tsconfig that does not include it; the format pass printed it, every
		// later pass re-linted all 2.8 MB with every rule, and `--no-fix` reported prefer-template, strict and
		// more as rewrites of a vendored file the lint phase never looked at (#xn1k1gz).
		fixesWithheld := !linted[fileName] ||
			writable.Everything && repositoryRoot != "" && unwritableRepository(repositoryRoot, fileName) != ""

		return func(_ string, text string) ([]edit.Proposal, error) {
			if !used {
				used = true
				return firstPass, nil
			}
			if fixesWithheld {
				return nil, nil
			}
			proposals, relintError := relint(fileName, text)
			warnOnly := !write && unusedDisableSeverity(graph.LintConfiguration, fileName) == settings.SeverityWarn
			if runtimeHold.held[fileName] || warnOnly || madeUp != (fixHeld{}) {
				kept := proposals[:0]
				for _, proposal := range proposals {
					held := heldForRuntimes(fileName, proposal.RuleName) ||
						madeUp != (fixHeld{}) && restsOnTypes(proposal.RuleName, typed)
					if !held && !(warnOnly && proposal.RuleName == settings.UnusedDisable) {
						kept = append(kept, proposal)
					}
				}
				proposals = kept
			}
			return proposals, relintError
		}
	}
	// A speculative result stands for a file only where the parallel pass below would have computed the
	// same one: no proposal, and the bytes the walk read. The rest are formatted here, as before.
	speculated := speculation.keepable(byFileName, graph)
	if early != nil {
		early.programs.withdraw()
	}
	// A file's stall notice writes to the terminal itself, from a timer of its own, so what this run said first
	// is delivered first. See watchedFile.
	streams.Show(invocation.streams.errors)
	watched := func(fileName string, process func() (edit.FileResult, error)) (edit.FileResult, error) {
		return watchedFile(
			invocation.streams.errorsFile,
			&invocation.streams.delivery,
			slowFixNotice,
			fileName,
			process,
		)
	}
	// A run that writes writes only inside writeRoot, the run's root with every link resolved: a file a
	// link leads outside it is fixed and formatted in memory and never written, and comes back naming
	// where it really is (#td3zta2). A run that writes nothing never asks.
	judged := &judgedFiles{files: map[string]edit.SettledFile{}}
	attempts := settleInParallel(fileNames, speculated, write, func() fileSettler {
		relint := newRelinter(graph, rules, crashes.add).proposals
		return fileSettler{
			// A file a rule fixed waits for the guard. One only formatted is written as soon as every file is settled.
			keep: func(settled edit.SettledFile) bool {
				if !guard.guards(settled.Result) {
					return false
				}
				judged.add(settled)
				return true
			},
			settle: func(fileName string) (edit.SettledFile, error) {
				var settled edit.SettledFile
				_, settleError := watched(fileName, func() (edit.FileResult, error) {
					var fileError error
					settled, fileError = edit.SettleFile(fileName, propose(fileName, relint), transform, maximumPasses)
					return settled.Result, fileError
				})
				return settled, settleError
			},
			write: func(settled edit.SettledFile) (edit.FileResult, error) {
				return watched(settled.Result.FileName, func() (edit.FileResult, error) {
					return settled.Write(writeRoot)
				})
			},
		}
	})

	results := make([]edit.FileResult, 0, len(fileNames))
	for index, fileName := range fileNames {
		fileResult, processError := attempts[index].result, attempts[index].formatError
		if processError != nil {
			// One file failing must not abandon the rest. The failure is reported rather than
			// swallowed, and the tree is left in a state where every other fix still landed.
			outcome.failures[fileName] = processError

			// A failure is its own category rather than a flavor of "did not converge". The two send a
			// reader somewhere different: not-converged means the pass budget ran out with work still
			// landing, which points at two rules arguing, while a failure means the file never entered
			// the loop at all. A zero-value FileResult has Converged false, so leaving it alone would
			// file this under the wrong heading: a real number reported as the wrong finding.
			fileResult.FileName = fileName
			fileResult.Failed = true
			fileResult.Changed = false
		}
		// The walk found nothing in a file it never linted, so a save during its fix leaves no finding stale.
		if !linted[fileName] {
			fileResult.ChangedDuringRun = false
		}
		results = append(results, fileResult)
	}

	if len(judged.files) > 0 {
		guard.settleAgainWith(rules, crashes.add, propose)
		holds, judgeError := guard.judge(results, judged, aliases, write)
		if judgeError != nil {
			return fixOutcome{}, judgeError
		}
		// One carried from the round before is said once, for the later reason, where this round held its rule again.
		carried = slices.DeleteFunc(carried, func(repair heldRepair) bool {
			return holdNaming(holds[repair.fileName], repair.ruleName) != nil
		})
		outcome.held = slices.Concat(held, carried, onMadeUpTypes, guard.heldRepairs(holds, proposedBy, aliases))
		if write {
			for fileName, attempt := range writeInParallel(judged.files, func(settled edit.SettledFile) (
				edit.FileResult, error) {
				return watched(settled.Result.FileName, func() (edit.FileResult, error) {
					return settled.WriteJudged(writeRoot)
				})
			}) {
				written := attempt.result
				if attempt.formatError != nil {
					// As above: one file failing doesn't abandon the rest.
					outcome.failures[fileName] = attempt.formatError
					written.Failed, written.Changed = true, false
				}
				results[slices.Index(fileNames, fileName)] = written
			}
		}
	}
	if write {
		guard.keepWhenLanded(results)
	}

	outcome.results = results
	return outcome, nil
}

// watchedFile runs one file's fix and format, and names the file on out if it is still running after after.
// The run goes on: the notice says which file to report, or to leave out, while it is still happening rather
// than after a wait nobody can explain.
//
// The notice is written from the timer's own goroutine, so out is never one of the run's buffered streams, which
// only the main goroutine writes: it is the real stderr, unbuffered, and a write to it that fails is reported to
// delivery, the run's, which counts it in the exit code. The caller shows the run's streams.errors first, so the
// notice cannot arrive ahead of what was said before it.
func watchedFile(
	out io.Writer,
	delivery *streams.Delivery,
	after time.Duration,
	fileName string,
	process func() (edit.FileResult, error),
) (edit.FileResult, error) {
	notice := time.AfterFunc(after, func() {
		_, writeError := fmt.Fprintf(out, "cohere: %s is still being fixed and formatted after %s, which no file "+
			"should take. This is likely a bug in cohere, not in your code: please report it at %s with the output "+
			"of `cohere --version` and the file.\n", fileName, after, reportBugsAt)
		if writeError != nil {
			delivery.Report(fmt.Errorf("saying which file the fix phase is stuck on: %w", writeError))
		}
	})
	defer notice.Stop()
	return process()
}

// errorRelintRefused is what the format speculation's proposer answers when a file would need its rules run, which
// leaves the file to the pass after the walk.
var errorRelintRefused = errors.New("re-linting is left to the pass after the walk")

// refuseToRelint is the speculation's answer to a later fix pass: it runs beside the walk, and runs no rule.
func refuseToRelint(string, string) ([]edit.Proposal, error) {
	return nil, errorRelintRefused
}

// parallelFormatWorkers is how many files the fix phase settles at once. A variable so a test can set it to zero, which
// settles one file at a time with nothing formatted ahead (speculationWorkers), and compare the two runs.
var parallelFormatWorkers = func() int { return runtime.GOMAXPROCS(0) }

// formatAttempt is what one file came to.
type formatAttempt struct {
	result      edit.FileResult
	formatError error
}

// fileSettler is one worker's way to settle a file and to write what it settled. Only that worker calls it, so what it
// keeps between files, the rules' decoded options among them (relinter), needs no lock.
type fileSettler struct {
	settle func(fileName string) (edit.SettledFile, error)
	write  func(settled edit.SettledFile) (edit.FileResult, error)
	// keep takes a changed file its caller writes later, once it has judged it, and says whether it did. Nil takes
	// none.
	keep func(settled edit.SettledFile) bool
}

// settleInParallel fixes and formats every candidate, many at once, and returns one attempt per file name, in the same
// order.
//
// Every file is settled in memory before any is written. A rule may read other files than the one it judges, so a file
// settled beside one that had already been written would be judged against whichever happened to be done. Settled
// first, each is judged against what the run found, however many workers there are, and as a run that writes nothing
// judges it.
//
// The rules run here side by side, each worker on a file of its own, as the walk runs them over the program's files
// (TestEveryRegisteredRuleLintsAMixedTreeInParallel). One at a time, on a project with 2,500 files to fix, they held a
// run for 45 of its 76 seconds with the other cores idle (#par687b).
//
// speculated holds what speculateFormat already computed for some of the files, which is taken as their attempt rather
// than computed again.
func settleInParallel(
	fileNames []string,
	speculated map[string]formatAttempt,
	write bool,
	newSettler func() fileSettler,
) []formatAttempt {
	attempts := make([]formatAttempt, len(fileNames))
	next := make(chan int, len(fileNames))
	for index, fileName := range fileNames {
		if attempt, found := speculated[fileName]; found {
			attempts[index] = attempt
			continue
		}
		next <- index
	}
	close(next)

	workerCount := max(min(parallelFormatWorkers(), len(next)), 1)
	var workers sync.WaitGroup
	// settling holds every worker back from writing until the last file is settled.
	var settling sync.WaitGroup
	settling.Add(workerCount)
	for range workerCount {
		workers.Go(func() {
			settler := newSettler()
			toWrite := map[int]edit.SettledFile{}
			for index := range next {
				settled, settleError := settler.settle(fileNames[index])
				attempts[index] = formatAttempt{result: settled.Result, formatError: settleError}
				if settleError != nil || !settled.Result.Changed || settler.keep != nil && settler.keep(settled) {
					continue
				}
				if write {
					toWrite[index] = settled
				}
			}
			settling.Done()
			settling.Wait()
			for index, settled := range toWrite {
				result, writeError := settler.write(settled)
				attempts[index] = formatAttempt{result: result, formatError: writeError}
			}
		})
	}
	workers.Wait()
	return attempts
}

// writeInParallel writes each of files with write, many at once, and returns one attempt per file name.
func writeInParallel(
	files map[string]edit.SettledFile,
	write func(settled edit.SettledFile) (edit.FileResult, error),
) map[string]formatAttempt {
	next := make(chan edit.SettledFile, len(files))
	for _, settled := range files {
		next <- settled
	}
	close(next)
	attempts := make(map[string]formatAttempt, len(files))
	var mutex sync.Mutex
	var workers sync.WaitGroup
	for range max(min(parallelFormatWorkers(), len(files)), 1) {
		workers.Go(func() {
			for settled := range next {
				result, writeError := write(settled)
				mutex.Lock()
				attempts[settled.Result.FileName] = formatAttempt{result: result, formatError: writeError}
				mutex.Unlock()
			}
		})
	}
	workers.Wait()
	return attempts
}

// printWouldChange reports each file a `--no-fix` run found that `--fix` would rewrite, one finding
// per file, in the shape every other finding prints so an editor's problem matcher and a reader keyed
// on `[rule/id]` both see it.
//
// A file, not a fix, is the unit: formatting rewrites a file as a whole, and the fixable findings
// behind a repair already print under lint at their own positions. What this adds is the fact the
// rest of the run cannot state, that this file is not what the gate would leave, and which rules or
// the formatter would change it. Before it, an unformatted file passed a clean `--no-fix` run unseen.
//
// A file that arrived with CRLF says so, with the .gitattributes line that stops git writing it that way:
// the run's CRLF note prints only under --verbose, and without the cause a fresh Windows checkout reads
// as a tree of unformatted files (#dr78rt8).
func printWouldChange(
	invocation *cohereInvocation,
	out *bufio.Writer,
	changed []edit.ChangedFile,
	lineEndings *crlfFiles,
) {
	for _, file := range changed {
		message := "--fix would rewrite this file: " + strings.Join(file.Changers, ", ")
		if lineEndings.has(file.FileName) {
			message += crlfReason
		}
		printFinding(invocation, out,
			runFinding{
				Path:      file.FileName,
				Line:      1,
				Column:    1,
				Severity:  "error",
				Rule:      "fix",
				MessageId: "would-change",
				Message:   message,
			},
			fmt.Sprintf("%s:1:1 - %s [fix/would-change]\n", file.FileName, message))
	}
}

// reportWithheld names the files whose repairs were withheld because they sit outside what the
// caller stated.
//
// Named rather than counted, and capped so a whole-tree fallback over thousands of files stays one
// readable note. Silence here would let a reader believe the run repaired everything it could, when
// the files it checked beyond the stated scope still carry fixable findings.
func reportWithheld(invocation *cohereInvocation, withheld map[string]struct{}, writable formatScope) {
	if len(withheld) == 0 {
		return
	}
	names := make([]string, 0, len(withheld))
	for fileName := range withheld {
		names = append(names, fileName)
	}
	sort.Strings(names)

	const shown = 5
	listed := names
	if len(listed) > shown {
		listed = listed[:shown]
	}
	more := ""
	if len(names) > shown {
		more = fmt.Sprintf(" and %d more", len(names)-shown)
	}

	stated := writable.RequestDescription
	if stated == "" {
		stated = writable.Description
	}
	verb := "were"
	if len(names) == 1 {
		verb = "was"
	}
	fmt.Fprintf(accountOutput(invocation, invocation.streams.errors),
		"note: %d file%s outside %s had fixable findings and %s not rewritten, because only what was stated is written: %s%s\n",
		len(names), plural(len(names)), stated, verb, strings.Join(listed, ", "), more)
	showWarning(invocation)
}

// fixWriteRoot is where the fix phase may write: the project's root, every link resolved, so a file a link leads
// outside it is checked and never written (#td3zta2). A root that cannot be resolved, which the run has already read,
// leaves the zero WriteRoot, so every write is withheld and named rather than made blind, as cohere-go does, and a
// run that writes says so first.
func fixWriteRoot(invocation *cohereInvocation, root string, write bool) write_root.WriteRoot {
	writeRoot, writeRootError := write_root.New(root)
	if writeRootError != nil && write {
		fmt.Fprintf(accountOutput(invocation, invocation.streams.errors), "note: no file will be written: %s\n",
			sentence.FromError(writeRootError))
		showWarning(invocation)
	}
	return writeRoot
}

// oneNamePerRealFile keeps one name for each real file among fileNames, which are sorted, and keeps their order.
//
// A link inside the root is written through to its target (#td3zta2), so a file the program holds under two
// names, its own and a link's, is one file on disk. Fixed once under each name, the second read the text the
// first had written and applied proposals measured against the text before it: on a probe tree prefer-const's
// `let` to `const` landed twice and the parse guard refused the file, and a fix whose stale offsets still parsed
// would have been written. Both names hold the same text, so their proposals are the same, and one name's are
// all the file needs. The name kept is one that is not itself a link where there is one, so the real file is
// named, and otherwise the first in order. A name that cannot be resolved is kept as its own file, and the fix
// phase reports it as it always has. The names let go come back beside them, each with the name kept for its file.
func oneNamePerRealFile(fileNames []string, writeRoot write_root.WriteRoot) ([]string, map[string]string) {
	keptByRealPath := make(map[string]int, len(fileNames))
	kept := make([]string, 0, len(fileNames))
	placeOf := map[string]int{}
	for _, fileName := range fileNames {
		realPath, _, resolveError := writeRoot.Inside(fileName)
		if resolveError != nil {
			kept = append(kept, fileName)
			continue
		}
		index, seen := keptByRealPath[realPath]
		if !seen {
			keptByRealPath[realPath] = len(kept)
			kept = append(kept, fileName)
			continue
		}
		if isLink(kept[index]) && !isLink(fileName) {
			placeOf[kept[index]] = index
			kept[index] = fileName
			continue
		}
		placeOf[fileName] = index
	}
	aliases := make(map[string]string, len(placeOf))
	for fileName, index := range placeOf {
		aliases[fileName] = kept[index]
	}
	return kept, aliases
}

// isLink is whether fileName is itself a symbolic link, as distinct from a file reached through a linked directory.
func isLink(fileName string) bool {
	information, statError := os.Lstat(fileName)
	return statError == nil && information.Mode()&os.ModeSymlink != 0
}

// recordFixedFiles keeps the fix phase's account in the run's summary: on a run that writes, the files it rewrote,
// printed in the views that list them, and the files it would have rewritten and did not, since a link leads each
// outside the root (#td3zta2). Those are the run's gap, in the footer and in --json, as cohere-go's are.
//
// A file that changed between the walk and the fix is the run's gap whether it writes or not, since its findings
// describe bytes that are gone either way (#bxmcf34).
//
// Mutates: invocation what the fix phase wrote, and what it could not, is the run's summary
func recordFixedFiles(invocation *cohereInvocation, summary edit.Summary, root string, write bool) {
	invocation.summary.Gaps.ChangedDuringRun = append(
		invocation.summary.Gaps.ChangedDuringRun,
		summary.ChangedDuringRun...,
	)
	if len(summary.ChangedDuringRun) > 0 {
		// What this run reports of those files is of text they no longer hold, so it is never replayed.
		declineRunCache(invocation, "a file changed during the run")
	}
	if !write {
		return
	}
	invocation.summary.Changed = changedFilesFrom(summary.ChangedFiles, root)
	printChangedFiles(invocation, invocation.streams.output, invocation.summary.Changed)
	for _, file := range summary.NotWritten {
		invocation.summary.Gaps.NotWritten = append(invocation.summary.Gaps.NotWritten,
			notWrittenFile{File: file.FileName, RealPath: file.RealPath})
	}
}

// reportNotWritten names each file a run that writes left as it was because a link leads it outside the
// run's root, with where it really is, as cohere-go names its own (#hwz114g, #td3zta2). Every one,
// never a count alone: a gap nobody can find is half a gap.
func reportNotWritten(out *bufio.Writer, notWritten []edit.NotWrittenFile) {
	for _, file := range notWritten {
		fmt.Fprintf(out, "  not written: %s → %s\n", file.FileName, file.RealPath)
	}
}

// reportChangedDuringRun names each file whose text changed between the walk and the fix: its walk's fixes were
// refused, since their offsets point into bytes it no longer holds, and asked for again against the text in hand
// (#bxmcf34). Its findings above describe the text the walk read.
func reportChangedDuringRun(out *bufio.Writer, changed []string) {
	for _, fileName := range changed {
		fmt.Fprintf(out, "  changed during the run: %s, so its findings describe the text the walk read, and its "+
			"fixes were measured again against the text it holds now\n", fileName)
	}
}

// reportOutsideRepository says how many fixes a whole-tree run did not apply because they sit outside the
// repository the run writes: in the project outside a library the run started in. A repository of its own
// below the run's is the run's to write (#s1jv8bs).
//
// Said every time there are any, because the alternative is the defect this replaces in reverse: a
// run that quietly leaves fixable findings in place reads as a run that fixed everything it could.
func reportOutsideRepository(out *bufio.Writer, fixesByRepository map[string]int) {
	repositories := make([]string, 0, len(fixesByRepository))
	for repository := range fixesByRepository {
		repositories = append(repositories, repository)
	}
	sort.Strings(repositories)
	for _, repository := range repositories {
		count := fixesByRepository[repository]
		noun := "fixes"
		if count == 1 {
			noun = "fix"
		}
		fmt.Fprintf(out, "note: %d %s not applied: in %s, which a run here does not write unless it is named\n",
			count, noun, repository)
	}
}

// speculateFormat starts formatting every candidate at once, on its own workers, and returns at once.
//
// Formatting needs no checker and no program, only each file's text and the options its directory resolves
// to, so it waits on neither the walk nor the type check and can run beside them, on a quarter of the cores
// (speculationWorkers), rather than after the walk. Measured on a large project in October 2026 (#679s763), the pass
// after the walk was 0.5 to 0.6s of a 3.2s cold run, and starting it early takes about 0.17s off: the rest is
// the type check, which then sets the run.
//
// It never writes. Each attempt goes through edit.CheckFile, and a file its formatting left unchanged is kept,
// which is the common case: on a cold run nearly every file is already formatted. A file the printer changed is
// discarded where it came back refused (a TypeScript file, whose rules would be asked about the printed text),
// and, on a run that writes, where it simply changed (a markdown, css or json file, which has none), since the
// path after the walk is what writes it. On a run that writes nothing, write false, that changed file is kept:
// the path after the walk would only settle it again, to the same result. A file the walk then
// proposes a fix for, or whose bytes are not the ones the walk read, is discarded too (keepable), so what is kept
// is exactly what settleInParallel would have computed, and everything else is computed as it always was.
//
// A TypeScript file is formatted from the program's own tree where the program has one of exactly the bytes read,
// already bound, rather than parsed twice more, once by the fix pass's guard and once by the printer (#dk2502g).
// programs is where the program arrives once it is built, or nil. Every other file goes first, so the program
// has the time to be built while they are formatted, and a TypeScript file reached before then is parsed, as
// before: nothing waits for the program.
func speculateFormat(
	candidates []string,
	transform edit.Transform,
	maximumPasses int,
	write bool,
	programs *programOffer,
) *formatSpeculation {
	return speculateFormatOn(candidates, transform, maximumPasses, speculationWorkers(), write, programs)
}

// speculateFormatOn is speculateFormat on a given number of workers.
func speculateFormatOn(
	candidates []string,
	transform edit.Transform,
	maximumPasses int,
	workers int,
	write bool,
	programs *programOffer,
) *formatSpeculation {
	speculation := &formatSpeculation{
		done:     make(chan struct{}),
		attempts: map[string]formatAttempt{},
		read:     map[string]string{},
		stopped:  make(chan struct{}),
	}
	speculation.limit.Store(int32(workers))
	if transform == nil || len(candidates) == 0 || workers == 0 {
		close(speculation.done)
		return speculation
	}
	next := make(chan string, len(candidates))
	for _, fileName := range candidates {
		if !edit.TypeScriptParsable(fileName) {
			next <- fileName
		}
	}
	for _, fileName := range candidates {
		if edit.TypeScriptParsable(fileName) {
			next <- fileName
		}
	}
	close(next)
	var mutex sync.Mutex
	var group sync.WaitGroup
	for worker := range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for {
				select {
				case <-speculation.stopped:
					return
				default:
				}
				if int32(worker) >= speculation.limit.Load() {
					return
				}
				fileName, more := <-next
				if !more {
					return
				}
				first := true
				unproposed := func(_ string, _ string) ([]edit.Proposal, error) {
					if first {
						first = false
						return nil, nil
					}
					return refuseToRelint("", "")
				}
				var result edit.FileResult
				var checkError error
				if tree := programs.unchangedTreeOf(fileName); tree != nil {
					result, checkError = edit.CheckTextSeeded(
						fileName,
						tree.Text(),
						tree,
						unproposed,
						transform,
						maximumPasses,
					)
				} else {
					result, checkError = edit.CheckFileSeeded(
						fileName,
						programs.boundTreeOf(fileName),
						unproposed,
						transform,
						maximumPasses,
					)
				}
				// A changed result is final this early only where the path after the walk would compute it
				// again and do nothing else with it. On a run that writes, that path writes it, and keeping it
				// would report a rewrite that this check, which writes nothing, never made, so it is left
				// there. On a run that writes nothing, that path writes nothing either, and for a markdown,
				// css or json file, which has no rules to re-lint, it formats the same bytes to the same
				// result. On a copy of adamic, where about 4,900 such files would change, keeping them took
				// `--no-fix --format-only` from 115 to 61 CPU-seconds. A TypeScript file's changed result is
				// discarded on every run, since its rules must be asked about the printed text: the check asks
				// unproposed again, which refuses, so it comes back refused.
				// TestANoFixRunFormatsAChangedFileWithNoRulesOnce holds that, reading Ugly.ts formatted twice.
				if errors.Is(checkError, errorRelintRefused) || checkError == nil && result.Changed && write {
					continue
				}
				mutex.Lock()
				speculation.attempts[fileName] = formatAttempt{result: result, formatError: checkError}
				// A changed result's text is what the printer made, not what was read, so it has no entry,
				// and keepable discards it wherever the program holds the file and could tell.
				if !result.Changed {
					speculation.read[fileName] = result.Text
				}
				mutex.Unlock()
			}
		}()
	}
	go func() {
		group.Wait()
		close(speculation.done)
	}()
	return speculation
}

// speculationWorkers is how many files speculateFormat formats at once: a quarter of the cores, and none
// when the parallel pass is off. The walk and the type check have every core besides, and the type check is
// what a cold run waits on once formatting has left the critical path. Measured on a large project (#679s763), load 7
// to 15, interleaved: 4 workers 3.02s median against 3.19s without speculating, 8 workers 3.12s and 16 workers
// 3.13s, the type check slowing from 1.6s to 2.2s as more formatting competed with it.
func speculationWorkers() int {
	if parallelFormatWorkers() == 0 {
		return 0
	}
	return max(runtime.GOMAXPROCS(0)/4, 1)
}
