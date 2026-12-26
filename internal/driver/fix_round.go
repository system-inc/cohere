package driver

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fixRound is one round of fixes over a program (applyProposedFixes): what it was asked for, and what its steps hand
// each other. It ends with the round. What the guard keeps after it is proposed's alone.
type fixRound struct {
	invocation    *cohereInvocation
	callerContext context.Context
	graph         *program.Graph
	projectFiles  []*ast.SourceFile
	rules         []rule.Entry
	// writable, repositoryRoot and writeRoot are where the run may write, and write is whether it does.
	writable       formatScope
	repositoryRoot string
	writeRoot      write_root.WriteRoot
	write          bool
	maximumPasses  int
	early          *earlyFormat
	runtimeHoldOf  func() (runtimeFixHold, error)
	guard          *typeGuard
	restated       []restatedSettings

	// transform and formatCandidates come from the format scope, which formatPlan draws (takePlan). Without an early
	// pass they are needed before the walk, to start the speculation. With one, the speculation is already running from
	// the early pass's own scope and the walk needs neither, so they are taken only once the walk is done: on a cold
	// run of a large project the scope was ready 36 to 51ms after the graph, and the walk used to wait for it
	// (#g3046x5).
	formatPlan       func() (edit.Transform, []string)
	planTaken        bool
	transform        edit.Transform
	formatCandidates []string
	lineEndings      *crlfFiles
	// speculation is the files formatted beside the walk as if no rule proposed anything for them.
	speculation *formatSpeculation

	result  program.Result
	crashes *fixCrashes

	proposed *proposedFixes
	// proposedBy is the findings those repairs are of, for the guard to say which it held.
	proposedBy map[string][]rule.Diagnostic
	// measuredOn is each file's digest of the text the walk read, which its proposals carry, so the child refuses them
	// against any other text (#bxmcf34). Hashed once per file with proposals.
	measuredOn        map[string]edit.Digest
	withheld          map[string]struct{}
	outsideRepository map[string]int
	// held is the repairs a runtime holds and those the walk held (heldByWalk), onMadeUpTypes those that may rest on a
	// type the checker made up, and carried those the round before held for a type error, which this one leaves held.
	held          []heldRepair
	onMadeUpTypes []heldRepair
	carried       []heldRepair

	// fileNames is the files the round goes over, sorted, each under one name, and aliases the other names of them.
	fileNames []string
	aliases   map[string]string
	// judged is the files a rule fixed, which wait for the guard, and results what became of each of fileNames.
	judged  *judgedFiles
	results []edit.FileResult
	outcome fixOutcome
	// heldLater is the files a pass after the walk's held a fix in, which no finding of the walk may say.
	heldLater sync.Map
	// silenced is the code that no fix and no formatting may part from its disable comment.
	silenced *silencedCode
}

// takePlan asks for the transform and the files it may format, once. Every line it is given is counted on the way into
// the formatter, so a checkout git wrote with CRLF is named once rather than left to read as unformatted files.
func (round *fixRound) takePlan() {
	if round.planTaken {
		return
	}
	round.planTaken = true
	round.transform, round.formatCandidates = round.formatPlan()
	if round.transform != nil {
		round.transform = round.lineEndings.observing(round.transform)
	}
}

// collect takes a finding's repairs to the file they are in.
func (round *fixRound) collect(fileName string, diagnostic rule.Diagnostic) {
	digest, hashed := round.measuredOn[fileName]
	if !hashed {
		digest = edit.DigestOf(diagnostic.SourceFile.Text())
		round.measuredOn[fileName] = digest
	}
	round.proposed.byFileName[fileName] = append(round.proposed.byFileName[fileName], edit.Proposal{
		RuleName:   diagnostic.RuleName,
		Fixes:      diagnostic.Fixes,
		MeasuredOn: digest,
		AskedOnce: round.proposed.typed[diagnostic.RuleName] || round.proposed.heldForRuntimes(fileName,
			diagnostic.RuleName),
	})
	round.proposedBy[fileName] = append(round.proposedBy[fileName], diagnostic)
}

// watched runs process on a file and says when it takes too long.
func (round *fixRound) watched(fileName string, process func() (edit.FileResult, error)) (edit.FileResult, error) {
	return watchedFile(
		round.invocation.streams.errorsFile,
		&round.invocation.streams.delivery,
		slowFixNotice,
		fileName,
		process,
	)
}

