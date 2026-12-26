package driver

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
	round := &fixRound{
		invocation: invocation, callerContext: callerContext, graph: graph, projectFiles: projectFiles, rules: rules,
		formatPlan: formatPlan, writable: writable, repositoryRoot: repositoryRoot, writeRoot: writeRoot,
		maximumPasses: maximumPasses, write: write, early: early, runtimeHoldOf: runtimeHoldOf, guard: guard,
		restated: restated,
		proposed: &proposedFixes{graph: graph, writable: writable, repositoryRoot: repositoryRoot, write: write},
	}
	round.proposed.readsProgram = map[string]bool{}
	round.proposed.typed = typedRules(round.rules)
	for _, subject := range round.rules {
		if subject.NeedsTypeChecker || subject.ProgramReads != 0 {
			round.proposed.readsProgram[subject.Name] = true
		}
	}

	// Counted on the way into the formatter, so a checkout git wrote with CRLF is named once below rather
	// than left to read as a tree of unformatted files.
	round.lineEndings = &crlfFiles{}
	if round.early != nil {
		round.lineEndings = round.early.lineEndings
	}
	round.crashes = &fixCrashes{}
	// Once the guard is done too, since it asks the rules again about each file it leaves a fix out of.
	defer func() { done.crashes = slices.Concat(crashesFrom(round.result.Coverage), round.crashes.sorted()) }()
	if walkError := round.walk(); walkError != nil {
		return fixOutcome{}, walkError
	}

	if groupError := round.group(); groupError != nil {
		return fixOutcome{}, groupError
	}

	if !round.nameFiles() {
		return round.outcome, nil
	}

	round.settle()

	if judgeError := round.judge(); judgeError != nil {
		return fixOutcome{}, judgeError
	}
	if round.write {
		round.guard.keepWhenLanded(round.results)
	}

	round.outcome.results = round.results
	round.outcome.hasOldHolds = round.holdsInWhatItWrote()
	return round.outcome, nil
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