// walk runs the rules over the files in scope, with the format pass beside it.
//
// This is the run's first walk over the program, since fix is phase 2 and lint runs after phase 3, and it is
// returned so the lint phase can reuse it rather than repeat it: measured on a large project a run costs
// roughly a fixed 0.9s plus 1.1s per walk, so it is about a third of a default run.
//
// Returning the result rather than dropping it is what lets the caller decide. That decision is
// the caller's and not the round's, because only the caller knows whether anything was
// rewritten afterward: a file rewritten here makes these diagnostics describe bytes that no
// longer exist.
//
// No program file in scope is a run about files the program does not hold, such as
// `cohere --fix --format notes.md`, and there are no rules to ask. Walking anyway refused the empty
// set ("nothing to walk"), which bailed the phase before the format candidates below were ever
// formatted, so naming a .md, .css, .json or .graphql formatted nothing. The empty result is not
// handed on as a walk: the caller reuses it only when projectFiles is non-empty.
func (round *fixRound) walk() error {
	if round.early == nil {
		round.takePlan()
	}

	// The format pass starts now, beside the walk and the type check the walk does, rather than after them (#679s763).
	// Every format candidate is formatted as if no rule proposed anything for it; after the walk, a result
	// is kept only for a file the walk proposed nothing for and whose bytes are the ones the walk read,
	// and every other file takes the path it always took. See speculateFormat.
	if round.early != nil {
		// Begun during the graph build on every idle core; the walk wants the cores now, so it keeps the share it
		// always had. See startEarlyFormat.
		round.early.narrow(speculationWorkers())
	} else {
		var programs programOffer
		if round.graph != nil {
			programs.offer(round.graph)
		}
		round.speculation = speculateFormat(round.formatCandidates, round.transform, round.maximumPasses, round.write,
			&programs)
	}

	if len(round.projectFiles) > 0 {
		walked, walkError := round.graph.Walk(round.callerContext, round.projectFiles, round.rules)
		if walkError != nil {
			if round.early != nil {
				round.speculation = round.early.speculationOf()
			}
			round.speculation.wait()
			return fmt.Errorf("collecting proposals: %w", walkError)
		}
		// Before anything the walk prints, so the scope's own notes come where they always came.
		round.takePlan()
		reportForeignCheckers(round.invocation, round.graph, walked, len(round.projectFiles))
		reportTestCheckers(round.invocation, round.graph)
		round.result = walked
	}
	round.takePlan()
	if round.early != nil {
		round.speculation = round.early.speculationOf()
	}
	// Nothing else wants the cores now on a run whose walk did the type check, and on a run with no program, which
	// has no walk to overlap and no type check beside it, so settleInParallel takes what the speculation has not
	// begun on every core. Left running, a quarter of them set the run's end: on a copy of adamic,
	// `--no-fix --no-cache --format-only` spent 61 CPU-seconds in 28 to 38s of wall (#9h6g0s3). A run with a
	// program and no fused check keeps its speculation, since its type check is still running beside it.
	if round.graph == nil || round.graph.FusedCheck != nil {
		round.speculation.stop()
	}
	return nil
}

// group takes each repair to its file, or holds or withholds it and says why.
func (round *fixRound) group() error {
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
	round.proposed.byFileName = map[string][]edit.Proposal{}
	round.proposedBy = map[string][]rule.Diagnostic{}
	round.measuredOn = map[string]edit.Digest{}
	round.withheld = map[string]struct{}{}
	round.outsideRepository = map[string]int{}
	if slices.ContainsFunc(round.result.Diagnostics, func(diagnostic rule.Diagnostic) bool {
		return diagnostic.SourceFile != nil && len(diagnostic.Fixes) > 0 &&
			(round.proposed.readsProgram[diagnostic.RuleName] || diagnostic.RuleName == settings.UnusedDisable)
	}) {
		hold, holdError := round.runtimeHoldOf()
		if holdError != nil {
			round.speculation.wait()
			return holdError
		}
		round.proposed.runtimeHold = hold
	}
	if len(round.projectFiles) > 0 {
		round.proposed.madeUp = repairsOnMadeUpTypes(round.callerContext, round.graph)
	}

	// The repairs the runtimes are asked about, which land only if every one that judges them lets them.
	var askable []repairCandidate
	for _, diagnostic := range round.result.Diagnostics {
		if held := heldByWalk(diagnostic); held != (fixHeld{}) {
			if fileName := filepath.Clean(diagnostic.SourceFile.FileName().AsString()); round.mayWrite(fileName) {
				round.held = append(round.held, heldRepairOf(
					repairCandidate{fileName: fileName, diagnostic: diagnostic}, held))
			}
			continue
		}
		if diagnostic.SourceFile == nil || len(diagnostic.Fixes) == 0 {
			continue
		}
		// A warning-only directive repair is available to --fix, but must not turn --no-fix red.
		if !round.write && diagnostic.RuleName == settings.UnusedDisable &&
			unusedDisableSeverity(
				round.graph.LintConfiguration,
				diagnostic.SourceFile.FileName().AsString(),
			) == settings.SeverityWarn {
			continue
		}
		// In the form the format scope holds, since both halves of the union below are keyed by it. The
		// compiler names a file `C:/work/a.ts` and the walk `C:\work\a.ts` on Windows, and one file under
		// both names was fixed under one and formatted under the other, from the text before its fixes.
		// Clean converts the separators there and changes nothing elsewhere.
		fileName := filepath.Clean(diagnostic.SourceFile.FileName().AsString())
		if !round.writable.Everything && !round.writable.includes(fileName) {
			round.withheld[fileName] = struct{}{}
			continue
		}
		if round.writable.Everything && round.repositoryRoot != "" {
			if elsewhere := unwritableRepository(round.repositoryRoot, fileName); elsewhere != "" {
				round.outsideRepository[elsewhere]++
				continue
			}
		}
		if stillHeld := round.guard.stillHeld(diagnostic); stillHeld != (fixHeld{}) {
			round.carried = append(round.carried, heldRepairOf(
				repairCandidate{fileName: fileName, diagnostic: diagnostic}, stillHeld))
			round.proposedBy[fileName] = append(round.proposedBy[fileName], diagnostic)
			continue
		}
		if round.proposed.madeUp != (fixHeld{}) && restsOnTypes(diagnostic.RuleName, round.proposed.typed) {
			round.onMadeUpTypes = append(round.onMadeUpTypes, heldRepairOf(
				repairCandidate{fileName: fileName, diagnostic: diagnostic}, round.proposed.madeUp))
			continue
		}
		if round.proposed.heldForRuntimes(fileName, diagnostic.RuleName) {
			askable = append(askable, repairCandidate{fileName: fileName, diagnostic: diagnostic})
			continue
		}
		round.collect(fileName, diagnostic)
	}
	verdicts, askError := askRuntimes(round.callerContext, round.proposed.runtimeHold, askable, round.rules)
	if askError != nil {
		round.speculation.wait()
		return askError
	}
	for index, candidate := range askable {
		if verdicts[index] != (fixHeld{}) {
			round.held = append(round.held, heldRepairOf(candidate, verdicts[index]))
			continue
		}
		round.collect(candidate.fileName, candidate.diagnostic)
	}
	for _, file := range round.restated {
		repair, isRepairable := file.repair()
		if !isRepairable {
			continue
		}
		if elsewhere := unwritableRepository(round.repositoryRoot, file.path); elsewhere != "" {
			round.outsideRepository[elsewhere]++
			continue
		}
		fileName := filepath.Clean(file.path)
		round.proposed.byFileName[fileName] = append(round.proposed.byFileName[fileName], repair)
	}
	round.outcome = fixOutcome{
		failures:          map[string]error{},
		walk:              round.result,
		lineEndings:       round.lineEndings,
		held:              slices.Concat(round.held, round.carried, round.onMadeUpTypes),
		withheld:          round.withheld,
		outsideRepository: round.outsideRepository,
	}
	return nil
}

// mayWrite is whether fileName is one the run writes, so a repair held there is one it would have made.
func (round *fixRound) mayWrite(fileName string) bool {
	if !round.writable.Everything {
		return round.writable.includes(fileName)
	}
	return round.repositoryRoot == "" || unwritableRepository(round.repositoryRoot, fileName) == ""
}

// nameFiles decides which files the round goes over, and is false when there is none.
func (round *fixRound) nameFiles() bool {
	// The file set is the union of "something proposed a fix here" and "this file can be formatted",
	// and the union rather than the intersection is the whole point. Fixing is driven by findings, so
	// it only visits files a rule complained about. Formatting is not: a file can be perfectly correct
	// and badly formatted, and a formatter that only ran where a rule had already fired would never
	// touch most of a tree while reporting a clean run.
	//
	// When no transform is configured the union collapses back to the files with proposals, so a
	// fix-only run costs exactly what it did before.
	candidates := map[string]struct{}{}
	for fileName := range round.proposed.byFileName {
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
	for _, fileName := range round.formatCandidates {
		candidates[fileName] = struct{}{}
	}

	if len(candidates) == 0 {
		round.speculation.wait()
		return false
	}

	// A file a round before found under several names is one under all of them here too, whichever of them has a
	// repair, so the program over the fixes holds the same text under each.
	for link, kept := range round.guard.linkNames() {
		_, hasLink := candidates[link]
		_, hasKept := candidates[kept]
		if hasLink || hasKept {
			candidates[link], candidates[kept] = struct{}{}, struct{}{}
		}
	}

	// Sorted so a run is reproducible and a diff of two runs is readable.
	round.fileNames = make([]string, 0, len(candidates))
	for fileName := range candidates {
		round.fileNames = append(round.fileNames, fileName)
	}
	sort.Strings(round.fileNames)
	names, links := oneNamePerRealFile(round.fileNames, round.writeRoot)
	round.fileNames = names
	round.aliases = links
	round.guard.learnLinks(round.aliases)

	// linted is every file the walk ran the rules over, in the form the candidates are keyed by.
	round.proposed.linted = make(map[string]bool, len(round.projectFiles))
	for _, sourceFile := range round.projectFiles {
		round.proposed.linted[filepath.Clean(sourceFile.FileName().AsString())] = true
	}
	return true
}
